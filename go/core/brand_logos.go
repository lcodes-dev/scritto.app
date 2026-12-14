package core

// Brand logos (BIMI): a domain can publish its logo in DNS. The logo is only
// shown when the email passed DMARC, so nobody can borrow another brand's logo.

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"scritto/mailmessage"
)

const largestLogoInBytes = 32 * 1024
const largestIconInBytes = 96 * 1024

// logoOfVerifiedSender is the logo of the sender's domain as a list shows it:
// only for an email that passed DMARC.
const logoOfVerifiedSender = `(SELECT logo_data_address FROM brand_logos
      WHERE newest.sender_is_verified AND brand_logos.domain = substr(newest.sender_address, instr(newest.sender_address, '@') + 1))`

// readBrandLogo: lookedUp is false while the domain was never looked up.
func readBrandLogo(runner sqlRunner, domain string) (logo sql.NullString, lookedUp bool, err error) {
	lookedUp, err = queryOptional(runner, "SELECT logo_data_address FROM brand_logos WHERE domain = ?1", []any{domain}, &logo)
	return logo, lookedUp, err
}

// senderPassedDMARC: an email passed DMARC when the receiving server says so.
func senderPassedDMARC(parsed *mailmessage.Message) bool {
	results, found := parsed.Headers.GetRaw("Authentication-Results")
	return found && strings.Contains(strings.ToLower(results), "dmarc=pass")
}

// readDomainsToLookUp are domains of verified senders whose logo was never looked up, a few at a time.
func readDomainsToLookUp(runner sqlRunner) ([]string, error) {
	return queryStrings(runner, `SELECT DISTINCT lower(substr(sender_address, instr(sender_address, '@') + 1)) AS domain FROM messages
         WHERE sender_is_verified AND mailbox NOT IN ('sent', 'trash', 'spam')
           AND domain NOT IN (SELECT domain FROM brand_logos)
         LIMIT 25`)
}

// sendersCheckedAtEachSync: how many emails saved before DMARC was kept are checked again at each sync.
const sendersCheckedAtEachSync = 2000

// checkSendersOfOlderMail reads the Authentication-Results of mail saved before Scritto kept who passed
// DMARC, the newest first, so their logos show in lists too.
func (scritto *Scritto) checkSendersOfOlderMail() error {
	type unchecked struct{ id, rawMessageFile string }
	emails, err := queryAll(scritto.screens, func(rows *sql.Rows) (unchecked, error) {
		var email unchecked
		return email, rows.Scan(&email.id, &email.rawMessageFile)
	}, `SELECT id, raw_message_file FROM messages WHERE NOT sender_was_checked AND mailbox NOT IN ('sent', 'trash')
         ORDER BY received_at DESC LIMIT ?1`, sendersCheckedAtEachSync)
	if err != nil {
		return err
	}
	for _, email := range emails {
		passed := false
		if raw, err := readSavedMessage(scritto.savedMessages.folder, email.rawMessageFile); err == nil {
			if headerEnd := strings.Index(string(raw), "\r\n\r\n"); headerEnd > 0 {
				raw = raw[:headerEnd+4]
			}
			if parsed, isParsed := mailmessage.Parse(raw); isParsed {
				passed = senderPassedDMARC(parsed)
			}
		}
		_, err := scritto.changes.Exec("UPDATE messages SET sender_was_checked = 1, sender_is_verified = sender_is_verified OR ?2 WHERE id = ?1",
			email.id, passed)
		if err != nil {
			return err
		}
	}
	return nil
}

func saveBrandLogo(runner sqlRunner, domain string, logo string) error {
	var value any
	if logo != "" {
		value = logo
	}
	_, err := runner.Exec("INSERT OR REPLACE INTO brand_logos (domain, logo_data_address) VALUES (?1, ?2)", domain, value)
	return err
}

// personalMailDomains give addresses to people, not brands: their mail shows initials.
var personalMailDomains = []string{"gmail.com", "googlemail.com", "icloud.com", "me.com", "mac.com", "outlook.com", "hotmail.com",
	"hotmail.it", "live.com", "live.it", "msn.com", "yahoo.com", "yahoo.it", "libero.it", "virgilio.it", "tiscali.it", "alice.it",
	"tin.it", "fastwebnet.it", "proton.me", "protonmail.com", "fastmail.com", "aol.com", "gmx.com", "gmx.de", "web.de"}

// lookUpBrandLogo returns the logo as a data address, or "" when there is none: the BIMI logo of the
// domain or of the domain it belongs to, or else the icon the website gives phones.
func lookUpBrandLogo(domain string) (string, error) {
	if slices.Contains(personalMailDomains, mainDomain(domain)) {
		return "", nil
	}
	for _, owner := range []string{domain, mainDomain(domain)} {
		if logo, err := lookUpBIMILogo(owner); err != nil || logo != "" {
			return logo, err
		}
	}
	return lookUpWebsiteIcon(mainDomain(domain))
}

// lookUpWebsiteIcon is the icon the domain's website names for phones (apple-touch-icon), or its largest
// PNG or SVG icon, a square picture most brands publish.
func lookUpWebsiteIcon(domain string) (string, error) {
	for _, home := range []string{"https://www." + domain + "/", "https://" + domain + "/"} {
		addresses := iconAddressesOnPage(home)
		addresses = append(addresses, home+"apple-touch-icon.png", home+"favicon.ico")
		for _, address := range addresses {
			if icon := downloadIcon(address); icon != "" {
				return icon, nil
			}
		}
	}
	return "", nil
}

var iconLinkPattern = regexp.MustCompile(`(?is)<link\b[^>]*>`)
var attributePattern = regexp.MustCompile(`(?is)\b(rel|href|sizes|type)\s*=\s*("[^"]*"|'[^']*'|[^\s>]+)`)

// iconAddressesOnPage are the icons a page links to, the best first: apple-touch-icon, then by size.
func iconAddressesOnPage(page string) []string {
	response, err := browserGet(page)
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	html, _ := io.ReadAll(io.LimitReader(response.Body, 512*1024))
	base := response.Request.URL
	var icons []siteIcon
	for _, link := range iconLinkPattern.FindAllString(string(html), -1) {
		attributes := map[string]string{}
		for _, match := range attributePattern.FindAllStringSubmatch(link, -1) {
			attributes[strings.ToLower(match[1])] = strings.Trim(match[2], `"'`)
		}
		rel := strings.ToLower(attributes["rel"])
		if rel == "manifest" && attributes["href"] != "" {
			if manifest, err := base.Parse(attributes["href"]); err == nil {
				for _, icon := range iconsOfManifest(manifest) {
					icons = append(icons, icon)
				}
			}
			continue
		}
		if !strings.Contains(rel, "icon") || attributes["href"] == "" {
			continue
		}
		address, err := base.Parse(attributes["href"])
		if err != nil || address.Scheme != "https" {
			continue
		}
		score := 0
		if strings.Contains(rel, "apple-touch-icon") {
			score = 1000
		}
		if size, _, found := strings.Cut(attributes["sizes"], "x"); found {
			if pixels, err := strconv.Atoi(size); err == nil {
				score += pixels
			}
		}
		if strings.HasSuffix(strings.ToLower(address.Path), ".ico") {
			score -= 500
		}
		icons = append(icons, siteIcon{address.String(), score})
	}
	slices.SortStableFunc(icons, func(one, other siteIcon) int { return other.score - one.score })
	addresses := []string{}
	for _, icon := range icons {
		addresses = append(addresses, icon.address)
	}
	return addresses
}

type siteIcon struct {
	address string
	score   int
}

// iconsOfManifest are the icons a web app manifest lists, which are often the largest a site has.
func iconsOfManifest(manifest *url.URL) []siteIcon {
	response, err := browserGet(manifest.String())
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	var listed struct {
		Icons []struct {
			Source string `json:"src"`
			Sizes  string `json:"sizes"`
		} `json:"icons"`
	}
	if json.NewDecoder(io.LimitReader(response.Body, 64*1024)).Decode(&listed) != nil {
		return nil
	}
	icons := []siteIcon{}
	for _, listedIcon := range listed.Icons {
		address, err := manifest.Parse(listedIcon.Source)
		if err != nil || address.Scheme != "https" {
			continue
		}
		score := 900
		if size, _, found := strings.Cut(listedIcon.Sizes, "x"); found {
			if pixels, err := strconv.Atoi(size); err == nil && pixels <= 512 {
				score += pixels
			}
		}
		icons = append(icons, siteIcon{address.String(), score})
	}
	return icons
}

// browserGet fetches as a browser does: some websites turn other programs away.
func browserGet(address string) (*http.Response, error) {
	request, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", browserUserAgent)
	return publicInternetClient().Do(request)
}

const browserUserAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15"

// pngInsideIcon is the largest PNG picture inside an .ico file, as modern favicons hold them.
func pngInsideIcon(icon []byte) []byte {
	if len(icon) < 6 || icon[0] != 0 || icon[1] != 0 || icon[2] != 1 {
		return nil
	}
	count := int(icon[4]) | int(icon[5])<<8
	var best []byte
	bestSide := -1
	for index := range count {
		entry := 6 + index*16
		if entry+16 > len(icon) {
			break
		}
		side := int(icon[entry])
		if side == 0 {
			side = 256
		}
		size := int(icon[entry+8]) | int(icon[entry+9])<<8 | int(icon[entry+10])<<16 | int(icon[entry+11])<<24
		offset := int(icon[entry+12]) | int(icon[entry+13])<<8 | int(icon[entry+14])<<16 | int(icon[entry+15])<<24
		if offset < 0 || size <= 0 || offset+size > len(icon) || !strings.HasPrefix(string(icon[offset:]), "\x89PNG") {
			continue
		}
		if side > bestSide {
			best, bestSide = icon[offset:offset+size], side
		}
	}
	return best
}

// downloadIcon is the icon at address as a data address, or "" when it isn't a PNG or SVG picture.
func downloadIcon(address string) string {
	response, err := browserGet(address)
	if err != nil {
		return ""
	}
	defer response.Body.Close()
	icon, err := readAtMost(response.Body, largestIconInBytes)
	if err != nil || response.StatusCode >= 400 {
		return ""
	}
	if inside := pngInsideIcon(icon); inside != nil {
		icon = inside
	}
	switch {
	case strings.HasPrefix(string(icon), "\x89PNG") && len(icon) > 24 && int(icon[18])<<8|int(icon[19]) < 32:
		// Too small to look sharp in a list.
		return ""
	case strings.HasPrefix(string(icon), "\x89PNG"):
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(icon)
	case strings.Contains(string(icon), "<svg"):
		return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(icon)
	}
	return ""
}

func lookUpBIMILogo(domain string) (string, error) {
	records, err := net.LookupTXT("default._bimi." + domain + ".")
	if err != nil {
		return "", nil
	}
	logoAddress := ""
	for _, record := range records {
		if address, found := logoAddressInBIMIRecord(record); found {
			logoAddress = address
			break
		}
	}
	if logoAddress == "" {
		return "", nil
	}
	response, err := publicInternetClient().Get(logoAddress)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		return "", fmt.Errorf("status %d", response.StatusCode)
	}
	logo, err := readAtMost(response.Body, largestLogoInBytes)
	if err != nil {
		return "", fmt.Errorf("the logo of %s is too large", domain)
	}
	if !strings.Contains(string(logo), "<svg") {
		return "", fmt.Errorf("the logo of %s is not an SVG image", domain)
	}
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(logo), nil
}

// logoAddressInBIMIRecord reads `v=BIMI1; l=https://example.com/logo.svg; a=...`.
func logoAddressInBIMIRecord(record string) (string, bool) {
	tags := strings.Split(record, ";")
	if !strings.EqualFold(strings.TrimSpace(tags[0]), "v=BIMI1") {
		return "", false
	}
	for _, tag := range tags[1:] {
		if address, found := strings.CutPrefix(strings.TrimSpace(tag), "l="); found {
			if strings.HasPrefix(address, "https://") {
				return address, true
			}
			return "", false
		}
	}
	return "", false
}
