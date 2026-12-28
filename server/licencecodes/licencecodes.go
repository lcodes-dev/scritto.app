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
// "trial", on one computer (empty for any), until a Unix time (0 for ever),
// with the updates released until another (0 for every update, and in trials).
type Grant struct {
	For          string `json:"for"`
	Computer     string `json:"computer,omitempty"`
	Until        int64  `json:"until,omitempty"`
	UpdatesUntil int64  `json:"updates_until,omitempty"`
}

// SigningKey is the private half of the pair, as its 32-byte seed. It is empty while LICENCE_SIGNING_KEY isn't set.
type SigningKey []byte

func NewSigningKey() (SigningKey, error) {
	_, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		return nil, err
	}
	return SigningKey(private.Seed()), nil
}

func ParseSigningKey(text string) (SigningKey, error) {
	if text == "" {
		return nil, nil
	}
	seed, err := base64.RawURLEncoding.DecodeString(text)
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, errors.New("LICENCE_SIGNING_KEY isn't a key made by the licence:new-key command")
	}
	return seed, nil
}

func (key SigningKey) Text() string { return base64.RawURLEncoding.EncodeToString(key) }

// PublicText is the public half, which release builds of the app check codes with.
func (key SigningKey) PublicText() string {
	return base64.RawURLEncoding.EncodeToString(key.private().Public().(ed25519.PublicKey))
}

func (key SigningKey) private() ed25519.PrivateKey { return ed25519.NewKeyFromSeed(key) }

// Sign makes the code for the grant.
func (key SigningKey) Sign(grant Grant) (string, error) {
	if len(key) == 0 {
		return "", errors.New("licencecodes: LICENCE_SIGNING_KEY is not set")
	}
	text, err := json.Marshal(grant)
	if err != nil {
		return "", err
	}
	signature := ed25519.Sign(key.private(), text)
	return base64.RawURLEncoding.EncodeToString(text) + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}
