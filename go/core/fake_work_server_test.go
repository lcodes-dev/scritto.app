package core

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

const (
	fakeWorkToken = "work-token"
	fakeJiraUser  = "me@studio.example"
)

type openWorkItem struct{ id, title, dueOn string }

// fakeWorkServer answers as GitHub, Jira, Linear and Todoist answer the requests for the
// person's open work, only with the right token.
type fakeWorkServer struct {
	address   string
	lock      sync.Mutex
	openItems []openWorkItem
}

func startFakeWorkServer(t *testing.T, openItems ...openWorkItem) *fakeWorkServer {
	server := &fakeWorkServer{openItems: openItems}
	httpServer := httptest.NewServer(http.HandlerFunc(server.answer))
	t.Cleanup(httpServer.Close)
	server.address = httpServer.URL
	return server
}

// close: the item is closed or done in the service.
func (server *fakeWorkServer) close(id string) {
	server.lock.Lock()
	defer server.lock.Unlock()
	server.openItems = slices.DeleteFunc(server.openItems, func(item openWorkItem) bool { return item.id == id })
}

func (server *fakeWorkServer) answer(response http.ResponseWriter, request *http.Request) {
	server.lock.Lock()
	items := slices.Clone(server.openItems)
	server.lock.Unlock()
	dueOrNil := func(item openWorkItem, value func(day string) any) any {
		if item.dueOn == "" {
			return nil
		}
		return value(item.dueOn)
	}
	authorization := request.Header.Get("Authorization")
	jiraAuthorization := "Basic " + base64.StdEncoding.EncodeToString([]byte(fakeJiraUser+":"+fakeWorkToken))
	var answer any
	switch {
	case request.URL.Path == "/search/issues" && authorization == "Bearer "+fakeWorkToken:
		isReviewSearch := strings.Contains(request.URL.Query().Get("q"), "review-requested")
		found := []any{}
		for _, item := range items {
			if strings.HasPrefix(item.id, "review") != isReviewSearch {
				continue
			}
			found = append(found, map[string]any{
				"id": item.id, "number": 230 + len(found), "title": item.title,
				"html_url":       "https://github.com/studio/kiko-shop/issues/" + item.id,
				"repository_url": "https://api.github.com/repos/studio/kiko-shop",
				"milestone":      dueOrNil(item, func(day string) any { return map[string]any{"due_on": day + "T08:00:00Z"} }),
			})
		}
		answer = map[string]any{"items": found}
	case strings.HasPrefix(request.URL.Path, "/rest/api/3/search/jql") && authorization == jiraAuthorization:
		issues := []any{}
		for _, item := range items {
			issues = append(issues, map[string]any{"id": item.id, "key": "KIKO-" + item.id,
				"fields": map[string]any{"summary": item.title, "duedate": dueOrNil(item, func(day string) any { return day })}})
		}
		answer = map[string]any{"issues": issues}
	case request.URL.Path == "/graphql" && authorization == fakeWorkToken:
		nodes := []any{}
		for _, item := range items {
			nodes = append(nodes, map[string]any{"id": item.id, "identifier": "ENG-" + item.id, "title": item.title,
				"url": "https://linear.app/studio/issue/ENG-" + item.id, "dueDate": dueOrNil(item, func(day string) any { return day })})
		}
		answer = map[string]any{"data": map[string]any{"viewer": map[string]any{"assignedIssues": map[string]any{"nodes": nodes}}}}
	case request.URL.Path == "/api/v1/tasks" && authorization == "Bearer "+fakeWorkToken:
		tasks := []any{}
		for _, item := range items {
			tasks = append(tasks, map[string]any{"id": item.id, "content": item.title, "project_id": "inbox",
				"due": dueOrNil(item, func(day string) any { return map[string]any{"date": day} })})
		}
		answer = map[string]any{"results": tasks, "next_cursor": nil}
	case request.URL.Path == "/api/v1/projects" && authorization == "Bearer "+fakeWorkToken:
		answer = map[string]any{"results": []any{map[string]any{"id": "inbox", "name": "Inbox"}}, "next_cursor": nil}
	default:
		response.WriteHeader(http.StatusUnauthorized)
		return
	}
	response.Header().Set("Content-Type", "application/json")
	json.NewEncoder(response).Encode(answer)
}
