package featurerequestvotes

import (
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

func Store(r *web.Request) *web.Response {
	request, err := model.FromRoute[models.FeatureRequest](r, "featureRequest")
	if err != nil {
		return web.Fail(err)
	}
	vote := db.Values{"feature_request_id": request.ID, "user_id": models.CurrentUser(r).ID}
	if _, _, err := model.FirstOrCreate[models.FeatureRequestVote](r, vote, nil); err != nil {
		return web.Fail(err)
	}
	return web.Back()
}

func Destroy(r *web.Request) *web.Response {
	_, err := model.Query[models.FeatureRequestVote]().
		WhereEq("feature_request_id", r.PathValue("featureRequest")).
		WhereEq("user_id", models.CurrentUser(r).ID).
		Delete(r)
	if err != nil {
		return web.Fail(err)
	}
	return web.Back()
}
