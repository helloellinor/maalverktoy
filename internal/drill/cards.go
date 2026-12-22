// Package drill is vendored from gehoer/internal/drill (commit
// c2e77f9, ~/gehoer, owned by other sessions; never changed from
// here).
//
// Only the parts that are not about music are kept: the cards with
// FSRS, keyed by a plain string id, and the Progress (stars, XP, day
// streak with repair, daily goal). gehoer saves both as they stand; here
// they are replayed from a log (log.go, state.go), so that a phone and a
// server can both be used. FSRS itself is the vendored copy of
// go-fsrs v4 in internal/fsrs, as v4 asks for Go 1.26 and heim has
// 1.24.
//
// Identifiers and comments stay in English, as in gehoer.
package drill

import (
	"slices"
	"strings"
	"time"
)

// Due is the usable cards that are due, the one that has waited longest
// first; ties go by id. Cards of a kind we do not know are passed over.
func (s *State) Due(now time.Time, usable func(Event) bool) []string {
	var ids []string
	for id, card := range s.Cards {
		if c := s.Info[id]; !card.Due.After(now) && c.Known() &&
			usable(c) {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, func(a, b string) int {
		if c := s.Cards[a].Due.Compare(s.Cards[b].Due); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	return ids
}

// Soonest returns the earliest due time of the usable cards.
func (s *State) Soonest(usable func(Event) bool) (time.Time, bool) {
	var soonest time.Time
	for id, card := range s.Cards {
		if c := s.Info[id]; c.Known() && usable(c) &&
			(soonest.IsZero() || card.Due.Before(soonest)) {
			soonest = card.Due
		}
	}
	return soonest, !soonest.IsZero()
}

// InWords says how long it is until t, in Nynorsk.
func InWords(t time.Time) string {
	d := t.Sub(Now())
	switch {
	case d < 90*time.Second:
		return "om 1 minutt"
	case d < 90*time.Minute:
		return fmtInt("om %d minutt", int(d.Minutes()+0.5))
	case d < 36*time.Hour:
		if h := int(d.Hours() + 0.5); h > 1 {
			return fmtInt("om %d timar", h)
		}
		return "om 1 time"
	default:
		return fmtInt("om %d dagar", int(d.Hours()/24+0.5))
	}
}
