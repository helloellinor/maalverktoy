package drill

import (
	"strings"
	"time"

	fsrs "aasen/internal/fsrs"
)

// Rating is the FSRS grade of one answer.
type Rating = fsrs.Rating

// The grades, as gehoer gives them: wrong is Again, right but slow is
// Hard, right is Good.
const (
	Again = fsrs.Again
	Hard  = fsrs.Hard
	Good  = fsrs.Good
)

// Slow is the time a right answer may take before it counts as Hard.
const Slow = 10 * time.Second

// Points is what a right answer gives.
const Points = 10

// Grade is the grade of an answer.
func Grade(right bool, ms int) Rating {
	switch {
	case !right:
		return Again
	case time.Duration(ms)*time.Millisecond > Slow:
		return Hard
	}
	return Good
}

// State is what the log says: the cards with when each is due (FSRS-6,
// 90 % wanted retention, no fuzz), and the progress.
type State struct {
	Info     map[string]Event // the card.add of each card there is
	Cards    map[string]fsrs.Card
	Progress Progress
	Places   map[string]Event // the last place in each book

	scheduler *fsrs.FSRS
}

// NewState is the state of an empty log.
func NewState() *State {
	return &State{Info: map[string]Event{},
		Cards:     map[string]fsrs.Card{},
		Places:    map[string]Event{},
		scheduler: fsrs.NewFSRS(fsrs.DefaultParam())}
}

func squeeze(s string) string { return strings.Join(strings.Fields(s), " ") }

// Right tells whether the answer is right. The card decides, not the
// device that sent it; only for a card that is gone, or that says no
// answer, is the device's word taken.
func (s *State) Right(e Event) bool {
	c, ok := s.Info[e.Card]
	if !ok || c.Answer == "" {
		return e.Right
	}
	return squeeze(e.Chose) == squeeze(c.Answer)
}

// Apply moves the state on by one event. Events come in order.
func (s *State) Apply(e Event) {
	switch e.Type {
	case CardAdd:
		if _, ok := s.Info[e.Card]; !ok {
			s.Info[e.Card] = e
			s.Cards[e.Card] = fsrs.NewCard(e.T)
		}
	case Place:
		s.Places[e.Book] = e
	case CardRemove:
		delete(s.Info, e.Card)
		delete(s.Cards, e.Card)
	case Answer:
		right := s.Right(e)
		if card, ok := s.Cards[e.Card]; ok {
			info, err := s.scheduler.Next(card, e.T,
				Grade(right, e.Ms))
			if err == nil {
				s.Cards[e.Card] = info.Card
			}
		}
		if right {
			s.Progress.CountRight(DayOf(e.T), Points)
		}
	}
}

// NextDue returns the card that has been due the longest, among those
// usable says yes to; ties go by id.
func (s *State) NextDue(now time.Time,
	usable func(Event) bool) (string, bool) {
	due := s.Due(now, usable)
	if len(due) == 0 {
		return "", false
	}
	return due[0], true
}
