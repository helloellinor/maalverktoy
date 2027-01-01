package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

// phraseBook is a dictionary that knows the last words of the expressions
// it is asked for, and one expression whole. asked is every form it got.
func phraseBook(t *testing.T) (b *Bibliotek, asked func() []string) {
	var mu sync.Mutex
	var forms []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		q := r.URL.Query()
		word := q.Get("ord") + q.Get("word")
		mu.Lock()
		forms = append(forms, word)
		mu.Unlock()
		switch {
		case r.URL.Path == "/danish":
			io.WriteString(w, `{"lemmas":[{"lemma":"surr",`+
				`"class":"namnord","norwegian":["surr"],"tail":true}]}`)
		case r.URL.Path == "/wiktionary":
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path != "/tyding":
			http.NotFound(w, r)
		case slices.Contains([]string{"surr", "det heile", "heile",
			"på langt nær"}, word):
			io.WriteString(w, `{"kjelder":[{"kjelde":"ordbokapi",`+
				`"uppslag":[{"lemma":"`+word+`","klassa":"uttrykk",`+
				`"tydingar":["tydingi av `+word+`"]}]}]}`)
		default:
			io.WriteString(w, `{"kjelder":[]}`)
		}
	}))
	t.Cleanup(s.Close)
	return &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
			minne: &uppslagsminne{ord: map[string]Ordside{}}},
		func() []string {
			mu.Lock()
			defer mu.Unlock()
			return slices.Clone(forms)
		}
}

// An expression is looked up as it stands, or not found. The last word of
// it is another thing.
func TestExpressionIsNotGuessed(t *testing.T) {
	for _, lang := range []string{"nn", "nb", "da", "aasen", "non", "en",
		"nl"} {
		for _, words := range []string{"Gikk i surr", "i det heile"} {
			b, asked := phraseBook(t)
			var s Ordside
			for shown := range 3 {
				s = b.lookUpNow(t.Context(), words, "", lang, shown)
			}
			if len(s.Kjelder) > 0 || s.Form != "" || s.Pending > 0 {
				t.Errorf("%s, %s: %+v", lang, words, s)
			}
			if !strings.Contains(s.Empty(), "dette uttrykket") {
				t.Errorf("%s, %s: says %q", lang, words, s.Empty())
			}
			for _, f := range asked() {
				if !strings.Contains(f, " ") || !strings.EqualFold(
					f[:1], words[:1]) {
					t.Errorf("%s, %s: asked for %q", lang, words, f)
				}
			}
		}
	}
}

func TestExpressionIsFound(t *testing.T) {
	b, _ := phraseBook(t)
	s := b.lookUpNow(t.Context(), "På\nlangt  nær", "", "nn", 2)
	if len(s.Kjelder) != 1 || s.Ord != "på langt nær" || s.Form != "" ||
		s.Plator()[0].Tyding != "tydingi av på langt nær" {
		t.Errorf("%+v", s)
	}
	// One word is still found by its last part.
	if s = b.lookUpNow(t.Context(), "maskinsurr", "", "nn", 2); s.Form !=
		"surr" {
		t.Errorf("one word: %+v", s)
	}
	if e := (Ordside{Ord: "gvank"}).Empty(); e != "–" {
		t.Errorf("one word says %q", e)
	}
}
