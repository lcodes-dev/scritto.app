// Package licencecodes makes the codes the Scritto app checks offline:
// "<text in base64url>.<Ed25519 signature of the text in base64url>".
package licencecodes

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
)

// Make signs text with the signing key, the base64url seed that
// `cargo run --example licence_codes -- new-key` prints.
func Make(signingKey, text string) (string, error) {
	seed, err := base64.RawURLEncoding.DecodeString(signingKey)
	if err != nil || len(seed) != ed25519.SeedSize {
		return "", errors.New("licencecodes: LICENCE_SIGNING_KEY is not a base64url Ed25519 seed")
	}
	signature := ed25519.Sign(ed25519.NewKeyFromSeed(seed), []byte(text))
	return base64.RawURLEncoding.EncodeToString([]byte(text)) + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}
