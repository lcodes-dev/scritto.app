package core

// Brand logos (BIMI): a domain can publish its logo in DNS. The logo is only
// shown when the email passed DMARC, so nobody can borrow another brand's logo.

import (
	"database/sql"
	"encoding/base64"
	"fmt"
	"io"
	"net"
	"net/http"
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

// readDomainsToLookUp are domains of verified senders in the inbox whose logo
// was never looked up, a few at a time.
func readDomainsToLookUp(runner sqlRunner) ([]string, error) {
	return queryStrings(runner, `SELECT DISTINCT substr(sender_address, instr(sender_address, '@') + 1) AS domain FROM messages
         WHERE sender_is_verified AND mailbox = 'inbox'
           AND domain NOT IN (SELECT domain FROM brand_logos)
         LIMIT 10`)
}

func saveBrandLogo(runner sqlRunner, domain string, logo string) error {
	var value any
	if logo != "" {
		value = logo
	}
	_, err := runner.Exec("INSERT OR REPLACE INTO brand_logos (domain, logo_data_address) VALUES (?1, ?2)", domain, value)
	return err
}

// lookUpBrandLogo returns the logo as a data address, or "" when there is none: the BIMI logo of the
// domain or of the domain it belongs to, or else the icon the website gives phones.
func lookUpBrandLogo(domain string) (string, error) {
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
		addresses = append(addresses, home+"apple-touch-icon.png")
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
	request, err := http.NewRequest(http.MethodGet, page, nil)
	if err != nil {
		return nil
	}
	request.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 14_0) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15")
	response, err := publicInternetClient().Do(request)
	if err != nil {
		return nil
	}
	defer response.Body.Close()
	html, _ := io.ReadAll(io.LimitReader(response.Body, 512*1024))
	base := response.Request.URL
	type icon struct {
		address string
		score   int
	}
	var icons []icon
	for _, link := range iconLinkPattern.FindAllString(string(html), -1) {
		attributes := map[string]string{}
		for _, match := range attributePattern.FindAllStringSubmatch(link, -1) {
			attributes[strings.ToLower(match[1])] = strings.Trim(match[2], `"'`)
		}
		rel := strings.ToLower(attributes["rel"])
		if !strings.Contains(rel, "icon") || attributes["href"] == "" || strings.HasSuffix(strings.ToLower(attributes["href"]), ".ico") {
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
		icons = append(icons, icon{address.String(), score})
	}
	slices.SortStableFunc(icons, func(one, other icon) int { return other.score - one.score })
	addresses := []string{}
	for _, icon := range icons {
		addresses = append(addresses, icon.address)
	}
	return addresses
}

// downloadIcon is the icon at address as a data address, or "" when it isn't a PNG or SVG picture.
func downloadIcon(address string) string {
	response, err := publicInternetClient().Get(address)
	if err != nil {
		return ""
	}
	defer response.Body.Close()
	icon, err := readAtMost(response.Body, largestIconInBytes)
	if err != nil || response.StatusCode >= 400 {
		return ""
	}
	switch {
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
