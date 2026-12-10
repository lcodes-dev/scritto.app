package core

import "testing"

func TestAReplyHasOneReHoweverManyPrefixesTheOriginalHad(t *testing.T) {
	expectEqual(t, replySubject("Dinner"), "Re: Dinner")
	expectEqual(t, replySubject("Re: Dinner"), "Re: Dinner")
	expectEqual(t, replySubject("RE: R: Re[2]: AW : Dinner"), "Re: Dinner")
	expectEqual(t, replySubject("Fwd: Dinner"), "Re: Fwd: Dinner")
	expectEqual(t, replySubject("Agenda: lunedì"), "Re: Agenda: lunedì")
	expectEqual(t, replySubject("Results"), "Re: Results")
}

func TestAForwardHasOneFwd(t *testing.T) {
	expectEqual(t, forwardSubject("Fw: I: Plan"), "Fwd: Plan")
	expectEqual(t, forwardSubject("Re: Plan"), "Fwd: Re: Plan")
}

func TestScreensShowSubjectsWithoutRe(t *testing.T) {
	expectEqual(t, shownSubject("R: Re: preventivi"), "preventivi")
	expectEqual(t, shownSubject("Re: Fwd: Plan"), "Fwd: Plan")
	expectEqual(t, shownSubject("Re:"), "")
	expectEqual(t, baseSubject("Re: Fwd: R: Plan"), "Plan")
}
