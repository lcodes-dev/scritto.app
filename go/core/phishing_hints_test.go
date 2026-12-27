package core

import "testing"

func hintsFor(displayName string, address string) []string {
	return phishingHints(senderToCheck{displayName: displayName, address: address})
}

func TestMailFromTheRealDomainHasNoHints(t *testing.T) {
	expectStrings(t, hintsFor("PayPal", "service@mail.paypal.com"))
	expectStrings(t, hintsFor("Anna Ferri", "anna@kiko.example"))
}

func TestLookalikeDomainsArePointedOut(t *testing.T) {
	expectStrings(t, hintsFor("Service", "info@paypa1.com"), "paypa1.com looks like paypal.com, but it's a different address.")
	expectStrings(t, hintsFor("Security", "alert@paypal-security.net"),
		"paypal-security.net looks like paypal.com, but it's a different address.")
}

func TestAWordThatIsAShortBrandWithoutALetterHasNoHints(t *testing.T) {
	expectStrings(t, hintsFor("Anna Ferri", "anna@post.example"))
	expectStrings(t, hintsFor("Anna Ferri", "anna@mail.com"))
	expectStrings(t, hintsFor("Service", "info@app1e.com"), "app1e.com looks like apple.com, but it's a different address.")
	expectStrings(t, hintsFor("Service", "info@gmaill.com"), "gmaill.com looks like gmail.com, but it's a different address.")
}

func TestABrandNameFromAnUnknownDomainIsPointedOut(t *testing.T) {
	expectStrings(t, hintsFor("Apple Support", "help@support-desk.example"),
		"The name says Apple, but the email doesn't come from apple.com.")
	expectStrings(t, hintsFor("Pineapple Studio", "hello@pineapple.example"))
}

func TestADifferentAddressInTheNameIsPointedOut(t *testing.T) {
	expectStrings(t, hintsFor("ceo@acme.example", "x@random.example"),
		"The name shows ceo@acme.example, but the email comes from x@random.example.")
}

func TestRepliesToAnotherDomainAndFailedDMARCArePointedOut(t *testing.T) {
	replyTo := "marco@elsewhere.example"
	results := "mx.google.com; dkim=fail; spf=softfail; dmarc=fail (p=REJECT)"
	hints := phishingHints(senderToCheck{
		displayName:           "Marco",
		address:               "marco@acme.example",
		replyToAddress:        &replyTo,
		authenticationResults: &results,
		isKnown:               true,
	})
	expectStrings(t, hints,
		"acme.example couldn't confirm that this email really comes from it.",
		"Replies go to marco@elsewhere.example, not to marco@acme.example.")
}

func TestABrandsCountryDomainsAreItsOwn(t *testing.T) {
	expectStrings(t, hintsFor("Amazon.it", "order-update@amazon.it"))
	expectStrings(t, hintsFor("Amazon", "shipment@amazon.co.uk"))
	expectStrings(t, hintsFor("PayPal", "service@mail.paypal.de"))
	expectStrings(t, hintsFor("Amazon", "deals@amazon.shop.example"),
		"The name says Amazon, but the email doesn't come from amazon.com.")
}
