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
	Marks    map[string]Mark
	Editions map[string]time.Time // when each book was last chosen
	Read     map[string]time.Time // when each read book was marked

	Bookmarks map[Spot]Event // the last bookmark.set of each

	// made is when each mark was first set. It outlives the mark: a mark
	// that is deleted and brought back with undo is as old as it was.
	made map[string]time.Time
	// sorted is the last kind, done and line of each mark; it outlives the mark
	// in the same way.
	sorted    map[string]sorting
	scheduler *fsrs.FSRS
}

type sorting struct {
	kind string
	done *bool
	n    int
}

// isSorted: the reader has given the mark a kind that is known here.
func (s sorting) isSorted() bool {
	for _, k := range lineKinds {
		if s.kind == k {
			return true
		}
	}
	return false
}

// Spot is what names a bookmark: the place as it was when it was set.
type Spot struct {
	Book, Block string
	From        int
}

// Mark is some words a reader has marked: the last mark.set, and the note
// that hangs on it.
type Mark struct {
	Event
	Note string
	Made time.Time // the first mark.set
}

// Off tells whether the reader has taken the mark off its list.
func (m Mark) Off() bool { return m.Done != nil && *m.Done }

// NewState is the state of an empty log.
func NewState() *State {
	return &State{Info: map[string]Event{},
		Cards:     map[string]fsrs.Card{},
		Places:    map[string]Event{},
		Marks:     map[string]Mark{},
		Editions:  map[string]time.Time{},
		Read:      map[string]time.Time{},
		Bookmarks: map[Spot]Event{},
		made:      map[string]time.Time{},
		sorted:    map[string]sorting{},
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
	case EditionSet:
		s.Editions[e.Book] = e.T
	case MarkSet:
		if e.Mark != "" && e.Book != "" && e.Block != "" {
			if _, ok := s.made[e.Mark]; !ok {
				s.made[e.Mark] = e.T
			}
			// The phone may write a mark.set without these two. The
			// line says the kind, so a new line on a sorted mark is
			// a new kind, and the mark is on its list again.
			was := s.sorted[e.Mark]
			if e.Kind == "" {
				e.Kind = was.kind
				line := lineKinds[e.N]
				if e.N != was.n && line != "" && was.isSorted() {
					e.Kind = line
					if e.Done == nil && was.done != nil {
						e.Done = new(bool)
					}
				}
			}
			if e.Done == nil {
				e.Done = was.done
			}
			s.sorted[e.Mark] = sorting{e.Kind, e.Done, e.N}
			s.Marks[e.Mark] = Mark{e, s.Marks[e.Mark].Note,
				s.made[e.Mark]}
		}
	case ReadSet:
		s.Read[e.Book] = e.T
	case ReadClear:
		delete(s.Read, e.Book)
	case BookmarkSet:
		if e.Book != "" && e.Block != "" && e.From >= 0 {
			s.Bookmarks[Spot{e.Book, e.Block, e.From}] = e
		}
	case BookmarkDelete:
		delete(s.Bookmarks, Spot{e.Book, e.Block, e.From})
	case MarkDelete:
		delete(s.Marks, e.Mark)
	case NoteSet:
		if m, ok := s.Marks[e.Mark]; ok {
			m.Note = e.Text
			s.Marks[e.Mark] = m
		}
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
