package core

// Work on imported items goes back to their service. A GitHub, Jira or Linear item opens on its own
// page, read from the service each time and saved for when it can't be reached; comments, Close,
// Merge and Complete go to the service at once. A Todoist task is ticked off like any to-do, and the
// tick (or its Undo) is sent by the connections' sync.

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// WorkItem is an imported GitHub, Jira or Linear item as its page shows it.
type WorkItem struct {
	TodoID       string `json:"todoId"`
	ConnectionID string `json:"connectionId"`
	Service      string `json:"service"`
	ServiceName  string `json:"serviceName"`
	// Heading is "kiko-shop#234" or "ENG-219 · Studio team".
	Heading string `json:"heading"`
	// Label is "kiko-shop#234" or "ENG-219", for "Comment on …".
	Label   string         `json:"label"`
	Title   string         `json:"title"`
	Address string         `json:"address"`
	Facts   []WorkItemFact `json:"facts"`
	// Problem is said under the facts, as "It can be merged once the checks pass, on GitHub."
	Problem string          `json:"problem"`
	Entries []WorkItemEntry `json:"entries"`
	// Changes is a pull request's changed files; nil for an issue.
	Changes *PullRequestChanges `json:"changes"`
	// IsOpen: Close, Merge and Complete only show while it is.
	IsOpen      bool `json:"isOpen"`
	CanClose    bool `json:"canClose"`
	CanComplete bool `json:"canComplete"`
	// Merge is set for a pull request that can be merged now.
	Merge *MergeChoice `json:"merge"`
	// NeedsSignIn: the connection can only read; signing in again asks for permission to write.
	NeedsSignIn bool `json:"needsSignIn"`
	// IsSavedCopy: the service can't be reached, so this is what was read at SavedAt.
	IsSavedCopy bool  `json:"isSavedCopy"`
	SavedAt     int64 `json:"savedAt"`
	// SyncedLabel is "Synced 2 minutes ago" or "Last synced 14:02".
	SyncedLabel string `json:"syncedLabel"`
	// SavedAtLabel is "14:02".
	SavedAtLabel string `json:"savedAtLabel"`
}

type WorkItemFact struct {
	Icon string `json:"icon"`
	Text string `json:"text"`
	// Tone is "", "good", "bad" or "warn".
	Tone string `json:"tone"`
}

type WorkItemEntry struct {
	Author string `json:"author"`
	// Verb is "opened this pull request", "commented" or "reviewed".
	Verb string `json:"verb"`
	// Review is "Approved" or "Changes requested", beside a review.
	Review     string `json:"review"`
	ReviewTone string `json:"reviewTone"`
	At         int64  `json:"at"`
	WhenLabel  string `json:"whenLabel"`
	Body       string `json:"body"`
	// IsWaiting: a comment of the person's that waits to be sent.
	IsWaiting bool `json:"isWaiting"`
}

type PullRequestChanges struct {
	Files        int    `json:"files"`
	Added        int    `json:"added"`
	Removed      int    `json:"removed"`
	CodeComments int    `json:"codeComments"`
	Address      string `json:"address"`
}

// MergeChoice is what the Merge popover says and offers.
type MergeChoice struct {
	// Question is "Merge kiko-shop#234 into main?"
	Question string `json:"question"`
	// Branch is "marco/safari-checkout"; Commits counts the commits from it.
	Branch  string `json:"branch"`
	Commits int    `json:"commits"`
	// Summary is "Checks passed · Approved by tommaso."
	Summary string `json:"summary"`
	// Methods are those the repository allows: "merge", "squash", "rebase".
	Methods []string `json:"methods"`
	// CanDeleteBranch: the branch is in the same repository.
	CanDeleteBranch     bool `json:"canDeleteBranch"`
	DeletesBranchItself bool `json:"deletesBranchItself"`
}

// JiraStepChoice is asked when an issue's workflow has more than one way to Done.
type JiraStepChoice struct {
	Project string     `json:"project"`
	Steps   []JiraStep `json:"steps"`
}

type JiraStep struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// importedTodo is where an imported to-do came from.
type importedTodo struct {
	todoID, connectionID, service, serverAddress, userName, importedID, address, label, kind string
}

func readImportedTodo(runner sqlRunner, todoID string) (importedTodo, error) {
	item := importedTodo{todoID: todoID}
	found, err := queryOptional(runner, `SELECT connections.id, connections.service, connections.server_address, connections.user_name,
                coalesce(todos.imported_id, ''), coalesce(todos.imported_address, ''), coalesce(todos.imported_label, ''), coalesce(todos.imported_kind, '')
         FROM todos JOIN connections ON connections.id = todos.connection_id WHERE todos.id = ?1`, []any{todoID},
		&item.connectionID, &item.service, &item.serverAddress, &item.userName, &item.importedID, &item.address, &item.label, &item.kind)
	if err != nil {
		return item, err
	}
	if !found {
		return item, errors.New("This item is no longer imported.")
	}
	return item, nil
}

// HasItsOwnPage: GitHub, Jira and Linear items open on their own page; Todoist tasks open like a to-do.
func HasItsOwnPage(service string) bool {
	return service == "github" || service == "jira" || service == "linear"
}

// ReadWorkItem reads the item from its service, or shows the saved copy when the service can't be reached.
func (scritto *Scritto) ReadWorkItem(ctx context.Context, todoID string) (*WorkItem, error) {
	imported, err := readImportedTodo(scritto.screens, todoID)
	if err != nil {
		return nil, err
	}
	now := scritto.now()
	if imported.serverAddress == demoServerAddress {
		item, err := readWorkItemCopy(scritto.screens, todoID)
		if item == nil || err != nil {
			return nil, errors.New("This demo item has no page.")
		}
		return scritto.finishWorkItem(item, imported, true, now)
	}
	authorization, canWrite, err := scritto.connectionAccess(ctx, imported.connectionID, imported.service)
	if err != nil {
		scritto.noteSignedOut(imported.connectionID, err)
		return nil, err
	}
	item, err := fetchWorkItem(ctx, imported, authorization)
	var unreachable serviceUnreachable
	if errors.As(err, &unreachable) {
		item, err = readWorkItemCopy(scritto.screens, todoID)
		if item == nil && err == nil {
			return nil, unreachable
		}
		if item != nil {
			item.IsSavedCopy = true
		}
	} else if err == nil {
		item.SavedAt = now.Unix()
		if _, err := scritto.changes.Exec(`INSERT INTO work_item_copies (todo_id, item, saved_at) VALUES (?1, ?2, ?3)
             ON CONFLICT (todo_id) DO UPDATE SET item = excluded.item, saved_at = excluded.saved_at`,
			todoID, encodeJSON(item), item.SavedAt); err != nil {
			return nil, err
		}
	}
	if err != nil {
		return nil, err
	}
	return scritto.finishWorkItem(item, imported, canWrite, now)
}

// finishWorkItem adds what's known here: where it's from, the comments waiting, and the time labels.
func (scritto *Scritto) finishWorkItem(item *WorkItem, imported importedTodo, canWrite bool, now time.Time) (*WorkItem, error) {
	todoID := imported.todoID
	item.TodoID = todoID
	item.ConnectionID = imported.connectionID
	item.Service = imported.service
	if service, err := serviceWithID(imported.service); err == nil {
		item.ServiceName = service.Name
	}
	item.NeedsSignIn = !canWrite
	waiting, err := queryAll(scritto.screens, func(rows *sql.Rows) (WorkItemEntry, error) {
		entry := WorkItemEntry{Author: "You", Verb: "commented", IsWaiting: true}
		return entry, rows.Scan(&entry.Body, &entry.At)
	}, "SELECT body, created_at FROM waiting_comments WHERE todo_id = ?1 ORDER BY created_at", todoID)
	if err != nil {
		return nil, err
	}
	item.Entries = append(item.Entries, waiting...)
	for index := range item.Entries {
		item.Entries[index].WhenLabel = fullTimeLabel(item.Entries[index].At, now)
		if moment := localTime(item.Entries[index].At, now); moment.Year() == now.Year() {
			item.Entries[index].WhenLabel = moment.Format("Monday 2 January, 15:04")
		}
		if item.Entries[index].At == 0 {
			item.Entries[index].WhenLabel = ""
		}
	}
	item.SavedAtLabel = localTime(item.SavedAt, now).Format("15:04")
	switch {
	case item.IsSavedCopy:
		item.SyncedLabel = "Last synced " + shortTimeLabel(item.SavedAt, now)
	case now.Unix()-item.SavedAt < 60:
		item.SyncedLabel = "Synced just now"
	default:
		item.SyncedLabel = "Synced " + shortTimeLabel(item.SavedAt, now)
	}
	return item, nil
}

func readWorkItemCopy(runner sqlRunner, todoID string) (*WorkItem, error) {
	var kept string
	found, err := queryOptional(runner, "SELECT item FROM work_item_copies WHERE todo_id = ?1", []any{todoID}, &kept)
	if err != nil || !found {
		return nil, err
	}
	var item WorkItem
	return &item, json.Unmarshal([]byte(kept), &item)
}

// noteSignedOut keeps on the connection a problem only reconnecting fixes, so Overview and Connections show it.
func (scritto *Scritto) noteSignedOut(connectionID string, err error) {
	if text := err.Error(); NeedsReconnecting(text) {
		if recordSyncResult(scritto.changes, connectionID, &text) == nil {
			scritto.announceChange()
		}
	}
}

// connectionAccess is the connection's authorization, and whether it may write.
func (scritto *Scritto) connectionAccess(ctx context.Context, connectionID string, service string) (string, bool, error) {
	authorization, err := scritto.connectionAuthorization(ctx, connectionID, service)
	if err != nil {
		return "", false, err
	}
	return authorization, scritto.canWriteWith(connectionID, service), nil
}

// canWriteWith: a pasted token and GitHub's sign-in may write; Linear and Todoist sign-ins only once they asked for it.
func (scritto *Scritto) canWriteWith(connectionID string, service string) bool {
	secret, err := scritto.secrets.Read(connectionID)
	if err != nil {
		return false
	}
	kept, isSignedIn := strings.CutPrefix(secret, signedInTokenPrefix)
	if !isSignedIn || service == "github" {
		return true
	}
	var tokens connectionTokens
	json.Unmarshal([]byte(kept), &tokens)
	return tokens.CanWrite
}

func fetchWorkItem(ctx context.Context, imported importedTodo, authorization string) (*WorkItem, error) {
	switch imported.service {
	case "github":
		return fetchGitHubItem(ctx, imported, authorization)
	case "linear":
		return fetchLinearItem(ctx, imported, authorization)
	case "jira":
		return fetchJiraItem(ctx, imported, authorization)
	}
	return nil, fmt.Errorf("%s items open in %s.", imported.service, imported.service)
}

// CommentOnWorkItem sends the comment, or keeps it until the service can be reached.
func (scritto *Scritto) CommentOnWorkItem(ctx context.Context, todoID string, body string) error {
	body = strings.TrimSpace(body)
	if body == "" {
		return nil
	}
	imported, authorization, err := scritto.importedWithWriteAccess(ctx, todoID)
	if err == nil {
		err = sendComment(ctx, imported, authorization, body)
	}
	var unreachable serviceUnreachable
	if errors.As(err, &unreachable) {
		_, err = scritto.changes.Exec("INSERT INTO waiting_comments (id, todo_id, body, created_at) VALUES (?1, ?2, ?3, ?4)",
			newUlid(), todoID, body, scritto.now().Unix())
	}
	return scritto.changed(err)
}

func (scritto *Scritto) importedWithWriteAccess(ctx context.Context, todoID string) (importedTodo, string, error) {
	imported, err := readImportedTodo(scritto.screens, todoID)
	if err != nil {
		return imported, "", err
	}
	if imported.serverAddress == demoServerAddress {
		return imported, "", errors.New("The demo's items can't be changed. Connect your own in Settings › Connections.")
	}
	authorization, canWrite, err := scritto.connectionAccess(ctx, imported.connectionID, imported.service)
	if err != nil {
		scritto.noteSignedOut(imported.connectionID, err)
		return imported, "", err
	}
	if !canWrite {
		service, _ := serviceWithID(imported.service)
		return imported, "", fmt.Errorf("Sign in to %s again to let Scritto write there.", service.Name)
	}
	return imported, authorization, nil
}

func sendComment(ctx context.Context, imported importedTodo, authorization string, body string) error {
	switch imported.service {
	case "github":
		repository, number := githubRepositoryAndNumber(imported.address)
		_, err := answerOf(ctx, githubCall(imported.serverAddress, authorization, "POST", "/repos/"+repository+"/issues/"+number+"/comments",
			map[string]string{"body": body}))
		return err
	case "linear":
		_, err := linearQuery(ctx, imported.serverAddress, authorization, `mutation($issueId: String!, $body: String!) {
            commentCreate(input: { issueId: $issueId, body: $body }) { success } }`,
			map[string]any{"issueId": imported.importedID, "body": body})
		return err
	case "jira":
		_, err := answerOf(ctx, jiraCall(imported, authorization, "POST", "/rest/api/3/issue/"+imported.importedID+"/comment",
			map[string]any{"body": jiraDocument(body)}))
		return err
	}
	return fmt.Errorf("Comments on %s items are written in %s.", imported.service, imported.service)
}

// sendWaitingComments sends the comments written while the connection's service couldn't be reached.
func (scritto *Scritto) sendWaitingComments(ctx context.Context, connectionID string, service string, authorization string) error {
	type waitingComment struct{ commentID, todoID, body string }
	waiting, err := queryAll(scritto.changes, func(rows *sql.Rows) (waitingComment, error) {
		var comment waitingComment
		return comment, rows.Scan(&comment.commentID, &comment.todoID, &comment.body)
	}, `SELECT waiting_comments.id, waiting_comments.todo_id, waiting_comments.body FROM waiting_comments
         JOIN todos ON todos.id = waiting_comments.todo_id WHERE todos.connection_id = ?1 ORDER BY waiting_comments.created_at`, connectionID)
	if err != nil {
		return err
	}
	for _, comment := range waiting {
		imported, err := readImportedTodo(scritto.changes, comment.todoID)
		if err != nil {
			return err
		}
		if err := sendComment(ctx, imported, authorization, comment.body); err != nil {
			return err
		}
		if _, err := scritto.changes.Exec("DELETE FROM waiting_comments WHERE id = ?1", comment.commentID); err != nil {
			return err
		}
	}
	return nil
}

// CloseWorkItem closes a GitHub issue or pull request, and ticks off its to-do.
func (scritto *Scritto) CloseWorkItem(ctx context.Context, todoID string) error {
	imported, authorization, err := scritto.importedWithWriteAccess(ctx, todoID)
	if err != nil {
		return err
	}
	repository, number := githubRepositoryAndNumber(imported.address)
	if _, err := answerOf(ctx, githubCall(imported.serverAddress, authorization, "PATCH", "/repos/"+repository+"/issues/"+number,
		map[string]string{"state": "closed"})); err != nil {
		return err
	}
	return scritto.tickOffImported(todoID)
}

// MergePullRequest merges it the way the person chose, and deletes its branch if they asked.
func (scritto *Scritto) MergePullRequest(ctx context.Context, todoID string, method string, deleteBranch bool) error {
	imported, authorization, err := scritto.importedWithWriteAccess(ctx, todoID)
	if err != nil {
		return err
	}
	repository, number := githubRepositoryAndNumber(imported.address)
	pull, err := answerOf(ctx, githubCall(imported.serverAddress, authorization, "GET", "/repos/"+repository+"/pulls/"+number, nil))
	if err != nil {
		return err
	}
	if _, err := answerOf(ctx, githubCall(imported.serverAddress, authorization, "PUT", "/repos/"+repository+"/pulls/"+number+"/merge",
		map[string]string{"merge_method": method, "sha": jsonText(jsonAt(pull, "head", "sha"))})); err != nil {
		return err
	}
	if deleteBranch && jsonText(jsonAt(pull, "head", "repo", "full_name")) == repository {
		answerOf(ctx, githubCall(imported.serverAddress, authorization, "DELETE",
			"/repos/"+repository+"/git/refs/heads/"+url.PathEscape(jsonText(jsonAt(pull, "head", "ref"))), nil))
	}
	return scritto.tickOffImported(todoID)
}

// CompleteWorkItem moves a Linear or Jira issue to done. A Jira workflow with more than one way to
// Done returns the choice, unless the step for the project was remembered or is given.
func (scritto *Scritto) CompleteWorkItem(ctx context.Context, todoID string, jiraStepID string, rememberStep bool) (*JiraStepChoice, error) {
	imported, authorization, err := scritto.importedWithWriteAccess(ctx, todoID)
	if err != nil {
		return nil, err
	}
	switch imported.service {
	case "linear":
		err = completeLinearIssue(ctx, imported, authorization)
	case "jira":
		var choice *JiraStepChoice
		choice, err = scritto.completeJiraIssue(ctx, imported, authorization, jiraStepID, rememberStep)
		if choice != nil || err != nil {
			return choice, err
		}
	default:
		err = fmt.Errorf("%s items are completed in %s.", imported.service, imported.service)
	}
	if err != nil {
		return nil, err
	}
	return nil, scritto.tickOffImported(todoID)
}

func (scritto *Scritto) tickOffImported(todoID string) error {
	_, err := scritto.changes.Exec("UPDATE todos SET done_at = ?2 WHERE id = ?1 AND done_at IS NULL", todoID, scritto.now().Unix())
	return scritto.changed(err)
}

// sendImportedStates tells Todoist which of its tasks the person ticked off, or brought back, here.
func (scritto *Scritto) sendImportedStates(ctx context.Context, connectionID string, service string, authorization string) error {
	if service != "todoist" {
		return nil
	}
	type stateToSend struct{ todoID, taskID, state string }
	toSend, err := queryAll(scritto.changes, func(rows *sql.Rows) (stateToSend, error) {
		var item stateToSend
		return item, rows.Scan(&item.todoID, &item.taskID, &item.state)
	}, `SELECT id, imported_id, imported_state_to_send FROM todos
         WHERE connection_id = ?1 AND imported_state_to_send IS NOT NULL`, connectionID)
	if err != nil {
		return err
	}
	_, serverAddress, _, err := readConnection(scritto.changes, connectionID)
	if err != nil {
		return err
	}
	for _, item := range toSend {
		action := "close"
		if item.state == "open" {
			action = "reopen"
		}
		if _, err := answerOf(ctx, serviceRequest{method: "POST", address: serverAddress + "/api/v1/tasks/" + item.taskID + "/" + action,
			headers: map[string]string{"Authorization": "Bearer " + authorization}, serviceName: "Todoist"}); err != nil {
			return err
		}
		if _, err := scritto.changes.Exec("UPDATE todos SET imported_state_to_send = NULL WHERE id = ?1 AND imported_state_to_send = ?2",
			item.todoID, item.state); err != nil {
			return err
		}
	}
	return nil
}

func importedStatesWait(runner sqlRunner) (bool, error) {
	var waiting bool
	err := runner.QueryRow(`SELECT EXISTS (SELECT 1 FROM todos WHERE imported_state_to_send IS NOT NULL)
             OR EXISTS (SELECT 1 FROM waiting_comments)`).Scan(&waiting)
	return waiting, err
}

// GitHub

func githubCall(serverAddress string, authorization string, method string, path string, body any) serviceRequest {
	return serviceRequest{method: method, address: serverAddress + path, jsonBody: body, serviceName: "GitHub",
		headers: map[string]string{"Authorization": "Bearer " + authorization, "Accept": "application/vnd.github+json"}}
}

var githubItemAddress = regexp.MustCompile(`github\.com/([^/]+/[^/]+)/(?:issues|pull)/([^/#?]+)`)

// githubRepositoryAndNumber reads "owner/repo" and "231" from the item's address.
func githubRepositoryAndNumber(address string) (string, string) {
	found := githubItemAddress.FindStringSubmatch(address)
	if found == nil {
		return "", ""
	}
	return found[1], found[2]
}

func unixOf(value any) int64 {
	moment, err := time.Parse(time.RFC3339, jsonText(value))
	if err != nil {
		moment, err = time.Parse("2006-01-02T15:04:05.000-0700", jsonText(value))
	}
	if err != nil {
		return 0
	}
	return moment.Unix()
}

func fetchGitHubItem(ctx context.Context, imported importedTodo, authorization string) (*WorkItem, error) {
	repository, number := githubRepositoryAndNumber(imported.address)
	if repository == "" {
		return nil, errors.New("This item's address isn't a GitHub issue or pull request.")
	}
	github := gitHubReader{get: func(path string) (any, error) {
		return answerOf(ctx, githubCall(imported.serverAddress, authorization, "GET", path, nil))
	}, repository: repository, number: number}
	viewer, err := github.get("/user")
	if err != nil {
		return nil, err
	}
	github.me = jsonText(jsonAt(viewer, "login"))
	issue, err := github.get("/repos/" + repository + "/issues/" + number)
	if err != nil {
		return nil, err
	}
	comments, err := github.get("/repos/" + repository + "/issues/" + number + "/comments?per_page=100")
	if err != nil {
		return nil, err
	}
	isPullRequest := jsonAt(issue, "pull_request") != nil
	label := repository[strings.Index(repository, "/")+1:] + "#" + number
	item := &WorkItem{Heading: label, Label: label, Title: jsonText(jsonAt(issue, "title")), Address: imported.address,
		IsOpen: jsonText(jsonAt(issue, "state")) == "open"}
	item.CanClose = item.IsOpen
	opened := "opened this issue"
	if isPullRequest {
		opened = "opened this pull request"
	}
	item.Entries = append(item.Entries, WorkItemEntry{Author: github.authorOf(jsonAt(issue, "user")), Verb: opened,
		At: unixOf(jsonAt(issue, "created_at")), Body: strings.TrimSpace(jsonText(jsonAt(issue, "body")))})
	for _, comment := range jsonList(comments) {
		item.Entries = append(item.Entries, WorkItemEntry{Author: github.authorOf(jsonAt(comment, "user")), Verb: "commented",
			At: unixOf(jsonAt(comment, "created_at")), Body: strings.TrimSpace(jsonText(jsonAt(comment, "body")))})
	}
	if isPullRequest {
		return item, github.addPullRequest(item, label)
	}
	item.Facts = append(item.Facts, gitHubStateFact(item.IsOpen, false, false))
	for _, assignee := range jsonList(jsonAt(issue, "assignees")) {
		if jsonText(jsonAt(assignee, "login")) == github.me {
			item.Facts = append(item.Facts, WorkItemFact{Icon: "person", Text: "Assigned to you"})
		}
	}
	for _, tag := range jsonList(jsonAt(issue, "labels")) {
		item.Facts = append(item.Facts, WorkItemFact{Icon: "tag", Text: jsonText(jsonAt(tag, "name"))})
	}
	return item, nil
}

// gitHubReader reads one issue or pull request, for the person signed in as me.
type gitHubReader struct {
	get        func(path string) (any, error)
	repository string
	number     string
	me         string
}

func (github gitHubReader) authorOf(user any) string {
	if login := jsonText(jsonAt(user, "login")); login != github.me {
		return login
	}
	return "You"
}

func gitHubStateFact(isOpen bool, isMerged bool, isDraft bool) WorkItemFact {
	switch {
	case isMerged:
		return WorkItemFact{Icon: "dot", Text: "Merged"}
	case !isOpen:
		return WorkItemFact{Icon: "dot", Text: "Closed"}
	case isDraft:
		return WorkItemFact{Icon: "dot", Text: "Draft"}
	}
	return WorkItemFact{Icon: "dot", Text: "Open", Tone: "good"}
}

// addPullRequest adds a pull request's reviews, checks, changes and, when it can be merged now, the merge choice.
func (github gitHubReader) addPullRequest(item *WorkItem, label string) error {
	repository, number := github.repository, github.number
	pull, err := github.get("/repos/" + repository + "/pulls/" + number)
	if err != nil {
		return err
	}
	reviews, err := github.get("/repos/" + repository + "/pulls/" + number + "/reviews?per_page=100")
	if err != nil {
		return err
	}
	approvedBy := []string{}
	for _, review := range jsonList(reviews) {
		entry := WorkItemEntry{Author: github.authorOf(jsonAt(review, "user")), Verb: "reviewed", At: unixOf(jsonAt(review, "submitted_at")),
			Body: strings.TrimSpace(jsonText(jsonAt(review, "body")))}
		switch jsonText(jsonAt(review, "state")) {
		case "APPROVED":
			entry.Review, entry.ReviewTone = "Approved", "good"
			approvedBy = append(approvedBy, entry.Author)
		case "CHANGES_REQUESTED":
			entry.Review, entry.ReviewTone = "Changes requested", "bad"
		case "COMMENTED":
			if entry.Body == "" {
				continue
			}
		default:
			continue
		}
		item.Entries = append(item.Entries, entry)
	}
	sortEntriesByTime(item.Entries)
	isDraft := jsonText(jsonAt(pull, "draft")) == "true"
	item.Facts = append(item.Facts, gitHubStateFact(item.IsOpen, jsonText(jsonAt(pull, "merged")) == "true", isDraft))
	for _, reviewer := range jsonList(jsonAt(pull, "requested_reviewers")) {
		if jsonText(jsonAt(reviewer, "login")) == github.me {
			item.Facts = append(item.Facts, WorkItemFact{Icon: "eye", Text: "Review requested from you"})
		}
	}
	checks, err := github.get("/repos/" + repository + "/commits/" + jsonText(jsonAt(pull, "head", "sha")) + "/check-runs?per_page=100")
	if err != nil {
		return err
	}
	checksFact, checksFailed := gitHubChecksFact(checks)
	if checksFact != nil {
		item.Facts = append(item.Facts, *checksFact)
	}
	base := jsonText(jsonAt(pull, "base", "ref"))
	hasConflicts := jsonText(jsonAt(pull, "mergeable")) == "false" || jsonText(jsonAt(pull, "mergeable_state")) == "dirty"
	if hasConflicts && item.IsOpen {
		item.Facts = append(item.Facts, WorkItemFact{Icon: "warning", Text: "Conflicts with " + base})
	}
	commits := jsonNumber(jsonAt(pull, "commits"))
	if item.IsOpen {
		author, wants := github.authorOf(jsonAt(pull, "user")), "wants"
		if author == "You" {
			wants = "want"
		}
		item.Facts = append(item.Facts, WorkItemFact{Icon: "branch",
			Text: fmt.Sprintf("%s %s to merge %s into %s", author, wants, plural(commits, "commit", "commits"), base)})
	}
	item.Changes = &PullRequestChanges{Files: jsonNumber(jsonAt(pull, "changed_files")), Added: jsonNumber(jsonAt(pull, "additions")),
		Removed: jsonNumber(jsonAt(pull, "deletions")), CodeComments: jsonNumber(jsonAt(pull, "review_comments")),
		Address: item.Address + "/files"}
	if !item.IsOpen {
		return nil
	}
	waitsFor := []string{}
	if checksFailed {
		waitsFor = append(waitsFor, "the checks pass")
	}
	if hasConflicts {
		waitsFor = append(waitsFor, "the conflict is fixed")
	}
	if isDraft {
		waitsFor = append(waitsFor, "it's ready for review")
	}
	if len(waitsFor) == 0 && jsonText(jsonAt(pull, "mergeable_state")) == "blocked" {
		waitsFor = append(waitsFor, "the reviews and checks the repository asks for are done")
	}
	if len(waitsFor) > 0 {
		item.Problem = "It can be merged once " + strings.Join(waitsFor, " and ") + ", on GitHub."
		return nil
	}
	repositoryAnswer, err := github.get("/repos/" + repository)
	if err != nil {
		return err
	}
	summary := []string{}
	if checksFact != nil {
		summary = append(summary, checksFact.Text)
	}
	if len(approvedBy) > 0 {
		summary = append(summary, "Approved by "+strings.Join(approvedBy, ", "))
	}
	summaryText := strings.Join(summary, " · ")
	if summaryText != "" {
		summaryText += "."
	}
	item.Merge = &MergeChoice{Question: "Merge " + label + " into " + base + "?", Branch: jsonText(jsonAt(pull, "head", "label")),
		Commits: commits, Summary: summaryText, Methods: gitHubMergeMethods(repositoryAnswer),
		CanDeleteBranch:     jsonText(jsonAt(pull, "head", "repo", "full_name")) == repository,
		DeletesBranchItself: jsonText(jsonAt(repositoryAnswer, "delete_branch_on_merge")) == "true"}
	return nil
}

// gitHubChecksFact says how a commit's checks went; nil when it has none.
func gitHubChecksFact(checks any) (fact *WorkItemFact, failed bool) {
	failures, running, total := 0, 0, 0
	for _, run := range jsonList(jsonAt(checks, "check_runs")) {
		total++
		switch {
		case jsonText(jsonAt(run, "status")) != "completed":
			running++
		case jsonText(jsonAt(run, "conclusion")) == "failure" || jsonText(jsonAt(run, "conclusion")) == "timed_out":
			failures++
		}
	}
	switch {
	case failures > 0:
		return &WorkItemFact{Icon: "failed", Text: plural(failures, "check failed", "checks failed"), Tone: "bad"}, true
	case running > 0:
		return &WorkItemFact{Icon: "later", Text: "Checks running", Tone: "warn"}, false
	case total > 0:
		return &WorkItemFact{Icon: "done", Text: "Checks passed"}, false
	}
	return nil, false
}

// gitHubMergeMethods are the ways of merging the repository allows.
func gitHubMergeMethods(repository any) []string {
	methods := []string{}
	for _, method := range []string{"merge", "squash", "rebase"} {
		key := "allow_" + method + "_merge"
		if method == "merge" {
			key = "allow_merge_commit"
		}
		if jsonText(jsonAt(repository, key)) != "false" {
			methods = append(methods, method)
		}
	}
	return methods
}

// sortEntriesByTime keeps the first entry, the item's own text, first.
func sortEntriesByTime(entries []WorkItemEntry) {
	if len(entries) > 1 {
		slices.SortStableFunc(entries[1:], func(one WorkItemEntry, other WorkItemEntry) int { return cmp.Compare(one.At, other.At) })
	}
}

func plural(count int, one string, many string) string {
	if count == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", count, many)
}

// Linear

func linearQuery(ctx context.Context, serverAddress string, authorization string, query string, variables map[string]any) (any, error) {
	answer, err := answerOf(ctx, serviceRequest{method: "POST", address: serverAddress + "/graphql",
		headers: map[string]string{"Authorization": authorization}, jsonBody: map[string]any{"query": query, "variables": variables},
		serviceName: "Linear"})
	if err != nil {
		return nil, err
	}
	if message, isText := jsonAt(answer, "errors", 0, "message").(string); isText {
		return nil, fmt.Errorf("Linear refused the request: %s", message)
	}
	return answer, nil
}

func fetchLinearItem(ctx context.Context, imported importedTodo, authorization string) (*WorkItem, error) {
	answer, err := linearQuery(ctx, imported.serverAddress, authorization, `query($id: String!) { issue(id: $id) {
        identifier title description url createdAt dueDate priority priorityLabel
        creator { name isMe } state { name type } team { name }
        comments(first: 100) { nodes { body createdAt user { name isMe } } } } }`, map[string]any{"id": imported.importedID})
	if err != nil {
		return nil, err
	}
	issue := jsonAt(answer, "data", "issue")
	authorOf := func(user any) string {
		if jsonText(jsonAt(user, "isMe")) == "true" {
			return "You"
		}
		if name := jsonText(jsonAt(user, "name")); name != "" {
			return name
		}
		return "Someone"
	}
	identifier := jsonText(jsonAt(issue, "identifier"))
	stateType := jsonText(jsonAt(issue, "state", "type"))
	item := &WorkItem{Heading: identifier + " · " + jsonText(jsonAt(issue, "team", "name")), Label: identifier,
		Title: jsonText(jsonAt(issue, "title")), Address: jsonText(jsonAt(issue, "url")),
		IsOpen: stateType != "completed" && stateType != "canceled"}
	item.CanComplete = item.IsOpen
	stateTone := ""
	if stateType == "started" {
		stateTone = "warn"
	}
	item.Facts = append(item.Facts, WorkItemFact{Icon: "dot", Text: jsonText(jsonAt(issue, "state", "name")), Tone: stateTone})
	if jsonNumber(jsonAt(issue, "priority")) > 0 {
		item.Facts = append(item.Facts, WorkItemFact{Icon: "priority", Text: jsonText(jsonAt(issue, "priorityLabel")) + " priority"})
	}
	if due := jsonDay(jsonAt(issue, "dueDate")); due != nil {
		item.Facts = append(item.Facts, WorkItemFact{Icon: "calendar", Text: "Due " + dueDayText(*due)})
	}
	item.Entries = append(item.Entries, WorkItemEntry{Author: authorOf(jsonAt(issue, "creator")), Verb: "created this issue",
		At: unixOf(jsonAt(issue, "createdAt")), Body: strings.TrimSpace(jsonText(jsonAt(issue, "description")))})
	for _, comment := range jsonList(jsonAt(issue, "comments", "nodes")) {
		item.Entries = append(item.Entries, WorkItemEntry{Author: authorOf(jsonAt(comment, "user")), Verb: "commented",
			At: unixOf(jsonAt(comment, "createdAt")), Body: strings.TrimSpace(jsonText(jsonAt(comment, "body")))})
	}
	sortEntriesByTime(item.Entries)
	return item, nil
}

// dueDayText is "Fri 18 Dec".
func dueDayText(day string) string {
	moment, err := time.Parse("2006-01-02", day)
	if err != nil {
		return day
	}
	return moment.Format("Mon 2 Jan")
}

// completeLinearIssue moves it to its team's first completed state.
func completeLinearIssue(ctx context.Context, imported importedTodo, authorization string) error {
	answer, err := linearQuery(ctx, imported.serverAddress, authorization, `query($id: String!) { issue(id: $id) {
        team { states(filter: { type: { eq: "completed" } }) { nodes { id position } } } } }`, map[string]any{"id": imported.importedID})
	if err != nil {
		return err
	}
	stateID, lowest := "", 0.0
	for _, state := range jsonList(jsonAt(answer, "data", "issue", "team", "states", "nodes")) {
		var position float64
		fmt.Sscan(jsonText(jsonAt(state, "position")), &position)
		if stateID == "" || position < lowest {
			stateID, lowest = jsonText(jsonAt(state, "id")), position
		}
	}
	if stateID == "" {
		return errors.New("This issue's team has no completed state in Linear.")
	}
	_, err = linearQuery(ctx, imported.serverAddress, authorization, `mutation($id: String!, $stateId: String!) {
        issueUpdate(id: $id, input: { stateId: $stateId }) { success } }`, map[string]any{"id": imported.importedID, "stateId": stateID})
	return err
}

// Jira

func jiraCall(imported importedTodo, authorization string, method string, path string, body any) serviceRequest {
	return serviceRequest{method: method, address: imported.serverAddress + path, jsonBody: body, serviceName: "Jira",
		headers: map[string]string{"Authorization": "Basic " + basicCredentials(imported.userName, authorization), "Accept": "application/json"}}
}

// jiraDocument is the text as Jira's document format, one paragraph a line.
func jiraDocument(text string) map[string]any {
	paragraphs := []any{}
	for _, line := range strings.Split(text, "\n") {
		content := []any{}
		if line != "" {
			content = append(content, map[string]any{"type": "text", "text": line})
		}
		paragraphs = append(paragraphs, map[string]any{"type": "paragraph", "content": content})
	}
	return map[string]any{"type": "doc", "version": 1, "content": paragraphs}
}

func fetchJiraItem(ctx context.Context, imported importedTodo, authorization string) (*WorkItem, error) {
	issue, err := answerOf(ctx, jiraCall(imported, authorization, "GET",
		"/rest/api/3/issue/"+imported.importedID+"?fields=summary,description,status,duedate,issuetype,project,creator,created,comment,priority", nil))
	if err != nil {
		return nil, err
	}
	myself, err := answerOf(ctx, jiraCall(imported, authorization, "GET", "/rest/api/3/myself", nil))
	if err != nil {
		return nil, err
	}
	me := jsonText(jsonAt(myself, "accountId"))
	authorOf := func(user any) string {
		if jsonText(jsonAt(user, "accountId")) == me {
			return "You"
		}
		return jsonText(jsonAt(user, "displayName"))
	}
	fields := jsonAt(issue, "fields")
	key := jsonText(jsonAt(issue, "key"))
	category := jsonText(jsonAt(fields, "status", "statusCategory", "key"))
	item := &WorkItem{Heading: key + " · " + jsonText(jsonAt(fields, "project", "name")), Label: key,
		Title: jsonText(jsonAt(fields, "summary")), Address: imported.address, IsOpen: category != "done"}
	item.CanComplete = item.IsOpen
	stateTone := ""
	if category == "indeterminate" {
		stateTone = "warn"
	}
	item.Facts = append(item.Facts, WorkItemFact{Icon: "dot", Text: jsonText(jsonAt(fields, "status", "name")), Tone: stateTone})
	if due := jsonDay(jsonAt(fields, "duedate")); due != nil {
		item.Facts = append(item.Facts, WorkItemFact{Icon: "calendar", Text: "Due " + dueDayText(*due)})
	}
	if kind := jsonText(jsonAt(fields, "issuetype", "name")); kind != "" {
		item.Facts = append(item.Facts, WorkItemFact{Icon: "todo", Text: kind})
	}
	item.Entries = append(item.Entries, WorkItemEntry{Author: authorOf(jsonAt(fields, "creator")), Verb: "created this issue",
		At: unixOf(jsonAt(fields, "created")), Body: jiraMarkdown(jsonAt(fields, "description"))})
	for _, comment := range jsonList(jsonAt(fields, "comment", "comments")) {
		item.Entries = append(item.Entries, WorkItemEntry{Author: authorOf(jsonAt(comment, "author")), Verb: "commented",
			At: unixOf(jsonAt(comment, "created")), Body: jiraMarkdown(jsonAt(comment, "body"))})
	}
	return item, nil
}

func jiraStepSetting(project string) string { return "jira done step: " + project }

// completeJiraIssue takes the issue's step to Done: the only one, the remembered one, or the one chosen.
func (scritto *Scritto) completeJiraIssue(ctx context.Context, imported importedTodo, authorization string, chosenStepID string, rememberStep bool) (*JiraStepChoice, error) {
	project := imported.label[:max(strings.LastIndex(imported.label, "-"), 0)]
	answer, err := answerOf(ctx, jiraCall(imported, authorization, "GET", "/rest/api/3/issue/"+imported.importedID+"/transitions", nil))
	if err != nil {
		return nil, err
	}
	steps := []JiraStep{}
	for _, transition := range jsonList(jsonAt(answer, "transitions")) {
		if jsonText(jsonAt(transition, "to", "statusCategory", "key")) == "done" {
			steps = append(steps, JiraStep{ID: jsonText(jsonAt(transition, "id")), Name: jsonText(jsonAt(transition, "name"))})
		}
	}
	if len(steps) == 0 {
		return nil, errors.New("This issue can't be moved to Done from where it is. Open it in Jira.")
	}
	stepID := chosenStepID
	if stepID == "" && len(steps) == 1 {
		stepID = steps[0].ID
	}
	if stepID == "" {
		if remembered, found, err := readSettingText(scritto.changes, jiraStepSetting(project)); err == nil && found {
			for _, step := range steps {
				if step.Name == remembered {
					stepID = step.ID
				}
			}
		}
	}
	if stepID == "" {
		return &JiraStepChoice{Project: project, Steps: steps}, nil
	}
	if chosenStepID != "" && rememberStep {
		for _, step := range steps {
			if step.ID == chosenStepID {
				if err := saveSettingText(scritto.changes, jiraStepSetting(project), step.Name); err != nil {
					return nil, err
				}
			}
		}
	}
	_, err = answerOf(ctx, jiraCall(imported, authorization, "POST", "/rest/api/3/issue/"+imported.importedID+"/transitions",
		map[string]any{"transition": map[string]string{"id": stepID}}))
	return nil, err
}

// ForgetJiraSteps makes Complete ask again which step completes issues, in every Jira project.
func (scritto *Scritto) ForgetJiraSteps() error {
	_, err := scritto.changes.Exec("DELETE FROM settings WHERE name LIKE 'jira done step: %'")
	return err
}

// ProbeWorkItems reads the page of each open imported item, without changing anything, and says how it went.
func (scritto *Scritto) ProbeWorkItems(ctx context.Context) []string {
	todoIDs, err := queryStrings(scritto.screens, `SELECT todos.id FROM todos JOIN connections ON connections.id = todos.connection_id
         WHERE todos.done_at IS NULL AND todos.deleted_at IS NULL AND connections.service IN ('github', 'jira', 'linear')`)
	if err != nil {
		return []string{err.Error()}
	}
	results := []string{}
	for _, todoID := range todoIDs {
		item, err := scritto.ReadWorkItem(ctx, todoID)
		if err != nil {
			results = append(results, todoID+": "+err.Error())
			continue
		}
		facts := []string{}
		for _, fact := range item.Facts {
			facts = append(facts, fact.Text)
		}
		results = append(results, fmt.Sprintf("%s %s: %d entries, facts [%s], problem %q, merge %v, close %v, complete %v, needs sign-in %v",
			item.ServiceName, item.Heading, len(item.Entries), strings.Join(facts, " | "), item.Problem, item.Merge != nil, item.CanClose, item.CanComplete, item.NeedsSignIn))
	}
	return results
}
