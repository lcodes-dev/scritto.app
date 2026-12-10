package core

import (
	"errors"
	"sync"

	"github.com/egoist/mygo"
)

const keychainService = "app.scritto.mail"

// Secrets keeps passwords and sign-in tokens, one per account. They live in the system's
// keychain (macOS Keychain, or the Secret Service on Linux), never in the database.
type Secrets interface {
	Save(accountID string, secret string) error
	Read(accountID string) (string, error)
	Remove(accountID string) error
}

// KeychainSecrets are kept under the same service as the Rust app's, so an account keeps its password.
type KeychainSecrets struct{}

func (KeychainSecrets) Save(accountID string, secret string) error {
	if err := mygo.Secrets.Service(keychainService).Set(accountID, []byte(secret)); err != nil {
		return errors.New("the password could not be saved in the keychain")
	}
	return nil
}

func (KeychainSecrets) Read(accountID string) (string, error) {
	secret, err := mygo.Secrets.Service(keychainService).Get(accountID)
	if err != nil {
		return "", errors.New("the password is missing from the keychain")
	}
	return string(secret), nil
}

func (KeychainSecrets) Remove(accountID string) error {
	return mygo.Secrets.Service(keychainService).Delete(accountID)
}

// InMemorySecrets are for tests and throwaway profiles: forgotten when the app quits.
type InMemorySecrets struct {
	lock    sync.Mutex
	secrets map[string]string
}

func NewInMemorySecrets() *InMemorySecrets {
	return &InMemorySecrets{secrets: map[string]string{}}
}

func (memory *InMemorySecrets) Save(accountID string, secret string) error {
	memory.lock.Lock()
	defer memory.lock.Unlock()
	memory.secrets[accountID] = secret
	return nil
}

func (memory *InMemorySecrets) Read(accountID string) (string, error) {
	memory.lock.Lock()
	defer memory.lock.Unlock()
	secret, found := memory.secrets[accountID]
	if !found {
		return "", errors.New("the password is missing")
	}
	return secret, nil
}

func (memory *InMemorySecrets) Remove(accountID string) error {
	memory.lock.Lock()
	defer memory.lock.Unlock()
	delete(memory.secrets, accountID)
	return nil
}
