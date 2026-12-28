package featurerequests

import (
	"slices"
	"strings"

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

type StatusFilter struct {
	Status   string
	Count    int
	Selected bool
}

type FeatureRequestsPage struct {
	Rows           []FeatureRequestRow
	TotalCount     int
	StatusFilters  []StatusFilter
	MyVotesCount   int
	ShowingMyVotes bool
	ShowingAll     bool
}

// Index lists every request, filtered by ?status= or ?mine=1, with the most
// voted first.
func Index(r *web.Request) *web.Response {
	query := r.URL.Query()
	requests, err := model.Query[models.FeatureRequest]().WithCount("votes").OrderByCountDesc("votes").Latest("created_at").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	myVotes, err := idsOfRequestsVotedBy(r, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}
	page := FeatureRequestsPage{
		TotalCount:     len(requests),
		MyVotesCount:   len(myVotes),
		ShowingMyVotes: query.Get("mine") == "1",
		ShowingAll:     query.Get("mine") != "1" && query.Get("status") == "",
	}

	for _, status := range models.FeatureRequestStatuses {
		filter := StatusFilter{Status: status, Selected: query.Get("status") == status}
		for _, request := range requests {
			if request.Status == status {
				filter.Count++
			}
		}
		if filter.Count > 0 || status != "Not planned" {
			page.StatusFilters = append(page.StatusFilters, filter)
		}
	}
	for _, request := range requests {
		votedByMe := slices.Contains(myVotes, request.ID)
		if query.Get("status") != "" && request.Status != query.Get("status") || page.ShowingMyVotes && !votedByMe {
			continue
		}
		page.Rows = append(page.Rows, FeatureRequestRow{FeatureRequest: request, VotedByMe: votedByMe})
	}
	return web.View("feature-requests", page)
}

type NewRequestPage struct {
	Areas   []string
	Similar SimilarRequests
}

func New(r *web.Request) *web.Response {
	return web.View("feature-requests-new", NewRequestPage{Areas: models.FeatureRequestAreas})
}

type FeatureRequestForm struct {
	Title       string `json:"title"`
	Area        string `json:"area"`
	Description string `json:"description"`
}

func (form *FeatureRequestForm) Rules() validation.Rules {
	return validation.For(form,
		rule.Field(&form.Title, rule.Required, rule.Max(120)),
		rule.Field(&form.Area, rule.Required, rule.In(models.FeatureRequestAreas...)),
		rule.Field(&form.Description, rule.Max(2000)),
	)
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[FeatureRequestForm]()
	if err != nil {
		return web.Fail(err)
	}
	request := models.FeatureRequest{UserID: models.CurrentUser(r).ID, Title: form.Title, Area: form.Area, Details: form.Description}
	if err := model.Create(r, &request); err != nil {
		return web.Fail(err)
	}
	if err := model.Create(r, &models.FeatureRequestVote{FeatureRequestID: request.ID, UserID: request.UserID}); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("feature-requests").With("status", "Thanks! Your request is on the list, with your vote.")
}

type SimilarRequests struct {
	Title string
	Rows  []FeatureRequestRow
}

// Similar finds up to three requests that share the most words with ?title=,
// so people vote for an existing one instead of asking again.
func Similar(r *web.Request) *web.Response {
	similar := SimilarRequests{Title: r.URL.Query().Get("title")}
	words := wordsOf(similar.Title)
	requests, err := model.Query[models.FeatureRequest]().WithCount("votes").OrderByCountDesc("votes").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	myVotes, err := idsOfRequestsVotedBy(r, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}
	sharedWords := func(request models.FeatureRequest) (shared int) {
		for _, word := range wordsOf(request.Title) {
			if slices.Contains(words, word) {
				shared++
			}
		}
		return shared
	}
	requests = slices.DeleteFunc(requests, func(request models.FeatureRequest) bool { return sharedWords(request) == 0 })
	slices.SortStableFunc(requests, func(a, b models.FeatureRequest) int { return sharedWords(b) - sharedWords(a) })
	for _, request := range requests[:min(3, len(requests))] {
		similar.Rows = append(similar.Rows, FeatureRequestRow{FeatureRequest: request, VotedByMe: slices.Contains(myVotes, request.ID)})
	}
	return web.View("feature-requests-new", similar).Fragment("similar")
}

func idsOfRequestsVotedBy(r *web.Request, user *models.User) ([]int64, error) {
	return model.Query[models.FeatureRequestVote]().WhereEq("user_id", user.ID).Pluck[int64](r, "feature_request_id")
}

// wordsOf returns the lowercased words of at least three letters.
func wordsOf(text string) []string {
	var words []string
	for _, word := range strings.FieldsFunc(strings.ToLower(text), isNotLetterOrDigit) {
		if len([]rune(word)) >= 3 && !slices.Contains(words, word) {
			words = append(words, word)
		}
	}
	return words
}

func isNotLetterOrDigit(character rune) bool {
	return !('a' <= character && character <= 'z' || '0' <= character && character <= '9' || character > 127)
}
