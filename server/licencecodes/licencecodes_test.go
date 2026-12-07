package licencecodes

import (
	"crypto/ed25519"
	"encoding/base64"
	"strings"
	"testing"
)

func TestCodesAreTheGrantAndItsSignature(t *testing.T) {
	seed := make([]byte, ed25519.SeedSize)
	for index := range seed {
		seed[index] = 7
	}
	code, err := Make(base64.RawURLEncoding.EncodeToString(seed), Grant{For: "trial", Computer: "c1", Until: 1797000000})
	if err != nil {
		t.Fatal(err)
	}

	text, signature, _ := strings.Cut(code, ".")
	textBytes, _ := base64.RawURLEncoding.DecodeString(text)
	signatureBytes, _ := base64.RawURLEncoding.DecodeString(signature)
	publicKey := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	if string(textBytes) != `{"for":"trial","computer":"c1","until":1797000000}` || !ed25519.Verify(publicKey, textBytes, signatureBytes) {
		t.Errorf("the code %q isn't the grant and its signature", code)
	}
}

func TestAMissingSigningKeyIsAnError(t *testing.T) {
	if _, err := Make("", Grant{For: "ABCDE-12345"}); err == nil {
		t.Error("made a code without a signing key")
	}
}
