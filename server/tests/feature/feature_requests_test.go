package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestAskingForAFeatureListsItWithTheAskersVote(t *testing.T) {
	client := tests.New(t)
	anna := client.Create(factories.User)

	client.ActingAs(&anna).Post("/feature-requests", url.Values{"title": {"Unread count in the Dock"}, "details": {"Like Mail does."}}).
		AssertRedirect("/feature-requests").
		AssertSee("Your idea is on the list.").
		AssertSee("Unread count in the Dock").
		AssertSee("Voted")
	client.AssertDatabaseCount("feature_request_votes", 1)
}

func TestAFeatureRequestNeedsATitle(t *testing.T) {
	client := tests.New(t)
	anna := client.Create(factories.User)

	client.ActingAs(&anna).From("/feature-requests").Post("/feature-requests", url.Values{"title": {" "}}).
		AssertRedirectBackWithErrors("title")
}

func TestPeopleVoteForAFeatureOnceAndCanTakeTheVoteBack(t *testing.T) {
	client := tests.New(t)
	anna := client.Create(factories.User)
	ben := client.Create(factories.User)
	request := models.FeatureRequest{UserID: anna.ID, Title: "Unread count in the Dock"}
	if err := model.Create(client.Context(), &request); err != nil {
		t.Fatal(err)
	}
	votePath := "/feature-requests/" + strconv.FormatInt(request.ID, 10) + "/vote"

	asBen := client.ActingAs(&ben).From("/feature-requests")
	asBen.Post(votePath, nil).AssertRedirect("/feature-requests")
	asBen.Post(votePath, nil).AssertRedirect("/feature-requests")
	client.AssertDatabaseCount("feature_request_votes", 1)

	asBen.Delete(votePath).AssertRedirect("/feature-requests")
	client.AssertDatabaseMissing("feature_request_votes", db.Values{"user_id": ben.ID})
}
