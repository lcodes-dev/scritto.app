package core

// Connections import the person's open work from GitHub, Jira, Linear and
// Todoist into To-do. Each item becomes a to-do; an item that is no longer
// open there is ticked off here. Work on the items goes back: see work_items.go.

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Service struct {
	ID      string
	Name    string
	Imports string
	// TokenPage is where the person makes the token Scritto asks for.
	TokenPage string
	// APIAddress is where its API is; Jira's is the person's own site.
	APIAddress string
}

var Services = []Service{
	{
		ID:         "github",
		Name:       "GitHub",
		Imports:    "Issues and pull requests assigned to you, and review requests",
		TokenPage:  "https://github.com/settings/personal-access-tokens",
		APIAddress: "https://api.github.com",
	},
	{
		ID:         "jira",
		Name:       "Jira",
		Imports:    "Issues assigned to you that aren't done",
		TokenPage:  "https://id.atlassian.com/manage-profile/security/api-tokens",
		APIAddress: "",
	},
	{
		ID:         "linear",
		Name:       "Linear",
		Imports:    "Open issues assigned to you",
		TokenPage:  "https://linear.app/settings/account/security",
		APIAddress: "https://api.linear.app",
	},
	{
		ID:         "todoist",
		Name:       "Todoist",
		Imports:    "Your open tasks, with their dates",
		TokenPage:  "https://app.todoist.com/app/settings/integrations/developer",
		APIAddress: "https://api.todoist.com",
	},
}

type ConnectionsScreen struct {
	Connected     []ConnectionRow `json:"connected"`
	ServicesToAdd []ServiceToAdd  `json:"servicesToAdd"`
}

type ConnectionRow struct {
	ConnectionID string `json:"connectionId"`
	Service      string `json:"service"`
	Name         string `json:"name"`
	Imports      string `json:"imports"`
	// Detail is "3 open items · synced 09:41".
	Detail string `json:"detail"`
	// SyncProblem is what went wrong in the last sync; empty when it worked.
	SyncProblem string `json:"syncProblem"`
	// IsDemo: one of the demo's, which never syncs.
	IsDemo bool `json:"isDemo"`
	// NeedsSignIn: it can only read, so ticks and comments can't go back until the person signs in again.
	NeedsSignIn bool `json:"needsSignIn"`
	// NeedsReconnecting: the sign-in ended or the token was refused, so nothing syncs until it's connected again.
	NeedsReconnecting bool `json:"needsReconnecting"`
	// CanSignIn: it reconnects by signing in in the browser; otherwise with a new token.
	CanSignIn bool `json:"canSignIn"`
}

type ServiceToAdd struct {
	Service   string `json:"service"`
	Name      string `json:"name"`
	Imports   string `json:"imports"`
	TokenPage string `json:"tokenPage"`
	// NeedsSite: Jira asks for the site and the account's email address too.
	NeedsSite bool `json:"needsSite"`
	// CanSignIn: it connects by signing in in the browser, with the token as the other way.
	CanSignIn bool `json:"canSignIn"`
}

type NewConnection struct {
	Service string `json:"service"`
	Token   string `json:"token"`
	// ServerAddress is the Jira site, as https://studio.atlassian.net; empty for the service's own address.
	ServerAddress string `json:"serverAddress"`
	// UserName is the Jira account's email address; empty for the others.
	UserName string `json:"userName"`
}

// ImportedItem is an open item in the service, as it becomes a to-do.
type ImportedItem struct {
	ImportedID string
	Title      string
	Address    string
	// Label is "kiko-shop#231", "ENG-418" or the Todoist project.
	Label string
	// Kind is "issue", "pull request", "review requested" or "task".
	Kind string
	// DueOn is a day, as 2026-12-24.
	DueOn *string
}

func serviceWithID(id string) (Service, error) {
	for _, service := range Services {
		if service.ID == id {
			return service, nil
		}
	}
	return Service{}, fmt.Errorf("There is no connection to %s.", id)
}

func readConnectionsScreen(runner sqlRunner, now time.Time) (ConnectionsScreen, error) {
	connected, err := queryAll(runner, func(rows *sql.Rows) (ConnectionRow, error) {
		var row ConnectionRow
		var syncedAt sql.NullInt64
		var openCount int
		if err := rows.Scan(&row.ConnectionID, &row.Service, &syncedAt, &row.SyncProblem, &openCount, &row.IsDemo); err != nil {
			return row, err
		}
		service, err := serviceWithID(row.Service)
		if err != nil {
			return row, err
		}
		row.Name = service.Name
		row.Imports = service.Imports
		row.NeedsReconnecting = !row.IsDemo && NeedsReconnecting(row.SyncProblem)
		items := "open items"
		if openCount == 1 {
			items = "open item"
		}
		if syncedAt.Valid {
			row.Detail = fmt.Sprintf("%d %s · synced %s", openCount, items, shortTimeLabel(syncedAt.Int64, now))
		} else {
			row.Detail = "Not synced yet"
		}
		return row, nil
	}, `SELECT id, service, synced_at, coalesce(sync_problem, ''),
                (SELECT count(*) FROM todos WHERE connection_id = connections.id
                   AND done_at IS NULL AND deleted_at IS NULL), server_address = 'demo'
         FROM connections ORDER BY created_at`)
	if err != nil {
		return ConnectionsScreen{}, err
	}
	servicesToAdd := []ServiceToAdd{}
	for _, service := range Services {
		isConnected := false
		for _, row := range connected {
			isConnected = isConnected || row.Service == service.ID
		}
		if !isConnected {
			servicesToAdd = append(servicesToAdd, ServiceToAdd{
				Service:   service.ID,
				Name:      service.Name,
				Imports:   service.Imports,
				TokenPage: service.TokenPage,
				NeedsSite: service.APIAddress == "",
				CanSignIn: CanSignInTo(service.ID),
			})
		}
	}
	return ConnectionsScreen{Connected: connected, ServicesToAdd: servicesToAdd}, nil
}

// serverAddressOf is where the service's API is for this new connection.
func serverAddressOf(newConnection NewConnection) (string, error) {
	service, err := serviceWithID(newConnection.Service)
	if err != nil {
		return "", err
	}
	address := strings.TrimRight(strings.TrimSpace(newConnection.ServerAddress), "/")
	if address == "" {
		address = service.APIAddress
	}
	if address == "" {
		return "", fmt.Errorf("Type your %s site's address.", service.Name)
	}
	if strings.HasPrefix(address, "http://") || strings.HasPrefix(address, "https://") {
		return address, nil
	}
	return "https://" + address, nil
}

func insertConnection(runner sqlRunner, service string, serverAddress string, userName string) (string, error) {
	connectionID := newUlid()
	_, err := runner.Exec(`INSERT INTO connections (id, service, server_address, user_name, created_at)
         VALUES (?1, ?2, ?3, ?4, unixepoch())`, connectionID, service, serverAddress, userName)
	return connectionID, err
}

// readConnection returns its service, server address and user name.
func readConnection(runner sqlRunner, connectionID string) (service string, serverAddress string, userName string, err error) {
	err = runner.QueryRow("SELECT service, server_address, user_name FROM connections WHERE id = ?1", connectionID).
		Scan(&service, &serverAddress, &userName)
	return
}

// connectionIDs are the connections to sync: all but the demo's.
func connectionIDs(runner sqlRunner) ([]string, error) {
	return queryStrings(runner, "SELECT id FROM connections WHERE server_address != 'demo' ORDER BY created_at")
}

// removeConnection removes the connection and the to-dos it imported.
func removeConnection(runner sqlRunner, connectionID string) error {
	_, err := runner.Exec("DELETE FROM connections WHERE id = ?1", connectionID)
	return err
}

func recordSyncResult(runner sqlRunner, connectionID string, problem *string) error {
	_, err := runner.Exec(`UPDATE connections SET sync_problem = ?2,
                synced_at = CASE WHEN ?2 IS NULL THEN unixepoch() ELSE synced_at END
         WHERE id = ?1`, connectionID, problem)
	return err
}

// keepImportedTodos makes the connection's to-dos match the items open in the service.
func keepImportedTodos(database *sql.DB, connectionID string, items []ImportedItem, now time.Time) error {
	return inTransaction(database, func(transaction *sql.Tx) error {
		type importedTodo struct{ importedID, todoID string }
		existing, err := queryAll(transaction, func(rows *sql.Rows) (importedTodo, error) {
			var todo importedTodo
			return todo, rows.Scan(&todo.importedID, &todo.todoID)
		}, "SELECT imported_id, id FROM todos WHERE connection_id = ?1", connectionID)
		if err != nil {
			return err
		}
		todoOfItem := map[string]string{}
		for _, todo := range existing {
			todoOfItem[todo.importedID] = todo.todoID
		}
		isOpen := map[string]bool{}
		for _, item := range items {
			isOpen[item.ImportedID] = true
			if todoID, found := todoOfItem[item.ImportedID]; found {
				_, err = transaction.Exec(`UPDATE todos SET title = ?2, imported_address = ?3, imported_label = ?4,
	                        due_on = coalesce(?5, due_on), imported_kind = ?6
	                 WHERE id = ?1`, todoID, item.Title, item.Address, item.Label, item.DueOn, item.Kind)
			} else {
				_, err = transaction.Exec(`INSERT INTO todos (id, title, due_on, connection_id, imported_id, imported_address, imported_label,
	                                    imported_kind, created_at)
	                 VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9)`,
					newUlid(), item.Title, item.DueOn, connectionID, item.ImportedID, item.Address, item.Label, item.Kind, now.Unix())
			}
			if err != nil {
				return err
			}
		}
		for importedID, todoID := range todoOfItem {
			if !isOpen[importedID] {
				// One brought back here is open again once Todoist is told.
				if _, err := transaction.Exec("UPDATE todos SET done_at = ?2 WHERE id = ?1 AND done_at IS NULL AND imported_state_to_send IS NULL",
					todoID, now.Unix()); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// serviceRequest is one call to a service's API.
type serviceRequest struct {
	method      string
	address     string
	query       url.Values
	headers     map[string]string
	jsonBody    any
	serviceName string
}

// fetchOpenItems returns the items open for the person in the service. A refused token fails.
func fetchOpenItems(ctx context.Context, service string, serverAddress string, userName string, token string, today string) ([]ImportedItem, error) {
	switch service {
	case "github":
		return fetchGitHubItems(ctx, serverAddress, token, today)
	case "jira":
		return fetchJiraIssues(ctx, serverAddress, userName, token)
	case "linear":
		return fetchLinearIssues(ctx, serverAddress, token)
	case "todoist":
		return fetchTodoistTasks(ctx, serverAddress, token)
	}
	return nil, fmt.Errorf("There is no connection to %s.", service)
}

// fetchGitHubItems: the open issues and pull requests assigned to the person or opened by them, and the
// pull requests waiting for their review.
func fetchGitHubItems(ctx context.Context, serverAddress string, token string, today string) ([]ImportedItem, error) {
	items := []ImportedItem{}
	seen := map[string]bool{}
	for _, search := range []struct{ query, kind string }{
		{"is:open assignee:@me archived:false", ""},
		{"is:open author:@me archived:false", ""},
		{"is:open is:pr review-requested:@me", "review requested"},
	} {
		found, err := githubSearch(ctx, serverAddress, token, search.query)
		if err != nil {
			return nil, err
		}
		for _, item := range found {
			if seen[item.ImportedID] {
				continue
			}
			seen[item.ImportedID] = true
			if search.kind != "" {
				item.Kind = search.kind
			}
			items = append(items, item)
		}
	}
	return items, nil
}

func fetchJiraIssues(ctx context.Context, serverAddress string, userName string, token string) ([]ImportedItem, error) {
	answer, err := answerOf(ctx, serviceRequest{
		method:  "GET",
		address: serverAddress + "/rest/api/3/search/jql",
		query: url.Values{
			"jql":        {"assignee = currentUser() AND statusCategory != Done ORDER BY duedate"},
			"fields":     {"summary,duedate"},
			"maxResults": {"100"},
		},
		headers:     map[string]string{"Authorization": "Basic " + basicCredentials(userName, token)},
		serviceName: "Jira",
	})
	if err != nil {
		return nil, err
	}
	items := []ImportedItem{}
	for _, issue := range jsonList(jsonAt(answer, "issues")) {
		key := jsonText(jsonAt(issue, "key"))
		items = append(items, ImportedItem{
			ImportedID: jsonText(jsonAt(issue, "id")),
			Title:      jsonText(jsonAt(issue, "fields", "summary")),
			Address:    serverAddress + "/browse/" + key,
			Label:      key,
			DueOn:      jsonDay(jsonAt(issue, "fields", "duedate")),
		})
	}
	return items, nil
}

func fetchLinearIssues(ctx context.Context, serverAddress string, token string) ([]ImportedItem, error) {
	query := `query { viewer { assignedIssues(first: 100, filter: { state: { type: { nin: ["completed", "canceled"] } } }) { nodes { id identifier title url dueDate } } } }`
	answer, err := answerOf(ctx, serviceRequest{
		method:      "POST",
		address:     serverAddress + "/graphql",
		headers:     map[string]string{"Authorization": token},
		jsonBody:    map[string]string{"query": query},
		serviceName: "Linear",
	})
	if err != nil {
		return nil, err
	}
	// GraphQL says what went wrong in the answer; without this check every
	// imported issue would look closed and be ticked off.
	if message, isText := jsonAt(answer, "errors", 0, "message").(string); isText {
		return nil, fmt.Errorf("Linear refused the request: %s", message)
	}
	items := []ImportedItem{}
	for _, issue := range jsonList(jsonAt(answer, "data", "viewer", "assignedIssues", "nodes")) {
		items = append(items, ImportedItem{
			ImportedID: jsonText(jsonAt(issue, "id")),
			Title:      jsonText(jsonAt(issue, "title")),
			Address:    jsonText(jsonAt(issue, "url")),
			Label:      jsonText(jsonAt(issue, "identifier")),
			Kind:       "issue",
			DueOn:      jsonDay(jsonAt(issue, "dueDate")),
		})
	}
	return items, nil
}

func fetchTodoistTasks(ctx context.Context, serverAddress string, token string) ([]ImportedItem, error) {
	projects, err := todoistProjectNames(ctx, serverAddress, token)
	if err != nil {
		return nil, err
	}
	items := []ImportedItem{}
	cursor := ""
	for {
		query := url.Values{"limit": {"200"}}
		if cursor != "" {
			query.Set("cursor", cursor)
		}
		answer, err := answerOf(ctx, serviceRequest{
			method:      "GET",
			address:     serverAddress + "/api/v1/tasks",
			query:       query,
			headers:     map[string]string{"Authorization": "Bearer " + token},
			serviceName: "Todoist",
		})
		if err != nil {
			return nil, err
		}
		for _, task := range jsonList(jsonAt(answer, "results")) {
			taskID := jsonText(jsonAt(task, "id"))
			items = append(items, ImportedItem{
				ImportedID: taskID,
				Title:      jsonText(jsonAt(task, "content")),
				Address:    "https://app.todoist.com/app/task/" + taskID,
				Label:      projects[jsonText(jsonAt(task, "project_id"))],
				Kind:       "task",
				DueOn:      jsonDay(jsonAt(task, "due", "date")),
			})
		}
		next, isText := jsonAt(answer, "next_cursor").(string)
		if !isText || next == "" {
			return items, nil
		}
		cursor = next
	}
}

// todoistProjectNames are the person's Todoist projects by id, for the label of their tasks.
func todoistProjectNames(ctx context.Context, serverAddress string, token string) (map[string]string, error) {
	names := map[string]string{}
	cursor := ""
	for {
		query := url.Values{"limit": {"200"}}
		if cursor != "" {
			query.Set("cursor", cursor)
		}
		answer, err := answerOf(ctx, serviceRequest{
			method:      "GET",
			address:     serverAddress + "/api/v1/projects",
			query:       query,
			headers:     map[string]string{"Authorization": "Bearer " + token},
			serviceName: "Todoist",
		})
		if err != nil {
			return nil, err
		}
		for _, project := range jsonList(jsonAt(answer, "results")) {
			names[jsonText(jsonAt(project, "id"))] = jsonText(jsonAt(project, "name"))
		}
		next, isText := jsonAt(answer, "next_cursor").(string)
		if !isText || next == "" {
			return names, nil
		}
		cursor = next
	}
}

// importedDescription is "GitHub issue · kiko-shop#231" or "Todoist task · Inbox".
func importedDescription(serviceID string, kind string, label string) string {
	name := serviceID
	if service, err := serviceWithID(serviceID); err == nil {
		name = service.Name
	}
	description := name
	switch kind {
	case "":
	case "review requested":
		description = "Review requested on " + name
	default:
		description = name + " " + kind
	}
	if label != "" && label != name {
		description += " · " + label
	}
	return description
}

func githubSearch(ctx context.Context, serverAddress string, token string, query string) ([]ImportedItem, error) {
	answer, err := answerOf(ctx, serviceRequest{
		method:      "GET",
		address:     serverAddress + "/search/issues",
		query:       url.Values{"q": {query}, "per_page": {"100"}},
		headers:     map[string]string{"Authorization": "Bearer " + token, "Accept": "application/vnd.github+json"},
		serviceName: "GitHub",
	})
	if err != nil {
		return nil, err
	}
	items := []ImportedItem{}
	for _, item := range jsonList(jsonAt(answer, "items")) {
		repositoryAddress := jsonText(jsonAt(item, "repository_url"))
		repository := repositoryAddress[strings.LastIndex(repositoryAddress, "/")+1:]
		kind := "issue"
		if jsonAt(item, "pull_request") != nil {
			kind = "pull request"
		}
		items = append(items, ImportedItem{
			ImportedID: jsonText(jsonAt(item, "id")),
			Title:      jsonText(jsonAt(item, "title")),
			Address:    jsonText(jsonAt(item, "html_url")),
			Label:      repository + "#" + jsonText(jsonAt(item, "number")),
			Kind:       kind,
			DueOn:      jsonDay(jsonAt(item, "milestone", "due_on")),
		})
	}
	return items, nil
}

func basicCredentials(userName string, password string) string {
	return base64.StdEncoding.EncodeToString([]byte(userName + ":" + password))
}

var serviceClient = &http.Client{Timeout: 60 * time.Second}

func answerOf(ctx context.Context, call serviceRequest) (any, error) {
	address := call.address
	if len(call.query) > 0 {
		address += "?" + call.query.Encode()
	}
	var body io.Reader
	if call.jsonBody != nil {
		encoded, err := json.Marshal(call.jsonBody)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, call.method, address, body)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "Scritto")
	if call.jsonBody != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	for name, value := range call.headers {
		request.Header.Set(name, value)
	}
	response, err := serviceClient.Do(request)
	if err != nil {
		return nil, serviceUnreachable{call.serviceName}
	}
	defer response.Body.Close()
	answer, decodeErr := decodeJSONKeepingNumbers(response.Body)
	status := response.StatusCode
	if status >= 200 && status <= 299 {
		if decodeErr == io.EOF {
			return nil, nil
		}
		return answer, decodeErr
	}
	if status == 401 || status == 403 || jsonAt(answer, "errors", 0, "extensions", "code") == "AUTHENTICATION_ERROR" {
		return nil, fmt.Errorf("%s refused the token. Make a new one and connect again.", call.serviceName)
	}
	if message, found := serviceErrorMessage(answer); found {
		return nil, fmt.Errorf("%s answered with an error (%d): %s", call.serviceName, status, message)
	}
	return nil, fmt.Errorf("%s answered with an error (%d).", call.serviceName, status)
}

// serviceUnreachable: the service didn't answer, so its item page shows what was saved and comments wait.
type serviceUnreachable struct{ serviceName string }

func (problem serviceUnreachable) Error() string { return problem.serviceName + " can't be reached." }

// serviceErrorMessage is what the service says went wrong: GitHub's message, Jira's errorMessages, Linear's errors.
func serviceErrorMessage(answer any) (string, bool) {
	for _, path := range [][]any{{"message"}, {"errorMessages", 0}, {"errors", 0, "message"}} {
		if message, isText := jsonAt(answer, path...).(string); isText {
			return message, true
		}
	}
	return "", false
}
