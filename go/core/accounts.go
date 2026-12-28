package core

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

var accountColors = []string{"#2F6BFF", "#E5484D", "#30A46C", "#F76B15", "#8E4EC6", "#12A594"}

const fastmailSessionAddress = "https://api.fastmail.com/jmap/session"

// NewPasswordAccount is what the person types to add a Gmail, iCloud, Fastmail or other IMAP account.
type NewPasswordAccount struct {
	// Provider is "gmail", "icloud", "fastmail", "proton" or "imap".
	Provider     string `json:"provider"`
	EmailAddress string `json:"emailAddress"`
	// Password is, for Fastmail, an API token.
	Password string `json:"password"`
	// IMAPHost is only for "imap".
	IMAPHost string `json:"imapHost"`
	IMAPPort int    `json:"imapPort"`
	// SMTPHost is only for "imap".
	SMTPHost string `json:"smtpHost"`
	SMTPPort int    `json:"smtpPort"`
	// SignInName is only for "imap": the user name, when it is not the email address.
	SignInName string `json:"signInName"`
	// AddCalendar also brings in the account's calendar, where the provider has one on the same password.
	AddCalendar bool `json:"addCalendar"`
}

// MailServer is where an account's mail is and how to sign in to it.
type MailServer struct {
	Provider     string
	EmailAddress string
	IMAPHost     string
	IMAPPort     int
	SMTPHost     string
	SMTPPort     int
	SignInName   string
	// JMAPSessionAddress is only for accounts that sync over JMAP instead of IMAP and SMTP.
	JMAPSessionAddress string
}

func mailServerForNewAccount(newAccount NewPasswordAccount) (MailServer, error) {
	emailAddress := strings.TrimSpace(newAccount.EmailAddress)
	if !strings.Contains(emailAddress, "@") {
		return MailServer{}, errors.New("Please type the whole email address.")
	}
	server := MailServer{Provider: newAccount.Provider, EmailAddress: emailAddress, SignInName: emailAddress}
	switch newAccount.Provider {
	case "gmail":
		server.IMAPHost, server.IMAPPort, server.SMTPHost, server.SMTPPort = "imap.gmail.com", 993, "smtp.gmail.com", 465
	case "icloud":
		server.IMAPHost, server.IMAPPort, server.SMTPHost, server.SMTPPort = "imap.mail.me.com", 993, "smtp.mail.me.com", 587
	case "fastmail":
		server.JMAPSessionAddress = fastmailSessionAddress
	case "proton":
		// Proton Mail Bridge, running on this computer with its usual ports.
		server.IMAPHost, server.IMAPPort, server.SMTPHost, server.SMTPPort = "127.0.0.1", 1143, "127.0.0.1", 1025
	case "imap":
		if strings.TrimSpace(newAccount.IMAPHost) == "" {
			return MailServer{}, errors.New("Please type the IMAP server.")
		}
		if strings.TrimSpace(newAccount.SMTPHost) == "" {
			return MailServer{}, errors.New("Please type the SMTP server.")
		}
		server.IMAPHost, server.IMAPPort = strings.TrimSpace(newAccount.IMAPHost), newAccount.IMAPPort
		server.SMTPHost, server.SMTPPort = strings.TrimSpace(newAccount.SMTPHost), newAccount.SMTPPort
		if signInName := strings.TrimSpace(newAccount.SignInName); signInName != "" {
			server.SignInName = signInName
		}
	default:
		return MailServer{}, fmt.Errorf("unknown provider %q", newAccount.Provider)
	}
	return server, nil
}

// passwordFor is what was typed as the provider's servers take it. Google shows its app passwords in
// groups of four letters, and its servers refuse the account's own password.
func passwordFor(provider string, typed string) (string, error) {
	if provider != "gmail" {
		return typed, nil
	}
	password := strings.Join(strings.Fields(typed), "")
	if !isGoogleAppPassword(password) {
		return "", errors.New("That isn't an app password. Google's app passwords have 16 letters, and your usual password doesn't work here.")
	}
	return password, nil
}

// isGoogleAppPassword tells an app password from the much longer token of an earlier browser sign-in.
func isGoogleAppPassword(secret string) bool {
	if len(secret) != 16 {
		return false
	}
	for _, character := range secret {
		if !unicode.IsLetter(character) && !unicode.IsDigit(character) {
			return false
		}
	}
	return true
}

func mailServerSignedInInBrowser(provider *BrowserSignInProvider, emailAddress string) MailServer {
	return MailServer{
		Provider:     provider.Provider,
		EmailAddress: emailAddress,
		IMAPHost:     provider.IMAPHost,
		IMAPPort:     993,
		SMTPHost:     provider.SMTPHost,
		SMTPPort:     provider.SMTPPort,
		SignInName:   emailAddress,
	}
}

// findAccount is the account already in Scritto for this address and provider, archived or not.
func findAccount(runner sqlRunner, emailAddress string, provider string) (*string, error) {
	var accountID string
	found, err := queryOptional(runner, "SELECT id FROM accounts WHERE email_address = ?1 COLLATE NOCASE AND provider = ?2",
		[]any{emailAddress, provider}, &accountID)
	if err != nil || !found {
		return nil, err
	}
	return &accountID, nil
}

// signInKind is how the person signs in to the account again: "browser" (Outlook),
// "password" (Gmail, iCloud, Fastmail, Proton, IMAP), or "" for mail that never syncs (demo, Thunderbird).
func signInKind(provider string) string {
	switch provider {
	case "outlook":
		return "browser"
	case "gmail", "icloud", "fastmail", "proton", "imap":
		return "password"
	}
	return ""
}

// removeAccount deletes the account and all its mail from this computer; it returns the
// vault files of its messages, for the caller to delete once committed.
func removeAccount(database *sql.DB, accountID string) ([]string, error) {
	var rawMessageFiles []string
	err := inTransaction(database, func(transaction *sql.Tx) error {
		var err error
		if rawMessageFiles, err = queryStrings(transaction, "SELECT raw_message_file FROM messages WHERE account_id = ?1", accountID); err != nil {
			return err
		}
		const ofItsMessages = "IN (SELECT id FROM messages WHERE account_id = ?1)"
		for _, statement := range []string{
			"DELETE FROM message_search WHERE message_id " + ofItsMessages,
			"DELETE FROM pending_changes WHERE target " + ofItsMessages,
			"DELETE FROM conversation_message_ids WHERE account_id = ?1",
			// Messages, folders, sender addresses with their drafts and AI permissions go with it.
			"DELETE FROM accounts WHERE id = ?1",
			"DELETE FROM conversations WHERE account_id = ?1",
		} {
			if _, err := transaction.Exec(statement, accountID); err != nil {
				return err
			}
		}
		return removeSampleItemsWithTheDemo(transaction)
	})
	return rawMessageFiles, err
}

// removeSampleItemsWithTheDemo: once the last demo mail is removed, its sample to-dos, notes, events
// and the rest go too, as the migration that first removed them does.
func removeSampleItemsWithTheDemo(runner sqlRunner) error {
	cleanup, err := migrationFiles.ReadFile("migrations/0029_no_sample_items.sql")
	if err != nil {
		return err
	}
	_, err = runner.Exec(string(cleanup))
	return err
}

// bringBackAccount: after signing in again, the account syncs again, its problem cleared.
func bringBackAccount(runner sqlRunner, accountID string) error {
	_, err := runner.Exec("UPDATE accounts SET archived_at = NULL, sync_problem = '' WHERE id = ?1", accountID)
	return err
}

func insertAccount(runner sqlRunner, server MailServer) (string, error) {
	var alreadyAdded bool
	err := runner.QueryRow("SELECT count(*) > 0 FROM accounts WHERE email_address = ?1 AND provider != 'demo'",
		server.EmailAddress).Scan(&alreadyAdded)
	if err != nil {
		return "", err
	}
	if alreadyAdded {
		return "", fmt.Errorf("%s is already in Scritto.", server.EmailAddress)
	}
	var accountCount int
	if err := runner.QueryRow("SELECT count(*) FROM accounts").Scan(&accountCount); err != nil {
		return "", err
	}
	accountID := newUlid()
	_, err = runner.Exec(`INSERT INTO accounts (id, email_address, display_name, provider, imap_host, imap_port, smtp_host, smtp_port,
                               sign_in_name, color, jmap_session_address, created_at)
         VALUES (?1, ?2, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, unixepoch())`,
		accountID, server.EmailAddress, server.Provider, server.IMAPHost, server.IMAPPort, server.SMTPHost, server.SMTPPort,
		server.SignInName, accountColors[accountCount%len(accountColors)], server.JMAPSessionAddress)
	if err != nil {
		return "", err
	}
	return accountID, addOwnSenderAddress(runner, accountID)
}

// addOwnSenderAddress: the account's own address is the sender address with the account's id.
func addOwnSenderAddress(runner sqlRunner, accountID string) error {
	_, err := runner.Exec(`INSERT INTO sender_addresses (id, account_id, email_address, display_name)
         SELECT id, id, email_address, '' FROM accounts WHERE id = ?1`, accountID)
	return err
}

func readMailServer(runner sqlRunner, accountID string) (MailServer, error) {
	var server MailServer
	err := runner.QueryRow(`SELECT provider, email_address, imap_host, imap_port, smtp_host, smtp_port, sign_in_name,
                jmap_session_address
         FROM accounts WHERE id = ?1`, accountID).Scan(&server.Provider, &server.EmailAddress, &server.IMAPHost,
		&server.IMAPPort, &server.SMTPHost, &server.SMTPPort, &server.SignInName, &server.JMAPSessionAddress)
	return server, err
}

func accountsToSync(runner sqlRunner) ([]string, error) {
	return queryStrings(runner, `SELECT id FROM accounts WHERE provider != 'demo' AND archived_at IS NULL AND sync_paused = 0
             ORDER BY created_at`)
}

// pauseSyncing pauses syncing the account, or resumes it.
func pauseSyncing(runner sqlRunner, accountID string, paused bool) error {
	_, err := runner.Exec("UPDATE accounts SET sync_paused = ?2 WHERE id = ?1", accountID, paused)
	return err
}

// setAccountNotifications turns notifications for the account's mail on or off.
func setAccountNotifications(runner sqlRunner, accountID string, on bool) error {
	_, err := runner.Exec("UPDATE accounts SET notifications_off = ?2 WHERE id = ?1", accountID, !on)
	return err
}

func recordAccountSyncResult(runner sqlRunner, accountID string, problem *string) error {
	var err error
	if problem == nil {
		_, err = runner.Exec("UPDATE accounts SET sync_problem = '', last_synced_at = unixepoch() WHERE id = ?1", accountID)
	} else {
		_, err = runner.Exec("UPDATE accounts SET sync_problem = ?2 WHERE id = ?1", accountID, *problem)
	}
	return err
}

// archiveAccount stops syncing the account and drops the changes it hasn't sent yet. Its
// mail stays on this computer.
func archiveAccount(runner sqlRunner, accountID string) error {
	if _, err := runner.Exec("UPDATE accounts SET archived_at = unixepoch() WHERE id = ?1", accountID); err != nil {
		return err
	}
	_, err := runner.Exec(`DELETE FROM pending_changes WHERE state = 'waiting'
           AND target IN (SELECT id FROM messages WHERE account_id = ?1)`, accountID)
	return err
}
