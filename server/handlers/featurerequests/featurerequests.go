package featurerequests

import (
	"slices"

	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
)

type FeatureRequestRow struct {
	models.FeatureRequest
	VotedByMe bool
}

type FeatureRequestForm struct {
	Title   string `json:"title"`
	Details string `json:"details"`
}

func (form *FeatureRequestForm) Rules() validation.Rules {
	return validation.For(form,
		rule.Field(&form.Title, rule.Required, rule.Max(120)),
		rule.Field(&form.Details, rule.Max(4000)),
	)
}

func Index(r *web.Request) *web.Response {
	requests, err := model.Query[models.FeatureRequest]().
		WithCount("votes").
		OrderByCountDesc("votes").
		Latest("created_at").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	myVotes, err := model.Query[models.FeatureRequestVote]().
		WhereEq("user_id", models.CurrentUser(r).ID).
		Pluck[int64](r, "feature_request_id")
	if err != nil {
		return web.Fail(err)
	}
	rows := make([]FeatureRequestRow, len(requests))
	for index, request := range requests {
		rows[index] = FeatureRequestRow{FeatureRequest: request, VotedByMe: slices.Contains(myVotes, request.ID)}
	}
	return web.View("feature-requests", rows)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[FeatureRequestForm]()
	if err != nil {
		return web.Fail(err)
	}
	request := models.FeatureRequest{UserID: models.CurrentUser(r).ID, Title: form.Title, Details: form.Details}
	if err := model.Create(r, &request); err != nil {
		return web.Fail(err)
	}
	if err := model.Create(r, &models.FeatureRequestVote{FeatureRequestID: request.ID, UserID: request.UserID}); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("feature-requests").With("status", "Thanks! Your idea is on the list.")
}
