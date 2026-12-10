package core

// Brand logos (BIMI): a domain can publish its logo in DNS. The logo is only
// shown when the email passed DMARC, so nobody can borrow another brand's logo.

import (
	"database/sql"
	"encoding/base64"
	"fmt"
	"net"
	"strings"

	"scritto/mailmessage"
)

const largestLogoInBytes = 32 * 1024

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

// lookUpBrandLogo returns the logo as a data address, or "" when the domain publishes none.
func lookUpBrandLogo(domain string) (string, error) {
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
