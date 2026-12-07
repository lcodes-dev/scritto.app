package licencecodes

import (
	"crypto/ed25519"
	"encoding/base64"
	"strings"
	"testing"
)

func TestCodesAreTheTextAndItsSignature(t *testing.T) {
	seed := make([]byte, ed25519.SeedSize)
	for index := range seed {
		seed[index] = 7
	}
	code, err := Make(base64.RawURLEncoding.EncodeToString(seed), "ABCDE-12345")
	if err != nil {
		t.Fatal(err)
	}

	text, signature, _ := strings.Cut(code, ".")
	textBytes, _ := base64.RawURLEncoding.DecodeString(text)
	signatureBytes, _ := base64.RawURLEncoding.DecodeString(signature)
	publicKey := ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
	if string(textBytes) != "ABCDE-12345" || !ed25519.Verify(publicKey, textBytes, signatureBytes) {
		t.Errorf("the code %q isn't the text and its signature", code)
	}
}

func TestAMissingSigningKeyIsAnError(t *testing.T) {
	if _, err := Make("", "ABCDE-12345"); err == nil {
		t.Error("made a code without a signing key")
	}
}
