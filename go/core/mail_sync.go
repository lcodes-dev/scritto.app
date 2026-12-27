package core

// Keeps one account in step with its IMAP server.
//
// A pass first sends the changes made in Scritto, then looks at every folder
// that maps to a mailbox (Inbox, Sent, Trash, Spam, Archive) in two rounds:
// first it notes which messages left each folder, then it saves new ones and
// updates read states. Doing every folder's "left" round first means a
// message moved on another device is found in its new folder in one pass.
//
// Messages are recognised across folders by their Message-ID header. A saved
// message whose server copy is unknown (it left a folder, or Scritto moved
// it) takes the place of the first copy found with the same Message-ID.

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"scritto/imap"
	"scritto/mailmessage"
)

const (
	headersPerFetch       = 200
	messagesPerFetch      = 25
	mostAttemptsPerChange = 5
)

type ServerFolder struct {
	Name                      string
	Mailbox                   string
	KeepsCopiesOfOtherFolders bool
}

type serverAbilities struct {
	canMove          bool
	canReportChanges bool
}

type folderState struct {
	uidValidity         uint32
	nextUID             uint32
	messageCount        uint32
	highestChangeNumber uint64
}

type changedFolder struct {
	folder      ServerFolder
	savedState  folderState
	serverState folderState
	serverUIDs  []uint32
}

func readServerAbilities(session *imap.Client) (serverAbilities, error) {
	var abilities serverAbilities
	var err error
	if abilities.canMove, err = session.Has("MOVE"); err != nil {
		return abilities, err
	}
	condstore, _ := session.Has("CONDSTORE")
	qresync, _ := session.Has("QRESYNC")
	abilities.canReportChanges = condstore || qresync
	return abilities, nil
}

// syncImapAccount is one full pass: send local changes, then bring every folder up to date.
func syncImapAccount(scritto *Scritto, accountID string, session *imap.Client, abilities serverAbilities) error {
	folders, err := findImapFolders(session)
	if err != nil {
		return err
	}
	if err := saveServerFolders(scritto.changes, accountID, folders); err != nil {
		return err
	}
	if err := sendImapPendingChanges(scritto, accountID, session, abilities); err != nil {
		return err
	}
	newMailRequests := scritto.newMailRequestsOf(accountID)
	var changedFolders []changedFolder
	for _, folder := range folders {
		changed, err := noteImapMessagesThatLeft(scritto, accountID, session, abilities, folder)
		if err != nil {
			return err
		}
		if changed != nil {
			changedFolders = append(changedFolders, *changed)
		}
	}
	for _, changed := range changedFolders {
		isFinished, err := saveImapNewMessagesAndReadStates(scritto, accountID, session, abilities, changed, newMailRequests)
		if err != nil {
			return err
		}
		if !isFinished {
			// The person asked for new mail: start again from the inbox, and
			// carry on with this folder after it.
			break
		}
	}
	return nil
}

func findImapFolders(session *imap.Client) ([]ServerFolder, error) {
	names, err := session.List()
	if err != nil {
		return nil, err
	}
	var folders []ServerFolder
	for _, name := range names {
		if slices.ContainsFunc(name.Attributes, func(attribute string) bool { return strings.EqualFold(attribute, `\Noselect`) }) {
			continue
		}
		mailbox, keepsCopies, found := mailboxOfFolder(name.Name, name.Attributes)
		if !found {
			continue
		}
		// A real Archive folder is better than Gmail-like All Mail.
		folders = keepRows(folders, func(known ServerFolder) bool {
			return !(known.Mailbox == mailbox && known.KeepsCopiesOfOtherFolders && !keepsCopies)
		})
		if !slices.ContainsFunc(folders, func(known ServerFolder) bool { return known.Mailbox == mailbox }) {
			folders = append(folders, ServerFolder{Name: name.Name, Mailbox: mailbox, KeepsCopiesOfOtherFolders: keepsCopies})
		}
	}
	if !slices.ContainsFunc(folders, func(folder ServerFolder) bool { return folder.Mailbox == "archive" }) {
		if err := session.Create("Archive"); err != nil {
			return nil, fmt.Errorf("Couldn't create the Archive folder.: %w", err)
		}
		folders = append(folders, ServerFolder{Name: "Archive", Mailbox: "archive"})
	}
	order := []string{"inbox", "sent", "trash", "spam", "archive"}
	sort.SliceStable(folders, func(first, second int) bool {
		return slices.Index(order, folders[first].Mailbox) < slices.Index(order, folders[second].Mailbox)
	})
	return folders, nil
}

// mailboxOfFolder is the mailbox a server folder stands for, from its special-use attribute or
// else its usual name, and whether it holds copies of other folders.
func mailboxOfFolder(name string, attributes []string) (mailbox string, keepsCopies bool, found bool) {
	if strings.EqualFold(name, "INBOX") {
		return "inbox", false, true
	}
	for _, attribute := range attributes {
		switch strings.ToLower(attribute) {
		case `\sent`:
			return "sent", false, true
		case `\trash`:
			return "trash", false, true
		case `\junk`:
			return "spam", false, true
		case `\archive`:
			return "archive", false, true
		case `\all`:
			return "archive", true, true
		}
	}
	lastPart := strings.ToLower(name[strings.LastIndexAny(name, "/.")+1:])
	switch lastPart {
	case "sent", "sent messages", "sent items", "sent mail":
		return "sent", false, true
	case "trash", "deleted messages", "deleted items", "bin":
		return "trash", false, true
	case "junk", "spam", "junk e-mail", "junk email":
		return "spam", false, true
	case "archive", "archives":
		return "archive", false, true
	}
	return "", false, false
}

func saveServerFolders(runner sqlRunner, accountID string, folders []ServerFolder) error {
	var folderNames []string
	for _, folder := range folders {
		if _, err := runner.Exec(`INSERT INTO server_folders (account_id, name, mailbox, keeps_copies_of_other_folders)
             VALUES (?1, ?2, ?3, ?4)
             ON CONFLICT (account_id, name) DO UPDATE SET mailbox = ?3, keeps_copies_of_other_folders = ?4`,
			accountID, folder.Name, folder.Mailbox, folder.KeepsCopiesOfOtherFolders); err != nil {
			return err
		}
		folderNames = append(folderNames, folder.Name)
	}
	savedNames, err := queryStrings(runner, "SELECT name FROM server_folders WHERE account_id = ?1", accountID)
	if err != nil {
		return err
	}
	for _, savedName := range savedNames {
		if !slices.Contains(folderNames, savedName) {
			if _, err := runner.Exec("DELETE FROM server_folders WHERE account_id = ?1 AND name = ?2", accountID, savedName); err != nil {
				return err
			}
		}
	}
	return nil
}

type pendingChange struct {
	id              string
	messageID       string
	kind            ChangeKind
	valueAfter      string
	serverFolder    *string
	serverUID       *uint32
	messageIDHeader string
	attempts        int
}

// changeRefusedError: the server can be reached, but can't take this change. It is tried again a few
// times without holding up the rest of the sync; after any other error the changes wait.
type changeRefusedError string

func (refusal changeRefusedError) Error() string { return string(refusal) }

func sendImapPendingChanges(scritto *Scritto, accountID string, session *imap.Client, abilities serverAbilities) error {
	changes, err := readWaitingChanges(scritto.changes, accountID)
	if err != nil {
		return err
	}
	for _, change := range changes {
		err := sendChange(scritto, accountID, session, abilities, change)
		var refused imap.RefusedError
		var changeRefused changeRefusedError
		if err != nil && !errors.As(err, &refused) && !errors.As(err, &changeRefused) {
			return err
		}
		if err := recordChangeResult(scritto.changes, change.id, change.attempts, err); err != nil {
			return err
		}
	}
	_, err = scritto.changes.Exec("DELETE FROM pending_changes WHERE state != 'waiting' AND created_at < unixepoch() - 86400")
	return err
}

func readWaitingChanges(runner sqlRunner, accountID string) ([]pendingChange, error) {
	return queryAll(runner, func(rows *sql.Rows) (pendingChange, error) {
		var change pendingChange
		var serverFolder sql.NullString
		var serverUID sql.NullInt64
		err := rows.Scan(&change.id, &change.messageID, &change.kind, &change.valueAfter, &serverFolder, &serverUID,
			&change.messageIDHeader, &change.attempts)
		if serverFolder.Valid {
			change.serverFolder = &serverFolder.String
		}
		if serverUID.Valid {
			uid := uint32(serverUID.Int64)
			change.serverUID = &uid
		}
		return change, err
	}, `SELECT pending_changes.id, target, change_kind, value_after, server_folder, server_uid,
                message_id_header, attempts
         FROM pending_changes JOIN messages ON messages.id = pending_changes.target
         WHERE state = 'waiting' AND messages.account_id = ?1
         ORDER BY pending_changes.id`, accountID)
}

func accountHasWaitingChanges(runner sqlRunner, accountID string) (bool, error) {
	var hasChanges bool
	err := runner.QueryRow(`SELECT EXISTS (SELECT 1 FROM pending_changes JOIN messages ON messages.id = pending_changes.target
         WHERE state = 'waiting' AND messages.account_id = ?1)`, accountID).Scan(&hasChanges)
	return hasChanges, err
}

func sendChange(scritto *Scritto, accountID string, session *imap.Client, abilities serverAbilities, change pendingChange) error {
	// A message without a known server folder only exists in Scritto now.
	if change.serverFolder == nil {
		return nil
	}
	folderName := *change.serverFolder
	if _, err := session.Select(folderName, false); err != nil {
		return err
	}
	uid, found, err := findUID(session, change)
	if err != nil || !found {
		return err
	}
	uidText := strconv.FormatUint(uint64(uid), 10)
	switch change.kind {
	case SetRead:
		flagChange := `-FLAGS.SILENT (\Seen)`
		if change.valueAfter == "true" {
			flagChange = `+FLAGS.SILENT (\Seen)`
		}
		return session.UIDStore(uidText, flagChange)
	case MoveToMailbox:
		targetFolder, sourceKeepsCopies, err := folderForMove(scritto.changes, accountID, folderName, change.valueAfter)
		if err != nil {
			return err
		}
		if targetFolder == folderName {
			return nil
		}
		switch {
		case sourceKeepsCopies:
			// Copying out of Gmail's All Mail adds a label; moving would delete.
			err = session.UIDCopy(uidText, targetFolder)
		case abilities.canMove:
			err = session.UIDMove(uidText, targetFolder)
		default:
			if err = session.UIDCopy(uidText, targetFolder); err == nil {
				if err = session.UIDStore(uidText, `+FLAGS.SILENT (\Deleted)`); err == nil {
					err = session.Expunge()
				}
			}
		}
		if err != nil {
			return err
		}
		_, err = scritto.changes.Exec("UPDATE messages SET server_folder = ?2, server_uid = NULL WHERE id = ?1", change.messageID, targetFolder)
		return err
	}
	return nil
}

func findUID(session *imap.Client, change pendingChange) (uint32, bool, error) {
	if change.serverUID != nil {
		return *change.serverUID, true, nil
	}
	if change.messageIDHeader == "" {
		return 0, false, nil
	}
	quotedHeader := strings.ReplaceAll(strings.ReplaceAll(change.messageIDHeader, `\`, `\\`), `"`, `\"`)
	uids, err := session.UIDSearch(`HEADER Message-ID "` + quotedHeader + `"`)
	if err != nil || len(uids) == 0 {
		return 0, false, err
	}
	return slices.Max(uids), true, nil
}

func folderForMove(runner sqlRunner, accountID string, sourceFolder string, targetMailbox string) (string, bool, error) {
	var targetFolder string
	found, err := queryOptional(runner, "SELECT name FROM server_folders WHERE account_id = ?1 AND mailbox = ?2",
		[]any{accountID, targetMailbox}, &targetFolder)
	if err != nil {
		return "", false, err
	}
	if !found {
		return "", false, changeRefusedError(fmt.Sprintf("The server has no folder for %s.", targetMailbox))
	}
	var sourceKeepsCopies bool
	_, err = queryOptional(runner, "SELECT keeps_copies_of_other_folders FROM server_folders WHERE account_id = ?1 AND name = ?2",
		[]any{accountID, sourceFolder}, &sourceKeepsCopies)
	return targetFolder, sourceKeepsCopies, err
}

func recordChangeResult(runner sqlRunner, changeID string, attemptsBefore int, changeError error) error {
	if changeError == nil {
		_, err := runner.Exec("UPDATE pending_changes SET state = 'sent' WHERE id = ?1", changeID)
		return err
	}
	attempts := attemptsBefore + 1
	state := "waiting"
	if attempts >= mostAttemptsPerChange {
		state = "failed"
	}
	_, err := runner.Exec("UPDATE pending_changes SET attempts = ?2, last_error = ?3, state = ?4 WHERE id = ?1",
		changeID, attempts, changeError.Error(), state)
	return err
}

// noteImapMessagesThatLeft returns the folder for the second round, unless nothing changed in it.
func noteImapMessagesThatLeft(scritto *Scritto, accountID string, session *imap.Client, abilities serverAbilities, folder ServerFolder) (*changedFolder, error) {
	selected, err := session.Select(folder.Name, abilities.canReportChanges)
	if err != nil {
		return nil, err
	}
	serverState := folderState{
		uidValidity:         selected.UIDValidity,
		nextUID:             selected.UIDNext,
		messageCount:        selected.Exists,
		highestChangeNumber: selected.HighestModseq,
	}
	savedState, err := readFolderState(scritto.changes, accountID, folder.Name)
	if err != nil {
		return nil, err
	}
	if abilities.canReportChanges && serverState == savedState {
		return nil, nil
	}
	if savedState.uidValidity != serverState.uidValidity {
		// The server numbered the folder anew: find every message again.
		if _, err := scritto.changes.Exec("UPDATE messages SET server_uid = NULL WHERE account_id = ?1 AND server_folder = ?2",
			accountID, folder.Name); err != nil {
			return nil, err
		}
	}
	serverUIDs, err := session.UIDSearch("ALL")
	if err != nil {
		return nil, err
	}
	knownUIDs, err := readKnownUIDs(scritto.changes, accountID, folder.Name)
	if err != nil {
		return nil, err
	}
	onServer := map[uint32]bool{}
	for _, uid := range serverUIDs {
		onServer[uid] = true
	}
	err = inTransaction(scritto.changes, func(transaction *sql.Tx) error {
		for uid, messageID := range knownUIDs {
			if onServer[uid] {
				continue
			}
			// Mail that leaves the inbox elsewhere was archived (or is found in
			// its new folder below). Mail deleted on the server stays in Scritto.
			if _, err := transaction.Exec(`UPDATE messages SET server_folder = NULL, server_uid = NULL,
                        mailbox = CASE WHEN mailbox = 'inbox' THEN 'archive' ELSE mailbox END
                 WHERE id = ?1 AND NOT EXISTS (SELECT 1 FROM pending_changes
                                               WHERE target = ?1 AND state = 'waiting')`, messageID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &changedFolder{folder: folder, savedState: savedState, serverState: serverState, serverUIDs: serverUIDs}, nil
}

func saveImapNewMessagesAndReadStates(scritto *Scritto, accountID string, session *imap.Client, abilities serverAbilities,
	changed changedFolder, newMailRequests uint32) (bool, error) {
	folder := changed.folder
	if _, err := session.Select(folder.Name, abilities.canReportChanges); err != nil {
		return false, err
	}
	knownUIDs, err := readKnownUIDs(scritto.changes, accountID, folder.Name)
	if err != nil {
		return false, err
	}
	var newUIDs []uint32
	for _, uid := range changed.serverUIDs {
		if _, known := knownUIDs[uid]; !known {
			newUIDs = append(newUIDs, uid)
		}
	}
	sort.Slice(newUIDs, func(first, second int) bool { return newUIDs[first] > newUIDs[second] })

	for _, uids := range slices.Collect(slices.Chunk(newUIDs, headersPerFetch)) {
		headers, err := session.UIDFetch(uidSet(uids), "(UID FLAGS ENVELOPE)")
		if err != nil {
			return false, err
		}
		uidsToDownload, err := placeKnownMessages(scritto.changes, accountID, folder, headers)
		if err != nil {
			return false, err
		}
		for _, uids := range slices.Collect(slices.Chunk(uidsToDownload, messagesPerFetch)) {
			messages, err := session.UIDFetch(uidSet(uids), "(UID FLAGS BODY.PEEK[])")
			if err != nil {
				return false, err
			}
			if err := saveDownloadedMessages(scritto, accountID, folder, messages); err != nil {
				return false, err
			}
			scritto.announceChange()
		}
		// The folder's state is not saved, so the next pass fetches the rest.
		if folder.Mailbox != "inbox" && scritto.newMailRequestsOf(accountID) != newMailRequests {
			return false, nil
		}
	}

	if changed.serverState.messageCount > 0 {
		saved := changed.savedState
		onlyChanges := abilities.canReportChanges && saved.uidValidity == changed.serverState.uidValidity && saved.highestChangeNumber > 0
		query := "(UID FLAGS)"
		if onlyChanges {
			query = fmt.Sprintf("(UID FLAGS) (CHANGEDSINCE %d)", saved.highestChangeNumber)
		}
		flags, err := session.UIDFetch("1:*", query)
		if err != nil {
			return false, err
		}
		if err := saveReadStates(scritto.changes, accountID, folder.Name, flags); err != nil {
			return false, err
		}
	}
	if err := saveFolderState(scritto.changes, accountID, folder.Name, changed.serverState); err != nil {
		return false, err
	}
	scritto.announceChange()
	return true, nil
}

func uidSet(uids []uint32) string {
	var written []string
	for _, uid := range uids {
		written = append(written, strconv.FormatUint(uint64(uid), 10))
	}
	return strings.Join(written, ",")
}

// placeKnownMessages gives saved messages whose server copy was unknown their place in this
// folder, and returns the UIDs of messages that still need downloading.
func placeKnownMessages(runner sqlRunner, accountID string, folder ServerFolder, headers []imap.Fetched) ([]uint32, error) {
	var uidsToDownload []uint32
	for _, fetched := range headers {
		uid, hasUID := fetched.UID()
		if !hasUID || fetched.HasFlag(`\Draft`) {
			continue
		}
		messageIDHeader := strings.TrimRight(strings.TrimLeft(strings.TrimSpace(fetched.MessageIDHeader()), "<"), ">")
		messageID, err := findSavedMessage(runner, accountID, messageIDHeader)
		if err != nil {
			return nil, err
		}
		if messageID == "" {
			uidsToDownload = append(uidsToDownload, uid)
			continue
		}
		if err := placeSavedMessage(runner, messageID, folder, uid); err != nil {
			return nil, err
		}
	}
	return uidsToDownload, nil
}

// placeSavedMessage gives a saved message whose server copy was unknown its place in this folder.
func placeSavedMessage(runner sqlRunner, messageID string, folder ServerFolder, uid uint32) error {
	followsTheServer := !folder.KeepsCopiesOfOtherFolders
	_, err := runner.Exec(`UPDATE messages SET server_folder = ?2, server_uid = ?3,
                mailbox = CASE WHEN ?4 AND NOT EXISTS (SELECT 1 FROM pending_changes
                                                       WHERE target = ?1 AND state = 'waiting')
                               THEN ?5 ELSE mailbox END
         WHERE id = ?1 AND server_uid IS NULL`, messageID, folder.Name, uid, followsTheServer, folder.Mailbox)
	return err
}

func saveDownloadedMessages(scritto *Scritto, accountID string, folder ServerFolder, messages []imap.Fetched) error {
	return inTransaction(scritto.changes, func(transaction *sql.Tx) error {
		for _, fetched := range messages {
			uid, hasUID := fetched.UID()
			rawMessage, hasBody := fetched.Body()
			if !hasUID || !hasBody {
				continue
			}
			// One without any header isn't an email, and must not stop the others.
			parsed, isEmail := mailmessage.Parse(rawMessage)
			if !isEmail {
				continue
			}
			// The same mail can come twice in one download, or be saved from another folder
			// since its headers were looked at (Gmail shows new mail in the inbox and in All Mail).
			savedMessageID, err := findSavedMessage(transaction, accountID, parsed.MessageID())
			if err != nil {
				return err
			}
			if savedMessageID != "" {
				if err := placeSavedMessage(transaction, savedMessageID, folder, uid); err != nil {
					return err
				}
				continue
			}
			folderName := folder.Name
			if _, err := saveNewMessage(transaction, scritto.savedMessages.folder, newMessage{
				accountID:    accountID,
				mailbox:      folder.Mailbox,
				serverFolder: &folderName,
				serverUID:    &uid,
				rawMessage:   rawMessage,
				isRead:       fetched.HasFlag(`\Seen`),
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

func saveReadStates(database *sql.DB, accountID string, folderName string, flags []imap.Fetched) error {
	return inTransaction(database, func(transaction *sql.Tx) error {
		for _, fetched := range flags {
			uid, hasUID := fetched.UID()
			if !hasUID {
				continue
			}
			if _, err := transaction.Exec(`UPDATE messages SET is_read = ?4
             WHERE account_id = ?1 AND server_folder = ?2 AND server_uid = ?3 AND is_read != ?4
               AND NOT EXISTS (SELECT 1 FROM pending_changes WHERE target = messages.id AND state = 'waiting')`,
				accountID, folderName, uid, fetched.HasFlag(`\Seen`)); err != nil {
				return err
			}
		}
		return nil
	})
}

func readKnownUIDs(runner sqlRunner, accountID string, folderName string) (map[uint32]string, error) {
	type known struct {
		uid       uint32
		messageID string
	}
	rows, err := queryAll(runner, func(rows *sql.Rows) (known, error) {
		var row known
		return row, rows.Scan(&row.uid, &row.messageID)
	}, `SELECT server_uid, id FROM messages
         WHERE account_id = ?1 AND server_folder = ?2 AND server_uid IS NOT NULL`, accountID, folderName)
	knownUIDs := map[uint32]string{}
	for _, row := range rows {
		knownUIDs[row.uid] = row.messageID
	}
	return knownUIDs, err
}

func readFolderState(runner sqlRunner, accountID string, folderName string) (folderState, error) {
	var state folderState
	var highest int64
	err := runner.QueryRow(`SELECT uid_validity, next_uid, message_count, highest_change_number FROM server_folders
         WHERE account_id = ?1 AND name = ?2`, accountID, folderName).Scan(&state.uidValidity, &state.nextUID, &state.messageCount, &highest)
	state.highestChangeNumber = uint64(highest)
	return state, err
}

func saveFolderState(runner sqlRunner, accountID string, folderName string, state folderState) error {
	_, err := runner.Exec(`UPDATE server_folders SET uid_validity = ?3, next_uid = ?4, message_count = ?5, highest_change_number = ?6
         WHERE account_id = ?1 AND name = ?2`, accountID, folderName, state.uidValidity, state.nextUID, state.messageCount,
		int64(state.highestChangeNumber))
	return err
}
