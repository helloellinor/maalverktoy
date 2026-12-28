package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// historyBooks hev ei ordbok med «gvelv» i tvo ordklassor. more vert lagt
// til i svaret paa /soga, og wait er kor lenge det dryger.
func historyBooks(t *testing.T, more string,
	wait time.Duration) (*Bibliotek, *atomic.Int32) {
	t.Helper()
	var asked atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		switch r.URL.Path {
		case "/tyding":
			io.WriteString(w, `{"kjelder":[{"kjelde":"naob","uppslag":[`+
				`{"lemma":"gvelv","klassa":"namnord","tydingar":`+
				`["ein","to","tre","fire"]}]}]}`)
		case "/soga":
			asked.Add(1)
			time.Sleep(wait)
			io.WriteString(w, `{"ord":"gvelv","upphav":[{"klassa":`+
				`"namnord · hankjøn","rot":{"maal":"norrønt",`+
				`"ord":"gvelfr","eldre":[{"maal":"urgermansk",`+
				`"ord":"*gwelbaz","berre_wiktionary":true}]},`+
				`"linor":[{"maal":"nynorsk","kjelda":"x",`+
				`"tekst":"av norrønt gvelfr ‘tak’"}]}],`+
				`"matriser":[{"klassa":"namnord · hankjøn",`+
				`"kolonnor":[{"maal":"landsmål"},{"maal":"nynorsk"}],`+
				`"radar":[`+
				`{"namn":"eintal ubunde","bolk":"bøygning","ruter":`+
				`[{},{"tekst":"gvelv"}]},`+
				`{"namn":"eintal bunde","bolk":"bøygning","ruter":`+
				`[{},{"tekst":"gvelven"}]},`+
				`{"namn":"fleirtal ubunde","bolk":"bøygning","ruter":`+
				`[{},{"tekst":"gvelvar"}]}]}]`+more+`}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
		minne: &uppslagsminne{ord: map[string]Ordside{}}}, &asked
}

const gvelvHistory = `"origins":[{"class":"namnord","gender":"hankjøn",` +
	`"word":"gvelv","chain":[{"lang":"norrønt","word":"gvelfr",` +
	`"sense":"‘tak’","time":"800–1350"},{"lang":"urgermansk",` +
	`"word":"*gwelbaz","time":"ca. 500 f.Kr.–200","weak":true}],` +
	`"notes":[{"source":"x","text":"av norrønt gvelfr ‘tak’"}]}],` +
	`"endings":[{"class":"namnord","gender":"hankjøn",` +
	`"lang":"nynorsk","text":"-en, -ar",` +
	`"forms":["gvelv","gvelven","gvelvar"]}]`

func TestHistoryForThePhone(t *testing.T) {
	b, asked := historyBooks(t, "", 0)
	ask := `{"book":"peer","lang":"nn","form":"gvelv"}`
	for range 2 {
		r, l := askWhole(t, b, ask)
		if e := l.Endings[0]; e.Chosen == nil || e.Chosen.Text != e.Text {
			t.Errorf("one way only: %+v", e)
		}
		l.Endings[0].Chosen = nil // not in lookup.jsonl
		raatt, _ := json.Marshal(l)
		if r.StatusCode != 200 || r.Header.Get("X-Late") != "" ||
			!strings.Contains(string(raatt), gvelvHistory) {
			t.Errorf("%d %s", r.StatusCode, raatt)
		}
		if e := l.Entries[0]; e.Count != 4 || len(e.Senses) != 4 {
			t.Errorf("count: %+v", e)
		}
	}
	if n := asked.Load(); n != 1 {
		t.Errorf("asked for the origin %d times", n)
	}
	line := string(b.uppslagi([]ordform{{"nn", "gvelv"}}))
	if !strings.Contains(line, gvelvHistory) {
		t.Errorf("lookup.jsonl: %s", line)
	}
	// a new answer about the meanings does not take the origin away
	s, _ := b.minne.hent("nn|gvelv")
	s.History = nil
	b.minne.legg("nn|gvelv", s)
	if s, _ = b.minne.hent("nn|gvelv"); s.History == nil {
		t.Error("the origin is gone")
	}
}

// A dictionary missing: what there is comes now, and is asked for again.
func TestHistoryLate(t *testing.T) {
	b, asked := historyBooks(t, `,"late":["wiktionary"]`, 0)
	ask := `{"lang":"nn","form":"gvelv"}`
	for i := range 2 {
		r, l := askWord(t, b, ask)
		if r.Header.Get("X-Late") != "1" || len(l.Origins) != 1 {
			t.Errorf("%d: %v %+v", i, r.Header, l)
		}
		b.sogaminne.ord = nil // a minute later
	}
	if n := asked.Load(); n != 2 {
		t.Errorf("asked %d times", n)
	}
	b.minne.addHistory("nn|gvelv", &wordHistory{Late: true})
	if s, _ := b.minne.hent("nn|gvelv"); len(s.History.Origins) != 1 {
		t.Error("a poorer answer took the place of a better")
	}
}

// «min» is under «jeg» in Danish. A Nynorsk book has no use for a table
// with only that.
func TestDanishPronounsInDanishBooksOnly(t *testing.T) {
	var svar sogaSvar
	err := json.Unmarshal([]byte(`{"ord":"gvin","upphav":[{"klassa":
		"pronomen","rot":{"maal":"norrønt","ord":"gvinn"}}],
		"matriser":[{"klassa":"pronomen","kolonnor":[{"maal":"nynorsk"},
		{"maal":"dansk"}],"radar":[
		{"bolk":"bøygning","namn":"nominativ","ruter":[{"tekst":""},
		{"tekst":"gveg"}]},
		{"bolk":"bøygning","namn":"akkusativ","ruter":[{"tekst":""},
		{"tekst":"gvig"}]},
		{"bolk":"tyding","namn":"tyding","ruter":[{"tekst":"ein"},
		{"tekst":"to"}]}]}]}`), &svar)
	if err != nil {
		t.Fatal(err)
	}
	for dict, want := range map[string]string{"nn": "gvin", "aasen": "gvin",
		"nb": "gvin", "ibsen": "gveg"} {
		s := byggSoga(svar.forBook(dict))
		if s.Upphav[0].Ord != want ||
			(len(s.Boygning) == 1) != (dict == "ibsen") {
			t.Errorf("%s: %+v", dict, s)
		}
	}
}

// The origin is asked for again when the rules are new. Does a dictionary
// refuse then, the reader keeps what was known.
func TestRefusedHistoryKeepsTheOld(t *testing.T) {
	b, _ := historyBooks(t, `,"late":["wiktionary"]`, 0)
	ask := `{"lang":"nn","form":"gvelv"}`
	askWord(t, b, ask)
	b.sogaminne.Lock()
	b.sogaminne.ord = nil
	b.sogaminne.Unlock()
	s, _ := b.minne.hent("nn|gvelv")
	old := *s.History
	old.Late, old.Edition = false, historyEdition-1
	old.Origins = append(old.Origins, lineOrigin{Class: "gjerningord"})
	s.History = &old
	b.minne.Lock() // the first look-up may still be running
	b.minne.ord["nn|gvelv"] = s
	b.minne.Unlock()
	r, l := askWord(t, b, ask)
	if len(l.Origins) != 2 || !l.Late || r.Header.Get("X-Late") != "1" {
		t.Errorf("%v %+v", r.Header, l)
	}
}

// The library sends every way to write a form, beside the usual one.
func TestAlternativesInTheAnswer(t *testing.T) {
	var svar sogaSvar
	if err := json.Unmarshal([]byte(`{"ord":"gvest","matriser":[
		{"klassa":"namnord","kolonnor":[{"maal":"nynorsk"}],"radar":[
		{"namn":"eintal ubunde","bolk":"bøygning","ruter":[
			{"tekst":"gvest"}]},
		{"namn":"eintal bunde","bolk":"bøygning","ruter":[
			{"tekst":"gvesten"}]},
		{"namn":"fleirtal ubunde","bolk":"bøygning","ruter":[
			{"tekst":"gvester · gvestar · gvester"}]}]},
		{"klassa":"kjenneord","kolonnor":[{"maal":"nynorsk"}],"radar":[
		{"namn":"positiv","bolk":"bøygning","ruter":[
			{"tekst":"gvest"}]},
		{"namn":"komparativ","bolk":"bøygning","ruter":[
			{"tekst":"gvestare"}]}]}]}`), &svar); err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(historyOf(byggSoga(svar)).Endings)
	want := `[{"class":"namnord","lang":"nynorsk",` +
		`"text":"-en, -er/-ar","forms":["gvest","gvesten","gvester"],` +
		`"alt":[[],[],["gvestar"]]},` +
		`{"class":"kjenneord","lang":"nynorsk","text":"-are",` +
		`"forms":["gvest","gvestare"]}]`
	if string(got) != want {
		t.Errorf("%s\nwant %s", got, want)
	}
}

// Edition 2 is new for Danish pronouns only, 3 for words that have
// endings, 4 for those with several ways to inflect them, and 5 for those
// that have an origin. The rest is not asked again.
func TestLiftHistory(t *testing.T) {
	dir := t.TempDir()
	word := func(class string, edition int) Ordside {
		return Ordside{Utg: ordutgaave, Heads: map[string]danishHead{
			class: {Danish: "gvin"}},
			History: &wordHistory{Edition: edition}}
	}
	noun := func(alt [][]string) *wordHistory {
		return &wordHistory{Edition: 3, Endings: []lineEnding{{
			Class: "namnord", Text: "-en", Alt: alt,
			Forms: []string{"gvest", "gvesten"}}}}
	}
	raatt, _ := json.Marshal(map[string]Ordside{
		"nn|gvist": {Utg: ordutgaave, History: noun(nil)},
		"nn|gvost": {Utg: ordutgaave, History: &wordHistory{Edition: 4,
			Origins: []lineOrigin{{Class: "namnord", Word: "gvost"}}}},
		"nn|gvust": {Utg: ordutgaave,
			History: noun([][]string{{}, {"gvesta"}})},
		"ibsen|gvin": word("pronomen", 1),
		"ibsen|gver": word("determinativ", 1),
		"ibsen|gvus": word("namnord", 1),
		"ibsen|gvas": word("namnord", 0),
		"nn|gvelv": {Utg: ordutgaave,
			History: &wordHistory{Edition: 1}},
		"nn|gvest": {Utg: ordutgaave, History: &wordHistory{Edition: 2,
			Endings: []lineEnding{{Class: "namnord", Text: "-en",
				Forms: []string{"gvest", "gvesten"}}}}},
	})
	os.WriteFile(filepath.Join(dir, "uppslag.json"), raatt, 0o644)
	m := lesMinne(dir)
	for key, want := range map[string]bool{"ibsen|gvin": false,
		"ibsen|gver": false, "ibsen|gvus": true, "ibsen|gvas": false,
		"nn|gvelv": true, "nn|gvest": false,
		"nn|gvist": true, "nn|gvust": false, "nn|gvost": false} {
		if s, _ := m.hent(key); s.History.whole() != want {
			t.Errorf("%s: %+v", key, s.History)
		}
	}
}

func TestLineSaysWhenItIsLate(t *testing.T) {
	f := ordform{"nn", "gvelv"}
	for _, c := range []struct {
		s    Ordside
		late bool
	}{
		{Ordside{Utg: ordutgaave}, false},
		{Ordside{Utg: ordutgaave, History: historyOf(Soga{})}, false},
		{Ordside{Utg: ordutgaave, History: &wordHistory{}}, true},
		{Ordside{Utg: ordutgaave, Late: true}, true},
		{Ordside{Utg: ordutgaave, History: &wordHistory{Late: true}},
			true},
		{Ordside{Utg: ordutgaave - 1}, true},
	} {
		raatt, _ := json.Marshal(f.line(c.s))
		if strings.Contains(string(raatt), `"late":true`) != c.late {
			t.Errorf("%+v: %s", c.s, raatt)
		}
	}
}

// The meaning does not wait long for the origin, which is kept when it
// comes.
func TestHistorySlow(t *testing.T) {
	b, _ := historyBooks(t, "", 200*time.Millisecond)
	r, l := askWord(t, b, `{"lang":"nn","form":"gvelv"}`)
	if r.StatusCode != 200 || r.Header.Get("X-Late") != "1" ||
		len(l.Entries) != 1 || l.Origins != nil {
		t.Errorf("%v %+v", r.Header, l)
	}
	for range 100 {
		if s, _ := b.minne.hent("nn|gvelv"); s.History != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Error("the origin was not kept")
}

// A class with a base word of its own is asked for by that word.
func TestFormsByTheBaseWord(t *testing.T) {
	var asked sync.Map
	table := func(class, one, two string) string {
		return `{"klassa":"` + class + `","kolonnor":[{"maal":"nynorsk"}],` +
			`"radar":[{"bolk":"bøygning","namn":"nominativ","ruter":` +
			`[{"tekst":"` + one + `"}]},{"bolk":"bøygning","namn":` +
			`"akkusativ","ruter":[{"tekst":"` + two + `"}]}]}`
	}
	origin := func(class, word string) string {
		return `{"klassa":"` + class + `","rot":{"maal":"norrønt","ord":"` +
			word + `"}}`
	}
	stories := map[string]string{
		"mig": `"upphav":[` + origin("pronomen", "mik") + `],"matriser":[` +
			table("gjerningord", "mige", "meig") + `]`,
		"meg": `"upphav":[` + origin("pronomen", "ek") + `,` +
			origin("namnord", "feil") + `],"matriser":[` +
			table("pronomen", "eg", "meg") + `,` +
			table("gjerningord", "feil", "feil") + `]`,
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		word := r.URL.Query().Get("ord")
		asked.Store(word, true)
		io.WriteString(w, `{"ord":"`+word+`",`+stories[word]+`}`)
	}))
	t.Cleanup(s.Close)
	b := &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
		minne: &uppslagsminne{ord: map[string]Ordside{}}}
	side := Ordside{Ord: "mig", Kjelder: []Ordkjelda{{Kjelde: "naob",
		Uppslag: []Uppslag{
			{Lemma: "meg", Klassa: "pronomen", Tydingar: []string{"x"}},
			{Lemma: "mig", Klassa: "gjerningord", Tydingar: []string{"y"}},
		}}}}
	x, ok := b.sogaOf(t.Context(), side, "ibsen", false)
	h := historyOf(x)
	var got []string
	for _, o := range h.Origins {
		got = append(got, o.Class+" "+o.Chain[0].Word)
	}
	for _, e := range h.Endings {
		got = append(got, e.Class+" "+strings.Join(e.Forms, " "))
	}
	if s := strings.Join(got, "; "); !ok || s != "pronomen mik; "+
		"gjerningord mige meig; pronomen eg meg" {
		t.Errorf("%v %q", ok, s)
	}
	// When the main answer is about another word than the one in the book,
	// what it says about this class does not hold, even with nothing better.
	x = Soga{Upphav: []SogaUpphav{{Klassa: "namnord · hankjøn"}},
		Boygning: []SogaTabell{{Klassa: "namnord"}, {Klassa: "pronomen"}}}
	y := x.withClasses([]classStory{{class: "namnord", ok: true,
		other: true}})
	if len(y.Upphav) != 0 || len(y.Boygning) != 1 || len(x.Boygning) != 2 {
		t.Errorf("%+v\n%+v", y, x)
	}
}

// In the Danish books the lookup knows the origin of each class already.
func TestOriginsOfADanishWord(t *testing.T) {
	l := ordform{"ibsen", "snig"}.line(Ordside{Ord: "snig",
		Chains: map[string][]Kjedeledd{
			"namnord":     {{"norrønt", "sník", "fals"}},
			"gjerningord": {{"norrønt", "sníkja", ""}},
			"biord":       nil}})
	raatt, _ := json.Marshal(l.Origins)
	if string(raatt) != `[{"class":"gjerningord","chain":[{"lang":`+
		`"norrønt","word":"sníkja","time":"800–1350"}]},{"class":`+
		`"namnord","chain":[{"lang":"norrønt","word":"sník",`+
		`"sense":"fals","time":"800–1350"}]}]` {
		t.Errorf("%s", raatt)
	}
}

// Soga er um det vanlegaste ordet. Dei andre klassone held sitt upphav.
func TestOriginsOfTheOtherClasses(t *testing.T) {
	s := Ordside{History: &wordHistory{Origins: []lineOrigin{
		{Class: "gjerningord", Word: "å gvelve"}}},
		Chains: map[string][]Kjedeledd{
			"gjerningord": {{"norrønt", "gvelfa", ""}},
			"namnord":     {{"norrønt", "gvelfr", ""}}}}
	o := s.origins()
	if len(o) != 2 || o[0].Word != "å gvelve" || o[1].Class != "namnord" ||
		o[1].Chain[0].Word != "gvelfr" || len(s.History.Origins) != 1 {
		t.Errorf("%+v", o)
	}
}

// «vor, vort, vore» stend under fana ordet hev i boki, òg naar det er
// pronomen. Hev ordet ei fane for determinativ, stend dei berre der.
func TestDanishPossessiveForms(t *testing.T) {
	table := SogaTabell{Klassa: "determinativ", Spaltor: []string{"dansk"}}
	for _, r := range [][2]string{{"hankjøn", "gvor"},
		{"inkjekjøn", "gvort"}, {"fleirtal", "gvore"}} {
		table.Radar = append(table.Radar, SogaRad{Namn: r[0], Vis: r[0],
			Ruter: [][]string{{r[1]}}})
	}
	story := classStory{class: "gvor", ok: true,
		soga: Soga{Boygning: []SogaTabell{table}}}
	for want, stories := range map[string]map[string]classStory{
		"pronomen":     {"pronomen": story},
		"determinativ": {"pronomen": story, "determinativ": story},
	} {
		b := Soga{}.withDanish(stories).Boygning
		if len(b) != 1 || b[0].Klassa != want ||
			!slices.Equal(b[0].Former, []string{"gvor", "gvort", "gvore"}) {
			t.Errorf("%s: %+v", want, b)
		}
	}
}
