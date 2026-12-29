package drill

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func markLine(seq int, rest string) string {
	return fmt.Sprintf(`{"dev":"phone","seq":%d,`+
		`"t":"2026-03-01T08:00:%02d+01:00",%s}`, seq, seq, rest)
}

func TestMarks(t *testing.T) {
	set := `"type":"mark.set","mark":"m-1","book":"x","block":"a1.b2",` +
		`"from":3,"to":9,"text":"stend her","n":`
	var events []Event
	add := func(rest string) {
		t.Helper()
		e, err := ParseEvent([]byte(markLine(len(events)+1, rest)))
		if err != nil {
			t.Fatal(err)
		}
		events = append(events, e)
	}
	s := NewState()
	replay := func() Mark {
		s = NewState()
		for _, e := range events {
			s.Apply(e)
		}
		return s.Marks["m-1"]
	}
	add(set + "1")
	add(`"type":"note.set","mark":"m-1","text":"ei note"`)
	add(set + "3")
	if m := replay(); m.N != 3 || m.Note != "ei note" || m.From != 3 ||
		m.To != 9 || m.Text != "stend her" ||
		!m.Made.Equal(events[0].T) || !m.T.Equal(events[2].T) {
		t.Errorf("changed: %+v", m)
	}
	add(`"type":"note.set","mark":"m-1"`)
	if m := replay(); m.Note != "" || m.N != 3 {
		t.Errorf("note taken away: %+v", m)
	}
	add(`"type":"mark.delete","mark":"m-1"`)
	add(`"type":"note.set","mark":"m-1","text":"for seint"`)
	if replay(); len(s.Marks) != 0 {
		t.Errorf("deleted: %+v", s.Marks)
	}
	add(set + "2")
	if m := replay(); m.N != 2 || m.Note != "" ||
		!m.Made.Equal(events[0].T) {
		t.Errorf("set again: %+v", m)
	}
}

// Marks were stored before there was a format for them. Such a line must
// never close the log, whatever is in it.
func TestOddMarksAreKept(t *testing.T) {
	dir := t.TempDir()
	odd := markLine(1, `"type":"mark.set","mark":7,"from":"her",`+
		`"x":[1,2]`) + "\n" +
		markLine(2, `"type":"note.set","text":{"a":1}`) + "\n"
	err := os.WriteFile(filepath.Join(dir, LogFile), []byte(odd), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	l := OpenLog(dir)
	if l.Broken() != nil {
		t.Fatal(l.Broken())
	}
	if s := state(l); len(s.Marks) != 0 {
		t.Errorf("%+v", s.Marks)
	}
	if got := l.Since(nil); len(got) != 2 ||
		string(got[0])+"\n"+string(got[1])+"\n" != odd {
		t.Errorf("changed: %s", got)
	}
	bad := markLine(1, `"type":"mark.set","mark":"m-1"`)
	if _, err := ParseEvent([]byte(bad[:len(bad)-1])); err == nil {
		t.Error("half a line was taken")
	}
}

func TestPassageCard(t *testing.T) {
	l := OpenLog(t.TempDir())
	id := "passage:x:m-1"
	if err := l.Add(Event{T: start, Type: CardAdd, Card: id,
		Kind: Passage, Book: "x", Mark: "m-1", Form: "stend her",
		Text: "ei ku stend her", N: 6, Answer: "yes"},
		Event{T: start.Add(time.Minute), Type: Answer, Card: id,
			Choices: []string{"yes", "no"},
			Chose:   "yes"}); err != nil {
		t.Fatal(err)
	}
	if s := state(l); s.Progress.Stars != 1 || s.Cards[id].Reps != 1 {
		t.Errorf("%+v", s.Progress)
	}
}

func TestBookmarks(t *testing.T) {
	s := NewState()
	seq := 0
	apply := func(rest string) {
		t.Helper()
		seq++
		e, err := ParseEvent([]byte(markLine(seq, rest)))
		if err != nil {
			t.Fatal(err)
		}
		s.Apply(e)
	}
	apply(`"type":"bookmark.set","book":"x","part":"a1","block":"a1.b2",` +
		`"from":31,"text":"Ho rekna bylgjene"`)
	apply(`"type":"bookmark.set","book":"x","part":"a1","block":"a1.b2",` +
		`"text":"Fyrste lina"`)
	apply(`"type":"bookmark.set","book":"x","part":"a1","block":"a1.b2",` +
		`"from":31,"text":"Ho rekna"`) // the same one again
	if b := s.Bookmarks[Spot{"x", "a1.b2", 31}]; len(s.Bookmarks) != 2 ||
		b.Text != "Ho rekna" {
		t.Errorf("set: %+v", s.Bookmarks)
	}
	apply(`"type":"bookmark.delete","book":"y","block":"a1.b2"`)
	apply(`"type":"bookmark.delete","book":"x","block":"a1.b2","from":31`)
	if _, ok := s.Bookmarks[Spot{"x", "a1.b2", 0}]; !ok ||
		len(s.Bookmarks) != 1 {
		t.Errorf("deleted: %+v", s.Bookmarks)
	}
	// Odd ones are stored and not shown.
	apply(`"type":"bookmark.set","book":"x","text":"ingi blokk"`)
	apply(`"type":"bookmark.set","book":"x","block":"a1.b1","from":"her"`)
	apply(`"type":"bookmark.set","book":7,"block":"a1.b1"`)
	if n := len(s.Bookmarks); n > 2 || len(s.Marks) != 0 {
		t.Errorf("odd: %+v", s.Bookmarks)
	}
}
