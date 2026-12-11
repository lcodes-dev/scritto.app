package core

// Scritto's loops: mail and calendar sync, the outbox, connections, sign-in and the AI apps.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"scritto/imap"
)

const (
	longestIdle           = 25 * time.Minute
	checkWithoutIdleEvery = 2 * time.Minute
	syncCalendarsEvery    = 5 * time.Minute
	syncConnectionsEvery  = 5 * time.Minute
	syncJmapAccountsEvery = time.Minute
	standardMCPPort       = 47823
)

// WaitUntilSomethingChanges returns as soon as anything has changed after seenChangeNumber,
// with the new change number. Screens on display should be read again.
func (scritto *Scritto) WaitUntilSomethingChanges(ctx context.Context, seenChangeNumber uint32) uint32 {
	return scritto.changeNumber.waitPast(ctx, seenChangeNumber)
}

// waitForWorkFromThePersonOr returns true once the person changed something that left work for
// this loop, and false after wait at the latest. hasWork is only asked after a change, so a change
// a server keeps refusing can't make a loop spin.
func (scritto *Scritto) waitForWorkFromThePersonOr(ctx context.Context, seenUserChange uint32, wait time.Duration, hasWork func() bool) bool {
	waitCtx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	for {
		seenUserChange = scritto.userChangeNumber.waitPast(waitCtx, seenUserChange)
		if waitCtx.Err() != nil {
			return false
		}
		if hasWork() {
			return true
		}
	}
}

// waitForUserChangeOr waits for the person to change something, at most wait.
func (scritto *Scritto) waitForUserChangeOr(ctx context.Context, seenUserChange uint32, wait time.Duration) {
	waitCtx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	scritto.userChangeNumber.waitPast(waitCtx, seenUserChange)
}

// StartSyncing keeps every mail and calendar account in step with its server from now
// on, and announces when conversations come back from Later and when notifications are due.
func (scritto *Scritto) StartSyncing(ctx context.Context) error {
	scritto.lock.Lock()
	if scritto.syncingAccounts == nil {
		scritto.syncingAccounts = map[string]bool{}
	}
	scritto.syncContext = ctx
	scritto.lock.Unlock()
	go scritto.announceTimedChanges(ctx)
	go scritto.keepSendingOutbox(ctx)
	go scritto.keepCalendarsInSync(ctx)
	go scritto.keepConnectionsInSync(ctx)
	go scritto.keepMCPServerRunning(ctx)
	go scritto.keepBundlingWithTheModel(ctx)
	accountIDs, err := accountsToSync(scritto.screens)
	if err != nil {
		return err
	}
	for _, accountID := range accountIDs {
		scritto.startSyncingAccount(accountID)
	}
	return nil
}

func (scritto *Scritto) startSyncingAccount(accountID string) {
	scritto.lock.Lock()
	defer scritto.lock.Unlock()
	if scritto.syncingAccounts == nil || scritto.syncingAccounts[accountID] {
		return
	}
	scritto.syncingAccounts[accountID] = true
	go scritto.keepAccountInSync(scritto.syncContext, accountID)
}

// announceTimedChanges wakes up when a conversation comes back from Later or a notification is
// due, and looks again after every change.
func (scritto *Scritto) announceTimedChanges(ctx context.Context) {
	for ctx.Err() == nil {
		seenChange := scritto.LatestChangeNumber()
		var nextChange *int64
		var nextReturn *int64
		scritto.screens.QueryRow("SELECT min(later_until) FROM conversations WHERE later_until > ?1", scritto.now().Unix()).Scan(&nextReturn)
		nextNotification, _ := nextNotificationAt(scritto.screens, scritto.now())
		for _, candidate := range []*int64{nextReturn, nextNotification} {
			if candidate != nil && (nextChange == nil || *candidate < *nextChange) {
				nextChange = candidate
			}
		}
		secondsToWait := int64(3600)
		if nextChange != nil {
			secondsToWait = min(max(*nextChange-scritto.now().Unix(), 1), 3600)
		}
		waitCtx, cancel := context.WithTimeout(ctx, time.Duration(secondsToWait)*time.Second)
		if scritto.changeNumber.waitPast(waitCtx, seenChange) == seenChange {
			scritto.announceChange()
		}
		cancel()
	}
}

// keepCalendarsInSync syncs every few minutes, and soon after the person changed an event.
func (scritto *Scritto) keepCalendarsInSync(ctx context.Context) {
	for ctx.Err() == nil {
		seenUserChange := scritto.userChangeNumber.current()
		accountIDs, _ := calendarAccountsToSync(scritto.screens)
		for _, accountID := range accountIDs {
			scritto.syncCalendarAccount(ctx, accountID)
		}
		wait := syncCalendarsEvery
		if nextDeletion, _ := nextDeletionToSendAt(scritto.screens); nextDeletion != nil {
			wait = time.Duration(min(max(*nextDeletion-time.Now().Unix(), 1), 300)) * time.Second
		}
		scritto.waitForWorkFromThePersonOr(ctx, seenUserChange, wait, func() bool {
			hasWork, _ := eventsWaitToUpload(scritto.screens)
			return hasWork
		})
	}
}

func (scritto *Scritto) keepConnectionsInSync(ctx context.Context) {
	for ctx.Err() == nil {
		connectionIDs, _ := connectionIDs(scritto.screens)
		for _, connectionID := range connectionIDs {
			scritto.SyncConnection(ctx, connectionID)
		}
		select {
		case <-ctx.Done():
		case <-time.After(syncConnectionsEvery):
		}
	}
}

// SyncCalendarAccountOnce is one sync pass for a calendar account.
func (scritto *Scritto) SyncCalendarAccountOnce(ctx context.Context, calendarAccountID string) error {
	return scritto.syncCalendarAccount(ctx, calendarAccountID)
}

// syncCalendarAccount keeps the outcome on the account, where the Calendar page shows it.
func (scritto *Scritto) syncCalendarAccount(ctx context.Context, accountID string) error {
	provider, _, userName, err := readCalendarAccount(scritto.changes, accountID)
	if err != nil {
		return err
	}
	var signIn CalendarSignIn
	if provider == "google" {
		token, err := scritto.freshAccessToken(ctx, &googleCalendarSignIn, accountID)
		if err != nil {
			return err
		}
		signIn.AccessToken = token
	} else {
		password, err := scritto.secrets.Read(accountID)
		if err != nil {
			return err
		}
		signIn.UserName = userName
		signIn.Password = password
	}
	_, syncError := syncCalendarAccount(ctx, scritto, accountID, signIn, scritto.now().Location())
	var problem *string
	if syncError != nil {
		text := syncError.Error()
		problem = &text
	}
	if err := recordCalendarSyncResult(scritto.changes, accountID, problem); err != nil {
		return err
	}
	scritto.announceChange()
	return syncError
}

// keepSendingOutbox uses the real clock, also when screens pretend another time.
func (scritto *Scritto) keepSendingOutbox(ctx context.Context) {
	for ctx.Err() == nil {
		seenUserChange := scritto.userChangeNumber.current()
		dueDraftIDs, _ := draftsDueToSend(scritto.screens, time.Now())
		scritto.sendEmails(ctx, dueDraftIDs)
		secondsToWait := int64(3600)
		if nextSend, _ := nextSendAt(scritto.screens); nextSend != nil {
			secondsToWait = min(max(*nextSend-time.Now().Unix(), 1), 3600)
		}
		scritto.waitForUserChangeOr(ctx, seenUserChange, time.Duration(secondsToWait)*time.Second)
	}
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

// sendEmails keeps a problem on the draft, which stays a draft, with the problem shown on Today.
func (scritto *Scritto) sendEmails(ctx context.Context, draftIDs []string) {
	for _, draftID := range draftIDs {
		if err := scritto.sendEmail(ctx, draftID); err != nil {
			recordSendProblem(scritto.changes, draftID, err.Error())
		}
		scritto.announceChange()
	}
}

// sendEmail claims the draft, hands it to the server, then keeps the sent copy. Once the
// server took it, a problem keeping the copy must not lead to sending it a second time.
func (scritto *Scritto) sendEmail(ctx context.Context, draftID string) error {
	isClaimed, err := claimDraftToSend(scritto.changes, draftID, time.Now())
	if err != nil || !isClaimed {
		return err
	}
	email, err := buildEmail(scritto.screens, scritto.savedMessages.folder, draftID, time.Now())
	if err != nil {
		return err
	}
	server, err := readMailServer(scritto.screens, email.AccountID)
	if err != nil {
		return err
	}
	client, err := scritto.connectToJmapServer(ctx, email.AccountID)
	if err != nil {
		return err
	}
	if client != nil {
		err = sendJmapEmail(client, email.Email)
	} else if server.Provider != "demo" {
		err = scritto.sendWithSMTPSignedIn(ctx, server, email)
	}
	if err != nil {
		return err
	}
	keepError := inTransaction(scritto.changes, func(transaction *sql.Tx) error {
		_, err := keepSentEmail(transaction, scritto.savedMessages.folder, email, time.Now())
		return err
	})
	if keepError != nil {
		return errors.New(mayHaveBeenSent)
	}
	if client == nil {
		scritto.copyToServerSentFolder(ctx, email)
	}
	return nil
}

func (scritto *Scritto) sendWithSMTPSignedIn(ctx context.Context, server MailServer, email EmailToSend) error {
	signIn, err := scritto.signInFor(ctx, email.AccountID, server.Provider)
	if err != nil {
		return err
	}
	return sendWithSMTP(ctx, server, signIn, email.Email)
}

// copyToServerSentFolder: a failure only means the copy is missing on the server.
func (scritto *Scritto) copyToServerSentFolder(ctx context.Context, email EmailToSend) {
	sentFolder, err := sentFolderToCopyTo(scritto.screens, email.AccountID)
	if err != nil || sentFolder == nil {
		return
	}
	if session, err := scritto.signInToServer(ctx, email.AccountID); err == nil {
		session.Append(*sentFolder, `(\Seen)`, email.Email.Formatted())
		session.Logout()
	}
}

// keepAccountInSync opens a connection that synced and then dropped (servers close idle ones,
// and Gmail and Outlook ones when the access token runs out) again right away; a problem is
// shown only when that doesn't work.
func (scritto *Scritto) keepAccountInSync(ctx context.Context, accountID string) {
	waitAfterProblem := 30 * time.Second
	for {
		if !scritto.stillSyncs(accountID) {
			scritto.lock.Lock()
			delete(scritto.syncingAccounts, accountID)
			scritto.lock.Unlock()
			return
		}
		syncCtx, stopSyncing := context.WithCancel(ctx)
		notSynced := make(chan struct{})
		go func() {
			scritto.waitUntilNotSynced(syncCtx, accountID)
			if syncCtx.Err() == nil {
				close(notSynced)
				stopSyncing()
			}
		}()
		hasSynced, syncError := scritto.syncUntilDisconnected(syncCtx, accountID)
		stopSyncing()
		select {
		case <-notSynced:
			// Paused, archived or removed: the loop ends above.
			continue
		default:
		}
		if hasSynced {
			waitAfterProblem = 30 * time.Second
			time.Sleep(2 * time.Second)
			continue
		}
		problem := "The server closed the connection."
		if syncError != nil {
			problem = syncError.Error()
		}
		recordAccountSyncResult(scritto.changes, accountID, &problem)
		scritto.announceChange()
		scritto.waitForUserChangeOr(ctx, scritto.userChangeNumber.current(), waitAfterProblem)
		waitAfterProblem = min(waitAfterProblem*2, 15*time.Minute)
	}
}

func (scritto *Scritto) stillSyncs(accountID string) bool {
	accountIDs, err := accountsToSync(scritto.screens)
	return err == nil && slices.Contains(accountIDs, accountID)
}

// waitUntilNotSynced returns once the person paused, archived or removed the account.
func (scritto *Scritto) waitUntilNotSynced(ctx context.Context, accountID string) {
	for ctx.Err() == nil {
		seenUserChange := scritto.userChangeNumber.current()
		if !scritto.stillSyncs(accountID) {
			return
		}
		scritto.userChangeNumber.waitPast(ctx, seenUserChange)
	}
}

func (scritto *Scritto) syncUntilDisconnected(ctx context.Context, accountID string) (hasSynced bool, err error) {
	client, err := scritto.connectToJmapServer(ctx, accountID)
	if err != nil {
		return false, err
	}
	if client != nil {
		return scritto.syncJmapAccountUntilItFails(ctx, accountID, client)
	}
	session, err := scritto.signInToServer(ctx, accountID)
	if err != nil {
		return false, err
	}
	defer session.Close()
	stopClosing := context.AfterFunc(ctx, func() { session.Close() })
	defer stopClosing()
	abilities, err := readServerAbilities(session)
	if err != nil {
		return false, err
	}
	canIdle, err := session.Has("IDLE")
	if err != nil {
		return false, err
	}
	hasOnlyChangesToSend := false
	for ctx.Err() == nil {
		seenUserChange := scritto.userChangeNumber.current()
		seenNewMailRequests := scritto.newMailRequests.Load()
		var syncError error
		if hasOnlyChangesToSend {
			syncError = sendPendingChanges(scritto, accountID, session, abilities)
		} else {
			stopShowing := scritto.showSyncingNow(accountID)
			syncError = syncAccount(scritto, accountID, session, abilities)
			stopShowing()
		}
		if syncError != nil {
			return hasSynced, syncError
		}
		if err := scritto.finishSyncPass(accountID); err != nil {
			return hasSynced, err
		}
		hasSynced = true
		thereIsWorkForThisAccount := func() bool {
			hasChanges, _ := accountHasWaitingChanges(scritto.screens, accountID)
			return hasChanges || scritto.newMailRequests.Load() != seenNewMailRequests
		}
		var isWokenByThePerson bool
		if canIdle {
			if isWokenByThePerson, err = scritto.idleUntilNewsOrWork(ctx, session, seenUserChange, thereIsWorkForThisAccount); err != nil {
				return hasSynced, err
			}
		} else {
			isWokenByThePerson = scritto.waitForWorkFromThePersonOr(ctx, seenUserChange, checkWithoutIdleEvery, thereIsWorkForThisAccount)
		}
		hasOnlyChangesToSend = isWokenByThePerson && scritto.newMailRequests.Load() == seenNewMailRequests
	}
	return hasSynced, nil
}

// idleUntilNewsOrWork waits in the inbox for the server's news, at most longestIdle, and returns
// early with true when the person left work for this account.
func (scritto *Scritto) idleUntilNewsOrWork(ctx context.Context, session *imap.Client, seenUserChange uint32, hasWork func() bool) (bool, error) {
	if _, err := session.Select("INBOX", false); err != nil {
		return false, err
	}
	idleCtx, stopIdle := context.WithCancel(ctx)
	isWokenByThePerson := make(chan bool, 1)
	go func() {
		hasWorkNow := scritto.waitForWorkFromThePersonOr(idleCtx, seenUserChange, longestIdle, hasWork)
		isWokenByThePerson <- hasWorkNow
		if hasWorkNow {
			stopIdle()
		}
	}()
	_, idleError := session.Idle(idleCtx, longestIdle)
	stopIdle()
	return <-isWokenByThePerson, idleError
}

// syncJmapAccountUntilItFails asks JMAP servers for news every minute, and soon after the
// person changed something.
func (scritto *Scritto) syncJmapAccountUntilItFails(ctx context.Context, accountID string, client *jmapClient) (hasSynced bool, err error) {
	for ctx.Err() == nil {
		seenUserChange := scritto.userChangeNumber.current()
		seenNewMailRequests := scritto.newMailRequests.Load()
		stopShowing := scritto.showSyncingNow(accountID)
		syncError := syncJmapAccount(scritto, accountID, client)
		stopShowing()
		if syncError != nil {
			return hasSynced, syncError
		}
		if err := scritto.finishSyncPass(accountID); err != nil {
			return hasSynced, err
		}
		hasSynced = true
		scritto.waitForWorkFromThePersonOr(ctx, seenUserChange, syncJmapAccountsEvery, func() bool {
			hasChanges, _ := accountHasWaitingChanges(scritto.screens, accountID)
			return hasChanges || scritto.newMailRequests.Load() != seenNewMailRequests
		})
	}
	return hasSynced, nil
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
		err = syncAccount(scritto, accountID, session, abilities)
		session.Logout()
	}
	if err != nil {
		return err
	}
	return scritto.finishSyncPass(accountID)
}

// finishSyncPass notes that the account synced and looks up the brand logos of senders new to it.
func (scritto *Scritto) finishSyncPass(accountID string) error {
	if err := recordAccountSyncResult(scritto.changes, accountID, nil); err != nil {
		return err
	}
	if err := scritto.lookUpMissingBrandLogos(); err != nil {
		return err
	}
	scritto.announceChange()
	return nil
}

// showSyncingNow marks the account as syncing in the sidebar until the returned func is called.
func (scritto *Scritto) showSyncingNow(accountID string) func() {
	scritto.lock.Lock()
	scritto.syncingNow[accountID] = true
	scritto.lock.Unlock()
	scritto.announceChange()
	return func() {
		scritto.lock.Lock()
		delete(scritto.syncingNow, accountID)
		scritto.lock.Unlock()
		scritto.announceChange()
	}
}

// connectToJmapServer is nil for accounts that sync over IMAP.
func (scritto *Scritto) connectToJmapServer(ctx context.Context, accountID string) (*jmapClient, error) {
	server, err := readMailServer(scritto.changes, accountID)
	if err != nil || server.JMAPSessionAddress == "" {
		return nil, err
	}
	token, err := scritto.secrets.Read(accountID)
	if err != nil {
		return nil, err
	}
	return connectJmap(ctx, server.JMAPSessionAddress, token)
}

func (scritto *Scritto) signInToServer(ctx context.Context, accountID string) (*imap.Client, error) {
	server, err := readMailServer(scritto.changes, accountID)
	if err != nil {
		return nil, err
	}
	signIn, err := scritto.signInFor(ctx, accountID, server.Provider)
	if err != nil {
		return nil, err
	}
	return connectAndSignIn(ctx, server, signIn)
}

// connectAndSignIn reaches a server on this computer (a bridge app, or a test server) with
// STARTTLS when it offers it, else without TLS; every other server with TLS.
func connectAndSignIn(ctx context.Context, server MailServer, signIn SignIn) (*imap.Client, error) {
	client, err := imap.Connect(ctx, server.IMAPHost, server.IMAPPort)
	if err != nil {
		return nil, err
	}
	if signIn.IsAccessToken {
		err = client.SignInWithAccessToken(server.SignInName, signIn.Secret)
	} else {
		err = client.Login(server.SignInName, signIn.Secret)
	}
	if err != nil {
		client.Close()
		return nil, errors.New("The server didn't accept the sign-in: " + err.Error())
	}
	return client, nil
}

// signInFor is the password, or a fresh access token for accounts that signed in in the browser.
func (scritto *Scritto) signInFor(ctx context.Context, accountID string, provider string) (SignIn, error) {
	if browserProvider := browserSignInProviderNamed(provider); browserProvider != nil {
		token, err := scritto.freshAccessToken(ctx, browserProvider, accountID)
		return SignIn{Secret: token, IsAccessToken: true}, err
	}
	password, err := scritto.secrets.Read(accountID)
	return SignIn{Secret: password}, err
}

// freshAccessToken is the access token asked for last, until a minute before it expires. A new one
// is asked for with the refresh token, and the provider's new refresh token kept when it hands one out.
func (scritto *Scritto) freshAccessToken(ctx context.Context, provider *BrowserSignInProvider, accountID string) (string, error) {
	scritto.lock.Lock()
	kept, isKept := scritto.accessTokens[accountID]
	scritto.lock.Unlock()
	if isKept && time.Until(kept.ExpiresAt) > time.Minute {
		return kept.AccessToken, nil
	}
	refreshToken, err := scritto.secrets.Read(accountID)
	if err != nil {
		return "", err
	}
	fresh, err := freshAccessToken(ctx, provider, refreshToken)
	if err != nil {
		return "", err
	}
	if fresh.NewRefreshToken != nil {
		if err := scritto.secrets.Save(accountID, *fresh.NewRefreshToken); err != nil {
			return "", err
		}
	}
	scritto.lock.Lock()
	scritto.accessTokens[accountID] = fresh
	scritto.lock.Unlock()
	return fresh.AccessToken, nil
}

// checkPassword signs in to the account's server with the password (or Fastmail API token) and out again.
func checkPassword(ctx context.Context, server MailServer, password string) error {
	if server.JMAPSessionAddress != "" {
		_, err := connectJmap(ctx, server.JMAPSessionAddress, password)
		return err
	}
	session, err := connectAndSignIn(ctx, server, SignIn{Secret: password})
	if err != nil {
		return err
	}
	session.Logout()
	return nil
}

// AddPasswordAccount checks the password with the server before saving the account.
func (scritto *Scritto) AddPasswordAccount(ctx context.Context, newAccount NewPasswordAccount) error {
	server, err := mailServerForNewAccount(newAccount)
	if err != nil {
		return err
	}
	if err := checkPassword(ctx, server, newAccount.Password); err != nil {
		return err
	}
	known, err := findAccount(scritto.changes, server.EmailAddress, server.Provider)
	if err != nil {
		return err
	}
	if known != nil {
		return scritto.SignInAgainWithPassword(ctx, *known, newAccount.Password)
	}
	accountID, err := insertAccount(scritto.changes, server)
	if err != nil {
		return err
	}
	if err := scritto.secrets.Save(accountID, newAccount.Password); err != nil {
		return err
	}
	scritto.announceChange()
	scritto.startSyncingAccount(accountID)
	return nil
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

// StartBrowserSignIn returns the address of the provider's sign-in page ("gmail", "outlook" or
// "google-calendar"), to open in the browser.
func (scritto *Scritto) StartBrowserSignIn(provider string) (string, error) {
	return scritto.startSignInWith(provider, nil)
}

func (scritto *Scritto) startSignInWith(provider string, emailAddress *string) (string, error) {
	browserProvider := browserSignInProviderNamed(provider)
	if browserProvider == nil {
		return "", errors.New(provider + " doesn't sign in in the browser.")
	}
	signIn, err := startSignIn(browserProvider, emailAddress)
	if err != nil {
		return "", err
	}
	scritto.lock.Lock()
	if scritto.browserSignIn != nil {
		scritto.browserSignIn.replace()
	}
	scritto.browserSignIn = signIn
	scritto.lock.Unlock()
	return signIn.SignInPage, nil
}

// FinishBrowserSignIn waits until the person has signed in in the browser, then adds the account.
func (scritto *Scritto) FinishBrowserSignIn(ctx context.Context) error {
	scritto.lock.Lock()
	signIn := scritto.browserSignIn
	scritto.lock.Unlock()
	if signIn == nil {
		return errors.New("No sign-in was started.")
	}
	provider := signIn.Provider
	account, err := finishSignIn(ctx, signIn)
	scritto.lock.Lock()
	if scritto.browserSignIn == signIn {
		scritto.browserSignIn = nil
	}
	scritto.lock.Unlock()
	if err != nil {
		return err
	}
	if provider.Provider == googleCalendarSignIn.Provider {
		accountID, err := findCalendarAccount(scritto.changes, "google", account.EmailAddress)
		if err != nil {
			return err
		}
		if accountID == "" {
			serverAddress := calendarStartAddress("google", account.EmailAddress, "")
			if accountID, err = insertCalendarAccount(scritto.changes, "google", serverAddress, account.EmailAddress); err != nil {
				return err
			}
		}
		if err := scritto.secrets.Save(accountID, account.RefreshToken); err != nil {
			return err
		}
		return scritto.SyncCalendarAccountOnce(ctx, accountID)
	}
	// Signing in again to an account already here gives it the new token.
	known, err := findAccount(scritto.changes, account.EmailAddress, provider.Provider)
	if err != nil {
		return err
	}
	var accountID string
	if known != nil {
		accountID = *known
		if err := bringBackAccount(scritto.changes, accountID); err != nil {
			return err
		}
	} else if accountID, err = insertAccount(scritto.changes, mailServerSignedInInBrowser(provider, account.EmailAddress)); err != nil {
		return err
	}
	if err := scritto.secrets.Save(accountID, account.RefreshToken); err != nil {
		return err
	}
	scritto.announceChangeByPerson()
	scritto.startSyncingAccount(accountID)
	return nil
}

// TakeDraftsToShow are the emails AI apps wrote since the last call, for the app to open.
func (scritto *Scritto) TakeDraftsToShow() []string {
	scritto.lock.Lock()
	defer scritto.lock.Unlock()
	drafts := scritto.draftsToShow
	scritto.draftsToShow = nil
	return drafts
}

func (scritto *Scritto) showDraftToThePerson(draftID string) {
	scritto.lock.Lock()
	scritto.draftsToShow = append(scritto.draftsToShow, draftID)
	scritto.lock.Unlock()
	scritto.announceChange()
}

// KeepMCPKeyFileAt: only the profile the person uses writes it, so scritto-mcp reaches that one.
func (scritto *Scritto) KeepMCPKeyFileAt(file string) {
	scritto.mcpKeyFile = file
}

// ConnectInstalledClaudeCodeAndCodex is for the app the person uses: whenever the MCP server is
// on, Claude Code and Codex, where installed, are connected to it without a terminal.
func (scritto *Scritto) ConnectInstalledClaudeCodeAndCodex() {
	scritto.connectsInstalledApps = true
}

// AddToClaudeApp adds Scritto to the Claude app's MCP servers; the app picks it up once reopened.
func (scritto *Scritto) AddToClaudeApp() error {
	return addToClaudeApp()
}

// AddToCodex adds Scritto to Codex's MCP servers, which its app, CLI and IDE extension share.
func (scritto *Scritto) AddToCodex() error {
	return addToCodex()
}

func (scritto *Scritto) ReadClaudeCodeAndCodexScreen() (ClaudeCodeAndCodexScreen, error) {
	scritto.lock.Lock()
	onSince, serverProblem := scritto.mcpListeningSince, scritto.mcpServerProblem
	scritto.lock.Unlock()
	return readClaudeCodeAndCodexScreen(scritto.screens, onSince, serverProblem, scritto.now())
}

func (scritto *Scritto) SetAiPermission(accountID string, permission AiPermission, isAllowed bool) error {
	return scritto.changed(setAiPermission(scritto.changes, accountID, permission, isAllowed))
}

func (scritto *Scritto) SetSameAiPermissionsForEveryAccount(isOn bool) error {
	return scritto.changed(setSameForEveryAccount(scritto.changes, isOn))
}

// UndoAiActivity deletes the draft, to-do or note an AI app made.
func (scritto *Scritto) UndoAiActivity(activityID string) error {
	madeKind, madeID, err := markActivityUndone(scritto.changes, activityID, scritto.now())
	if err != nil {
		return err
	}
	switch madeKind {
	case "draft":
		return scritto.DiscardDraft(madeID)
	case "todo":
		_, err = scritto.PerformUserAction(UserAction{Type: "deleteTodo", TodoID: madeID})
	default:
		_, err = scritto.PerformUserAction(UserAction{Type: "deleteNote", NoteID: madeID})
	}
	return err
}

// DisconnectAiApps stops the MCP server and forgets the apps; what they made stays.
func (scritto *Scritto) DisconnectAiApps() error {
	return scritto.changedByPerson(forgetApps(scritto.changes))
}

// longestReplyDraft is how long Claude Code or Codex may take to draft a reply.
const longestReplyDraft = 3 * time.Minute

// AiAppToDraftReply is the app used last (Claude Code or Codex), or else the other, that is
// installed and may draft for this account; "" when there is none. It looks for the apps with
// the person's shell PATH, so call it in the background.
func (scritto *Scritto) AiAppToDraftReply(conversationID string) (string, error) {
	if isOn, err := isSettingOn(scritto.screens, "mcp"); err != nil || !isOn {
		return "", err
	}
	var accountID string
	if err := scritto.screens.QueryRow("SELECT account_id FROM messages WHERE conversation_id = ?1 LIMIT 1", conversationID).Scan(&accountID); err != nil {
		return "", err
	}
	for _, permission := range []AiPermission{"read", "draft"} {
		if allows, err := accountAllows(scritto.screens, accountID, permission); err != nil || !allows {
			return "", err
		}
	}
	apps := []string{"Claude Code", "Codex"}
	if usedLast, _ := appUsedLast(scritto.screens); usedLast != nil && *usedLast == "Codex" {
		apps = []string{"Codex", "Claude Code"}
	}
	for _, appName := range apps {
		if replyDraftCommand(context.Background(), appName, conversationID) != nil {
			return appName, nil
		}
	}
	return "", nil
}

// DraftReplyWithAiApp runs the app until it has drafted the reply through Scritto's tools, which
// puts the draft in the reply box.
func (scritto *Scritto) DraftReplyWithAiApp(ctx context.Context, conversationID string, appName string) error {
	ctx, cancel := context.WithTimeout(ctx, longestReplyDraft)
	defer cancel()
	command := replyDraftCommand(ctx, appName, conversationID)
	if command == nil {
		return fmt.Errorf("%s isn't installed any more.", appName)
	}
	output, err := command.CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("%s took too long to draft the reply.", appName)
	}
	if err != nil {
		reason := err.Error()
		if lines := textLines(strings.TrimSpace(string(output))); len(lines) > 0 {
			reason = lines[len(lines)-1]
		}
		return fmt.Errorf("%s couldn't draft the reply: %s", appName, reason)
	}
	return nil
}

func (scritto *Scritto) mcpServerIsOn() bool {
	isOn, err := isSettingOn(scritto.screens, "mcp")
	return err == nil && isOn
}

// writeMCPKeyFile makes it readable by the person only, as it holds the key.
func (scritto *Scritto) writeMCPKeyFile() {
	if scritto.mcpKeyFile == "" {
		return
	}
	key, _, _ := readSettingText(scritto.screens, "mcp_key")
	contents, _ := json.Marshal(map[string]any{"port": scritto.mcpPort, "key": key})
	os.MkdirAll(filepath.Dir(scritto.mcpKeyFile), 0o755)
	os.WriteFile(scritto.mcpKeyFile, contents, 0o600)
	os.Chmod(scritto.mcpKeyFile, 0o600)
}
