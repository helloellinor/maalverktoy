package drill

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"math/rand"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

var update = flag.Bool("update", false, "write vectors/log.json anew")

// A step is one event and what the log says after it.
type step struct {
	Event json.RawMessage `json:"event"`
	Card  *vectorCard     `json:"state,omitempty"`
	Progress
}

type vectorCard struct {
	Due        time.Time `json:"due"`
	Stability  float64   `json:"stability"`
	Difficulty float64   `json:"difficulty"`
	Reps       uint64    `json:"reps"`
	Lapses     uint64    `json:"lapses"`
	State      int       `json:"state"` // 0 new 1 learning 2 review 3 re
}

type vector struct {
	Name  string `json:"name"`
	Steps []step `json:"steps"`
}

func run(name string, events []Event) vector {
	s, v := NewState(), vector{Name: name}
	for i, e := range events {
		e.Dev, e.Seq = "phone", i+1
		line, err := json.Marshal(e)
		if err != nil {
			panic(err)
		}
		if e, err = ParseEvent(line); err != nil {
			panic(err)
		}
		s.Apply(e)
		st := step{Event: line, Progress: s.Progress}
		if c, ok := s.Cards[e.Card]; ok {
			st.Card = &vectorCard{c.Due.UTC(), c.Stability,
				c.Difficulty, c.Reps, c.Lapses, int(c.State)}
		}
		v.Steps = append(v.Steps, st)
	}
	return v
}

// The vectors in the repo are what the code does. They are for the
// other reader, and tell here when a change moves someone's cards.
func TestVectors(t *testing.T) {
	const ku = "word:x:ku"
	after := func(gaps ...time.Duration) (ut []Event) {
		at := start
		for _, g := range gaps {
			at = at.Add(g)
			ut = append(ut, answer(ku, "ku", at))
		}
		return ut
	}
	const day = 24 * time.Hour
	add := []Event{card(ku, "ku")}
	all := []vector{run("always right", append(add, after(time.Minute,
		10*time.Minute, 3*day, 11*day, 40*day, 120*day)...))}

	r := rand.New(rand.NewSource(1))
	mixed, at := add, start
	for range 40 {
		at = at.Add(time.Duration(r.Intn(5*24*60)) * time.Minute)
		e := answer(ku, []string{"ku", " ku ", "hest"}[r.Intn(3)], at)
		e.Ms = []int{800, 10000, 10001, 25000}[r.Intn(4)]
		mixed = append(mixed, e)
	}
	all = append(all, run("mixed", mixed))

	// two missed days, and then enough to make them good
	repair := append(add, after(day, day, day)...)
	at = repair[len(repair)-1].T.Add(3 * day)
	for i := range 60 {
		repair = append(repair, answer(ku, "ku",
			at.Add(time.Duration(i)*time.Second)))
	}
	all = append(all, run("streak repaired", repair))

	west := answer(ku, "ku", time.Date(2026, 3, 2, 1, 0, 0, 0,
		time.FixedZone("", 3600)))
	home := answer(ku, "ku", time.Date(2026, 3, 1, 20, 0, 0, 0,
		time.FixedZone("", -5*3600)))
	gone := answer(ku, "hest", home.T.Add(time.Hour))
	gone.Right = true
	all = append(all, run("flying west; a card that is gone",
		append(add, west, home, Event{T: home.T, Type: CardRemove,
			Card: ku}, gone)))

	data, err := json.MarshalIndent(all, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	const path = "../../vectors/log.json"
	old, err := os.ReadFile(path)
	if err != nil && !*update {
		t.Fatal(err)
	}
	diff := differences(t, old, data)
	if len(diff) == 0 {
		return // also with -update: another machine's last decimals
	}
	if *update {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Errorf("the state after a log is not what vectors/log.json says; "+
		"-update if it was meant to change. %d differences:\n%s",
		len(diff), strings.Join(diff[:min(len(diff), 5)], "\n"))
}

// tolerance is how far stability and difficulty may be from the vectors,
// relative to the value. Processors round the last decimals differently
// (arm64 multiplies and adds in one step, amd64 in two), which gives about
// 1e-14. A 32-bit float is off by 1e-7, and must not pass. SPEC.md has the
// same number.
const tolerance = 1e-9

// differences lists where two vector files disagree. Everything but
// stability and difficulty must be equal, due dates too.
func differences(t *testing.T, old, new []byte) (ut []string) {
	t.Helper()
	read := func(data []byte) (v any) {
		if len(data) == 0 {
			return nil
		}
		if err := json.Unmarshal(data, &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	var compare func(at, key string, a, b any)
	compare = func(at, key string, a, b any) {
		switch x := a.(type) {
		case []any:
			y, ok := b.([]any)
			if !ok || len(x) != len(y) {
				break
			}
			for i := range x {
				compare(fmt.Sprintf("%s[%d]", at, i), "",
					x[i], y[i])
			}
			return
		case map[string]any:
			y, ok := b.(map[string]any)
			if !ok {
				break
			}
			for k := range x {
				compare(at+"."+k, k, x[k], y[k])
			}
			for k := range y {
				if _, ok := x[k]; !ok {
					compare(at+"."+k, k, nil, y[k])
				}
			}
			return
		case float64:
			y, ok := b.(float64)
			if ok && (key == "stability" || key == "difficulty") &&
				math.Abs(x-y) <= tolerance*math.Abs(x) {
				return
			}
		}
		if !reflect.DeepEqual(a, b) {
			ut = append(ut, fmt.Sprintf("%s: %v, now %v", at, a, b))
		}
	}
	compare("", "", read(old), read(new))
	return ut
}

func TestDifferences(t *testing.T) {
	const old = `[{"steps":[{"event":{"ms":800},"state":{` +
		`"due":"2026-03-03T07:11:00Z","stability":2.3065,` +
		`"difficulty":2.1112142357853942,"reps":2},"stars":1}]}]`
	for _, d := range []struct {
		from, to string
		want     int
	}{
		{"", "", 0},
		{"2.1112142357853942", "2.1112142357853955", 0}, // amd64
		{"2.1112142357853942", "2.111214235785", 0},
		{"2.1112142357853942", "2.1112142", 1}, // 32 bits
		{"2.3065", "2.3066", 1},
		{"2.3065", "0", 1},
		{"07:11:00Z", "07:11:01Z", 1},
		{`"reps":2`, `"reps":3`, 1},
		{`"reps":2`, `"reps":2.0000000001`, 1},
		{`,"reps":2`, "", 1},
		{`"stars":1`, `"stars":1,"xp":10`, 1},
		{`"ms":800`, `"ms":801`, 1},
		{"[{", "[{},{", 1},
	} {
		new := strings.Replace(old, d.from, d.to, 1)
		if got := differences(t, []byte(old), []byte(new)); len(got) !=
			d.want {
			t.Errorf("%q to %q: %v, want %d", d.from, d.to,
				got, d.want)
		}
	}
}
