// Package themes knows the looks the website can wear, which are the app's own
// themes, and which one a visitor picked.
package themes

import (
	"context"

	"go.laravel.com/web"
)

const CookieName = "theme"

type Theme struct {
	Slug   string
	Name   string
	Ground string
}

// All has two grounds for Blood, on black and on paper. The first theme is the
// one a new visitor sees.
var All = []Theme{
	{Slug: "blood", Name: "Blood", Ground: "On black"},
	{Slug: "blood-paper", Name: "Blood", Ground: "On paper"},
	{Slug: "git", Name: "Git"},
	{Slug: "cutout", Name: "Cutout"},
	{Slug: "paper", Name: "Paper"},
	{Slug: "sage", Name: "Sage"},
	{Slug: "harbour", Name: "Harbour"},
	{Slug: "lilac", Name: "Lilac"},
}

type pickedKey struct{}

func Find(slug string) (Theme, bool) {
	for _, theme := range All {
		if theme.Slug == slug {
			return theme, true
		}
	}
	return Theme{}, false
}

// ReadPicked lets Current find the theme the visitor's cookie names.
func ReadPicked(r *web.Request, next web.Next) *web.Response {
	if cookie, err := r.Cookie(CookieName); err == nil {
		if theme, found := Find(cookie.Value); found {
			r = r.WithContext(context.WithValue(r.Context(), pickedKey{}, theme))
		}
	}
	return next(r)
}

func Current(ctx context.Context) Theme {
	if theme, picked := ctx.Value(pickedKey{}).(Theme); picked {
		return theme
	}
	return All[0]
}
