package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Merket gjeng til slaaupp. Wiktionary vert berre spurd um ord nokon hev
// trykt paa, so paa fyrehand spyr me ingen veg som kann enda hjaa han, og
// det gjeld alle bøkene. Trykkjer nokon, kjem resten.
func TestPrefetchLeavesWiktionaryAlone(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		q := r.URL.Query()
		what := r.URL.Path
		if strings.Contains(q.Get("kjelder"), "wiktionary") {
			what += "+wiktionary"
		}
		mu.Lock()
		asked = append(asked, what+" "+r.Header.Get("X-Prefetch"))
		mu.Unlock()
		switch r.URL.Path {
		case "/danish":
			io.WriteString(w, `{"lemmas":[{"lemma":"gvelv",`+
				`"class":"namnord"}]}`)
		case "/tyding":
			k, _, _ := strings.Cut(q.Get("kjelder"), ",")
			io.WriteString(w, `{"kjelder":[{"kjelde":"`+k+`",`+
				`"uppslag":[{"lemma":"gvelv","klassa":"namnord",`+
				`"tydingar":["kvelv"]}]}]}`)
		case "/wiktionary":
			io.WriteString(w, `{"en":[{"partOfSpeech":"Noun",`+
				`"definitions":[{"definition":"vault"}]}]}`)
		case "/kjede":
			io.WriteString(w, `{"kjeder":[{"maal":"`+
				strings.Split(q.Get("maal"), ",")[0]+
				`","steg":[{"maal":"norrønt","ord":"gvelfr"}]}]}`)
		default:
			io.WriteString(w, `{}`)
		}
	}))
	defer s.Close()
	for _, lang := range []string{"nn", "nb", "ibsen", "aasen", "non"} {
		b := &Bibliotek{ordbok: s.URL, upphav: s.URL,
			klient: s.Client(),
			minne:  &uppslagsminne{ord: map[string]Ordside{}}}
		mux := http.NewServeMux()
		b.apiruter(mux)
		ask := func() (*httptest.ResponseRecorder, []string) {
			r := httptest.NewRequest("POST", "/api/v1/lookup",
				strings.NewReader(`{"lang":"`+lang+
					`","form":"gvelv"}`))
			r.Header.Set("X-Prefetch", "1")
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			mu.Lock()
			defer mu.Unlock()
			got := asked
			asked = nil
			return w, got
		}
		w, got := ask()
		for _, a := range got {
			if a != "/tyding 1" && a != "/danish 1" {
				t.Errorf("%s: spurde %q", lang, a)
			}
		}
		if w.Code != 200 || w.Header().Get("X-Late") != "1" ||
			!strings.Contains(w.Body.String(), `"late":true`) ||
			!strings.Contains(w.Body.String(), "kvelv") {
			t.Errorf("%s: %d %s", lang, w.Code, w.Body)
		}
		if _, got = ask(); len(got) > 0 { // ei tyding er nok
			t.Errorf("%s att: %q", lang, got)
		}
		_, l := askWhole(t, b, `{"lang":"`+lang+`","form":"gvelv"}`)
		if l.Late || l.Miss || len(l.Chain) != 1 {
			t.Errorf("%s, trykt: %+v", lang, l)
		}
		mu.Lock()
		if slices.ContainsFunc(asked, func(a string) bool {
			return strings.HasSuffix(a, "1")
		}) || !slices.Contains(asked, "/kjede ") {
			t.Errorf("%s, trykt: %q", lang, asked)
		}
		asked = nil
		mu.Unlock()
	}

	// Engelsk stend berre hjaa Wiktionary. Det tome svaret er ikkje visst,
	// og vert ikkje gøymt.
	b := &Bibliotek{ordbok: s.URL, upphav: s.URL, klient: s.Client(),
		minne: &uppslagsminne{ord: map[string]Ordside{}}}
	ahead := context.WithValue(t.Context(), prefetchKey{}, true)
	p := b.lookUpForeign(ahead, "gvelv", "en")
	if !p.Late || p.Feil != "" || len(asked) > 0 || len(b.minne.ord) > 0 {
		t.Errorf("engelsk: spurde %q: %+v", asked, p)
	}
	if p = b.lookUpForeign(t.Context(), "gvelv", "en"); p.Late ||
		!p.answers() {
		t.Errorf("engelsk, trykt: %+v", p)
	}
}

// Det gamle svaret, med tyding og upphav, vert standande til nokon
// trykkjer, ogso naar det vantar noko.
func TestPrefetchKeepsWhatWeHave(t *testing.T) {
	b := danishBooks(t, true)
	s := b.slaaUpp(t.Context(), "snig", "", "ibsen")
	if len(s.Kjede) == 0 {
		t.Fatalf("%+v", s)
	}
	s.Late = true
	b.minne.ord["ibsen|snig"] = s
	ahead := context.WithValue(t.Context(), prefetchKey{}, true)
	if s = b.slaaUpp(ahead, "snig", "", "ibsen"); len(s.Kjede) == 0 {
		t.Errorf("%+v", s)
	}
}
