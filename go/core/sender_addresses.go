package core

// The addresses mail is sent from. Each account has its own address, and the
// person can add more (aliases the provider lets them send from), each with a
// name and a signature.

import (
	"database/sql"
	"errors"
	"strings"
	"unicode"
)

type SenderAddressesScreen struct {
	Accounts []AccountSenderAddresses `json:"accounts"`
}

type AccountSenderAddresses struct {
	AccountID    string `json:"accountId"`
	AccountName  string `json:"accountName"`
	AccountColor string `json:"accountColor"`
	// SenderAddresses are the account's own address first.
	SenderAddresses []SenderAddress `json:"senderAddresses"`
}

type SenderAddress struct {
	ID           string `json:"id"`
	EmailAddress string `json:"emailAddress"`
	DisplayName  string `json:"displayName"`
	Signature    string `json:"signature"`
}

func readSenderAddressesScreen(runner sqlRunner) (SenderAddressesScreen, error) {
	accounts, err := queryAll(runner, func(rows *sql.Rows) (AccountSenderAddresses, error) {
		var account AccountSenderAddresses
		return account, rows.Scan(&account.AccountID, &account.AccountName, &account.AccountColor)
	}, "SELECT id, display_name, color FROM accounts ORDER BY created_at")
	if err != nil {
		return SenderAddressesScreen{}, err
	}
	for index := range accounts {
		if accounts[index].SenderAddresses, err = readSenderAddressesOfAccount(runner, accounts[index].AccountID); err != nil {
			return SenderAddressesScreen{}, err
		}
	}
	return SenderAddressesScreen{Accounts: accounts}, nil
}

func scanSenderAddress(row rowScanner) (SenderAddress, error) {
	var address SenderAddress
	return address, row.Scan(&address.ID, &address.EmailAddress, &address.DisplayName, &address.Signature)
}

func readSenderAddressesOfAccount(runner sqlRunner, accountID string) ([]SenderAddress, error) {
	return queryAll(runner, func(rows *sql.Rows) (SenderAddress, error) { return scanSenderAddress(rows) },
		`SELECT id, email_address, display_name, signature FROM sender_addresses
         WHERE account_id = ?1 ORDER BY id != account_id, email_address`, accountID)
}

func readSenderAddress(runner sqlRunner, senderAddressID string) (SenderAddress, error) {
	return scanSenderAddress(runner.QueryRow(
		"SELECT id, email_address, display_name, signature FROM sender_addresses WHERE id = ?1", senderAddressID))
}

func addSenderAddress(runner sqlRunner, accountID string, emailAddress string) (string, error) {
	emailAddress = strings.TrimSpace(emailAddress)
	if !strings.Contains(emailAddress, "@") {
		return "", errors.New("Please type the whole email address.")
	}
	id := newUlid()
	_, err := runner.Exec("INSERT INTO sender_addresses (id, account_id, email_address, display_name) VALUES (?1, ?2, ?3, '')",
		id, accountID, emailAddress)
	return id, err
}

// saveSenderAddress saves the name and signature; the address itself doesn't change.
func saveSenderAddress(runner sqlRunner, senderAddress SenderAddress) error {
	_, err := runner.Exec("UPDATE sender_addresses SET display_name = ?2, signature = ?3 WHERE id = ?1",
		senderAddress.ID, strings.TrimSpace(senderAddress.DisplayName), strings.TrimRightFunc(senderAddress.Signature, unicode.IsSpace))
	return err
}

// removeSenderAddress: the account's own address can't be removed.
func removeSenderAddress(runner sqlRunner, senderAddressID string) error {
	_, err := runner.Exec("DELETE FROM sender_addresses WHERE id = ?1 AND id != account_id", senderAddressID)
	return err
}
