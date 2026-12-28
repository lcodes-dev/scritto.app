package core

// What the screens read and what the person's actions change, through Scritto.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"scritto/mailmessage"
)

func (scritto *Scritto) HasAccounts() (bool, error) {
	var count int
	err := scritto.screens.QueryRow("SELECT count(*) FROM accounts").Scan(&count)
	return count > 0, err
}

func (scritto *Scritto) AddDemoMailbox(messageCount int) error {
	if err := createDemoMailbox(scritto.changes, scritto.savedMessages.folder, messageCount, scritto.now()); err != nil {
		return err
	}
	scritto.announceChange()
	return nil
}

func (scritto *Scritto) ReadSidebarScreen() (SidebarScreen, error) {
	screen, err := readSidebarScreen(scritto.screens, scritto.now())
	if err != nil {
		return screen, err
	}
	scritto.lock.Lock()
	defer scritto.lock.Unlock()
	for index := range screen.Accounts {
		account := &screen.Accounts[index]
		if scritto.syncingNow[account.AccountID] && !account.IsPaused {
			account.IsSyncing = true
			if !account.HasSyncProblem {
				account.SyncStatus = "Syncing now…"
			}
		}
	}
	return screen, nil
}

func (scritto *Scritto) ReadTodayScreen() (TodayScreen, error) {
	return readTodayScreen(scritto.screens, scritto.now())
}

func (scritto *Scritto) ReadInboxScreen(filters InboxFilters, firstRowNumber int, rowCount int) (InboxScreen, error) {
	return readInboxScreen(scritto.screens, filters, firstRowNumber, rowCount, scritto.now())
}

// SuggestFilters are the filters the text typed in a filter field could be.
func (scritto *Scritto) SuggestFilters(typed string) ([]FilterSuggestion, error) {
	return filterSuggestions(scritto.screens, typed, scritto.now())
}

// ReadLaterChoices are the preset Later times, then the time typed means, if any.
func (scritto *Scritto) ReadLaterChoices(typed string) []LaterChoice {
	now := scritto.now()
	choices := laterPresets(now)
	if typedChoice := typedLaterTime(typed, now); typedChoice != nil {
		choices = append(choices, *typedChoice)
	}
	return choices
}

func (scritto *Scritto) ReadConversationScreen(conversationID string, shownMessageID *string) (*ConversationScreen, error) {
	screen, err := readConversationScreen(scritto.screens, scritto.savedMessages, conversationID, shownMessageID, scritto.now())
	if err != nil || screen == nil {
		return screen, err
	}
	if screen.ShownMessage.SenderIsVerified {
		if err := scritto.rememberVerifiedSender(screen.ShownMessage.MessageID, screen.ShownMessage.SenderAddress); err != nil {
			return nil, err
		}
	}
	return screen, nil
}

// OpenAttachment saves an attachment of the message in folder and opens it with the
// app the computer opens such files with; returns where it was saved.
func (scritto *Scritto) OpenAttachment(messageID string, index int, folder string) (string, error) {
	path, err := saveAttachment(scritto.screens, scritto.savedMessages.folder, messageID, index, folder)
	if err != nil {
		return "", err
	}
	return path, openWithDefaultApp(path)
}

// SaveAttachmentsAsZip saves all the message's attachments in one zip file in folder and
// shows it in the file manager; returns where it was saved.
func (scritto *Scritto) SaveAttachmentsAsZip(messageID string, folder string) (string, error) {
	path, err := saveAttachmentsAsZip(scritto.screens, scritto.savedMessages.folder, messageID, folder)
	if err != nil {
		return "", err
	}
	return path, showInFileManager(path)
}

// ReadMessage is one message of a conversation as it shows open.
func (scritto *Scritto) ReadMessage(messageID string) (*ShownMessage, error) {
	message, err := readMessage(scritto.screens, scritto.savedMessages, messageID, scritto.now())
	if err != nil || message == nil {
		return message, err
	}
	if message.SenderIsVerified {
		if err := scritto.rememberVerifiedSender(message.MessageID, message.SenderAddress); err != nil {
			return nil, err
		}
	}
	return message, nil
}

// rememberVerifiedSender: mail saved before Scritto kept who passed DMARC learns it once opened,
// so lists show its logo too.
func (scritto *Scritto) rememberVerifiedSender(messageID string, senderAddress string) error {
	var isRemembered bool
	if err := scritto.screens.QueryRow("SELECT sender_is_verified FROM messages WHERE id = ?1", messageID).Scan(&isRemembered); err != nil || isRemembered {
		return err
	}
	if _, err := scritto.changes.Exec("UPDATE messages SET sender_is_verified = 1 WHERE id = ?1", messageID); err != nil {
		return err
	}
	return scritto.lookUpBrandLogoOnce(senderDomain(senderAddress))
}

func (scritto *Scritto) lookUpMissingBrandLogos() error {
	domains, err := readDomainsToLookUp(scritto.screens)
	if err != nil {
		return err
	}
	for _, domain := range domains {
		if err := scritto.lookUpBrandLogoOnce(domain); err != nil {
			return err
		}
	}
	return nil
}

// lookUpBrandLogoOnce runs in the background; the screen is read again once the logo arrives.
func (scritto *Scritto) lookUpBrandLogoOnce(domain string) error {
	_, lookedUp, err := readBrandLogo(scritto.changes, domain)
	if err != nil || lookedUp {
		return err
	}
	if err := saveBrandLogo(scritto.changes, domain, ""); err != nil {
		return err
	}
	go func() {
		logo, err := lookUpBrandLogo(domain)
		if err == nil && logo != "" && saveBrandLogo(scritto.changes, domain, logo) == nil {
			scritto.announceChange()
		}
	}()
	return nil
}

// ReadMessageBodyWithImages is the message's HTML with the images from other websites put in.
func (scritto *Scritto) ReadMessageBodyWithImages(messageID string) (string, error) {
	safeHTML, err := readSafeBodyHTML(scritto.screens, scritto.savedMessages, messageID)
	if err != nil {
		return "", err
	}
	return putRemoteImagesInHTML(safeHTML), nil
}

// Unsubscribe leaves the list the conversation's newest email came from.
func (scritto *Scritto) Unsubscribe(ctx context.Context, conversationID string) (UnsubscribeResult, error) {
	email, err := readNewestListEmail(scritto.screens, conversationID)
	if err != nil {
		return UnsubscribeResult{}, err
	}
	rawMessage, err := readRawMessage(scritto.screens, scritto.savedMessages.folder, email.messageID)
	if err != nil {
		return UnsubscribeResult{}, err
	}
	var way *unsubscribeWay
	if parsed, isParsed := mailmessage.Parse(rawMessage); isParsed {
		way = findUnsubscribeWay(parsed)
	}
	if way == nil {
		return UnsubscribeResult{}, errors.New("This email doesn't say how to unsubscribe.")
	}
	switch way.kind {
	case unsubscribeWithOneClick:
		if err := unsubscribeWithOneClickAt(ctx, way.address); err != nil {
			return UnsubscribeResult{}, err
		}
	case unsubscribeByEmail:
		if err := scritto.sendUnsubscribeEmail(email.messageID, way.to, way.subject, way.body); err != nil {
			return UnsubscribeResult{}, err
		}
	case unsubscribeOnAWebPage:
		address := way.address
		return UnsubscribeResult{
			Confirmation:  email.senderName + "'s page to unsubscribe opens in your browser",
			WebPageToOpen: &address,
		}, nil
	}
	if err := recordUnsubscribedSender(scritto.changes, email.senderAddress); err != nil {
		return UnsubscribeResult{}, err
	}
	scritto.announceChange()
	return UnsubscribeResult{Confirmation: "Unsubscribed from " + email.senderName}, nil
}

// sendUnsubscribeEmail writes it as a reply to the list's email, so it goes from the address the list sends to.
func (scritto *Scritto) sendUnsubscribeEmail(listMessageID string, to string, subject string, body string) error {
	draftID, err := scritto.StartDraft(NewDraft{Type: "reply", MessageID: listMessageID})
	if err != nil {
		return err
	}
	draft, err := readDraftScreen(scritto.screens, draftID)
	if err != nil {
		return err
	}
	if draft == nil {
		return errors.New("The unsubscribe email couldn't be written.")
	}
	if err := scritto.SaveDraft(draftID, DraftChanges{SenderAddressID: draft.SenderAddressID, To: to, Subject: subject, Body: body}); err != nil {
		return err
	}
	_, err = scritto.PerformUserAction(UserAction{Type: "sendDraft", DraftID: draftID})
	return err
}

func (scritto *Scritto) PerformUserAction(action UserAction) (ActionResult, error) {
	result, err := performUserAction(scritto.changes, action)
	if err != nil {
		return result, err
	}
	scritto.announceChangeByPerson()
	return result, nil
}

// StartDraft starts an email and returns its draft's id.
func (scritto *Scritto) StartDraft(newDraft NewDraft) (string, error) {
	return startDraft(scritto.changes, scritto.savedMessages.folder, newDraft, scritto.now())
}

// ReadDraftScreen is the draft as the composer shows it, or nil once it was sent or discarded.
func (scritto *Scritto) ReadDraftScreen(draftID string) (*DraftScreen, error) {
	return readDraftScreen(scritto.screens, draftID)
}

func (scritto *Scritto) SaveDraft(draftID string, changes DraftChanges) error {
	return saveDraft(scritto.changes, draftID, changes)
}

// ReadReplySenders is who a quick reply to the message would go out from, and the other choices.
func (scritto *Scritto) ReadReplySenders(messageID string) (ReplySenders, error) {
	return readReplySenders(scritto.screens, scritto.savedMessages.folder, messageID, scritto.now())
}

// SaveDraftHTML keeps the styled version of the draft, sent along with its plain text.
func (scritto *Scritto) SaveDraftHTML(draftID string, html string) error {
	return saveDraftHTML(scritto.changes, draftID, html)
}

func (scritto *Scritto) AddAttachmentToDraft(draftID string, fileName string, contentType string, content []byte) error {
	return addDraftAttachment(scritto.changes, draftID, fileName, contentType, content)
}

func (scritto *Scritto) RemoveAttachmentFromDraft(attachmentID string) error {
	return removeDraftAttachment(scritto.changes, attachmentID)
}

func (scritto *Scritto) DiscardDraft(draftID string) error {
	if err := discardDraft(scritto.changes, draftID); err != nil {
		return err
	}
	scritto.announceChange()
	return nil
}

// ArchiveAccount stops syncing the account and forgets its password; its mail stays, read-only.
func (scritto *Scritto) ArchiveAccount(accountID string) error {
	if err := archiveAccount(scritto.changes, accountID); err != nil {
		return err
	}
	scritto.forgetSecret(accountID)
	scritto.announceChangeByPerson()
	return nil
}

// CheckForNewMail asks every account's server for new mail now, instead of waiting for
// the next check (or for an account to try again after a problem).
func (scritto *Scritto) CheckForNewMail() error {
	accountIDs, err := accountsToSync(scritto.screens)
	if err != nil {
		return err
	}
	for _, accountID := range accountIDs {
		scritto.startSyncingAccount(accountID)
	}
	scritto.newMailRequests.Add(1)
	scritto.announceChangeByPerson()
	return nil
}

// CheckForNewMailIn asks one account's server for new mail now.
func (scritto *Scritto) CheckForNewMailIn(accountID string) {
	scritto.startSyncingAccount(accountID)
	requests, _ := scritto.accountNewMailRequests.LoadOrStore(accountID, &atomic.Uint32{})
	requests.(*atomic.Uint32).Add(1)
	scritto.announceChangeByPerson()
}

// newMailRequestsOf counts the person's asks for new mail that this account answers.
func (scritto *Scritto) newMailRequestsOf(accountID string) uint32 {
	count := scritto.newMailRequests.Load()
	if requests, found := scritto.accountNewMailRequests.Load(accountID); found {
		count += requests.(*atomic.Uint32).Load()
	}
	return count
}

// PauseSyncing pauses syncing the account (Scritto stops talking to its server at
// once), or resumes it.
func (scritto *Scritto) PauseSyncing(accountID string, paused bool) error {
	if err := pauseSyncing(scritto.changes, accountID, paused); err != nil {
		return err
	}
	scritto.announceChangeByPerson()
	if !paused {
		scritto.startSyncingAccount(accountID)
	}
	return nil
}

// SetAccountNotifications turns on or off notifications for the account's mail and for the to-dos
// and events that came of it.
func (scritto *Scritto) SetAccountNotifications(accountID string, on bool) error {
	if err := setAccountNotifications(scritto.changes, accountID, on); err != nil {
		return err
	}
	scritto.announceChangeByPerson()
	return nil
}

// RemoveAccount deletes the account and its mail from this computer, and forgets its password.
// forgetSecret: a password or token left in the Keychain is never used again, so a failure
// only goes to the log.
func (scritto *Scritto) forgetSecret(id string) {
	if err := scritto.secrets.Remove(id); err != nil {
		log.Printf("forgetting the secret of %s: %v", id, err)
	}
}

func (scritto *Scritto) RemoveAccount(accountID string) error {
	rawMessageFiles, err := removeAccount(scritto.changes, accountID)
	if err != nil {
		return err
	}
	// A file left behind is never read again, as no message names it.
	for _, file := range rawMessageFiles {
		os.Remove(filepath.Join(scritto.savedMessages.folder, file))
	}
	scritto.forgetSecret(accountID)
	scritto.announceChangeByPerson()
	return nil
}

// SignInAgainWithPassword checks the new password with the server, keeps it, and syncs the
// account again, also when it was archived.
func (scritto *Scritto) SignInAgainWithPassword(ctx context.Context, accountID string, password string) error {
	server, err := readMailServer(scritto.changes, accountID)
	if err != nil {
		return err
	}
	if password, err = passwordFor(server.Provider, password); err != nil {
		return err
	}
	if err := checkPassword(ctx, server, password); err != nil {
		return err
	}
	if err := scritto.secrets.Save(accountID, password); err != nil {
		return err
	}
	if err := bringBackAccount(scritto.changes, accountID); err != nil {
		return err
	}
	scritto.announceChangeByPerson()
	scritto.startSyncingAccount(accountID)
	return nil
}

// StartSigningInAgain is like StartBrowserSignIn, for an account already here: its address
// is suggested on the sign-in page, and FinishBrowserSignIn gives the account the new token.
func (scritto *Scritto) StartSigningInAgain(accountID string) (string, error) {
	server, err := readMailServer(scritto.changes, accountID)
	if err != nil {
		return "", err
	}
	emailAddress := server.EmailAddress
	return scritto.startSignInWith(server.Provider, &emailAddress)
}

// ExportAccountAsMbox writes the account's mail to an mbox file in folder and returns the file's path.
func (scritto *Scritto) ExportAccountAsMbox(accountID string, folder string) (string, error) {
	var emailAddress string
	if err := scritto.screens.QueryRow("SELECT email_address FROM accounts WHERE id = ?1", accountID).Scan(&emailAddress); err != nil {
		return "", err
	}
	mboxFile := filepath.Join(folder, emailAddress+".mbox")
	if _, err := exportMbox(scritto.screens, scritto.savedMessages.folder, accountID, mboxFile); err != nil {
		return "", err
	}
	return mboxFile, nil
}

// ImportFromThunderbird brings in the mail of Thunderbird's Local Folders, found under homeFolder,
// as an archived account. Returns how many emails came in.
func (scritto *Scritto) ImportFromThunderbird(homeFolder string) (int, error) {
	var addedCount int
	err := inTransaction(scritto.changes, func(transaction *sql.Tx) error {
		var err error
		addedCount, err = importFromThunderbird(transaction, scritto.savedMessages.folder, homeFolder)
		return err
	})
	if err != nil {
		return 0, err
	}
	scritto.announceChange()
	return addedCount, nil
}

func (scritto *Scritto) ReadRulesScreen() (RulesScreen, error) {
	return readRulesScreen(scritto.screens)
}

// AddRule adds the rule and runs it on the inbox; returns how many emails it changed.
func (scritto *Scritto) AddRule(newRule NewRule) (int, error) {
	changedCount, err := addRule(scritto.changes, newRule)
	if err != nil {
		return 0, err
	}
	scritto.announceChangeByPerson()
	return changedCount, nil
}

// changed runs a change, then tells the screens.
func (scritto *Scritto) changed(err error) error {
	if err != nil {
		return err
	}
	scritto.announceChange()
	return nil
}

// changedByPerson runs a change, then tells the screens and the sync loops.
func (scritto *Scritto) changedByPerson(err error) error {
	if err != nil {
		return err
	}
	scritto.announceChangeByPerson()
	return nil
}

func (scritto *Scritto) RemoveRule(ruleID string) error {
	return scritto.changed(removeRule(scritto.changes, ruleID))
}

func (scritto *Scritto) ReadSenderAddressesScreen() (SenderAddressesScreen, error) {
	return readSenderAddressesScreen(scritto.screens)
}

func (scritto *Scritto) AddSenderAddress(accountID string, emailAddress string) error {
	_, err := addSenderAddress(scritto.changes, accountID, emailAddress)
	return scritto.changed(err)
}

func (scritto *Scritto) SaveSenderAddress(senderAddress SenderAddress) error {
	return scritto.changed(saveSenderAddress(scritto.changes, senderAddress))
}

func (scritto *Scritto) RemoveSenderAddress(senderAddressID string) error {
	return scritto.changed(removeSenderAddress(scritto.changes, senderAddressID))
}

func (scritto *Scritto) ReadNotesScreen(search string) (NotesScreen, error) {
	return readNotesScreen(scritto.screens, search, scritto.now())
}

// ReadNoteDetail is the note as the editor shows it, or nil once it's deleted.
func (scritto *Scritto) ReadNoteDetail(noteID string) (*NoteDetail, error) {
	return readNoteDetail(scritto.screens, noteID, scritto.now())
}

// StartNote starts a note, about an email and quoting a passage of it when given them.
func (scritto *Scritto) StartNote(fromMessageID *string, passage string) (string, error) {
	noteID, err := startNote(scritto.changes, fromMessageID, passage, scritto.now())
	return noteID, scritto.changed(err)
}

func (scritto *Scritto) StartTitledNote(title string) (string, error) {
	noteID, err := startTitledNote(scritto.changes, title, scritto.now())
	return noteID, scritto.changed(err)
}

// StartMeetingNote starts (or opens again) the notes for a call, from Calendar's "Take notes for this call?".
func (scritto *Scritto) StartMeetingNote(eventID string) (string, error) {
	noteID, err := startMeetingNote(scritto.changes, eventID, scritto.now())
	return noteID, scritto.changed(err)
}

// SaveNote keeps the editor's document; its to-do lines become to-dos.
func (scritto *Scritto) SaveNote(noteID string, document string) error {
	return scritto.changed(inTransaction(scritto.changes, func(transaction *sql.Tx) error {
		return saveNote(transaction, noteID, document, scritto.now())
	}))
}

func (scritto *Scritto) ReadConnectionsScreen() (ConnectionsScreen, error) {
	screen, err := readConnectionsScreen(scritto.screens, scritto.now())
	for index, row := range screen.Connected {
		_, isSignedIn, _, _ := scritto.readConnectionTokens(row.ConnectionID)
		screen.Connected[index].CanSignIn = CanSignInTo(row.Service) && (isSignedIn || row.Service != "jira")
		screen.Connected[index].NeedsSignIn = !row.IsDemo && !row.NeedsReconnecting && !scritto.canWriteWith(row.ConnectionID, row.Service)
	}
	return screen, err
}

// StartConnectionSignIn begins signing in to GitHub, Linear or Todoist: the browser opens Page.
// With a connection's id, it signs that connection in again, asking for permission to write.
func (scritto *Scritto) StartConnectionSignIn(ctx context.Context, service string, connectionID string) (*ConnectionSignIn, error) {
	signIn, err := startConnectionSignIn(ctx, service)
	if signIn != nil {
		signIn.ConnectionID = connectionID
	}
	return signIn, err
}

// FinishConnectionSignIn waits for the person in the browser, then imports the open items and keeps the connection.
func (scritto *Scritto) FinishConnectionSignIn(ctx context.Context, signIn *ConnectionSignIn) error {
	tokens, err := signIn.finish(ctx)
	if err != nil {
		return err
	}
	tokens.CanWrite = true
	if signIn.ConnectionID != "" {
		if err := scritto.secrets.Save(signIn.ConnectionID, tokens.kept()); err != nil {
			return err
		}
		return scritto.SyncConnection(ctx, signIn.ConnectionID)
	}
	return scritto.addConnectionWith(ctx, NewConnection{Service: signIn.Service}, authorizationOf(signIn.Service, tokens), tokens.kept())
}

// ReconnectWithToken gives the connection a new token, once it imports with it, and syncs it.
func (scritto *Scritto) ReconnectWithToken(ctx context.Context, connectionID string, token string) error {
	token = strings.TrimSpace(token)
	service, serverAddress, userName, err := readConnection(scritto.changes, connectionID)
	if err != nil {
		return err
	}
	if _, err := fetchOpenItems(ctx, service, serverAddress, userName, token, dateOf(scritto.now()).String()); err != nil {
		return err
	}
	if err := scritto.secrets.Save(connectionID, token); err != nil {
		return err
	}
	return scritto.SyncConnection(ctx, connectionID)
}

// AddConnection checks the token by importing the open items, then keeps the connection.
func (scritto *Scritto) AddConnection(ctx context.Context, newConnection NewConnection) error {
	token := strings.TrimSpace(newConnection.Token)
	return scritto.addConnectionWith(ctx, newConnection, token, token)
}

// addConnectionWith imports with authorization, then keeps the connection with secret.
func (scritto *Scritto) addConnectionWith(ctx context.Context, newConnection NewConnection, authorization string, secret string) error {
	serverAddress, err := serverAddressOf(newConnection)
	if err != nil {
		return err
	}
	items, err := fetchOpenItems(ctx, newConnection.Service, serverAddress, newConnection.UserName,
		authorization, dateOf(scritto.now()).String())
	if err != nil {
		return err
	}
	connectionID, err := insertConnection(scritto.changes, newConnection.Service, serverAddress, strings.TrimSpace(newConnection.UserName))
	if err != nil {
		return err
	}
	if err := scritto.secrets.Save(connectionID, secret); err != nil {
		return err
	}
	if err := keepImportedTodos(scritto.changes, connectionID, items, scritto.now()); err != nil {
		return err
	}
	return scritto.changed(recordSyncResult(scritto.changes, connectionID, nil))
}

func (scritto *Scritto) RemoveConnection(connectionID string) error {
	if err := removeConnection(scritto.changes, connectionID); err != nil {
		return err
	}
	scritto.forgetSecret(connectionID)
	scritto.announceChange()
	return nil
}

// SyncConnection imports the open items again; what went wrong is kept on the connection too.
func (scritto *Scritto) SyncConnection(ctx context.Context, connectionID string) error {
	service, serverAddress, userName, err := readConnection(scritto.changes, connectionID)
	if err != nil {
		return err
	}
	token, err := scritto.connectionAuthorization(ctx, connectionID, service)
	var items []ImportedItem
	fetchError := err
	if err == nil {
		fetchError = scritto.sendWhatWaits(ctx, connectionID, service, token)
	}
	if fetchError == nil {
		items, fetchError = fetchOpenItems(ctx, service, serverAddress, userName, token, dateOf(scritto.now()).String())
	}
	var problem *string
	if fetchError != nil {
		text := fetchError.Error()
		problem = &text
	} else if err := keepImportedTodos(scritto.changes, connectionID, items, scritto.now()); err != nil {
		return err
	}
	if err := recordSyncResult(scritto.changes, connectionID, problem); err != nil {
		return err
	}
	scritto.announceChange()
	return fetchError
}

// sendWhatWaits sends what the person did to the connection's items while it couldn't be sent.
func (scritto *Scritto) sendWhatWaits(ctx context.Context, connectionID string, service string, authorization string) error {
	if err := scritto.sendImportedStates(ctx, connectionID, service, authorization); err != nil {
		return err
	}
	return scritto.sendWaitingComments(ctx, connectionID, service, authorization)
}

// SendWhatWaitsForConnection sends the ticks and comments waiting for the connection's service.
func (scritto *Scritto) SendWhatWaitsForConnection(ctx context.Context, connectionID string) error {
	service, _, _, err := readConnection(scritto.changes, connectionID)
	if err != nil {
		return err
	}
	authorization, err := scritto.connectionAuthorization(ctx, connectionID, service)
	if err != nil {
		return err
	}
	return scritto.changed(scritto.sendWhatWaits(ctx, connectionID, service, authorization))
}

// connectionAuthorization is the pasted token, or the signed-in one, renewed when it's about to run out.
// Renewals take turns and read the secret again, since each one makes the last refresh token useless.
func (scritto *Scritto) connectionAuthorization(ctx context.Context, connectionID string, service string) (string, error) {
	tokens, isSignedIn, secret, err := scritto.readConnectionTokens(connectionID)
	if err != nil || !isSignedIn {
		return strings.TrimSpace(secret), err
	}
	if !tokens.needRenewing(scritto.now()) {
		return authorizationOf(service, tokens), nil
	}
	scritto.connectionTokensLock.Lock()
	defer scritto.connectionTokensLock.Unlock()
	if tokens, _, _, err = scritto.readConnectionTokens(connectionID); err != nil {
		return "", err
	}
	if !tokens.needRenewing(scritto.now()) {
		return authorizationOf(service, tokens), nil
	}
	// The renewal finishes even when the sync that asked is stopped: an answer lost on the way holds
	// the only refresh token that still works.
	renewal, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	fresh, err := refreshConnectionTokens(renewal, service, tokens)
	if err != nil {
		if tokens.ExpiresAt > scritto.now().Unix() {
			// Still good for a few minutes; the next sync tries the renewal again.
			return authorizationOf(service, tokens), nil
		}
		return "", err
	}
	if err := scritto.secrets.Save(connectionID, fresh.kept()); err != nil {
		return "", err
	}
	return authorizationOf(service, fresh), nil
}

// readConnectionTokens is the connection's secret, and its tokens when it signed in in the browser.
func (scritto *Scritto) readConnectionTokens(connectionID string) (connectionTokens, bool, string, error) {
	var tokens connectionTokens
	secret, err := scritto.secrets.Read(connectionID)
	if err != nil {
		return tokens, false, "", err
	}
	kept, isSignedIn := strings.CutPrefix(secret, signedInTokenPrefix)
	if !isSignedIn {
		return tokens, false, secret, nil
	}
	return tokens, true, secret, json.Unmarshal([]byte(kept), &tokens)
}

func (scritto *Scritto) ReadTodoScreen(listID *string) (TodoScreen, error) {
	return readTodoScreen(scritto.screens, listID, scritto.now())
}

// ReadTodoDetail is the to-do as the detail panel shows it, or nil once it's deleted.
func (scritto *Scritto) ReadTodoDetail(todoID string) (*TodoDetail, error) {
	return readTodoDetail(scritto.screens, todoID, scritto.now())
}

// ReadQuickCapture is what the words typed in ⌘K would add, and what they find.
func (scritto *Scritto) ReadQuickCapture(typed string) (QuickCapture, error) {
	return readQuickCapture(scritto.screens, typed, scritto.now())
}

// ReadMoreFoundMail is the next page of mail the words typed in ⌘K find.
func (scritto *Scritto) ReadMoreFoundMail(typed string, alreadyShown int) ([]InboxRow, error) {
	return readMoreFoundMail(scritto.screens, typed, alreadyShown, scritto.now())
}

// ReadTypedTodo is the day and list the typed words name, shown while typing.
func (scritto *Scritto) ReadTypedTodo(typed string) (TypedTodo, error) {
	return readTypedTodo(scritto.screens, typed, scritto.now())
}

func (scritto *Scritto) AddTodo(newTodo NewTodo) (string, error) {
	todoID, err := addTodo(scritto.changes, newTodo, scritto.now())
	return todoID, scritto.changed(err)
}

func (scritto *Scritto) SaveTodo(todoID string, changes TodoChanges) error {
	return scritto.changed(saveTodo(scritto.changes, todoID, changes))
}

// LinkPassage keeps a passage of an email marked, linked to the to-do, note or event made from it.
func (scritto *Scritto) LinkPassage(messageID string, passage string, kind string, itemID string) error {
	return scritto.changed(linkPassage(scritto.changes, messageID, passage, kind, itemID, scritto.now()))
}

func (scritto *Scritto) ReadLinkedPassages(messageID string) ([]LinkedPassage, error) {
	return readLinkedPassages(scritto.screens, messageID)
}

func (scritto *Scritto) LinkIssueToEmail(todoID string, messageID string) error {
	return scritto.changed(linkIssueToEmail(scritto.changes, todoID, &messageID))
}

func (scritto *Scritto) UnlinkIssueFromEmail(todoID string) error {
	return scritto.changed(linkIssueToEmail(scritto.changes, todoID, nil))
}

func (scritto *Scritto) AddTodoStep(todoID string, title string) error {
	return scritto.changed(addStep(scritto.changes, todoID, title))
}

func (scritto *Scritto) SetTodoStepDone(stepID string, isDone bool) error {
	return scritto.changed(setStepDone(scritto.changes, stepID, isDone))
}

func (scritto *Scritto) RemoveTodoStep(stepID string) error {
	return scritto.changed(removeStep(scritto.changes, stepID))
}

func (scritto *Scritto) AddTodoList(name string, colour *string) (string, error) {
	listID, err := addTodoList(scritto.changes, name, colour)
	return listID, scritto.changed(err)
}

func (scritto *Scritto) RemoveTodoList(listID string) error {
	return scritto.changed(removeTodoList(scritto.changes, listID))
}

// AddTodoWithTime adds a reminder: a to-do with a time.
func (scritto *Scritto) AddTodoWithTime(title string, remindAt int64, fromMessageID *string) (string, error) {
	todoID, err := addTodoWithTime(scritto.changes, title, remindAt, fromMessageID, scritto.now())
	return todoID, scritto.changed(err)
}

// AddInvitationToCalendar puts an event invited to by email in the calendar. Returns the event's id.
func (scritto *Scritto) AddInvitationToCalendar(invitationID string) (string, error) {
	eventID, err := addInvitationToCalendar(scritto.changes, invitationID)
	return eventID, scritto.changedByPerson(err)
}

// AnswerInvitation is Accept ("accepted"), Maybe ("tentative") or Decline ("declined") on a
// meeting found in mail. Returns what to confirm to the person.
func (scritto *Scritto) AnswerInvitation(invitationID string, answer string) (string, error) {
	var confirmation string
	err := inTransaction(scritto.changes, func(transaction *sql.Tx) error {
		var err error
		confirmation, err = answerInvitation(transaction, invitationID, answer, time.Now())
		return err
	})
	return confirmation, scritto.changedByPerson(err)
}

// IgnoreInvitation is Ignore on a meeting found in mail: it is no longer offered.
func (scritto *Scritto) IgnoreInvitation(invitationID string) error {
	return scritto.changedByPerson(ignoreInvitation(scritto.changes, invitationID))
}

func (scritto *Scritto) ReadCalendarScreen(view CalendarView) (CalendarScreen, error) {
	return readCalendarScreen(scritto.screens, view, scritto.now())
}

// ReadEventDetail is the event as its panel shows it, or nil once it's deleted.
func (scritto *Scritto) ReadEventDetail(eventID string) (*EventDetail, error) {
	return readEventDetail(scritto.screens, eventID, scritto.now())
}

func (scritto *Scritto) AddEvent(newEvent NewEvent) (string, error) {
	eventID, err := addEvent(scritto.changes, newEvent, scritto.now())
	return eventID, scritto.changedByPerson(err)
}

func (scritto *Scritto) SaveEvent(eventID string, changes EventChanges) error {
	return scritto.changedByPerson(saveEvent(scritto.changes, eventID, changes, scritto.now()))
}

// BlockTimeForTodo puts an hour for the to-do in the calendar and returns the event's id.
func (scritto *Scritto) BlockTimeForTodo(todoID string) (string, error) {
	eventID, err := blockTimeForTodo(scritto.changes, todoID, scritto.now())
	return eventID, scritto.changedByPerson(err)
}

func (scritto *Scritto) AddCalendarOnThisComputer(name string, colour string) (string, error) {
	calendarID, err := addCalendarOnThisComputer(scritto.changes, name, colour)
	return calendarID, scritto.changed(err)
}

func (scritto *Scritto) ShowCalendar(calendarID string, isShown bool) error {
	return scritto.changed(showCalendar(scritto.changes, calendarID, isShown))
}

func (scritto *Scritto) RemoveCalendarOnThisComputer(calendarID string) error {
	return scritto.changed(removeCalendarOnThisComputer(scritto.changes, calendarID))
}

// AddCalendarAccount checks the password by finding the calendars, then adds the account and syncs it.
func (scritto *Scritto) AddCalendarAccount(ctx context.Context, newAccount NewCalendarAccount) error {
	serverAddress := calendarStartAddress(newAccount.Provider, newAccount.UserName, newAccount.ServerAddress)
	signIn := CalendarSignIn{UserName: newAccount.UserName, Password: newAccount.Password}
	if _, err := findCalendars(ctx, serverAddress, signIn); err != nil {
		return err
	}
	accountID, err := insertCalendarAccount(scritto.changes, newAccount.Provider, serverAddress, newAccount.UserName)
	if err != nil {
		return err
	}
	if err := scritto.secrets.Save(accountID, newAccount.Password); err != nil {
		return err
	}
	return scritto.SyncCalendarAccountOnce(ctx, accountID)
}

func (scritto *Scritto) RemoveCalendarAccount(calendarAccountID string) error {
	if err := removeCalendarAccount(scritto.changes, calendarAccountID); err != nil {
		return err
	}
	scritto.forgetSecret(calendarAccountID)
	scritto.announceChange()
	return nil
}

// Today is the day it is now, as "2026-12-04".
func (scritto *Scritto) Today() string {
	return dateOf(scritto.now()).String()
}

// TakeDueNotifications are reminders, to-do reminders and event alerts due now, each given once.
func (scritto *Scritto) TakeDueNotifications() ([]DueNotification, error) {
	// Taken also while switched off, so switching on again doesn't bring a pile of old ones.
	due, err := takeDueNotifications(scritto.changes, scritto.now())
	if err != nil {
		return nil, err
	}
	isOn, err := isSettingOn(scritto.screens, "notifications")
	if err != nil || !isOn {
		return []DueNotification{}, err
	}
	return due, nil
}

func (scritto *Scritto) ReadLicenceScreen() (LicenceScreen, error) {
	now := scritto.now().Unix()
	if err := rememberTimeSeen(scritto.changes, now); err != nil {
		return LicenceScreen{}, err
	}
	return readLicenceScreen(scritto.screens, now, scritto.computer)
}

// EnterLicence takes a licence code, or a Creem licence key, which is activated for this computer first.
func (scritto *Scritto) EnterLicence(ctx context.Context, typed string) error {
	code := strings.TrimSpace(typed)
	if !isLicenceCode(code) {
		var err error
		if code, err = activateLicenceKey(ctx, scritto.licenceServer, code, computerName(), scritto.computer); err != nil {
			return err
		}
	}
	return scritto.changed(enterLicenceCode(scritto.changes, code, scritto.computer))
}

// StartTrial starts the 7-day trial, or brings back this computer's trial after a reinstall.
func (scritto *Scritto) StartTrial(ctx context.Context) error {
	code, err := startTrial(ctx, scritto.licenceServer, scritto.computer)
	if err != nil {
		return err
	}
	return scritto.changed(enterLicenceCode(scritto.changes, code, scritto.computer))
}

// UseTheBundleModelFrom downloads the bundle model from modelAddress once Scritto is licensed, and sorts mail with it.
func (scritto *Scritto) UseTheBundleModelFrom(modelAddress string) {
	scritto.bundleModelAddress = modelAddress
}

func (scritto *Scritto) ReadSettingsScreen() (SettingsScreen, error) {
	screen, err := readSettingsScreen(scritto.screens)
	scritto.lock.Lock()
	screen.BundleModelStatus = scritto.bundleModelStatus
	scritto.lock.Unlock()
	return screen, err
}

// InboxShowsDone is whether mail lists show done mail too, as the person left it.
func (scritto *Scritto) InboxShowsDone() bool {
	value, _, _ := readSettingText(scritto.screens, "inbox_shows_done")
	return value == "on"
}

func (scritto *Scritto) KeepInboxShowsDone(showsDone bool) error {
	value := "off"
	if showsDone {
		value = "on"
	}
	return saveSettingText(scritto.changes, "inbox_shows_done", value)
}

func (scritto *Scritto) SwitchSetting(setting string, isOn bool) error {
	return scritto.changedByPerson(switchSetting(scritto.changes, setting, isOn))
}

// ChooseLook keeps the theme and whether it shows light, dark or as the system does.
func (scritto *Scritto) ChooseLook(theme string, appearance string) error {
	return chooseLook(scritto.changes, theme, appearance)
}

// ChooseAppIcon keeps the icon the app shows in the Dock or the app list.
func (scritto *Scritto) ChooseAppIcon(appIcon string) error {
	return chooseAppIcon(scritto.changes, appIcon)
}

func computerName() string {
	if runtime.GOOS == "darwin" {
		if output, err := exec.Command("scutil", "--get", "ComputerName").Output(); err == nil {
			if name := strings.TrimSpace(string(output)); name != "" {
				return name
			}
		}
	}
	if name, err := os.Hostname(); err == nil && name != "" {
		return name
	}
	return "This computer"
}

func openWithDefaultApp(path string) error {
	program := "xdg-open"
	if runtime.GOOS == "darwin" {
		program = "open"
	}
	if err := exec.Command(program, path).Start(); err != nil {
		return fmt.Errorf("Couldn't open %s: %w", filepath.Base(path), err)
	}
	return nil
}

func showInFileManager(path string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", "-R", path).Start()
	}
	return exec.Command("xdg-open", filepath.Dir(path)).Start()
}

// FindInConversation are the conversation's messages whose sender, subject or own text has every word
// typed, each word also as the start of a longer one. Earlier mail quoted in a reply doesn't count.
func (scritto *Scritto) FindInConversation(conversationID string, text string) ([]string, error) {
	query := fullTextSearchQuery(text)
	if query == nil {
		return nil, nil
	}
	type foundMessage struct{ id, searchedText string }
	found, err := queryAll(scritto.screens, func(rows *sql.Rows) (foundMessage, error) {
		var message foundMessage
		var sender, subject, bodyText string
		err := rows.Scan(&message.id, &sender, &subject, &bodyText)
		message.searchedText = sender + " " + subject + " " + beforeQuotedMail(bodyText)
		return message, err
	}, `SELECT message_search.message_id, message_search.sender, message_search.subject, message_search.body_text
         FROM message_search JOIN messages ON messages.id = message_search.message_id
         WHERE messages.conversation_id = ?1 AND message_search MATCH ?2`, conversationID, *query)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	for _, message := range found {
		if HasEveryWord(message.searchedText, text) {
			ids = append(ids, message.id)
		}
	}
	return ids, nil
}

// HasEveryWord: each typed word starts a word of the text, whatever the case and accents.
func HasEveryWord(text string, typed string) bool {
	words := strings.FieldsFunc(withoutAccents(strings.ToLower(text)), func(letter rune) bool {
		return !unicode.IsLetter(letter) && !unicode.IsNumber(letter)
	})
	for _, wanted := range strings.FieldsFunc(withoutAccents(strings.ToLower(typed)), func(letter rune) bool {
		return !unicode.IsLetter(letter) && !unicode.IsNumber(letter)
	}) {
		if !slices.ContainsFunc(words, func(word string) bool { return strings.HasPrefix(word, wanted) }) {
			return false
		}
	}
	return true
}
