package main

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"html"
	"html/template"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"aasen/internal/drill"
	"aasen/internal/epub"
)

// withPoem puts a book with a poem in two languages in the library. The
// verse is made up.
func withPoem(t *testing.T) *Bibliotek {
	t.Helper()
	page := `<html><body><p class="t">PRØVEDIKT</p>`
	for _, side := range [][2]string{
		{"hestr stóð þar ok", "haukr með þeim ek sá"},
		{"eg ser ein hest og", "ein hauk som ikkje vil"}} {
		for nr := 1; nr <= 6; nr++ {
			page += fmt.Sprintf(`<p class="nr">%d</p><p class="l">%s`+
				`</p><p class="l">%s</p>`, nr, side[0], side[1])
		}
	}
	path := filepath.Join(t.TempDir(), "dikt.epub")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for _, file := range [][2]string{
		{"META-INF/container.xml", `<container><rootfiles><rootfile ` +
			`full-path="b.opf"/></rootfiles></container>`},
		{"b.opf", `<package><metadata><title>Dikt</title></metadata>` +
			`<manifest><item id="a" href="a.xhtml" ` +
			`media-type="application/xhtml+xml"/></manifest>` +
			`<spine><itemref idref="a"/></spine></package>`},
		{"a.xhtml", page + `</body></html>`},
	} {
		w, _ := z.Create(file[0])
		w.Write([]byte(file[1]))
	}
	z.Close()
	f.Close()
	bk, err := epub.Les(path)
	if err != nil {
		t.Fatal(err)
	}
	b := prøvebibliotek(t, t.TempDir())
	b.egne = prøvekatalog(t, bk)
	return b
}

// realPages shows pages with the real templates.
func realPages(t *testing.T) func(http.ResponseWriter, string, any) {
	mal := template.Must(template.New("").Funcs(template.FuncMap{
		"veg": base("").veg, "rom": func(s string) string { return s },
		"skil":    func(any) string { return "" },
		"punktum": func(s string) string { return s },
	}).Funcs(bibliotekFunc).ParseFS(malar, "malar/*.html"))
	return func(w http.ResponseWriter, name string, v any) {
		if err := mal.ExecuteTemplate(w, name, v); err != nil {
			t.Error(err)
		}
	}
}

// get asks the sound routes, with the real templates.
func (b *Bibliotek) get(t *testing.T, path string) string {
	t.Helper()
	mux := http.NewServeMux()
	b.soundRoutes(mux, realPages(t))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	if w.Code != 200 {
		t.Fatalf("%s: %d", path, w.Code)
	}
	return w.Body.String()
}

// The three cards go the way of the other cards: an event adds each, the
// question is made from the log, and what was chosen decides.
func TestSoundCards(t *testing.T) {
	b := withPoem(t)
	pages := b.soundPages("dikt")
	if len(pages) != 7 { // six stanzas and the key
		t.Fatalf("%d pages: %v", len(pages), pages)
	}
	var marks struct {
		Cards []drill.Event
		Made  int
	}
	get := func() {
		t.Helper()
		w := b.get(t, pages[0])
		if err := json.Unmarshal([]byte(w), &marks); err != nil {
			t.Fatalf("%v: %s", err, w)
		}
	}
	get()
	if len(marks.Cards) != 1 || marks.Made != 0 {
		t.Fatalf("%+v", marks)
	}
	rhyme := marks.Cards[0]
	if rhyme.Form != "hestr" || rhyme.Answer != "haukr" ||
		rhyme.Card != "rhyme:dikt:"+rhyme.Block+":hestr" {
		t.Errorf("%+v", rhyme)
	}
	if st, ok := b.findBlock("dikt", rhyme.Block); !ok || st.Del != 0 {
		t.Errorf("no block %q", rhyme.Block)
	}

	tile := b.get(t, "/sound/word?ord=Dagr&bok=dikt")
	cards := []drill.Event{rhyme}
	for _, m := range regexp.MustCompile(`data-(?:sound-)?card="([^"]+)"`).
		FindAllStringSubmatch(tile, -1) {
		var e drill.Event
		err := json.Unmarshal([]byte(html.UnescapeString(m[1])), &e)
		if err != nil {
			t.Fatal(err)
		}
		if e.Kind == drill.Aloud || e.Form == "g" {
			cards = append(cards, e)
		}
	}
	if len(cards) != 3 {
		t.Fatalf("%d cards in %s", len(cards), tile)
	}
	if e := cards[1]; e.Card != "sound:dikt:dagr:2" || e.Answer != "ɣ" {
		t.Errorf("%+v", e)
	}

	for i, e := range cards {
		if err := sjekkHending(e); err != nil {
			t.Error(err)
		}
		e.T = drill.Now()
		if err := b.kort.Add(e); err != nil {
			t.Fatal(err)
		}
		sp := b.spursmaal(b.kortAv(e), rand.New(rand.NewSource(1)))
		right := 0
		for _, a := range sp.Answers {
			if a.Rett && a.Key == e.Answer {
				right++
			}
		}
		if e.Kind == drill.Aloud && sp.Aloud == nil ||
			e.Kind != drill.Aloud && right != 1 {
			t.Errorf("%s: %+v", e.Kind, sp)
		}
		b.kort.Add(drill.Event{T: drill.Now(), Type: drill.Answer,
			Card: e.Card, Chose: e.Answer})
		b.kort.Look(func(s *drill.State) {
			if s.Progress.Stars != i+1 || s.Cards[e.Card].Reps != 1 {
				t.Errorf("%s did not count", e.Card)
			}
		})
		e.Card += "x"
		if sjekkHending(e) == nil {
			t.Errorf("took %s", e.Card)
		}
	}
	if get(); len(marks.Cards) != 0 || marks.Made != 1 {
		t.Errorf("made already: %+v", marks)
	}
}

// The tile is named «Uttale», both on its button and over its text.
func TestSoundTileLabel(t *testing.T) {
	b := withPoem(t)
	tile := b.get(t, "/sound/word?ord=hestr&bok=dikt")
	if !regexp.MustCompile(`<h4>Uttale <span class="ipa">`).
		MatchString(tile) {
		t.Errorf("the tile is not headed Uttale:\n%s", tile)
	}
	js, err := statisk.ReadFile("statisk/bibliotek.js")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`\["uttale", "Uttale"\]`).Match(js) {
		t.Error("the button is not named Uttale")
	}
}
