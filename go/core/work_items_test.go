package core

import (
	"context"
	"strings"
	"testing"
)

func readItem(t *testing.T, scritto *Scritto, todoID string) *WorkItem {
	return must[*WorkItem](t)(scritto.ReadWorkItem(context.Background(), todoID))
}

func expectWrite(t *testing.T, server *fakeWorkServer, start string) {
	t.Helper()
	for _, write := range server.writesAskedFor() {
		if strings.HasPrefix(write, start) {
			return
		}
	}
	t.Errorf("nothing asked for %q in %q", start, server.writesAskedFor())
}

func TestAGitHubIssueOpensWithItsCommentsAndClosesFromScritto(t *testing.T) {
	server := startFakeWorkServer(t, openWorkItem{"7", "Payment page stays blank", ""})
	scritto := connectedTo(t, "github", server)
	todoID := openTodos(t, scritto)[0].TodoID
	item := readItem(t, scritto, todoID)
	expectEqual(t, item.Heading, "kiko-shop#7")
	expectEqual(t, item.Entries[0].Author, "You")
	expectEqual(t, item.Entries[0].Verb, "opened this issue")
	expectEqual(t, item.Entries[1].Body, "Works for me on staging.")
	expectEqual(t, item.Facts[0].Text, "Open")
	expectEqual(t, item.Facts[1].Text, "Assigned to you")
	expectEqual(t, item.CanClose, true)
	expectEqual(t, item.Merge == nil, true)

	if err := scritto.CommentOnWorkItem(context.Background(), todoID, "On it"); err != nil {
		t.Fatal(err)
	}
	expectWrite(t, server, `POST /repos/studio/kiko-shop/issues/7/comments {"body":"On it"}`)
	if err := scritto.CloseWorkItem(context.Background(), todoID); err != nil {
		t.Fatal(err)
	}
	expectWrite(t, server, `PATCH /repos/studio/kiko-shop/issues/7 {"state":"closed"}`)
	expectEqual(t, len(openTodos(t, scritto)), 0)
}

func TestAPullRequestReadyToMergeOffersTheRepositorysWays(t *testing.T) {
	server := startFakeWorkServer(t, openWorkItem{"pr1", "Faster checkout on Safari", ""})
	scritto := connectedTo(t, "github", server)
	todoID := openTodos(t, scritto)[0].TodoID
	item := readItem(t, scritto, todoID)
	expectEqual(t, item.Entries[0].Verb, "opened this pull request")
	expectEqual(t, item.Entries[len(item.Entries)-1].Review, "Approved")
	expectEqual(t, item.Changes.Added, 120)
	texts := []string{}
	for _, fact := range item.Facts {
		texts = append(texts, fact.Text)
	}
	expectEqual(t, strings.Join(texts, " | "), "Open | Review requested from you | Checks passed | marco wants to merge 3 commits into main")
	expectEqual(t, item.Merge.Question, "Merge kiko-shop#pr1 into main?")
	expectEqual(t, strings.Join(item.Merge.Methods, ","), "merge,squash")
	expectEqual(t, item.Merge.Summary, "Checks passed · Approved by tommaso.")

	if err := scritto.MergePullRequest(context.Background(), todoID, "squash", true); err != nil {
		t.Fatal(err)
	}
	expectWrite(t, server, `PUT /repos/studio/kiko-shop/pulls/pr1/merge {"merge_method":"squash","sha":"abc"}`)
	expectWrite(t, server, "DELETE /repos/studio/kiko-shop/git/refs/heads/safari")
	expectEqual(t, len(openTodos(t, scritto)), 0)
}

func TestALinearIssueCompletesInItsTeamsFirstDoneState(t *testing.T) {
	server := startFakeWorkServer(t, openWorkItem{"7", "Launch checklist", ""})
	scritto := connectedTo(t, "linear", server)
	todoID := openTodos(t, scritto)[0].TodoID
	item := readItem(t, scritto, todoID)
	expectEqual(t, item.Heading, "ENG-7 · Studio team")
	expectEqual(t, item.Facts[1].Text, "High priority")
	expectEqual(t, item.Facts[2].Text, "Due Fri 18 Dec")
	expectEqual(t, item.Entries[1].Author, "Marco Bassi")
	if _, err := scritto.CompleteWorkItem(context.Background(), todoID, "", false); err != nil {
		t.Fatal(err)
	}
	expectWrite(t, server, "POST /graphql")
	expectEqual(t, strings.Contains(strings.Join(server.writesAskedFor(), " "), `"stateId":"done"`), true)
	expectEqual(t, len(openTodos(t, scritto)), 0)
}

func TestJiraAsksOnceWhichStepCompletesAProjectsIssues(t *testing.T) {
	server := startFakeWorkServer(t, openWorkItem{"7", "Update the VAT rules", ""}, openWorkItem{"8", "Check VIES", ""})
	scritto := connectedTo(t, "jira", server)
	todos := openTodos(t, scritto)
	item := readItem(t, scritto, todos[0].TodoID)
	expectEqual(t, item.Heading, "KIKO-7 · Kiko Shop")
	expectEqual(t, item.Entries[0].Body, "Resellers see prices without VAT.")
	choice := must[*JiraStepChoice](t)(scritto.CompleteWorkItem(context.Background(), todos[0].TodoID, "", false))
	expectEqual(t, len(choice.Steps), 2)
	expectEqual(t, choice.Steps[1].Name, "Won't do")
	if _, err := scritto.CompleteWorkItem(context.Background(), todos[0].TodoID, "31", true); err != nil {
		t.Fatal(err)
	}
	expectWrite(t, server, `POST /rest/api/3/issue/7/transitions {"transition":{"id":"31"}}`)
	choice = must[*JiraStepChoice](t)(scritto.CompleteWorkItem(context.Background(), todos[1].TodoID, "", false))
	expectEqual(t, choice == nil, true)
	expectWrite(t, server, `POST /rest/api/3/issue/8/transitions {"transition":{"id":"31"}}`)
}

func TestATodoistTaskTickedOffHereIsDoneInTodoistAndUndoBringsItBack(t *testing.T) {
	server := startFakeWorkServer(t, openWorkItem{"7", "Pay the gym", ""})
	scritto := connectedTo(t, "todoist", server)
	connectionID := firstConnectionID(t, scritto)
	todoID := openTodos(t, scritto)[0].TodoID
	result := must[ActionResult](t)(scritto.PerformUserAction(UserAction{Type: "markTodoDone", TodoID: todoID}))
	expectEqual(t, result.Confirmation, "Done in Todoist")
	expectEqual(t, result.Service, "todoist")
	must[bool](t)(importedStatesWait(scritto.screens))
	if err := scritto.SendWhatWaitsForConnection(context.Background(), connectionID); err != nil {
		t.Fatal(err)
	}
	expectWrite(t, server, "POST /api/v1/tasks/7/close")
	server.close("7")

	must[ActionResult](t)(scritto.PerformUserAction(UserAction{Type: "undoLastAction"}))
	// Brought back here before Todoist is told: the sync mustn't tick it off again.
	if err := scritto.SyncConnection(context.Background(), connectionID); err != nil {
		t.Fatal(err)
	}
	expectWrite(t, server, "POST /api/v1/tasks/7/reopen")
	expectEqual(t, len(openTodos(t, scritto)), 1)
}

func TestWhileTheServiceCantBeReachedTheSavedCopyShowsAndCommentsWait(t *testing.T) {
	server := startFakeWorkServer(t, openWorkItem{"7", "Payment page stays blank", ""})
	scritto := connectedTo(t, "github", server)
	todoID := openTodos(t, scritto)[0].TodoID
	readItem(t, scritto, todoID)
	server.goDown(true)
	item := readItem(t, scritto, todoID)
	expectEqual(t, item.IsSavedCopy, true)
	expectEqual(t, item.Title, "Payment page stays blank")
	if err := scritto.CommentOnWorkItem(context.Background(), todoID, "Back on it Monday"); err != nil {
		t.Fatal(err)
	}
	item = readItem(t, scritto, todoID)
	expectEqual(t, item.Entries[len(item.Entries)-1].IsWaiting, true)

	server.goDown(false)
	if err := scritto.SyncConnection(context.Background(), firstConnectionID(t, scritto)); err != nil {
		t.Fatal(err)
	}
	expectWrite(t, server, `POST /repos/studio/kiko-shop/issues/7/comments {"body":"Back on it Monday"}`)
	item = readItem(t, scritto, todoID)
	expectEqual(t, item.Entries[len(item.Entries)-1].IsWaiting, false)
}
