package core

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// What tests use to set Scritto up: test servers on this computer, a pretend clock,
// passwords kept in memory.

// PretendTheTimeIs makes every screen and the demo mailbox use this time instead of the
// clock, so tests and screenshots always look the same.
func (scritto *Scritto) PretendTheTimeIs(now time.Time) {
	scritto.fixedTime = &now
}

// KeepPasswordsInMemory: nothing goes to the Keychain.
func (scritto *Scritto) KeepPasswordsInMemory() {
	scritto.secrets = NewInMemorySecrets()
}

// UseMCPPort: the MCP server listens on this port instead, as the real Scritto may be open.
func (scritto *Scritto) UseMCPPort(port int) {
	scritto.mcpPort = port
}

// SendOutboxWithoutWaiting sends every email in the outbox, also those still waiting for Undo.
func (scritto *Scritto) SendOutboxWithoutWaiting(ctx context.Context) error {
	draftIDs, err := draftsDueToSend(scritto.screens, time.Now().AddDate(100, 0, 0))
	if err != nil {
		return err
	}
	scritto.sendEmails(ctx, draftIDs)
	return nil
}

// SyncAccountOnce is one sync pass for an account, without waiting for news afterwards.
func (scritto *Scritto) SyncAccountOnce(ctx context.Context, accountID string) error {
	client, err := scritto.connectToJmapServer(ctx, accountID)
	if err != nil {
		return err
	}
	if client != nil {
		err = syncJmapAccount(scritto, accountID, client)
	} else {
		session, signInError := scritto.signInToServer(ctx, accountID)
		if signInError != nil {
			return signInError
		}
		abilities, abilitiesError := readServerAbilities(session)
		if abilitiesError != nil {
			session.Close()
			return abilitiesError
		}
		err = syncImapAccount(scritto, accountID, session, abilities)
		session.Logout()
	}
	if err != nil {
		return err
	}
	return scritto.finishSyncPass(accountID)
}

// AddTestAccount adds an account for a test server on this computer, without checking it.
func (scritto *Scritto) AddTestAccount(imapPort int, smtpPort int, emailAddress string, password string) (string, error) {
	server, err := mailServerForNewAccount(NewPasswordAccount{
		Provider: "imap", EmailAddress: emailAddress, Password: password,
		IMAPHost: "127.0.0.1", IMAPPort: imapPort, SMTPHost: "127.0.0.1", SMTPPort: smtpPort,
	})
	if err != nil {
		return "", err
	}
	accountID, err := insertAccount(scritto.changes, server)
	if err != nil {
		return "", err
	}
	return accountID, scritto.secrets.Save(accountID, password)
}

// AddTestJmapAccount adds an account for a JMAP test server on this computer, without checking it.
func (scritto *Scritto) AddTestJmapAccount(sessionAddress string, emailAddress string, token string) (string, error) {
	server, err := mailServerForNewAccount(NewPasswordAccount{Provider: "fastmail", EmailAddress: emailAddress, Password: token})
	if err != nil {
		return "", err
	}
	server.JMAPSessionAddress = sessionAddress
	accountID, err := insertAccount(scritto.changes, server)
	if err != nil {
		return "", err
	}
	return accountID, scritto.secrets.Save(accountID, token)
}

// makeLicenceCode is a code for text, signed with the key whose seed is seed.
func makeLicenceCode(seed []byte, text string) (string, error) {
	if len(seed) != ed25519.SeedSize {
		return "", errors.New("That isn't a signing key.")
	}
	signature := ed25519.Sign(ed25519.NewKeyFromSeed(seed), []byte(text))
	return licenceBase64.EncodeToString([]byte(text)) + "." + licenceBase64.EncodeToString(signature), nil
}

// InMemorySecrets are forgotten when the test ends.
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

// UseLicenceServer asks this licence server instead of Scritto's, as this computer.
func (scritto *Scritto) UseLicenceServer(licenceServer string, computer string) {
	scritto.licenceServer = licenceServer
	scritto.computer = computer
}

func newTestDatabase(t *testing.T) *sql.DB {
	t.Helper()
	database, err := openDatabase(filepath.Join(t.TempDir(), "test.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	if err := bringSchemaUpToDate(database); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	return database
}

func mustExec(t *testing.T, runner sqlRunner, query string, arguments ...any) {
	t.Helper()
	if _, err := runner.Exec(query, arguments...); err != nil {
		t.Fatalf("%v\n%s", err, query)
	}
}

func must[Value any](t *testing.T) func(Value, error) Value {
	return func(value Value, err error) Value {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
}
