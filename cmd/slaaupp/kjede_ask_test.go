package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func askKjede(word string, prefetch bool) (int, string) {
	r := httptest.NewRequest("GET", "/kjede?maal=dansk,bokmål&ord="+
		word, nil)
	if prefetch {
		r.Header.Set(prefetchHeader, "1")
	}
	w := httptest.NewRecorder()
	markPrefetch(http.HandlerFunc(kjedeVeg)).ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

// Hev disken ordet utan upphav, vert Wiktionary spurd éin gong, naar nokon
// trykkjer paa det. Svaret gjeld sidan, ogso naar det ikkje er noko der.
func TestKjedeSpyrEinGong(t *testing.T) {
	prøveKaikkifil(t, prøveGrannar+`
{"word":"gvolk","lang":"Danish","lang_code":"da","pos":"noun","senses":[{"glosses":["a thing"]}]}`)
	eigiVakt(t, time.Minute, time.Minute)
	asked := fakeWiktionary(t, func(w http.ResponseWriter, word string) {
		if word == "gvolk" {
			fmt.Fprint(w, `{"error":{"code":"missingtitle"}}`)
			return
		}
		fmt.Fprintf(w, `{"parse":{"title":%q,"wikitext":`+
			`"==Danish==\n===Etymology===\n`+
			`From {{inh|da|non|gvelfa}}."}}`, word)
	})
	check := func(word string, prefetch bool, late, origin bool, n int) {
		t.Helper()
		code, s := askKjede(word, prefetch)
		if code != 200 || strings.Contains(s, `"late":true`) != late ||
			strings.Contains(s, `"steg":[{`) != origin {
			t.Errorf("%s: %d %s", word, code, s)
		}
		if got := asked(word); got != n {
			t.Errorf("%s: spurt %d gonger, venta %d", word, got, n)
		}
	}
	// Paa fyrehand: ingen vert spurd, og «inkje upphav» er ikkje visst.
	check("gvelve", true, true, false, 0)
	check("gvolk", true, true, false, 0)
	if n := len(later.waiting); n > 0 {
		t.Errorf("%d ord i køen", n)
	}
	for range 2 {
		check("gvelve", false, false, true, 1)
		check("gvelve", true, false, true, 1)
		check("gvolk", false, false, false, 1)
		check("gvolk", true, false, false, 1)
	}
	// Upphavet ligg paa disken.
	check("gvelv", false, false, true, 0)
	// Ordet ligg ikkje paa disken i det heile: som fyrr.
	check("snorkel", true, false, true, 1)
}

// Vil ikkje Wiktionary svara, stend ordet i køen, og eit nytt trykk spyr
// ikkje ein gong til.
func TestKjedeNektaStendIKøen(t *testing.T) {
	prøveKaikkifil(t, prøveGrannar)
	eigiVakt(t, time.Minute, time.Minute)
	asked := fakeWiktionary(t, func(w http.ResponseWriter, _ string) {
		w.Header().Set("Retry-After", "36")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	for range 3 {
		code, s := askKjede("gvelve", false)
		if code != 200 || !strings.Contains(s, `"late":true`) {
			t.Errorf("%d %s", code, s)
		}
	}
	if n := asked("gvelve"); n != 1 {
		t.Errorf("spurt %d gonger", n)
	}
	later.Lock()
	defer later.Unlock()
	if len(later.waiting) != 1 ||
		later.waiting[0] != (laterWord{word: "gvelve", page: true}) {
		t.Errorf("køen: %+v", later.waiting)
	}
}
