package core

// Warnings shown above an email that looks like it pretends to come from
// someone else. No guessing with AI: each hint is a plain rule a person can
// check in the email's headers.

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// imitatedBrands are brands whose names and domains are often imitated.
var imitatedBrands = []struct{ name, domain string }{
	{"PayPal", "paypal.com"},
	{"Apple", "apple.com"},
	{"iCloud", "icloud.com"},
	{"Google", "google.com"},
	{"Gmail", "gmail.com"},
	{"Microsoft", "microsoft.com"},
	{"Outlook", "outlook.com"},
	{"Amazon", "amazon.com"},
	{"Netflix", "netflix.com"},
	{"Facebook", "facebook.com"},
	{"Instagram", "instagram.com"},
	{"LinkedIn", "linkedin.com"},
	{"DHL", "dhl.com"},
	{"UPS", "ups.com"},
	{"FedEx", "fedex.com"},
	{"Poste Italiane", "poste.it"},
	{"Intesa Sanpaolo", "intesasanpaolo.com"},
	{"UniCredit", "unicredit.it"},
	{"Agenzia delle Entrate", "agenziaentrate.gov.it"},
	{"Revolut", "revolut.com"},
}

type senderToCheck struct {
	displayName    string
	address        string
	replyToAddress *string
	// authenticationResults is the Authentication-Results header the person's provider added.
	authenticationResults *string
	// isKnown: someone the person wrote to or allowed.
	isKnown bool
}

func phishingHints(sender senderToCheck) []string {
	domain := domainOf(sender.address)
	hints := []string{}

	if sender.authenticationResults != nil && strings.Contains(strings.ToLower(*sender.authenticationResults), "dmarc=fail") {
		hints = append(hints, domain+" couldn't confirm that this email really comes from it.")
	}

	if sender.replyToAddress != nil && mainDomain(domainOf(*sender.replyToAddress)) != mainDomain(domain) {
		hints = append(hints, fmt.Sprintf("Replies go to %s, not to %s.", *sender.replyToAddress, sender.address))
	}

	for _, word := range strings.Fields(sender.displayName) {
		if !strings.Contains(word, "@") {
			continue
		}
		nameAddress := strings.ToLower(strings.TrimFunc(word, func(character rune) bool { return !isAlphanumeric(character) }))
		if nameAddress != strings.ToLower(sender.address) {
			hints = append(hints, fmt.Sprintf("The name shows %s, but the email comes from %s.", nameAddress, sender.address))
		}
		break
	}

	senderMainDomain := mainDomain(domain)
	for _, brand := range imitatedBrands {
		if senderMainDomain == brand.domain || isCountryDomainOf(senderMainDomain, brand.domain) {
			continue
		}
		brandLabel := strings.Split(brand.domain, ".")[0]
		senderLabel := strings.Split(senderMainDomain, ".")[0]
		// A short brand without one of its letters is often a word of its own: "post" and "mail" aren't
		// meant to look like "poste" and "gmail".
		isAWordOfItsOwn := len(brandLabel) <= 5 && len(senderLabel) < len(brandLabel)
		looksLikeTheBrand := (len(brandLabel) >= 4 && !isAWordOfItsOwn && editDistance(senderLabel, brandLabel) == 1) ||
			slices.Contains(strings.Split(senderLabel, "-"), brandLabel) && senderLabel != brandLabel
		if looksLikeTheBrand {
			hints = append(hints, fmt.Sprintf("%s looks like %s, but it's a different address.", domain, brand.domain))
		} else if !sender.isKnown && namesTheBrand(sender.displayName, brand.name) {
			hints = append(hints, fmt.Sprintf("The name says %s, but the email doesn't come from %s.", brand.name, brand.domain))
		}
	}
	return hints
}

// isCountryDomainOf: amazon.it, amazon.de and amazon.co.uk are Amazon's own, as amazon.com is.
func isCountryDomainOf(domain string, brandDomain string) bool {
	label, ending, _ := strings.Cut(domain, ".")
	brandLabel, _, _ := strings.Cut(brandDomain, ".")
	countryCode := ending[strings.LastIndex(ending, ".")+1:]
	return label == brandLabel && len(countryCode) == 2 && !strings.Contains(strings.TrimSuffix(ending, "."+countryCode), ".") &&
		(ending == countryCode || strings.HasPrefix(ending, "co.") || strings.HasPrefix(ending, "com."))
}

func isAlphanumeric(character rune) bool {
	return unicode.IsLetter(character) || unicode.IsNumber(character)
}

func namesTheBrand(displayName string, brand string) bool {
	words := strings.FieldsFunc(strings.ToLower(displayName), func(character rune) bool { return !isAlphanumeric(character) })
	brandWords := strings.Split(strings.ToLower(brand), " ")
	for start := 0; start+len(brandWords) <= len(words); start++ {
		if slices.Equal(words[start:start+len(brandWords)], brandWords) {
			return true
		}
	}
	return false
}

func domainOf(address string) string {
	return strings.ToLower(address[strings.LastIndex(address, "@")+1:])
}

// mainDomain is the part of a domain someone registered: "mail.paypal.com" is "paypal.com",
// "news.bbc.co.uk" is "bbc.co.uk".
func mainDomain(domain string) string {
	labels := strings.Split(domain, ".")
	labelCount := 2
	if len(labels) >= 3 && slices.Contains([]string{"co", "com", "gov", "org", "ac", "net", "edu"}, labels[len(labels)-2]) {
		labelCount = 3
	}
	return strings.Join(labels[max(0, len(labels)-labelCount):], ".")
}

// editDistance is how many letters to add, remove or change to turn one word into the other.
func editDistance(first string, second string) int {
	secondRunes := []rune(second)
	previousRow := make([]int, len(secondRunes)+1)
	for column := range previousRow {
		previousRow[column] = column
	}
	row := 0
	for _, firstRune := range first {
		rowValues := []int{row + 1}
		for column, secondRune := range secondRunes {
			substitution := previousRow[column]
			if firstRune != secondRune {
				substitution++
			}
			rowValues = append(rowValues, min(substitution, previousRow[column+1]+1, rowValues[column]+1))
		}
		previousRow = rowValues
		row++
	}
	return previousRow[len(secondRunes)]
}
