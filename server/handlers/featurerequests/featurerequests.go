package featurerequests

import (
	"html/template"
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
	Class    string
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
	SortedByNewest bool
	SelectedStatus string
}

// Index lists every request, filtered by ?status= or ?mine=1 and sorted by
// votes, or by date with ?sort=newest.
func Index(r *web.Request) *web.Response {
	query := r.URL.Query()
	requestsQuery := model.Query[models.FeatureRequest]().WithCount("votes")
	if query.Get("sort") != "newest" {
		requestsQuery = requestsQuery.OrderByCountDesc("votes")
	}
	requests, err := requestsQuery.Latest("created_at").Get(r)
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
		SelectedStatus: query.Get("status"),
		ShowingMyVotes: query.Get("mine") == "1",
		ShowingAll:     query.Get("mine") != "1" && query.Get("status") == "",
		SortedByNewest: query.Get("sort") == "newest",
	}

	for _, status := range models.FeatureRequestStatuses {
		filter := StatusFilter{Status: status, Class: models.StatusClassOf(status), Selected: query.Get("status") == status}
		for _, request := range requests {
			if request.Status == status {
				filter.Count++
			}
		}
		page.StatusFilters = append(page.StatusFilters, filter)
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
	Areas     []string
	AreaIcons map[string]string
	Similar   SimilarRequests
}

func New(r *web.Request) *web.Response {
	return web.View("feature-requests-new", NewRequestPage{Areas: models.FeatureRequestAreas, AreaIcons: models.FeatureRequestAreaIcons})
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
	Rows  []SimilarRequest
}

type SimilarRequest struct {
	FeatureRequestRow
	HighlightedTitle template.HTML
	MatchingWords    int
	VeryClose        bool
}

// Similar finds up to three requests that share words with ?title=, so
// people vote for an existing one instead of asking again.
func Similar(r *web.Request) *web.Response {
	title := r.URL.Query().Get("title")
	words := wordsOf(title)
	requests, err := model.Query[models.FeatureRequest]().WithCount("votes").OrderByCountDesc("votes").Get(r)
	if err != nil {
		return web.Fail(err)
	}
	myVotes, err := idsOfRequestsVotedBy(r, models.CurrentUser(r))
	if err != nil {
		return web.Fail(err)
	}
	similar := SimilarRequests{Title: title}
	for _, request := range requests {
		highlighted, matches := highlightWords(request.Title, words)
		if matches == 0 {
			continue
		}
		similar.Rows = append(similar.Rows, SimilarRequest{
			FeatureRequestRow: FeatureRequestRow{FeatureRequest: request, VotedByMe: slices.Contains(myVotes, request.ID)},
			HighlightedTitle:  highlighted,
			MatchingWords:     matches,
			VeryClose:         matches == len(words),
		})
	}
	slices.SortStableFunc(similar.Rows, func(a, b SimilarRequest) int {
		return b.MatchingWords - a.MatchingWords
	})
	similar.Rows = similar.Rows[:min(3, len(similar.Rows))]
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

// highlightWords marks the words of the title that are in words, and counts
// how many of words it found.
func highlightWords(title string, words []string) (template.HTML, int) {
	var highlighted strings.Builder
	found := map[string]bool{}
	for index, word := range strings.Fields(title) {
		if index > 0 {
			highlighted.WriteString(" ")
		}
		key := strings.Trim(strings.ToLower(word), ".,:;!?’'\"()")
		if slices.Contains(words, key) {
			found[key] = true
			highlighted.WriteString("<mark>" + template.HTMLEscapeString(word) + "</mark>")
		} else {
			highlighted.WriteString(template.HTMLEscapeString(word))
		}
	}
	return template.HTML(highlighted.String()), len(found)
}

func isNotLetterOrDigit(character rune) bool {
	return !('a' <= character && character <= 'z' || '0' <= character && character <= '9' || character > 127)
}
