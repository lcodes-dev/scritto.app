package core

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func connectedTo(t *testing.T, service string, server *fakeWorkServer) *Scritto {
	scritto := must[*Scritto](t)(OpenScritto(t.TempDir()))
	scritto.KeepPasswordsInMemory()
	userName := ""
	if service == "jira" {
		userName = fakeJiraUser
	}
	if err := scritto.AddConnection(context.Background(), NewConnection{Service: service, Token: fakeWorkToken,
		ServerAddress: server.address, UserName: userName}); err != nil {
		t.Fatal(err)
	}
	return scritto
}

func openTodos(t *testing.T, scritto *Scritto) []TodoRow {
	var rows []TodoRow
	for _, group := range must[TodoScreen](t)(scritto.ReadTodoScreen(nil)).Groups {
		rows = append(rows, group.Rows...)
	}
	return rows
}

func firstConnectionID(t *testing.T, scritto *Scritto) string {
	return must[ConnectionsScreen](t)(scritto.ReadConnectionsScreen()).Connected[0].ConnectionID
}

func TestEachServiceImportsTheOpenItemsWithALinkToOpenThem(t *testing.T) {
	for _, service := range []struct{ name, label, address string }{
		{"github", "kiko-shop#230", "https://github.com/studio/kiko-shop/issues/7"},
		{"jira", "KIKO-7", "/browse/KIKO-7"},
		{"linear", "ENG-7", "https://linear.app/studio/issue/ENG-7"},
		{"todoist", "Inbox", "https://app.todoist.com/app/task/7"},
	} {
		server := startFakeWorkServer(t, openWorkItem{"7", "Fix rounding in invoice PDFs", "2026-12-04"})
		scritto := connectedTo(t, service.name, server)
		todos := openTodos(t, scritto)
		expectEqual(t, len(todos), 1)
		expectEqual(t, todos[0].Title, "Fix rounding in invoice PDFs")
		expectEqual(t, todos[0].Imported.Label, service.label)
		if !strings.HasSuffix(todos[0].Imported.Address, service.address) {
			t.Errorf("%s: %s", service.name, todos[0].Imported.Address)
		}
		detail := must[*TodoDetail](t)(scritto.ReadTodoDetail(todos[0].TodoID))
		expectEqual(t, *detail.DueOn, "2026-12-04")
		connections := must[ConnectionsScreen](t)(scritto.ReadConnectionsScreen())
		expectEqual(t, strings.HasPrefix(connections.Connected[0].Detail, "1 open item"), true)
		expectEqual(t, len(connections.ServicesToAdd), 3)
	}
}

func TestGitHubReviewRequestsSayWhatTheyAre(t *testing.T) {
	server := startFakeWorkServer(t, openWorkItem{"review-1", "Review the price list API", ""})
	todos := openTodos(t, connectedTo(t, "github", server))
	expectEqual(t, todos[0].Title, "Review the price list API")
	expectEqual(t, todos[0].DueLabel, "")
	expectEqual(t, strings.HasPrefix(todos[0].Imported.Description, "Review requested on GitHub · "), true)
}

func TestGitHubBringsInPullRequestsThePersonOpened(t *testing.T) {
	server := startFakeWorkServer(t, openWorkItem{"7", "Fix rounding", ""}, openWorkItem{"authored-1", "Add the price list API", ""})
	var titles []string
	for _, todo := range openTodos(t, connectedTo(t, "github", server)) {
		titles = append(titles, todo.Title)
	}
	slices.Sort(titles)
	expectEqual(t, strings.Join(titles, ","), "Add the price list API,Fix rounding")
}

func TestAnItemClosedInItsAppIsTickedOffAtTheNextSync(t *testing.T) {
	server := startFakeWorkServer(t, openWorkItem{"1", "Fix rounding", ""}, openWorkItem{"2", "Write the changelog", ""})
	scritto := connectedTo(t, "linear", server)
	server.close("1")
	if err := scritto.SyncConnection(context.Background(), firstConnectionID(t, scritto)); err != nil {
		t.Fatal(err)
	}
	todos := openTodos(t, scritto)
	expectEqual(t, len(todos), 1)
	expectEqual(t, todos[0].Title, "Write the changelog")
}

func TestAnIssueLinkedToAnEmailShowsOnBothSidesAndClosesWithItsApp(t *testing.T) {
	server := startFakeWorkServer(t, openWorkItem{"1", "Fix rounding", ""}, openWorkItem{"2", "Write the changelog", ""})
	scritto := connectedTo(t, "linear", server)
	connectionID := firstConnectionID(t, scritto)
	if err := scritto.AddDemoMailbox(5); err != nil {
		t.Fatal(err)
	}
	conversationID := must[InboxScreen](t)(scritto.ReadInboxScreen(InboxFilters{}, 0, 2)).Rows[1].ConversationID
	readConversation := func() *ConversationScreen {
		return must[*ConversationScreen](t)(scritto.ReadConversationScreen(conversationID, nil))
	}
	conversation := readConversation()
	fixRounding := conversation.IssuesToLink[slices.IndexFunc(conversation.IssuesToLink, func(issue LinkedItem) bool { return issue.Title == "Fix rounding" })]
	expectEqual(t, fixRounding.Detail, "Linear issue · ENG-1")

	if err := scritto.LinkIssueToEmail(fixRounding.ID, conversation.ShownMessage.MessageID); err != nil {
		t.Fatal(err)
	}
	conversation = readConversation()
	var linkedIssues []string
	for _, item := range conversation.Linked {
		if item.Kind == "issue" {
			linkedIssues = append(linkedIssues, item.Title)
		}
	}
	expectEqual(t, strings.Join(linkedIssues, ","), "Fix rounding")
	expectEqual(t, slices.ContainsFunc(conversation.IssuesToLink, func(issue LinkedItem) bool { return issue.ID == fixRounding.ID }), false)
	expectEqual(t, must[*TodoDetail](t)(scritto.ReadTodoDetail(fixRounding.ID)).SourceEmail.ConversationID, conversationID)

	server.close("1")
	if err := scritto.SyncConnection(context.Background(), connectionID); err != nil {
		t.Fatal(err)
	}
	expectEqual(t, slices.ContainsFunc(readConversation().Linked, func(item LinkedItem) bool { return item.ID == fixRounding.ID && item.IsDone }), true)

	if err := scritto.UnlinkIssueFromEmail(fixRounding.ID); err != nil {
		t.Fatal(err)
	}
	expectEqual(t, slices.ContainsFunc(readConversation().Linked, func(item LinkedItem) bool { return item.Kind == "issue" }), false)
}

func TestARefusedTokenAddsNoConnection(t *testing.T) {
	server := startFakeWorkServer(t)
	scritto := must[*Scritto](t)(OpenScritto(t.TempDir()))
	scritto.KeepPasswordsInMemory()
	err := scritto.AddConnection(context.Background(), NewConnection{Service: "todoist", Token: "wrong", ServerAddress: server.address})
	expectEqual(t, err.Error(), "Todoist refused the token. Make a new one and connect again.")
	expectEqual(t, len(must[ConnectionsScreen](t)(scritto.ReadConnectionsScreen()).Connected), 0)
}

func TestRemovingAConnectionRemovesItsTodos(t *testing.T) {
	server := startFakeWorkServer(t, openWorkItem{"1", "Fix rounding", ""})
	scritto := connectedTo(t, "todoist", server)
	if err := scritto.RemoveConnection(firstConnectionID(t, scritto)); err != nil {
		t.Fatal(err)
	}
	expectEqual(t, len(openTodos(t, scritto)), 0)
}
