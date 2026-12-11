package core

// "Re:" and "Fwd:" in subjects. RFC 5322 (3.6.5) lets a reply's subject start
// with one "Re: " before the original's; threads are joined by In-Reply-To and
// References, and Gmail also wants the subjects to match once such prefixes
// are set aside. So a reply gets exactly one "Re: ", whatever prefixes other
// apps stacked up ("R: RE: Re[2]:"), and the screens show subjects without them.

import (
	"slices"
	"strings"
	"unicode"
)

// replyPrefixes in the languages mail apps write them in: Re (English and
// most), R and Rif (Italian), AW and Antw (German, Dutch), SV (Nordic),
// VS (Finnish), Odp (Polish), RES (Portuguese), Ref.
var replyPrefixes = []string{"re", "r", "rif", "ri", "aw", "antw", "sv", "vs", "odp", "res", "ref"}

// forwardPrefixes: Fwd and Fw (English), I (Italian, "Inoltrato"), WG
// (German), TR (French), RV and Enc (Spanish, Portuguese), Doorst (Dutch).
var forwardPrefixes = []string{"fwd", "fw", "i", "wg", "tr", "rv", "enc", "doorst"}

// replySubject is one "Re: " before the original's subject without its reply
// prefixes. A forward's "Fwd:" stays, so "Fwd: Plan" becomes "Re: Fwd: Plan".
func replySubject(original string) string {
	return "Re: " + withoutPrefixes(original, replyPrefixes)
}

// forwardSubject is one "Fwd: " before the original's.
func forwardSubject(original string) string {
	return "Fwd: " + withoutPrefixes(original, forwardPrefixes)
}

// shownSubject is the subject as the screens show it: without the replies'
// "Re:", which only repeats what the conversation already says.
func shownSubject(subject string) string {
	return withoutPrefixes(subject, replyPrefixes)
}

// baseSubject is without any reply or forward prefix, for file names.
func baseSubject(subject string) string {
	rest := strings.TrimSpace(subject)
	for {
		shorter := withoutPrefixes(withoutPrefixes(rest, replyPrefixes), forwardPrefixes)
		if shorter == rest {
			return rest
		}
		rest = shorter
	}
}

// withoutPrefixes takes off every leading prefix, each written in any case,
// with a count ("Re[2]:", "Re(3):") or a space before the colon.
func withoutPrefixes(subject string, prefixes []string) string {
	rest := strings.TrimSpace(subject)
	for {
		after, found := afterPrefix(rest, prefixes)
		if !found {
			return rest
		}
		rest = strings.TrimLeftFunc(after, unicode.IsSpace)
	}
}

func afterPrefix(subject string, prefixes []string) (string, bool) {
	wordEnd := strings.IndexFunc(subject, func(character rune) bool { return !unicode.IsLetter(character) })
	if wordEnd < 0 || !slices.Contains(prefixes, strings.ToLower(subject[:wordEnd])) {
		return "", false
	}
	rest := subject[wordEnd:]
	for _, pair := range [][2]string{{"[", "]"}, {"(", ")"}} {
		inside, found := strings.CutPrefix(rest, pair[0])
		if !found {
			continue
		}
		count, after, found := strings.Cut(inside, pair[1])
		if found && count != "" && strings.Trim(count, "0123456789") == "" {
			rest = after
		}
	}
	rest = strings.TrimLeft(rest, " ")
	if after, found := strings.CutPrefix(rest, ":"); found {
		return after, true
	}
	return strings.CutPrefix(rest, "：")
}
