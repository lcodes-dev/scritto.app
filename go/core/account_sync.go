package core

// An account's loop: one connection kept open to the mail server, a sync pass after each
// piece of news, and the person's changes sent as soon as they are made.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"scritto/imap"
)

func (scritto *Scritto) startSyncingAccount(accountID string) {
	scritto.lock.Lock()
	defer scritto.lock.Unlock()
	if scritto.syncingAccounts == nil || scritto.syncingAccounts[accountID] {
		return
	}
	scritto.syncingAccounts[accountID] = true
	go scritto.keepAccountInSync(scritto.syncContext, accountID)
}

// keepAccountInSync opens a connection that synced and then dropped (servers close idle ones,
// and Gmail and Outlook ones when the access token runs out) again right away; a problem is
// shown only when that doesn't work.
func (scritto *Scritto) keepAccountInSync(ctx context.Context, accountID string) {
	waitAfterProblem := 30 * time.Second
	for ctx.Err() == nil {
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
			waitFor(ctx, 2*time.Second)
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
		seenNewMailRequests := scritto.newMailRequestsOf(accountID)
		var syncError error
		if hasOnlyChangesToSend {
			syncError = sendImapPendingChanges(scritto, accountID, session, abilities)
		} else {
			stopShowing := scritto.showSyncingNow(accountID)
			syncError = syncImapAccount(scritto, accountID, session, abilities)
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
			return hasChanges || scritto.newMailRequestsOf(accountID) != seenNewMailRequests
		}
		var isWokenByThePerson bool
		if canIdle {
			if isWokenByThePerson, err = scritto.idleUntilNewsOrWork(ctx, session, seenUserChange, thereIsWorkForThisAccount); err != nil {
				return hasSynced, err
			}
		} else {
			isWokenByThePerson = scritto.waitForWorkFromThePersonOr(ctx, seenUserChange, checkWithoutIdleEvery, thereIsWorkForThisAccount)
		}
		hasOnlyChangesToSend = isWokenByThePerson && scritto.newMailRequestsOf(accountID) == seenNewMailRequests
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
		seenNewMailRequests := scritto.newMailRequestsOf(accountID)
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
			return hasChanges || scritto.newMailRequestsOf(accountID) != seenNewMailRequests
		})
	}
	return hasSynced, nil
}

// finishSyncPass notes that the account synced and looks up the brand logos of senders new to it.
func (scritto *Scritto) finishSyncPass(accountID string) error {
	if err := recordAccountSyncResult(scritto.changes, accountID, nil); err != nil {
		return err
	}
	if err := scritto.checkSendersOfOlderMail(); err != nil {
		return err
	}
	if err := scritto.readOlderInvitationsAgain(); err != nil {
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
	client, err := connectAndSignIn(ctx, server, signIn)
	if err != nil && signIn.IsAccessToken && errors.Is(err, errSignInRefused) {
		// The provider may have ended the access token early: sign in once more with a new one.
		scritto.forgetAccessToken(accountID)
		if signIn, err = scritto.signInFor(ctx, accountID, server.Provider); err != nil {
			return nil, err
		}
		client, err = connectAndSignIn(ctx, server, signIn)
	}
	return client, err
}

func (scritto *Scritto) forgetAccessToken(accountID string) {
	scritto.lock.Lock()
	delete(scritto.accessTokens, accountID)
	scritto.lock.Unlock()
}

var errSignInRefused = errors.New("The server didn't accept the sign-in")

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
		return nil, fmt.Errorf("%w: %s", errSignInRefused, strings.TrimPrefix(err.Error(), errSignInRefused.Error()+": "))
	}
	return client, nil
}

// signInFor is the password, or a fresh access token for accounts that signed in in the browser:
// Outlook, and Gmail accounts added before app passwords.
func (scritto *Scritto) signInFor(ctx context.Context, accountID string, provider string) (SignIn, error) {
	browserProvider := browserSignInProviderNamed(provider)
	if browserProvider == nil {
		password, err := scritto.secrets.Read(accountID)
		if err != nil || provider != "gmail" || isGoogleAppPassword(password) {
			return SignIn{Secret: password}, err
		}
		browserProvider = &earlierGmailSignIn
	}
	token, err := scritto.freshAccessToken(ctx, browserProvider, accountID)
	return SignIn{Secret: token, IsAccessToken: true}, err
}

// freshAccessToken is the access token asked for last, until a minute before it expires. A new one
// is asked for with the refresh token, and the provider's new refresh token kept when it hands one out.
func (scritto *Scritto) freshAccessToken(ctx context.Context, provider *BrowserSignInProvider, accountID string) (string, error) {
	scritto.lock.Lock()
	kept, isKept := scritto.accessTokens[accountID]
	scritto.lock.Unlock()
	if isKept && kept.ExpiresAt.Round(0).Sub(time.Now().Round(0)) > time.Minute {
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
