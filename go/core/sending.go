package core

// Sending: the outbox loop sends each email whose wait for Undo is over, at most once.

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"time"
)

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

// sendEmails keeps a problem on the draft, which stays a draft, with the problem shown on Today.
func (scritto *Scritto) sendEmails(ctx context.Context, draftIDs []string) {
	for _, draftID := range draftIDs {
		if err := scritto.sendEmail(ctx, draftID); err != nil {
			// Not kept, the draft stays claimed and shows as "may have been sent" at the next start.
			if keepError := recordSendProblem(scritto.changes, draftID, err.Error()); keepError != nil {
				log.Printf("keeping why %s wasn't sent: %v", draftID, keepError)
			}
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
