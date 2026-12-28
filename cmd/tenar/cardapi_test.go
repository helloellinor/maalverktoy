package main

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// anyWord is slaaupp where every dictionary has every word.
func anyWord(t *testing.T) *Bibliotek {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		q := r.URL.Query()
		switch r.URL.Path {
		case "/tyding":
			var k []string
			for _, n := range strings.Split(q.Get("kjelder"), ",") {
				k = append(k, fmt.Sprintf(`{"kjelde":%q,"uppslag":[`+
					`{"lemma":%q,"klassa":"namnord",`+
					`"tydingar":["fraa %s"]}]}`, n, q.Get("ord"), n))
			}
			fmt.Fprintf(w, `{"kjelder":[%s]}`, strings.Join(k, ","))
		case "/wiktionary":
			fmt.Fprintf(w, `{%q:[{"partOfSpeech":"Noun","definitions":[`+
				`{"definition":"in %s"}]}]}`, q.Get("lang"),
				q.Get("lang"))
		default:
			io.WriteString(w, `{}`)
		}
	}))
	t.Cleanup(s.Close)
	return &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
		egne: &katalog{}, minne: &uppslagsminne{ord: map[string]Ordside{}}}
}

// A word without a book is looked up in the language it comes with, and
// kept under it. One we have no dictionary for is neither looked up nor
// kept: it was read as Danish before.
func TestLookupByLanguageAlone(t *testing.T) {
	for lang, want := range map[string][2]string{
		"nn": {"nn", "ordbokapi"}, "nb": {"nb", "naob"},
		"da": {"ibsen", "dansk"}, "sv": {"sv", "svenska"},
		"en": {"en", "wiktionary"}, "de": {"de", "wiktionary"},
		"fr": {"fr", "wiktionary"}, "nl": {"nl", "wiktionary"}} {
		b := anyWord(t)
		r, l := askWhole(t, b, `{"book":"","lang":"`+lang+
			`","form":"gvelv"}`)
		if r.StatusCode != 200 || l.Dict != want[0] ||
			len(l.Entries) == 0 || l.Entries[0].Src != want[1] {
			t.Errorf("%s: %d %+v", lang, r.StatusCode, l)
		}
		for key := range b.minne.ord {
			if key != want[0]+"|gvelv" {
				t.Errorf("%s: kept as %s", lang, key)
			}
		}
	}
	b := anyWord(t)
	for _, lang := range []string{"fi", "no", "en-GB", "x"} {
		r, _ := askWord(t, b, `{"lang":"`+lang+`","form":"gvelv"}`)
		if r.StatusCode != 400 {
			t.Errorf("%s: %d", lang, r.StatusCode)
		}
	}
	if len(b.minne.ord) > 0 {
		t.Errorf("kept: %v", b.minne.ord)
	}
	// In a book, the book has the last word, as before.
	if s := b.bokslag("grammatik", "en"); s != "aasen" {
		t.Errorf("in the grammar: %s", s)
	}
}

// The card under /api/v1/ is the one on the web, and a phone's token opens
// it. The word is in the body, and nothing else opens there.
func TestCardFromPhone(t *testing.T) {
	x := newRig(t)
	x.in(ownerID, "Eigar", true)
	words := anyWord(t)
	x.b.ordbok, x.b.upphav = words.ordbok, words.upphav
	token, err := x.g.access.newSession(session{Account: ownerID,
		Phone: true})
	if err != nil {
		t.Fatal(err)
	}
	auth := []string{"Authorization", "Bearer " + token}
	ask := func(path, body string) *httptest.ResponseRecorder {
		return x.do("POST", path, "", body, auth...)
	}
	for _, path := range []string{"/api/v1/ord", "/api/v1/soga"} {
		x.want(x.do("POST", path, "", "{}", "Origin", "https://"+site), 401)
		x.want(ask(path, `{"lang":"fi","form":"gvelv"}`), 400)
		x.want(ask(path, `{"lang":"nn","form":"tvo ord"}`), 400)
		x.want(ask(path, `{"lang":"nn"}`), 400)
	}
	w := ask("/api/v1/ord", `{"lang":"nn","form":"gvelv"}`)
	x.want(w, 200)
	if !strings.Contains(w.Body.String(), `class="plator"`) ||
		!strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
		t.Errorf("%v %s", w.Header(), w.Body)
	}
}
