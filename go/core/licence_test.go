package core

import (
	"strings"
	"testing"
)

func TestACodeSignedWithTheKeyOpensScrittoForItsTextAndAChangedOneDoesNot(t *testing.T) {
	code := must[string](t)(makeLicenceCode(testSeed, "anna@example.com"))
	expectEqual(t, must[licenceGrant](t)(checkLicenceCode(code, "any")).ForWhom, "anna@example.com")

	_, signature, _ := strings.Cut(code, ".")
	changed := licenceBase64.EncodeToString([]byte("marco@example.com")) + "." + signature
	if _, err := checkLicenceCode(changed, "any"); err == nil {
		t.Error("a changed code opened Scritto")
	}
	if _, err := checkLicenceCode("hello", "any"); err == nil {
		t.Error("hello opened Scritto")
	}
}

func TestACodeForOneComputerDoesNotOpenAnother(t *testing.T) {
	code := must[string](t)(makeLicenceCode(testSeed, `{"for":"SCRT-1","computer":"computer-1"}`))
	expectEqual(t, must[licenceGrant](t)(checkLicenceCode(code, "computer-1")).ForWhom, "SCRT-1")
	_, err := checkLicenceCode(code, "computer-2")
	expectEqual(t, err.Error(), "This licence code was made for another computer. Type your licence key instead.")
}
