package core

import (
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"sort"

	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// The migration that made conversations merge: mail saved before it may sit in
// several conversations that belong together.
const conversationsMergeFrom = 14

// previewsWithoutQuotesFrom is the first schema whose previews have no HTML codes or invisible
// characters, and stop before quoted earlier mail.
const previewsWithoutQuotesFrom = 26

func readMigrations() ([]string, error) {
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		return nil, err
	}
	sort.Strings(names)
	migrations := make([]string, 0, len(names))
	for _, name := range names {
		text, err := migrationFiles.ReadFile(name)
		if err != nil {
			return nil, err
		}
		migrations = append(migrations, string(text))
	}
	return migrations, nil
}

// openDatabase opens one connection to the profile's database.
func openDatabase(databaseFile string) (*sql.DB, error) {
	address := "file:" + databaseFile +
		"?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)"
	database, err := sql.Open("sqlite", address)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", databaseFile, err)
	}
	database.SetMaxOpenConns(1)
	if err := database.Ping(); err != nil {
		return nil, fmt.Errorf("opening %s: %w", databaseFile, err)
	}
	return database, nil
}

func bringSchemaUpToDate(database *sql.DB) error {
	migrations, err := readMigrations()
	if err != nil {
		return err
	}
	var applied int
	if err := database.QueryRow("PRAGMA user_version").Scan(&applied); err != nil {
		return err
	}
	if applied > len(migrations) {
		return fmt.Errorf("This profile was last opened by a newer Scritto (database version %d, this build knows %d). Open it with the newer build.", applied, len(migrations))
	}
	return inTransaction(database, func(transaction *sql.Tx) error {
		for index := applied; index < len(migrations); index++ {
			if _, err := transaction.Exec(migrations[index]); err != nil {
				return fmt.Errorf("applying migration %d: %w", index+1, err)
			}
		}
		if applied > 0 && applied < conversationsMergeFrom {
			if err := joinSplitConversations(transaction); err != nil {
				return fmt.Errorf("joining split conversations: %w", err)
			}
		}
		if applied > 0 && applied < previewsWithoutQuotesFrom {
			if err := cleanSavedPreviews(transaction); err != nil {
				return fmt.Errorf("cleaning previews: %w", err)
			}
		}
		_, err := transaction.Exec(fmt.Sprintf("PRAGMA user_version = %d", len(migrations)))
		return err
	})
}

// inTransaction runs work in one transaction: all of its writes are kept, or none.
func inTransaction(database *sql.DB, work func(transaction *sql.Tx) error) error {
	transaction, err := database.Begin()
	if err != nil {
		return err
	}
	defer transaction.Rollback()
	if err := work(transaction); err != nil {
		return err
	}
	return transaction.Commit()
}
