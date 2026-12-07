// Package licencecodes makes the codes the Scritto app checks offline:
// "<text in base64url>.<Ed25519 signature of the text in base64url>".
package licencecodes

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
)

// Grant is what a code allows, signed as JSON: Scritto for the licence key or
// "trial", on one computer (empty for any), until a Unix time (0 for ever).
type Grant struct {
	For      string `json:"for"`
	Computer string `json:"computer,omitempty"`
	Until    int64  `json:"until,omitempty"`
}

// Make signs the grant with the signing key, the base64url seed that
// `cargo run --example licence_codes -- new-key` prints.
func Make(signingKey string, grant Grant) (string, error) {
	seed, err := base64.RawURLEncoding.DecodeString(signingKey)
	if err != nil || len(seed) != ed25519.SeedSize {
		return "", errors.New("licencecodes: LICENCE_SIGNING_KEY is not a base64url Ed25519 seed")
	}
	text, err := json.Marshal(grant)
	if err != nil {
		return "", err
	}
	signature := ed25519.Sign(ed25519.NewKeyFromSeed(seed), text)
	return base64.RawURLEncoding.EncodeToString(text) + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}
