package core

// Starting the loops (timed changes, calendars, connections, accounts) and adding accounts.
// Each account's loop is in account_sync.go, the outbox in sending.go.

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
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

// waitFor waits, or stops waiting when Scritto stops.
func waitFor(ctx context.Context, wait time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(wait):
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

// keepConnectionsInSync imports every few minutes, and soon sends a Todoist task the person ticked off.
func (scritto *Scritto) keepConnectionsInSync(ctx context.Context) {
	nextImport := time.Now()
	for ctx.Err() == nil {
		seenUserChange := scritto.userChangeNumber.current()
		isImportDue := !time.Now().Before(nextImport)
		connectionIDs, _ := connectionIDs(scritto.screens)
		for _, connectionID := range connectionIDs {
			if isImportDue {
				scritto.SyncConnection(ctx, connectionID)
			} else {
				scritto.SendWhatWaitsForConnection(ctx, connectionID)
			}
		}
		if isImportDue {
			nextImport = time.Now().Add(syncConnectionsEvery)
		}
		scritto.waitForWorkFromThePersonOr(ctx, seenUserChange, time.Until(nextImport), func() bool {
			waiting, _ := importedStatesWait(scritto.screens)
			return waiting
		})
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

// AddPasswordAccount checks the password with the server before saving the account. For an IMAP
// account it signs in to both servers, and a *MailServerProblems says which didn't work.
func (scritto *Scritto) AddPasswordAccount(ctx context.Context, newAccount NewPasswordAccount) error {
	server, err := mailServerForNewAccount(newAccount)
	if err != nil {
		return err
	}
	if newAccount.Provider == "imap" {
		err = checkMailServers(ctx, server, newAccount.Password)
	} else {
		err = checkPassword(ctx, server, newAccount.Password)
	}
	if err != nil {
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
	if newAccount.AddCalendar && newAccount.Provider == "icloud" {
		go scritto.addCalendarOfMailAccount(ctx, NewCalendarAccount{Provider: "icloud", UserName: server.SignInName, Password: newAccount.Password})
	}
	return nil
}

// addCalendarOfMailAccount brings in the calendar that comes with a mail account. When it can't, the
// mail is there all the same, and the calendar can still be added on the Calendar page.
func (scritto *Scritto) addCalendarOfMailAccount(ctx context.Context, newAccount NewCalendarAccount) {
	if known, err := findCalendarAccount(scritto.changes, newAccount.Provider, newAccount.UserName); err != nil || known != "" {
		return
	}
	if err := scritto.AddCalendarAccount(ctx, newAccount); err != nil {
		log.Printf("the calendar of %s didn't come in: %v", newAccount.UserName, err)
	}
}

// addGoogleCalendarAccount keeps the Google calendar of this address with the refresh token that opens it, and syncs it.
func (scritto *Scritto) addGoogleCalendarAccount(ctx context.Context, emailAddress string, refreshToken string) error {
	accountID, err := findCalendarAccount(scritto.changes, "google", emailAddress)
	if err != nil {
		return err
	}
	if accountID == "" {
		serverAddress := calendarStartAddress("google", emailAddress, "")
		if accountID, err = insertCalendarAccount(scritto.changes, "google", serverAddress, emailAddress); err != nil {
			return err
		}
	}
	if err := scritto.secrets.Save(accountID, refreshToken); err != nil {
		return err
	}
	scritto.forgetAccessToken(accountID)
	return scritto.SyncCalendarAccountOnce(ctx, accountID)
}

// StartBrowserSignIn returns the address of the provider's sign-in page ("gmail", "outlook" or
// "google-calendar"), to open in the browser.
func (scritto *Scritto) StartBrowserSignIn(provider string) (string, error) {
	return scritto.startSignInWith(provider, nil)
}

// DeclineCalendarOffer stops offering the calendar of this mail account.
func (scritto *Scritto) DeclineCalendarOffer(accountID string) error {
	return scritto.changed(saveSettingText(scritto.changes, "no_calendar_offer_"+accountID, "1"))
}

// AcceptICloudCalendarOffer brings in the iCloud calendar with the password the mail account already has.
func (scritto *Scritto) AcceptICloudCalendarOffer(ctx context.Context, accountID string) error {
	server, err := readMailServer(scritto.changes, accountID)
	if err != nil {
		return err
	}
	password, err := scritto.secrets.Read(accountID)
	if err != nil {
		return err
	}
	return scritto.AddCalendarAccount(ctx, NewCalendarAccount{Provider: "icloud", UserName: server.SignInName, Password: password})
}

// StartGoogleCalendarSignInFor opens Google's sign-in for the calendar of this Gmail address; FinishBrowserSignIn adds it.
func (scritto *Scritto) StartGoogleCalendarSignInFor(emailAddress string) (string, error) {
	return scritto.beginSignIn(&googleCalendarSignIn, &emailAddress)
}

// StartBrowserSignInWithCalendar is StartBrowserSignIn for a mail account that also brings in its
// calendar, where the provider has one (Gmail).
func (scritto *Scritto) StartBrowserSignInWithCalendar(provider string, withCalendar bool) (string, error) {
	if provider == gmailSignIn.Provider && withCalendar {
		return scritto.beginSignIn(&gmailWithCalendarSignIn, nil)
	}
	return scritto.StartBrowserSignIn(provider)
}

func (scritto *Scritto) startSignInWith(provider string, emailAddress *string) (string, error) {
	browserProvider := browserSignInProviderNamed(provider)
	if browserProvider == nil {
		return "", errors.New(provider + " doesn't sign in in the browser.")
	}
	return scritto.beginSignIn(browserProvider, emailAddress)
}

// beginSignIn replaces any sign-in still waiting, and returns the new one's page.
func (scritto *Scritto) beginSignIn(provider *BrowserSignInProvider, emailAddress *string) (string, error) {
	signIn, err := startSignIn(provider, emailAddress)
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
		return scritto.addGoogleCalendarAccount(ctx, account.EmailAddress, account.RefreshToken)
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
	if slices.Contains(strings.Fields(account.GrantedScopes), googleCalendarSignIn.neededScope) {
		go func() {
			if err := scritto.addGoogleCalendarAccount(ctx, account.EmailAddress, account.RefreshToken); err != nil {
				log.Printf("the Google calendar of %s didn't come in: %v", account.EmailAddress, err)
			}
		}()
	}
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
