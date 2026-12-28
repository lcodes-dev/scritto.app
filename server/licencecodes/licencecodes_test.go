package licencecodes

import (
	"crypto/ed25519"
	"encoding/base64"
	"strings"
	"testing"
)

// The pair the app's own tests use: 32 bytes of 7.
const (
	testSigningKey = "BwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwcHBwc"
	testPublicKey  = "6kpsY-KcUgq-9VB7Ey7F-ZVHdq6-vnuSQh7qaRRG0iw"
)

func TestACodeIsTheGrantWithASignatureTheAppCanCheck(t *testing.T) {
	key, err := ParseSigningKey(testSigningKey)
	if err != nil {
		t.Fatal(err)
	}
	if key.PublicText() != testPublicKey {
		t.Fatalf("the public key is %s", key.PublicText())
	}
	public, _ := base64.RawURLEncoding.DecodeString(testPublicKey)
	for _, testCase := range []struct {
		grant    Grant
		expected string
	}{
		{Grant{For: "KX4PD", Computer: "computer-1", UpdatesUntil: 1830000000}, `{"for":"KX4PD","computer":"computer-1","updates_until":1830000000}`},
		{Grant{For: "KX4PD", Computer: "computer-1"}, `{"for":"KX4PD","computer":"computer-1"}`},
		{Grant{For: "trial", Computer: "computer-1", Until: 1800000000}, `{"for":"trial","computer":"computer-1","until":1800000000}`},
	} {
		code, err := key.Sign(testCase.grant)
		if err != nil {
			t.Fatal(err)
		}
		text, signature, _ := strings.Cut(code, ".")
		signedText, _ := base64.RawURLEncoding.DecodeString(text)
		signatureBytes, _ := base64.RawURLEncoding.DecodeString(signature)
		if string(signedText) != testCase.expected {
			t.Errorf("signed %s, not %s", signedText, testCase.expected)
		}
		if !ed25519.Verify(public, signedText, signatureBytes) {
			t.Errorf("the signature of %s doesn't verify", signedText)
		}
	}
}

// A code that never changes, to check the app's side against.
func TestTheVectorForTheApp(t *testing.T) {
	key, _ := ParseSigningKey(testSigningKey)
	code, err := key.Sign(Grant{For: "KX4PD-9TQWE-7MRLA-V2HJC-B8NZF", Computer: "computer-1", UpdatesUntil: 1830000000})
	const expected = "eyJmb3IiOiJLWDRQRC05VFFXRS03TVJMQS1WMkhKQy1COE5aRiIsImNvbXB1dGVyIjoiY29tcHV0ZXItMSIsInVwZGF0ZXNfdW50aWwiOjE4MzAwMDAwMDB9.dcSR3-4QCCOdaKDhShw8XB98-WypLXeFdgeHSMCY2NUWAfAlEMrGvefqRuqf_HyYM_XHnuhqFbByRvSnihnIBA"
	if err != nil || code != expected {
		t.Errorf("got %s (%v)", code, err)
	}
}

func TestAWrongSigningKeyIsRefusedWithoutShowingIt(t *testing.T) {
	_, err := ParseSigningKey("not-a-real-secret")
	if err == nil || strings.Contains(err.Error(), "not-a-real-secret") {
		t.Errorf("got %v", err)
	}
}

func TestNothingIsSignedWithoutAKey(t *testing.T) {
	key, _ := ParseSigningKey("")
	if _, err := key.Sign(Grant{For: "KX4PD"}); err == nil {
		t.Error("signed without a key")
	}
}
