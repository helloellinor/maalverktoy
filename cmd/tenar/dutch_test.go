package main

import (
	"bytes"
	"context"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const formLink = `<span class='form-of-definition-link'>`

// Invented words. «gvuis» is a noun, and a form of the verb «gvuizen».
// «gvas» is first a form of «gvijn», which is a verb and a determiner.
var dutchPages = map[string]string{
	"gvuis": `{"partOfSpeech":"Noun","article":"het","gender":"inkjekjøn",
		"definitions":[{"definition":"a gvouse","parsedExamples":[
			{"example":"Een <b>gvuis</b>."}]},{"definition":"a dynasty"}],
		"key":[{"name":"eintal","forms":["gvuis"]},
			{"name":"fleirtal","forms":["gvuizen","gvuisen"]},
			{"name":"diminutiv","forms":["gvuisje"]}],
		"chain":[{"maal":"mellomnederlandsk","ord":"gvuus"}]},
		{"partOfSpeech":"Noun","article":"de","gender":"hankjøn",
		"definitions":[{"definition":"another gvuis"}]},
		{"partOfSpeech":"Verb","definitions":[{"definition":
			"inflection of ` + formLink + `gvuizen</span>: imperative"}]}`,
	"gvuisje": `{"partOfSpeech":"Noun","definitions":[{"definition":
		"diminutive of ` + formLink + `gvuis</span>"}]}`,
	"gvuisjes": `{"partOfSpeech":"Noun","definitions":[{"definition":
		"plural of ` + formLink + `gvuisje</span>"}]}`,
	"gvuizen": `{"partOfSpeech":"Verb","definitions":[
		{"definition":"to dwell"}],
		"key":[{"name":"infinitiv","forms":["gvuizen"]},
			{"name":"presens","forms":["gvuist"]},
			{"name":"preteritum","forms":["gvuisde"]},
			{"name":"perfektum partisipp","forms":["gegvuisd"]}],
		"table":[{"group":"presens","name":"ik","forms":["gvuis"]},
			{"group":"presens","name":"jij","forms":["gvuist","gvuis"]},
			{"group":"partisipp","name":"presens","forms":["gvuizend"]}],
		"chain":[{"maal":"gamalnederlandsk","ord":"gvūson"}]}`,
	"gvas": `{"partOfSpeech":"Verb","definitions":[{"definition":
		"past of ` + formLink + `gvijn</span>"}]},
		{"partOfSpeech":"Noun","article":"de","gender":"hankjøn",
		"definitions":[{"definition":"laundry"}]}`,
	"gvijn": `{"partOfSpeech":"Verb","definitions":[
		{"definition":"to gve"}]},
		{"partOfSpeech":"Determiner","definitions":[
		{"definition":"his"}]}`,
}

func dutchLibrary(t *testing.T) *Bibliotek {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		q := r.URL.Query()
		switch {
		case r.URL.Path != "/wiktionary":
			io.WriteString(w, `{}`)
		case q.Get("lang") == "nl" && dutchPages[q.Get("word")] != "":
			io.WriteString(w, `{"nl":[`+dutchPages[q.Get("word")]+`]}`)
		default:
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(s.Close)
	return &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
		minne: &uppslagsminne{ord: map[string]Ordside{}}}
}

func TestDutchCard(t *testing.T) {
	b := dutchLibrary(t)
	look := func(word string) (Ordside, string) {
		p := b.lookUpForeign(context.Background(), word, "nl")
		var tabs []string
		for _, x := range p.Plator() {
			tabs = append(tabs, strings.TrimSpace(x.Article+" "+x.Lemma)+
				" "+x.Klassa+": "+x.Tyding)
		}
		return p, strings.Join(tabs, "; ")
	}
	for word, want := range map[string]string{
		"gvuis": "het gvuis namnord: a gvouse; " +
			"gvuizen gjerningord: to dwell",
		"gvuisjes": "het gvuis namnord: a gvouse",
		"gvas":     "gvijn gjerningord: to gve; de gvas namnord: laundry",
		"gvinus":   "gvinus : ",
	} {
		if _, got := look(word); got != want {
			t.Errorf("%s:\n got %s\nwant %s", word, got, want)
		}
	}
	p, _ := look("gvuis")
	if p.Form != "" || len(p.Kjelder[0].Shown()) != 3 {
		t.Errorf("gvuis: form %q, %d entries", p.Form,
			len(p.Kjelder[0].Shown()))
	}
	if x := p.Plator()[0]; len(x.Steg) != 2 || x.Steg[0].Ord != "gvuus" ||
		x.Examples[0] != "Een gvuis." {
		t.Errorf("gvuis: %+v", x)
	}
	if q, _ := look("gvuisjes"); q.Form != "gvuis" {
		t.Errorf("gvuisjes is a form of %q", q.Form)
	}
	mux := http.NewServeMux()
	b.apiruter(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/lookup",
		strings.NewReader(`{"book":"","lang":"nl","form":"gvuis"}`)))
	if !strings.Contains(w.Body.String(), `"dict":"nl"`) ||
		!strings.Contains(w.Body.String(), "a gvouse") {
		t.Errorf("from Rift: %d %s", w.Code, w.Body)
	}
	line := ordform{"nl", "gvuis"}.line(p)
	if line.Entries[0].Article != "het" || len(line.Origins) != 2 {
		t.Errorf("to the phone: %+v", line)
	}
}

// The key forms stand whole beside the word, and the rest are behind one
// press.
func TestDutchInflection(t *testing.T) {
	b := dutchLibrary(t)
	p := b.lookUpForeign(context.Background(), "gvuis", "nl")
	s := foreignSoga(p).chosen(b.inflections.get())
	if len(s.Boygning) != 2 || len(s.Upphav) != 2 ||
		s.Upphav[1].Klassa != "gjerningord" ||
		s.Upphav[1].Stamme[0].Ord != "gvūson" {
		t.Fatalf("%+v", s)
	}
	noun, verb := s.Boygning[0], s.Boygning[1]
	if noun.Endingar() != "gvuizen · gvuisje" || noun.Base() != "gvuis" ||
		verb.Endingar() != "gvuist · gvuisde · gegvuisd" {
		t.Errorf("%q, %q", noun.Endingar(), verb.Endingar())
	}
	if len(noun.WholeRows()) != 0 || len(verb.WholeRows()) != 3 ||
		verb.WholeRows()[1] != (wholeRow{"", "jij", "gvuist · gvuis"}) {
		t.Errorf("%+v", verb.WholeRows())
	}

	mal := template.Must(template.New("").Funcs(template.FuncMap{
		"veg": base("").veg, "rom": func(s string) string { return s },
		"skil":    func(any) string { return "" },
		"punktum": func(s string) string { return s },
	}).Funcs(bibliotekFunc).ParseFS(malar, "malar/*.html"))
	draw := func(name string, data any) string {
		var out bytes.Buffer
		if err := mal.ExecuteTemplate(&out, name, data); err != nil {
			t.Fatal(err)
		}
		return strings.Join(strings.Fields(out.String()), " ")
	}
	card, tiles := draw("ord.html", p), draw("soga.html", s)
	for _, want := range []string{
		`<span class="article" lang="nl">het</span> <span class="o"`,
		`<p class="lemma">het gvuis`} {
		if !strings.Contains(card, want) {
			t.Errorf("no %s in %s", want, card)
		}
	}
	for _, want := range []string{
		`<dt>preteritum</dt> <dd>gvuisde</dd>`,
		`<dt>jij</dt><dd>gvuist · gvuis</dd>`} {
		if !strings.Contains(tiles, want) {
			t.Errorf("no %s in %s", want, tiles)
		}
	}
	if strings.Count(tiles, "<details") != 1 ||
		strings.Contains(tiles, "gvuisen") {
		t.Errorf("%s", tiles)
	}
}
