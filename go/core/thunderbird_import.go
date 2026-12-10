package core

// Brings in the mail Thunderbird keeps on this computer, in its Local Folders
// (mail from POP accounts and what was archived locally). Mail of IMAP
// accounts is on their servers and comes by adding the account.
//
// The mail goes into an archived account called Thunderbird: read-only,
// grouped by year, out of the inbox. Importing again skips messages already
// there, by their Message-ID.

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"scritto/mailmessage"
)

// thunderbirdProfileFolders are where Thunderbird keeps its profiles on Linux (also as a Snap or Flatpak) and on the Mac.
var thunderbirdProfileFolders = []string{
	".thunderbird",
	"snap/thunderbird/common/.thunderbird",
	".var/app/org.mozilla.Thunderbird/.thunderbird",
	"Library/Thunderbird",
}

// skippedThunderbirdFolders are Thunderbird's own folders that hold nothing worth keeping.
var skippedThunderbirdFolders = []string{"Trash", "Unsent Messages", "Drafts"}

// importFromThunderbird returns how many messages were added.
func importFromThunderbird(runner sqlRunner, vaultFolder string, homeFolder string) (int, error) {
	var mboxFiles []string
	for _, profile := range findThunderbirdProfiles(homeFolder) {
		findMboxFiles(filepath.Join(profile, "Mail", "Local Folders"), &mboxFiles)
	}
	if len(mboxFiles) == 0 {
		return 0, errors.New("Thunderbird has no mail in Local Folders on this computer.")
	}
	accountID, err := thunderbirdAccount(runner)
	if err != nil {
		return 0, err
	}
	addedCount := 0
	for _, mboxFile := range mboxFiles {
		mailbox := "archive"
		if strings.EqualFold(filepath.Base(mboxFile), "Sent") {
			mailbox = "sent"
		}
		mbox, err := os.ReadFile(mboxFile)
		if err != nil {
			return addedCount, err
		}
		for _, rawMessage := range messagesInMbox(mbox) {
			isAdded, err := addImportedMessage(runner, vaultFolder, accountID, mailbox, rawMessage)
			if err != nil {
				return addedCount, err
			}
			if isAdded {
				addedCount++
			}
		}
	}
	return addedCount, nil
}

// findThunderbirdProfiles are the folders named in profiles.ini, of every place Thunderbird may be installed.
func findThunderbirdProfiles(homeFolder string) []string {
	var profiles []string
	for _, profileFolder := range thunderbirdProfileFolders {
		base := filepath.Join(homeFolder, profileFolder)
		profilesIni, err := os.ReadFile(filepath.Join(base, "profiles.ini"))
		if err != nil {
			continue
		}
		isRelative := true
		for _, line := range textLines(string(profilesIni)) {
			if value, found := strings.CutPrefix(line, "IsRelative="); found {
				isRelative = strings.TrimSpace(value) == "1"
			}
			if path, found := strings.CutPrefix(line, "Path="); found {
				path = strings.TrimSpace(path)
				if isRelative {
					path = filepath.Join(base, path)
				}
				profiles = append(profiles, path)
				isRelative = true
			}
		}
	}
	return profiles
}

// findMboxFiles: folders are mbox files without an extension; subfolders are in "<name>.sbd".
func findMboxFiles(folder string, mboxFiles *[]string) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return
	}
	for _, entry := range entries {
		path := filepath.Join(folder, entry.Name())
		name := entry.Name()
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		if info.IsDir() {
			if strings.HasSuffix(name, ".sbd") {
				findMboxFiles(path, mboxFiles)
			}
		} else if !strings.Contains(name, ".") && !slices.Contains(skippedThunderbirdFolders, name) {
			*mboxFiles = append(*mboxFiles, path)
		}
	}
}

// messagesInMbox: each message starts after a "From " line. Lines of the message that
// started with "From " were written with one more ">", which is taken away.
func messagesInMbox(mbox []byte) [][]byte {
	var messages [][]byte
	var current []byte
	isInMessage := false
	for _, line := range splitLinesKeepingEnds(mbox) {
		if bytes.HasPrefix(line, []byte("From ")) {
			if isInMessage {
				messages = append(messages, current)
			}
			current, isInMessage = []byte{}, true
			continue
		}
		if !isInMessage {
			continue
		}
		unquoted := bytes.TrimLeft(line, ">")
		if len(unquoted) < len(line) && bytes.HasPrefix(unquoted, []byte("From ")) {
			line = line[1:]
		}
		current = append(current, line...)
	}
	if isInMessage {
		messages = append(messages, current)
	}
	return messages
}

// addImportedMessage returns false for a message that is already there.
func addImportedMessage(runner sqlRunner, vaultFolder string, accountID string, mailbox string, rawMessage []byte) (bool, error) {
	parsed, isParsed := mailmessage.Parse(rawMessage)
	if !isParsed {
		return false, nil
	}
	known, err := findSavedMessage(runner, accountID, parsed.MessageID())
	if err != nil || known != "" {
		return false, err
	}
	_, err = saveNewMessage(runner, vaultFolder, newMessage{accountID: accountID, mailbox: mailbox, rawMessage: rawMessage, isRead: true})
	return err == nil, err
}

// thunderbirdAccount is the archived account the imported mail goes into, made on the first import.
func thunderbirdAccount(runner sqlRunner) (string, error) {
	var accountID string
	found, err := queryOptional(runner, "SELECT id FROM accounts WHERE provider = 'thunderbird'", nil, &accountID)
	if err != nil || found {
		return accountID, err
	}
	accountID = newUlid()
	_, err = runner.Exec(`INSERT INTO accounts (id, email_address, display_name, provider, color, created_at, archived_at)
         VALUES (?1, 'Thunderbird', 'Thunderbird', 'thunderbird', '#8E4EC6', unixepoch(), unixepoch())`, accountID)
	return accountID, err
}
