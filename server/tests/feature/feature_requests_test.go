package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func createFeatureRequest(t *testing.T, client *laraveltest.Client, asker models.User, title, status string) models.FeatureRequest {
	request := models.FeatureRequest{UserID: asker.ID, Title: title, Area: "Mail", Status: status}
	if err := model.Create(client.Context(), &request); err != nil {
		t.Fatal(err)
	}
	return request
}

func TestAskingForAFeatureListsItWithTheAskersVote(t *testing.T) {
	client := tests.New(t)
	anna := client.Create(factories.User)

	client.ActingAs(&anna).Post("/feature-requests", url.Values{"title": {"Unread count in the Dock"}, "area": {"Mail"}, "description": {"Like Mail does."}}).
		AssertRedirect("/feature-requests").
		AssertSee("Your request is on the list").
		AssertSee("Unread count in the Dock").
		AssertSee("You voted")
	client.AssertDatabaseHas("feature_requests", db.Values{"title": "Unread count in the Dock", "area": "Mail", "status": "Under review"})
	client.AssertDatabaseCount("feature_request_votes", 1)
}

func TestAFeatureRequestNeedsATitleAndAKnownArea(t *testing.T) {
	client := tests.New(t)
	anna := client.Create(factories.User)

	client.ActingAs(&anna).From("/feature-requests/new").Post("/feature-requests", url.Values{"title": {" "}, "area": {"Weather"}}).
		AssertRedirectBackWithErrors("title", "area")
}

func TestTheListFiltersByStatusAndByMyVotes(t *testing.T) {
	client := tests.New(t)
	anna := client.Create(factories.User)
	createFeatureRequest(t, client, anna, "Undo send", "Shipped")
	planned := createFeatureRequest(t, client, anna, "Snooze to a custom time", "Planned")
	if err := model.Create(client.Context(), &models.FeatureRequestVote{FeatureRequestID: planned.ID, UserID: anna.ID}); err != nil {
		t.Fatal(err)
	}
	asAnna := client.ActingAs(&anna)

	asAnna.Get("/feature-requests?status=Shipped").AssertOK().AssertSee("Undo send").AssertDontSee("Snooze to a custom time")
	asAnna.Get("/feature-requests?mine=1").AssertOK().AssertSee("Snooze to a custom time").AssertDontSee("Undo send")
}

func TestSimilarRequestsAreFoundByTheirWords(t *testing.T) {
	client := tests.New(t)
	anna := client.Create(factories.User)
	createFeatureRequest(t, client, anna, "GitLab issues", "Planned")
	createFeatureRequest(t, client, anna, "Undo send", "Shipped")

	client.ActingAs(&anna).Get("/feature-requests/similar?title=Sync+gitlab+issues").AssertOK().
		AssertSee("<mark>GitLab</mark> <mark>issues</mark>").
		AssertSee("1 match for").
		AssertDontSee("Undo send")
}

func TestPeopleVoteForAFeatureOnceAndCanTakeTheVoteBack(t *testing.T) {
	client := tests.New(t)
	anna := client.Create(factories.User)
	ben := client.Create(factories.User)
	request := createFeatureRequest(t, client, anna, "Unread count in the Dock", "Under review")
	votePath := "/feature-requests/" + strconv.FormatInt(request.ID, 10) + "/vote"

	asBen := client.ActingAs(&ben).From("/feature-requests")
	asBen.Post(votePath, nil).AssertRedirect("/feature-requests")
	asBen.Post(votePath, nil).AssertRedirect("/feature-requests")
	client.AssertDatabaseCount("feature_request_votes", 1)

	asBen.Delete(votePath).AssertRedirect("/feature-requests")
	client.AssertDatabaseMissing("feature_request_votes", db.Values{"user_id": ben.ID})
}
