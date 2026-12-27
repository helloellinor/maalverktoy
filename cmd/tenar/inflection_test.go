package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aasen/internal/inflection"
)

// choiceBooks has invented words with several ways to inflect them, one for
// each word class, as slaaupp sends them.
func choiceBooks(t *testing.T) (*Bibliotek, *http.ServeMux) {
	t.Helper()
	row := func(name string, cells ...string) string {
		var r []string
		for _, c := range cells {
			r = append(r, `{"tekst":"`+c+`"}`)
		}
		return `{"namn":"` + name + `","bolk":"bøygning","ruter":[` +
			strings.Join(r, ",") + `]}`
	}
	table := func(lemma string, forms ...string) string {
		var f []string
		for i := 0; i < len(forms); i += 2 {
			f = append(f, `"`+forms[i]+`":["`+
				strings.ReplaceAll(forms[i+1], " ", `","`)+`"]`)
		}
		return `{"lemma":"` + lemma + `","forms":{` +
			strings.Join(f, ",") + `}}`
	}
	noun := func(l, def, pl, plDef string) string {
		return table(l, "eintal ubunde", l, "eintal bunde", def,
			"fleirtal ubunde", pl, "fleirtal bunde", plDef)
	}
	matrix := func(class, cols string, rows ...string) string {
		return `{"klassa":"` + class + `","kolonnor":[` + cols +
			`],"radar":[` + strings.Join(rows, ",") + `]}`
	}
	col := func(lang string, tables ...string) string {
		return `{"maal":"` + lang + `","tables":[` +
			strings.Join(tables, ",") + `]}`
	}
	words := map[string]string{
		"fvagjest": matrix("namnord · hankjøn", col("nynorsk",
			noun("fvagjest", "fvagjesten", "fvagjestar", "fvagjestane"),
			noun("fvagjest", "fvagjesten", "fvagjester", "fvagjestene")),
			row("eintal ubunde", "fvagjest"),
			row("eintal bunde", "fvagjesten"),
			row("fleirtal ubunde", "fvagjestar · fvagjester"),
			row("fleirtal bunde", "fvagjestane · fvagjestene")),
		"gvinte": matrix("namnord · samkjøn", col("bokmål",
			noun("gvinte", "gvinten", "gvinter", "gvintene"),
			noun("gvinte", "gvinta", "gvinter", "gvintene")),
			row("eintal ubunde", "gvinte"),
			row("eintal bunde", "gvinten · gvinta"),
			row("fleirtal ubunde", "gvinter"),
			row("fleirtal bunde", "gvintene")),
		"gvuke": matrix("gjerningord", col("nynorsk",
			table("gvuke", "infinitiv", "gvuke gvuka",
				"presens", "gvuker", "preteritum", "gvukte",
				"perfektum partisipp", "gvukt"),
			table("gvuke", "infinitiv", "gvuke gvuka",
				"presens", "gvukar", "preteritum", "gvuka",
				"perfektum partisipp", "gvuka")),
			row("infinitiv", "gvuke · gvuka"),
			row("presens", "gvuker · gvukar"),
			row("preteritum", "gvukte · gvuka"),
			row("perfektum partisipp", "gvukt · gvuka")),
		"gvopen": matrix("kjenneord", col("nynorsk",
			table("gvopen", "positiv", "gvopen", "inkjekjøn", "gvopent",
				"komparativ", "gvopnare"),
			table("gvopen", "positiv", "gvopen", "inkjekjøn", "gvope",
				"komparativ", "gvopnare")),
			row("positiv", "gvopen"), row("inkjekjøn", "gvopent · gvope"),
			row("komparativ", "gvopnare")),
		"gvin": matrix("determinativ", `{"maal":"nynorsk"}`,
			row("hankjøn", "gvin"), row("hokjøn", "gvi"),
			row("inkjekjøn", "gvitt")),
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		if r.URL.Path == "/kjede" {
			io.WriteString(w, "{}")
			return
		}
		word := r.URL.Query().Get("ord")
		m, ok := words[word]
		switch {
		case !ok:
			http.NotFound(w, r)
		case r.URL.Path == "/tyding":
			class, _, _ := strings.Cut(m[len(`{"klassa":"`):], `"`)
			io.WriteString(w, `{"kjelder":[{"kjelde":"ordbokapi",`+
				`"uppslag":[{"lemma":"`+word+`","klassa":"`+class+
				`","tydingar":["ein"]}]}]}`)
		case r.URL.Path == "/soga":
			io.WriteString(w, `{"ord":"`+word+`","matriser":[`+m+`]}`)
		}
	}))
	t.Cleanup(s.Close)
	b := &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
		minne: &uppslagsminne{ord: map[string]Ordside{}}}
	b.inflections = readInflections(t.TempDir())
	mux := http.NewServeMux()
	b.apiruter(mux)
	return b, mux
}

func putInflection(mux *http.ServeMux, body string) (int, string) {
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("PUT", "/api/v1/inflection",
		strings.NewReader(body)))
	return w.Code, w.Body.String()
}

// The answer has the reader's forms, and all the others beside them.
func TestChosenInTheAnswer(t *testing.T) {
	b, mux := choiceBooks(t)
	for _, c := range []struct{ put, dict, word, text, chosen string }{
		{"", "nn", "fvagjest", "-en, -ar/-er, -ane/-ene", "-en, -er, -ene"},
		{"", "nb", "gvinte", "-en/-a, -er, -ene", "-en, -er, -ene"},
		{"", "nn", "gvuke", "-er, -te, -t", "-ar, -a, -a"},
		{"", "nn", "gvopen", "gvopnare", "gvopnare"},
		{"", "nn", "gvin", "gvi, gvitt", "gvi, gvitt"},
		{`{"nn":["ar","e-past"],"nb":["f"]}`,
			"nn", "fvagjest", "-en, -ar/-er, -ane/-ene", "-en, -ar, -ane"},
		{"", "nb", "gvinte", "-en/-a, -er, -ene", "-a, -er, -ene"},
		{"", "nn", "gvuke", "-er, -te, -t", "-er, -te, -t"},
	} {
		if c.put != "" {
			if code, body := putInflection(mux, c.put); code != 200 {
				t.Fatal(code, body)
			}
		}
		_, l := askWhole(t, b, `{"lang":"`+c.dict+`","form":"`+c.word+`"}`)
		if len(l.Endings) != 1 || l.Endings[0].Chosen == nil {
			t.Errorf("%s: %+v", c.word, l.Endings)
			continue
		}
		e := l.Endings[0]
		if e.Text != c.text || e.Chosen.Text != c.chosen ||
			e.Forms[0] != c.word || e.Chosen.Forms[0] != c.word {
			t.Errorf("%s: %q %v, chosen %+v, want %q and %q", c.word,
				e.Text, e.Forms, *e.Chosen, c.text, c.chosen)
		}
	}
	// what all readers share has the tables, and nobody's choice
	line := string(b.uppslagi([]ordform{{"nn", "fvagjest"}}))
	if strings.Contains(line, `"chosen"`) || !strings.Contains(line,
		`"tables":[{"marks":["ar"],"text":"-en, -ar, -ane","forms":[`+
			`"fvagjest","fvagjesten","fvagjestar","fvagjestane"]},`+
			`{"marks":["er","norse"],"default":true,"text":"-en, -er, -ene"`) {
		t.Errorf("lookup.jsonl: %s", line)
	}
}

// The table on the web has the chosen forms only.
func TestChosenTable(t *testing.T) {
	b, _ := choiceBooks(t)
	for _, c := range []struct{ word, dict, want string }{
		{"fvagjest", "nn", "fvagjest -en -er -ene"},
		{"gvinte", "nb", "gvinte -en -er -ene"},
		{"gvuke", "nn", "gvuka -ar -a -a"},
		{"gvopen", "nn", "gvopen gvope gvopnare"},
		{"gvin", "nn", "gvin gvi gvitt"},
	} {
		side := b.lookUpNow(t.Context(), c.word, "", c.dict, 1)
		s, ok := b.sogaOf(t.Context(), side, c.dict, false)
		if !ok || len(s.Boygning) != 1 {
			t.Errorf("%s: %v %+v", c.word, ok, s)
			continue
		}
		before, _ := json.Marshal(s)
		var got []string
		for _, r := range s.chosen(b.inflections.get()).Boygning[0].
			Paradigme()[0].Radar {
			got = append(got, strings.TrimPrefix(r.Form, "å "))
			if r.Andre != "" {
				t.Errorf("%s: also %s", c.word, r.Andre)
			}
		}
		if g := strings.Join(got, " "); g != c.want {
			t.Errorf("%s: %q, want %q", c.word, g, c.want)
		}
		if after, _ := json.Marshal(s); string(after) != string(before) {
			t.Errorf("%s: what all readers share was changed", c.word)
		}
	}
}

// The newest choice stands, wherever it was made.
func TestNewestInflection(t *testing.T) {
	_, mux := choiceBooks(t)
	now := time.Now()
	at := func(d time.Duration) string {
		return now.Add(d).UTC().Format(time.RFC3339Nano)
	}
	var o struct {
		Chosen wanted
		T      map[string]time.Time
	}
	for _, c := range []struct{ name, body, nn, nb string }{
		{"the phone, an hour ago", `{"nn":["ar"],"t":{"nn":"` +
			at(-time.Hour) + `"}}`, "ar", "usual-f"},
		{"older than that", `{"nn":["er"],"t":{"nn":"` +
			at(-2*time.Hour) + `"}}`, "ar", "usual-f"},
		{"one new and one old", `{"nn":["norse"],"nb":["m"],"t":{"nn":"` +
			at(-3*time.Hour) + `","nb":"` + at(-3*time.Hour) + `"}}`,
			"ar", "m"},
		{"the same again", `{"nn":["ar"],"t":{"nn":"` +
			at(-time.Hour) + `"}}`, "ar", "m"},
		{"the web, now", `{"nn":["er"]}`, "er", "m"},
		{"a time and no marks", `{"t":{"nn":"` + at(0) + `"}}`, "er", "m"},
		{"a clock that is ahead", `{"nb":["f"],"t":{"nb":"` +
			at(48*time.Hour) + `"}}`, "er", "f"},
		{"and then the web", `{"nb":["m"]}`, "er", "m"},
	} {
		code, body := putInflection(mux, c.body)
		o.T = nil
		if err := json.Unmarshal([]byte(body), &o); err != nil ||
			code != 200 {
			t.Fatal(c.name, code, body)
		}
		if o.Chosen["nn"][2] != c.nn || o.Chosen["nb"][0] != c.nb {
			t.Errorf("%s: %v", c.name, o.Chosen)
		}
		if _, ok := o.T["nb"]; ok != (c.nb != "usual-f") {
			t.Errorf("%s: %v", c.name, o.T)
		}
	}
	if o.T["nb"].After(time.Now()) {
		t.Error("a choice from the future")
	}
	if code, _ := putInflection(mux,
		`{"nn":["ar"],"t":{"nn":"yesterday"}}`); code != 400 {
		t.Error(code)
	}
}

func TestInflectionChoice(t *testing.T) {
	b, mux := choiceBooks(t)
	get := func() (o struct {
		Chosen, Default wanted
		Rows            map[string][]inflection.Row
	}) {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/inflection",
			nil))
		if err := json.Unmarshal(w.Body.Bytes(), &o); err != nil {
			t.Fatal(w.Code, err)
		}
		return o
	}
	marks := func(want wanted, lang string) string {
		return strings.Join(want[lang], " ")
	}
	o := get()
	if marks(o.Chosen, "nn") != marks(o.Default, "nn") ||
		len(o.Rows["nn"]) != 7 || len(o.Rows["nb"]) != 3 {
		t.Errorf("%+v", o)
	}
	for _, body := range []string{"", "null", "[]", `{"nn":"ar"}`,
		`{"nn":["` + strings.Repeat("a", 5000) + `"]}`} {
		if code, _ := putInflection(mux, body); code != 400 {
			t.Errorf("%.20s: %d", body, code)
		}
	}
	if code, _ := putInflection(mux,
		`{"nn":["ar","nonsense"],"xx":["ar"]}`); code != 200 {
		t.Error(code)
	}
	putInflection(mux, `{"nb":["m"]}`) // leaves nn as it is
	o = get()
	const nn = "f umlaut ar strong norse-past short-neuter inf-a"
	if marks(o.Chosen, "nn") != nn || marks(o.Chosen, "nb") !=
		"m et usual-def" || len(o.Chosen) != 2 {
		t.Errorf("%+v", o.Chosen)
	}
	// it is there after a restart, and another reader has their own
	again := readInflections(filepath.Dir(b.inflections.path))
	if marks(again.get(), "nn") != nn {
		t.Errorf("read again: %v", again.get())
	}
	if marks(readInflections(t.TempDir()).get(), "nn") == nn {
		t.Error("another reader got the same")
	}
	os.WriteFile(b.inflections.path, []byte("{"), 0o644)
	if marks(readInflections(filepath.Dir(b.inflections.path)).get(),
		"nn") != marks(o.Default, "nn") {
		t.Error("a broken file is not ours")
	}
}

// The languages without a choice show one form in each row too.
func TestOneFormInEveryColumn(t *testing.T) {
	s := SogaTabell{Klassa: "namnord", Spaltor: []string{"dansk", "svensk"},
		Lang: "dansk", Former: []string{"gvus", "gvusen"},
		Alt: [][]string{{}, {"gvuset"}},
		Radar: []SogaRad{
			{Namn: "eintal ubunde", Ruter: [][]string{{"gvus"}, {"gvus"}}},
			{Namn: "eintal bunde", Ruter: [][]string{
				{"gvusen", "gvuset"}, {"gvusen", "gvusan"}}}}}
	got := s.chosen((*inflections)(nil).get())
	for _, p := range got.Paradigme() {
		if len(p.Radar) != 2 || p.Radar[1].Form != "-en" ||
			p.Radar[1].Andre != "" {
			t.Errorf("%+v", p)
		}
	}
	if e := got.Endingar(); e != "-en" {
		t.Errorf("beside the word: %q", e)
	}
	if len(s.Radar[1].Ruter[0]) != 2 {
		t.Error("what all readers share was changed")
	}
}

// Lines from before the tables, and rows in other languages.
func TestChosenWithoutTables(t *testing.T) {
	rows := []lineEnding{
		{Class: "namnord", Lang: "bokmål", Text: "-en/-a",
			Forms: []string{"gvinte", "gvinten"},
			Alt:   [][]string{{}, {"gvinta"}}},
		{Class: "namnord", Lang: "dansk", Text: "-en",
			Forms: []string{"gvinte", "gvinten"}}}
	got := (*inflections)(nil).get().withChosen(rows)
	if c := got[0].Chosen; c == nil || c.Text != "-en" {
		t.Errorf("%+v", got[0])
	}
	if got[1].Chosen != nil || rows[0].Chosen != nil {
		t.Errorf("%+v %+v", got[1], rows[0])
	}
}
