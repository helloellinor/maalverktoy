package drill

import (
	"errors"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

var start = time.Date(2026, 3, 1, 8, 0, 0, 0,
	time.FixedZone("", 3600))

func card(id, answer string) Event {
	return Event{T: start, Type: CardAdd, Card: id, Kind: Word,
		Text: "ei ku stend her", Form: answer, Answer: answer}
}

func answer(id, chose string, at time.Time) Event {
	return Event{T: at, Type: Answer, Card: id, Chose: chose,
		Choices: []string{"ku", "hest"}, Ms: 2000}
}

func from(dev string, seq int, e Event) Event {
	line := fmt.Sprintf(`{"dev":%q,"seq":%d,"t":%q,"type":%q,`+
		`"card":%q,"kind":%q,"text":%q,"answer":%q,"chose":%q,`+
		`"ms":%d,"extra":1}`, dev, seq, e.T.Format(time.RFC3339Nano),
		e.Type, e.Card, e.Kind, e.Text, e.Answer, e.Chose, e.Ms)
	ut, err := ParseEvent([]byte(line))
	if err != nil {
		panic(err)
	}
	return ut
}

func yes(Event) error { return nil }

func state(l *Log) (ut State) {
	l.Look(func(s *State) { ut = *s })
	ut.scheduler = nil
	return ut
}

// Same lines in any order, and read back from disk: the same state.
func TestReplay(t *testing.T) {
	var all []Event
	all = append(all, from("heim", 1, card("word:x:ku", "ku")),
		from("heim", 2, card("word:x:hest", "hest")))
	seq := map[string]int{"heim": 2}
	r := rand.New(rand.NewSource(4))
	at := start
	for range 60 {
		at = at.Add(time.Duration(r.Intn(40)) * time.Hour)
		dev := []string{"heim", "phone"}[r.Intn(2)]
		seq[dev]++
		all = append(all, from(dev, seq[dev], answer(
			[]string{"word:x:ku", "word:x:hest"}[r.Intn(2)],
			[]string{"ku", "hest"}[r.Intn(2)], at)))
	}
	one := OpenLog(t.TempDir())
	if err := one.Merge(all, yes); err != nil {
		t.Fatal(err)
	}
	// the phone's all at once, afterwards
	dir := t.TempDir()
	two := OpenLog(dir)
	for _, dev := range []string{"phone", "heim"} {
		var part []Event
		for _, e := range all {
			if e.Dev == dev {
				part = append(part, e)
			}
		}
		if err := two.Merge(part, yes); err != nil {
			t.Fatal(err)
		}
	}
	a := state(one)
	if a.Progress.Stars == 0 || len(a.Cards) != 2 {
		t.Fatalf("%+v", a.Progress)
	}
	for name, l := range map[string]*Log{"order": two,
		"disk": OpenLog(dir)} {
		b := state(l)
		if a.Progress != b.Progress {
			t.Errorf("%s: %+v / %+v", name, a.Progress, b.Progress)
		}
		for id, c := range a.Cards {
			if d := b.Cards[id]; !c.Due.Equal(d.Due) ||
				c.Stability != d.Stability || c.Reps != d.Reps {
				t.Errorf("%s: %s: %+v / %+v", name, id, c, d)
			}
		}
	}
	// passed on as they came, fields unknown here with them
	lines := two.Since(map[string]int{"heim": seq["heim"]})
	if len(lines) != seq["phone"] ||
		!strings.Contains(string(lines[0]), `"extra":1`) {
		t.Errorf("%d lines: %s", len(lines), lines[0])
	}
}

func TestMergeTwiceAndGap(t *testing.T) {
	l := OpenLog(t.TempDir())
	e1 := from("phone", 1, card("word:x:ku", "ku"))
	e2 := from("phone", 2, answer("word:x:ku", "ku", start))
	e3 := from("phone", 3, answer("word:x:ku", "ku",
		start.Add(time.Hour)))
	if err := l.Merge([]Event{e1, e3}, yes); !errors.Is(err, ErrGap) {
		t.Errorf("gap: %v", err)
	}
	if n := len(l.Have()); n != 0 {
		t.Error("half was taken")
	}
	for range 2 {
		if err := l.Merge([]Event{e1, e2}, yes); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.Merge([]Event{e1, e2, e3}, yes); err != nil {
		t.Fatal(err)
	}
	if s := state(l); s.Progress.Stars != 2 {
		t.Errorf("%d stars", s.Progress.Stars)
	}
	if err := l.Add(answer("word:x:ku", "ku", start)); err != nil {
		t.Fatal(err)
	}
	own, _ := l.Device()
	if err := l.Merge([]Event{from(own, 2, answer("word:x:ku", "ku",
		start))}, yes); !errors.Is(err, ErrGap) {
		t.Error("someone else wrote as this server")
	}
}

// The card decides what is right.
func TestRightIsChecked(t *testing.T) {
	l := OpenLog(t.TempDir())
	lie := answer("word:x:ku", "hest", start)
	lie.Right = true
	if err := l.Add(card("word:x:ku", "ku"), lie); err != nil {
		t.Fatal(err)
	}
	if s := state(l); s.Progress.Stars != 0 {
		t.Error("a wrong answer gave a star")
	}
}

// What a newer reader wrote never closes the log: it is read back, kept
// as it is and passed over.
func TestUnknownIsKept(t *testing.T) {
	dir := t.TempDir()
	hum := `{"dev":"phone","seq":1,"t":"2026-03-01T08:00:00+01:00",` +
		`"type":"card.add","card":"hum:7","kind":"hum","text":[1]}`
	wave := `{"dev":"phone","seq":2,"t":"2026-03-01T08:00:00+01:00",` +
		`"type":"wave","n":"far","card":{"a":1}}`
	os.WriteFile(filepath.Join(dir, LogFile),
		[]byte(hum+"\n"+wave+"\n"), 0o600)
	l := OpenLog(dir)
	if l.Broken() != nil {
		t.Fatal(l.Broken())
	}
	all := func(Event) bool { return true }
	s := state(l)
	if _, ok := s.Soonest(all); ok || len(s.Due(Now(), all)) != 0 {
		t.Error("a card of an unknown kind is asked")
	}
	if err := l.Add(card("word:x:ku", "ku"),
		answer("word:x:ku", "ku", start)); err != nil {
		t.Fatal(err)
	}
	l = OpenLog(dir)
	if s := state(l); l.Broken() != nil || s.Progress.Stars != 1 {
		t.Errorf("%v, %d stars", l.Broken(), s.Progress.Stars)
	}
	got := l.Since(nil)
	if len(got) != 4 || string(got[0]) != hum || string(got[1]) != wave {
		t.Errorf("changed: %s", got)
	}
	bad := strings.Replace(hum, `"kind":"hum","text"`,
		`"kind":"word","text"`, 1)
	if _, err := ParseEvent([]byte(bad)); err == nil {
		t.Error("a known card with broken text was taken")
	}
}

func TestCrash(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, LogFile)
	l := OpenLog(dir)
	l.Add(card("word:x:ku", "ku"))
	whole, _ := os.ReadFile(path)
	os.WriteFile(path, append(whole, `{"dev":"s-1","se`...), 0o600)
	for range 2 { // the half line goes, and what comes after is read
		l = OpenLog(dir)
		if err := l.Add(answer("word:x:ku", "ku", start)); err != nil {
			t.Fatal(err)
		}
	}
	if s := state(OpenLog(dir)); s.Progress.Stars != 2 {
		t.Errorf("%d stars", s.Progress.Stars)
	}
	// damage in the middle: nothing is lost by writing on
	bad := append([]byte("{x}\n"), whole...)
	os.WriteFile(path, bad, 0o600)
	l = OpenLog(dir)
	if l.Broken() == nil || l.Add(card("word:x:a", "a")) == nil {
		t.Error("wrote to a log it could not read")
	}
	if now, _ := os.ReadFile(path); !reflect.DeepEqual(now, bad) {
		t.Error("the file was changed")
	}
}

// Two in the morning in Oslo is the day before in UTC. The day is the
// reader's, and flying west does not begin the day again.
func TestDays(t *testing.T) {
	oslo, ny := time.FixedZone("", 7200), time.FixedZone("", -4*3600)
	day := func(d, h int, z *time.Location) time.Time {
		return time.Date(2026, 6, d, h, 0, 0, 0, z)
	}
	s := NewState()
	s.Apply(card("word:x:ku", "ku"))
	for _, c := range []struct {
		at           time.Time
		streak, done int
	}{
		{day(1, 23, oslo), 1, 4}, {day(2, 2, oslo), 2, 4},
		{day(2, 3, oslo), 2, 5},
		{day(1, 22, ny), 2, 6}, // later, but the 1st again there
		{day(3, 9, ny), 3, 4}, {day(6, 9, ny), 1, 4},
	} {
		s.Apply(answer("word:x:ku", "ku", c.at))
		p := s.Progress
		if p.StreakDays != c.streak || p.GoalDone != c.done {
			t.Errorf("%v: %+v", c.at, p)
		}
	}
	p := s.Progress.On("2026-06-07")
	if p.GoalDone != HeadStart || p.StreakDays != 1 ||
		s.Progress.GoalDone != 4 {
		t.Errorf("%+v", p)
	}
}
