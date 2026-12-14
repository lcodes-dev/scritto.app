package core

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/egoist/mygo"
)

const keychainService = "app.scritto.mail"

// The one keychain item: the key that opens the file the passwords and tokens are kept in.
const profileKeyName = "profile-key"

// Secrets keeps passwords and sign-in tokens, one per account, never in the database.
type Secrets interface {
	Save(accountID string, secret string) error
	Read(accountID string) (string, error)
	Remove(accountID string) error
}

// KeychainSecrets keep every account's secret in one file sealed with a key from the system's keychain
// (macOS Keychain, or the Secret Service on Linux). With one keychain item, macOS asks at most once for
// a build it doesn't know yet, not once per account. Secrets kept one item per account, as before, move
// into the file the first time they're read.
type KeychainSecrets struct {
	file    string
	lock    sync.Mutex
	key     []byte
	secrets map[string]string
}

func newKeychainSecrets(profileFolder string) *KeychainSecrets {
	return &KeychainSecrets{file: filepath.Join(profileFolder, "secrets.sealed")}
}

func (keychain *KeychainSecrets) Save(accountID string, secret string) error {
	keychain.lock.Lock()
	defer keychain.lock.Unlock()
	if err := keychain.load(); err != nil {
		return errors.New("the password could not be saved in the keychain")
	}
	keychain.secrets[accountID] = secret
	if err := keychain.write(); err != nil {
		return errors.New("the password could not be saved in the keychain")
	}
	return nil
}

func (keychain *KeychainSecrets) Read(accountID string) (string, error) {
	keychain.lock.Lock()
	defer keychain.lock.Unlock()
	if err := keychain.load(); err != nil {
		return "", errors.New("the keychain didn't open the passwords")
	}
	if secret, found := keychain.secrets[accountID]; found {
		return secret, nil
	}
	old, err := mygo.Secrets.Service(keychainService).Get(accountID)
	if err != nil {
		return "", errors.New("the password is missing from the keychain")
	}
	keychain.secrets[accountID] = string(old)
	if keychain.write() == nil {
		_ = mygo.Secrets.Service(keychainService).Delete(accountID)
	}
	return string(old), nil
}

func (keychain *KeychainSecrets) Remove(accountID string) error {
	keychain.lock.Lock()
	defer keychain.lock.Unlock()
	_ = mygo.Secrets.Service(keychainService).Delete(accountID)
	if _, err := os.Stat(keychain.file); errors.Is(err, os.ErrNotExist) && keychain.secrets == nil {
		return nil
	}
	if err := keychain.load(); err != nil {
		return err
	}
	delete(keychain.secrets, accountID)
	return keychain.write()
}

// load reads the key and the file once.
func (keychain *KeychainSecrets) load() error {
	if keychain.secrets != nil {
		return nil
	}
	key, err := mygo.Secrets.Service(keychainService).Get(profileKeyName)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		key = make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return err
		}
		if err := mygo.Secrets.Service(keychainService).Set(profileKeyName, key); err != nil {
			return err
		}
		keychain.key, keychain.secrets = key, map[string]string{}
		return nil
	}
	if err != nil {
		return err
	}
	secrets := map[string]string{}
	sealed, err := os.ReadFile(keychain.file)
	if err == nil {
		opened, err := openSealed(key, sealed)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(opened, &secrets); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	keychain.key, keychain.secrets = key, secrets
	return nil
}

func (keychain *KeychainSecrets) write() error {
	plain, err := json.Marshal(keychain.secrets)
	if err != nil {
		return err
	}
	aead, err := sealer(keychain.key)
	if err != nil {
		return err
	}
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	sealed := aead.Seal(nonce, nonce, plain, nil)
	temporary := keychain.file + ".new"
	if err := os.WriteFile(temporary, sealed, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, keychain.file)
}

func sealer(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func openSealed(key []byte, sealed []byte) ([]byte, error) {
	aead, err := sealer(key)
	if err != nil {
		return nil, err
	}
	if len(sealed) < aead.NonceSize() {
		return nil, errors.New("the secrets file is damaged")
	}
	return aead.Open(nil, sealed[:aead.NonceSize()], sealed[aead.NonceSize():], nil)
}
