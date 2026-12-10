package core

// Unsubscribing from a list with the List-Unsubscribe header (RFC 2369). The
// one-click way (RFC 8058) is a POST that needs nothing from the person; an
// email address gets an email; a web page can only be opened in the browser.

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"scritto/mailmessage"
)

type UnsubscribeResult struct {
	Confirmation string `json:"confirmation"`
	// WebPageToOpen: the list only offers a web page, the app opens it in the browser.
	WebPageToOpen *string `json:"webPageToOpen"`
}

type unsubscribeKind int

const (
	unsubscribeWithOneClick unsubscribeKind = iota
	unsubscribeByEmail
	unsubscribeOnAWebPage
)

type unsubscribeWay struct {
	kind unsubscribeKind
	// address is the web address for one click or a web page.
	address string
	// to, subject and body are the email's.
	to, subject, body string
}

type listEmail struct {
	messageID     string
	senderAddress string
	senderName    string
}

// readNewestListEmail is the conversation's newest email that wasn't sent by the person.
func readNewestListEmail(runner sqlRunner, conversationID string) (listEmail, error) {
	var email listEmail
	err := runner.QueryRow(`SELECT id, sender_address, sender_name FROM messages
         WHERE conversation_id = ?1 AND mailbox != 'trash'
           AND sender_address NOT IN (SELECT email_address FROM accounts)
         ORDER BY received_at DESC LIMIT 1`, conversationID).Scan(&email.messageID, &email.senderAddress, &email.senderName)
	return email, err
}

func recordUnsubscribedSender(runner sqlRunner, senderAddress string) error {
	_, err := runner.Exec("INSERT OR REPLACE INTO unsubscribed_senders (sender_address, unsubscribed_at) VALUES (?1, unixepoch())",
		strings.ToLower(senderAddress))
	return err
}

func findUnsubscribeWay(parsed *mailmessage.Message) *unsubscribeWay {
	listUnsubscribe, found := parsed.Headers.GetRaw("List-Unsubscribe")
	if !found {
		return nil
	}
	var webAddress, emailAddress *url.URL
	for _, part := range strings.Split(listUnsubscribe, ",") {
		part = strings.TrimSpace(part)
		if !strings.HasPrefix(part, "<") || !strings.HasSuffix(part, ">") {
			continue
		}
		address, err := url.Parse(strings.TrimSpace(part[1 : len(part)-1]))
		if err != nil || address.Scheme == "" {
			continue
		}
		switch strings.ToLower(address.Scheme) {
		case "https":
			if webAddress == nil {
				webAddress = address
			}
		case "mailto":
			if emailAddress == nil {
				emailAddress = address
			}
		}
	}
	post, _ := parsed.Headers.GetRaw("List-Unsubscribe-Post")
	offersOneClick := strings.TrimSpace(post) == "List-Unsubscribe=One-Click"

	if webAddress != nil && offersOneClick {
		return &unsubscribeWay{kind: unsubscribeWithOneClick, address: webAddress.String()}
	}
	if emailAddress != nil {
		field := func(name string) string {
			for key, values := range emailAddress.Query() {
				if strings.EqualFold(key, name) && len(values) > 0 {
					return values[0]
				}
			}
			return "Unsubscribe"
		}
		to := emailAddress.Opaque
		if to == "" {
			to = emailAddress.Path
		}
		return &unsubscribeWay{kind: unsubscribeByEmail, to: to, subject: field("subject"), body: field("body")}
	}
	if webAddress != nil {
		return &unsubscribeWay{kind: unsubscribeOnAWebPage, address: webAddress.String()}
	}
	return nil
}

func unsubscribeWithOneClickAt(ctx context.Context, address string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, "POST", address, strings.NewReader("List-Unsubscribe=One-Click"))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return fmt.Errorf("The list didn't accept the unsubscribe (%s).", response.Status)
	}
	return nil
}
