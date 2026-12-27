package core

// A small JMAP server for tests, with Inbox, Sent, Trash, Archive and a Receipts mailbox that
// has no role.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const fakeJmapToken = "fmu1-test-token"

var fakeJmapMailboxes = []struct{ id, name string }{
	{"inbox", "Inbox"}, {"sent", "Sent"}, {"trash", "Trash"}, {"archive", "Archive"}, {"receipts", "Receipts"},
}

type fakeJmapEmail struct {
	id         string
	raw        string
	messageID  string
	mailboxIDs []string
	isRead     bool
}

type fakeJmapChange struct {
	state   int
	emailID string
	kind    string // "created", "updated" or "destroyed"
}

type fakeJmapSubmission struct {
	recipients []string
	raw        string
}

type fakeJmapServer struct {
	sessionAddress string

	lock        sync.Mutex
	emails      []*fakeJmapEmail
	changes     []fakeJmapChange
	uploads     []string
	submissions []fakeJmapSubmission
	// trouble is "", "status" for an error instead of every answer to a call, or "unavailable" for a refusal that says so.
	trouble string
}

// setTrouble makes calls fail, though the session can still be read.
func (server *fakeJmapServer) setTrouble(trouble string) {
	server.lock.Lock()
	defer server.lock.Unlock()
	server.trouble = trouble
}

func startFakeJmapServer(t *testing.T) *fakeJmapServer {
	server := &fakeJmapServer{}
	httpServer := httptest.NewServer(http.HandlerFunc(server.answer))
	t.Cleanup(httpServer.Close)
	server.sessionAddress = httpServer.URL + "/session"
	return server
}

func (server *fakeJmapServer) state() int {
	return len(server.changes)
}

func (server *fakeJmapServer) record(emailID string, kind string) {
	server.changes = append(server.changes, fakeJmapChange{state: server.state() + 1, emailID: emailID, kind: kind})
}

func (server *fakeJmapServer) deliver(mailbox string, messageID string, subject string) {
	server.store("From: Anna Ferri <anna@example.com>\r\nTo: me@example.com\r\nSubject: "+subject+
		"\r\nDate: Thu, 03 Dec 2026 09:00:00 +0000\r\nMessage-ID: <"+messageID+">\r\n\r\nHello!\r\n", mailbox, false)
}

var messageIDHeader = regexp.MustCompile(`Message-ID: <([^>]*)>`)

func (server *fakeJmapServer) store(raw string, mailbox string, isRead bool) string {
	messageID := ""
	if found := messageIDHeader.FindStringSubmatch(raw); found != nil {
		messageID = found[1]
	}
	server.lock.Lock()
	defer server.lock.Unlock()
	id := fmt.Sprintf("email-%d", len(server.emails)+1)
	server.emails = append(server.emails, &fakeJmapEmail{id: id, raw: raw, messageID: messageID, mailboxIDs: []string{mailbox}, isRead: isRead})
	server.record(id, "created")
	return id
}

// withMessageID runs change on the email, as another app would, while the server is locked.
func (server *fakeJmapServer) withMessageID(messageID string, change func(email *fakeJmapEmail)) {
	server.lock.Lock()
	defer server.lock.Unlock()
	for _, email := range server.emails {
		if email.messageID == messageID {
			change(email)
			return
		}
	}
	panic("no email " + messageID)
}

func (server *fakeJmapServer) moveEmail(messageID string, mailbox string) {
	server.withMessageID(messageID, func(email *fakeJmapEmail) {
		email.mailboxIDs = []string{mailbox}
		server.record(email.id, "updated")
	})
}

func (server *fakeJmapServer) readEmail(messageID string) {
	server.withMessageID(messageID, func(email *fakeJmapEmail) {
		email.isRead = true
		server.record(email.id, "updated")
	})
}

func (server *fakeJmapServer) deleteEmail(messageID string) {
	server.withMessageID(messageID, func(deleted *fakeJmapEmail) {
		server.emails = slices.DeleteFunc(server.emails, func(email *fakeJmapEmail) bool { return email == deleted })
		server.record(deleted.id, "destroyed")
	})
}

func (server *fakeJmapServer) mailboxesOf(messageID string) (mailboxes []string) {
	server.withMessageID(messageID, func(email *fakeJmapEmail) { mailboxes = slices.Clone(email.mailboxIDs) })
	return mailboxes
}

func (server *fakeJmapServer) isRead(messageID string) (isRead bool) {
	server.withMessageID(messageID, func(email *fakeJmapEmail) { isRead = email.isRead })
	return isRead
}

func (server *fakeJmapServer) emailsIn(mailbox string) []string {
	server.lock.Lock()
	defer server.lock.Unlock()
	raws := []string{}
	for _, email := range server.emails {
		if slices.Contains(email.mailboxIDs, mailbox) {
			raws = append(raws, email.raw)
		}
	}
	return raws
}

func (server *fakeJmapServer) sentSubmissions() []fakeJmapSubmission {
	server.lock.Lock()
	defer server.lock.Unlock()
	return slices.Clone(server.submissions)
}

func (server *fakeJmapServer) emailWithID(id string) *fakeJmapEmail {
	for _, email := range server.emails {
		if email.id == id {
			return email
		}
	}
	return nil
}

func (server *fakeJmapServer) answer(response http.ResponseWriter, request *http.Request) {
	if request.Header.Get("Authorization") != "Bearer "+fakeJmapToken {
		response.WriteHeader(http.StatusUnauthorized)
		return
	}
	body, _ := io.ReadAll(request.Body)
	base := strings.TrimSuffix(server.sessionAddress, "/session")
	response.Header().Set("Content-Type", "application/json")
	switch {
	case request.Method == "GET" && request.URL.Path == "/session":
		json.NewEncoder(response).Encode(map[string]any{
			"apiUrl":          base + "/api",
			"downloadUrl":     base + "/download/{accountId}/{blobId}/{name}?type={type}",
			"uploadUrl":       base + "/upload/{accountId}/",
			"primaryAccounts": map[string]string{"urn:ietf:params:jmap:mail": "account-1"},
		})
	case request.Method == "POST" && request.URL.Path == "/api":
		var call struct {
			MethodCalls [][]json.RawMessage `json:"methodCalls"`
		}
		json.Unmarshal(body, &call)
		server.lock.Lock()
		trouble := server.trouble
		server.lock.Unlock()
		if trouble == "status" {
			response.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if trouble == "unavailable" {
			io.WriteString(response, `{"methodResponses": [["error", {"type": "serverUnavailable"}, "0"]]}`)
			return
		}
		var method string
		var arguments map[string]any
		json.Unmarshal(call.MethodCalls[0][0], &method)
		json.Unmarshal(call.MethodCalls[0][1], &arguments)
		json.NewEncoder(response).Encode(map[string]any{"methodResponses": []any{[]any{method, server.answerMethod(method, arguments), "0"}}})
	case request.Method == "POST" && strings.HasPrefix(request.URL.Path, "/upload/"):
		server.lock.Lock()
		server.uploads = append(server.uploads, string(body))
		blobID := fmt.Sprintf("upload-%d", len(server.uploads)-1)
		server.lock.Unlock()
		json.NewEncoder(response).Encode(map[string]string{"blobId": blobID})
	case request.Method == "GET" && strings.HasPrefix(request.URL.Path, "/download/"):
		emailID := strings.TrimPrefix(strings.Split(request.URL.Path, "/")[3], "blob-")
		server.lock.Lock()
		raw := server.emailWithID(emailID).raw
		server.lock.Unlock()
		io.WriteString(response, raw)
	}
}

func (server *fakeJmapServer) answerMethod(method string, arguments map[string]any) any {
	switch method {
	case "Mailbox/get":
		list := []any{}
		for _, mailbox := range fakeJmapMailboxes {
			var role any = mailbox.id
			if mailbox.id == "receipts" {
				role = nil
			}
			list = append(list, map[string]any{"id": mailbox.id, "name": mailbox.name, "role": role})
		}
		return map[string]any{"list": list}
	case "Identity/get":
		return map[string]any{"list": []any{map[string]any{"id": "identity-1", "email": "me@example.com"}}}
	case "Email/import":
		return server.importEmail(arguments)
	}
	server.lock.Lock()
	defer server.lock.Unlock()
	switch method {
	case "Email/get":
		return server.getEmails(arguments)
	case "Email/query":
		return server.queryEmails(arguments)
	case "Email/changes":
		return server.changesSince(arguments)
	case "Email/set":
		return server.setEmails(arguments)
	case "EmailSubmission/set":
		return server.submit(arguments)
	}
	return map[string]any{}
}

func (server *fakeJmapServer) getEmails(arguments map[string]any) any {
	list := []any{}
	for _, id := range arguments["ids"].([]any) {
		email := server.emailWithID(id.(string))
		if email == nil {
			continue
		}
		mailboxIDs := map[string]bool{}
		for _, mailbox := range email.mailboxIDs {
			mailboxIDs[mailbox] = true
		}
		keywords := map[string]bool{}
		if email.isRead {
			keywords["$seen"] = true
		}
		list = append(list, map[string]any{"id": email.id, "blobId": "blob-" + email.id, "mailboxIds": mailboxIDs,
			"keywords": keywords, "messageId": []string{email.messageID}})
	}
	return map[string]any{"list": list, "state": strconv.Itoa(server.state())}
}

func (server *fakeJmapServer) queryEmails(arguments map[string]any) any {
	filter := arguments["filter"].(map[string]any)
	matches := func(email *fakeJmapEmail) bool {
		if header, ok := filter["header"].([]any); ok {
			return header[1].(string) == "<"+email.messageID+">"
		}
		for _, condition := range filter["conditions"].([]any) {
			if slices.Contains(email.mailboxIDs, condition.(map[string]any)["inMailbox"].(string)) {
				return true
			}
		}
		return false
	}
	ids := []string{}
	for index := len(server.emails) - 1; index >= 0; index-- {
		if matches(server.emails[index]) {
			ids = append(ids, server.emails[index].id)
		}
	}
	position, limit := 0, 1000
	if value, ok := arguments["position"].(float64); ok {
		position = int(value)
	}
	if value, ok := arguments["limit"].(float64); ok {
		limit = int(value)
	}
	ids = ids[min(position, len(ids)):]
	return map[string]any{"ids": ids[:min(limit, len(ids))]}
}

func (server *fakeJmapServer) changesSince(arguments map[string]any) any {
	since, _ := strconv.Atoi(arguments["sinceState"].(string))
	ofKind := func(kind string) []string {
		ids := []string{}
		for _, change := range server.changes {
			if change.state > since && change.kind == kind && (len(ids) == 0 || ids[len(ids)-1] != change.emailID) {
				ids = append(ids, change.emailID)
			}
		}
		return ids
	}
	return map[string]any{"created": ofKind("created"), "updated": ofKind("updated"), "destroyed": ofKind("destroyed"),
		"newState": strconv.Itoa(server.state()), "hasMoreChanges": false}
}

func (server *fakeJmapServer) setEmails(arguments map[string]any) any {
	updates, _ := arguments["update"].(map[string]any)
	for id, update := range updates {
		email := server.emailWithID(id)
		changes := update.(map[string]any)
		if seen, ok := changes["keywords/$seen"]; ok {
			email.isRead = seen == true
		}
		if mailboxIDs, ok := changes["mailboxIds"].(map[string]any); ok {
			email.mailboxIDs = nil
			for mailbox := range mailboxIDs {
				email.mailboxIDs = append(email.mailboxIDs, mailbox)
			}
		}
		server.record(id, "updated")
	}
	destroyed, _ := arguments["destroy"].([]any)
	for _, id := range destroyed {
		server.emails = slices.DeleteFunc(server.emails, func(email *fakeJmapEmail) bool { return email.id == id })
		server.record(id.(string), "destroyed")
	}
	return map[string]any{}
}

func (server *fakeJmapServer) importEmail(arguments map[string]any) any {
	toImport := arguments["emails"].(map[string]any)["sent"].(map[string]any)
	uploadNumber, _ := strconv.Atoi(strings.TrimPrefix(toImport["blobId"].(string), "upload-"))
	server.lock.Lock()
	raw := server.uploads[uploadNumber]
	server.lock.Unlock()
	var mailbox string
	for mailbox = range toImport["mailboxIds"].(map[string]any) {
	}
	id := server.store(raw, mailbox, true)
	return map[string]any{"created": map[string]any{"sent": map[string]any{"id": id}}}
}

func (server *fakeJmapServer) submit(arguments map[string]any) any {
	submission := arguments["create"].(map[string]any)["send"].(map[string]any)
	raw := server.emailWithID(submission["emailId"].(string)).raw
	recipients := []string{}
	for _, recipient := range submission["envelope"].(map[string]any)["rcptTo"].([]any) {
		recipients = append(recipients, recipient.(map[string]any)["email"].(string))
	}
	server.submissions = append(server.submissions, fakeJmapSubmission{recipients: recipients, raw: raw})
	return map[string]any{"created": map[string]any{"send": map[string]any{"id": "submission-1"}}}
}
