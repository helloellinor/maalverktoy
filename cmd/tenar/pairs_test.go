package main

import (
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"aasen/internal/pair"
)

// twoLanguages is a library with an invented book in two languages, and
// one that has no translation.
func twoLanguages(t *testing.T, books, cards string) *Bibliotek {
	t.Helper()
	write := func(id, title, lang string, chapters ...string) {
		s := "---\ntitle: " + title + "\nauthor: Oppdikta Forfattar\n" +
			"language: " + lang + "\n---\n"
		for _, c := range chapters {
			s += "\n## " + strings.ReplaceAll(c, "|", "\n\n") + "\n"
		}
		f := filepath.Join(books, id+".md")
		if _, err := os.Stat(f); err == nil {
			return
		}
		if err := os.WriteFile(f, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("bussen", "Bussen til Fjellvik", "nb",
		"Skiltet|Jeg venter på bussen. Klokken er 9.|"+
			"Jeg har en brødrister.|Den er til tante Gudrun.",
		"Fjellvik|Gudrun bor i Fjellvik, i et hus med 14 vinduer.|"+
			"Hun har en ku som heter Oline.")
	write("bus", "Bussen to Fjellvik", "en",
		"The Sign|I wait for the bus. It is 9 o'clock.|"+
			"I have a toaster. It is for aunt Gudrun.",
		"Fjellvik|Gudrun lives in Fjellvik, in a house with 14 "+
			"windows.|She has a cow called Oline.")
	write("fjell", "Noko heilt anna", "nn", "Ein|Fjellet er høgt.")
	b := &Bibliotek{verk: &Verk{}, account: accountOwner}
	b.loadOwn(cards)
	b.egne = opnaKatalog(books, cards)
	b.makePairs()
	return b
}

func TestBesides(t *testing.T) {
	books, cards := t.TempDir(), t.TempDir()
	b := twoLanguages(t, books, cards)
	mux := http.NewServeMux()
	text := func(s string) template.HTML { return template.HTML(s) }
	pages := template.Must(template.New("").Funcs(template.FuncMap{
		"veg": base("").veg, "rom": text,
		"skil":    func(any) string { return "" },
		"punktum": func(s string) string { return s },
	}).Funcs(bibliotekFunc).ParseFS(malar, "malar/*.html"))
	b.epubruter(mux, func(w http.ResponseWriter, name string, data any) {
		if err := pages.ExecuteTemplate(w, name, data); err != nil {
			t.Error(err)
		}
	}, "")
	get := func(p string) string {
		return fetchFrom(mux, p).Body.String()
	}
	// The button is only on a book with a translation, and the columns
	// are off until someone asks for them.
	if s := get("/bok/fjell/1"); strings.Contains(s, "pair-button") ||
		strings.Contains(s, "saman.js") {
		t.Error("a button on a book without a translation")
	}
	s := get("/bok/bussen/1")
	for _, want := range []string{`data-columns="false"`,
		`data-own="Bokmål"`, `>Saman</span>`, `>Engelsk</span>`} {
		if !strings.Contains(s, want) {
			t.Errorf("no %s", want)
		}
	}
	if strings.Contains(s, "toaster") {
		t.Error("the translation is there before anyone asked")
	}
	s = get("/bok/bussen/saman/1")
	if !strings.Contains(s, "toaster") || strings.Contains(s, "Oline") ||
		!strings.Contains(s, "[[1,0,0,18]]") {
		t.Errorf("%s", s)
	}
	for _, p := range []string{"/bok/bussen/saman/9",
		"/bok/fjell/saman/1", "/bok/ukjend/saman/1"} {
		if w := fetchFrom(mux, p); w.Code != 404 {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
	// Left on, they are there on the next page at once.
	if err := b.vising.set("bussen", visSaman); err != nil {
		t.Fatal(err)
	}
	s = get("/bok/bussen/2")
	if !strings.Contains(s, `data-columns="true"`) ||
		!strings.Contains(s, `class="wide">Bokmål<`) ||
		!strings.Contains(s, "a cow called Oline") {
		t.Error("the columns are not on")
	}
	if strings.Contains(get("/bok/bus/1"), `data-columns="true"`) {
		t.Error("on in the other edition too")
	}
	if n := len(b.pairPages("bus")); n != 2 {
		t.Errorf("%d pages to take along", n)
	}
	// A friend has no books of the owner's.
	if f := b.friendView(t.TempDir()); f.pairPages("bus") != nil {
		t.Error("a friend sees them")
	}
}

// The pairs are saved without text, used the next time, and made again
// when a book has changed.
func TestSavedPairs(t *testing.T) {
	books, cards := t.TempDir(), t.TempDir()
	b := twoLanguages(t, books, cards)
	f := filepath.Join(cards, "pairs", "bus+bussen.json")
	raw, err := os.ReadFile(f)
	if err != nil || strings.Contains(string(raw), "toaster") {
		t.Fatalf("%v %s", err, raw)
	}
	two := [2]string{"bus", "bussen"}
	b.egne.savePairs(two, []pair.Row{{A: []string{"a1.b1"},
		B: []string{"a1.b2"}}})
	b = twoLanguages(t, books, cards)
	if w, _ := b.pairs.get("bussen"); w.id != "bus" ||
		len(w.rows) != 1 || w.rows[0].A[0] != "a1.b2" {
		t.Errorf("not the saved ones: %+v", w)
	}
	bus := filepath.Join(books, "bus.md")
	text, _ := os.ReadFile(bus)
	text = append(text, "\nThe cow is asleep.\n"...)
	if err := os.WriteFile(bus, text, 0o600); err != nil {
		t.Fatal(err)
	}
	b = twoLanguages(t, books, cards)
	if w, _ := b.pairs.get("bussen"); len(w.rows) < 5 {
		t.Errorf("not made again: %+v", w)
	}
}

func TestOnPage(t *testing.T) {
	row := func(a, b string) pair.Row {
		return pair.Row{A: strings.Fields(a), B: strings.Fields(b)}
	}
	rows := []pair.Row{row("n1", "e1"), row("", "e2"), row("", "x1"),
		row("", "f0"), row("n2 n3", "f1"), row("n4", "f2"),
		row("", "f3")}
	rows[4].Steps = []pair.Step{{1, 0, 0, 9}}
	page := map[string]int{"e1": 1, "e2": 1, "x1": 2, "f0": 3, "f1": 3,
		"f2": 3, "f3": 3}
	for _, c := range []struct{ here, want string }{
		{"n1", "n1=e1 =e2"}, // the chapter x is in neither
		{"n2 n3 n4", "=f0 n2+n3=f1* n4=f2 =f3"},
		// the page turns in the middle of a row
		{"n1 n2", "n1=e1 =e2 =f0 n2=f1"},
		{"n3 n4", "n3= n4=f2 =f3"},
	} {
		here := map[string]bool{}
		for _, id := range strings.Fields(c.here) {
			here[id] = true
		}
		var got []string
		for _, r := range onPage(rows, here, page) {
			s := strings.Join(r.A, "+") + "=" + strings.Join(r.B, "+")
			if r.Steps != nil {
				s += "*"
			}
			got = append(got, s)
		}
		if s := strings.Join(got, " "); s != c.want {
			t.Errorf("%s: %s, want %s", c.here, s, c.want)
		}
	}
}

// The original goes beside a translation, and a Norwegian book in old
// spelling is no translation of itself.
func TestTranslationOf(t *testing.T) {
	b := twoLanguages(t, t.TempDir(), t.TempDir())
	got := map[string]string{}
	for _, bk := range b.hylla().bøker {
		if u := b.translationOf(bk); u != nil {
			got[bk.Id] = u.Id
		}
	}
	if !reflect.DeepEqual(got, map[string]string{"bussen": "bus",
		"bus": "bussen"}) {
		t.Errorf("%v", got)
	}
	o := *b.egne.syn("bus")
	o.Maal, o.OldSpelling = "da", true
	b.egne.etter["bus"].syn.Store(&o)
	if u := b.translationOf(b.hylla().etter["bussen"]); u != nil {
		t.Errorf("%s", u.Id)
	}
}
