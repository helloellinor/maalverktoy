package drill

import (
	"testing"
	"time"
)

// The last one by time counts, whatever order they came in.
func TestReadReplay(t *testing.T) {
	at := func(m int) time.Time {
		return time.Date(2026, 12, 21, 8, m, 0, 0, time.UTC)
	}
	l := OpenLog(t.TempDir())
	ok := func(Event) error { return nil }
	add := func(dev string, seq, min int, typ string) {
		t.Helper()
		e := Event{Dev: dev, Seq: seq, T: at(min), Type: typ,
			Book: "b", raw: []byte("{}")}
		if err := l.Merge([]Event{e}, ok); err != nil {
			t.Fatal(err)
		}
	}
	read := func() (got time.Time) {
		l.Look(func(s *State) { got = s.Read["b"] })
		return got
	}
	add("phone", 1, 10, ReadSet)
	add("web", 1, 5, ReadClear) // made before, sent after
	if !read().Equal(at(10)) {
		t.Errorf("read %v", read())
	}
	add("web", 2, 20, ReadClear)
	if !read().IsZero() {
		t.Error("still read")
	}
	if !(Event{Type: ReadSet}).Known() {
		t.Error("read.set is not known")
	}
	if _, err := check(Event{Type: ReadClear}); err == nil {
		t.Error("read.clear without a book is let in")
	}
}
