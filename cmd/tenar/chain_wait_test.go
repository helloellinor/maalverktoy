package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// Upphavet kjem or Wiktionary og kann vera treigt. Tydingi ventar ikkje
// paa det, korkje i norske eller danske bøker, men det kjem etterpaa.
func TestMeaningDoesNotWaitForTheChain(t *testing.T) {
	chain := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		switch r.URL.Path {
		case "/danish":
			io.WriteString(w, `{"lemmas":[{"lemma":"gvelv",`+
				`"class":"namnord","norwegian":["gvelv"]}]}`)
		case "/tyding":
			io.WriteString(w, `{"kjelder":[{"kjelde":"naob",`+
				`"uppslag":[{"lemma":"gvelv","klassa":"namnord",`+
				`"tydingar":["tak"]}]}]}`)
		case "/kjede":
			<-chain
			io.WriteString(w, `{"kjeder":[{"maal":"dansk","steg":[`+
				`{"maal":"norrønt","ord":"gvelfr"}]},{"maal":`+
				`"nynorsk","steg":[{"maal":"norrønt",`+
				`"ord":"gvelfr"}]}]}`)
		default:
			io.WriteString(w, `{}`)
		}
	}))
	defer s.Close()
	books := map[string]*Bibliotek{}
	for _, lang := range []string{"nn", "ibsen"} {
		b := &Bibliotek{ordbok: s.URL, upphav: s.URL,
			klient: s.Client(),
			minne:  &uppslagsminne{ord: map[string]Ordside{}}}
		books[lang] = b
		start := time.Now()
		for range 2 {
			r, l := askWord(t, b, `{"lang":"`+lang+
				`","form":"gvelv"}`)
			if len(l.Entries) != 1 || len(l.Chain) > 0 ||
				r.Header.Get("X-Late") != "1" {
				t.Errorf("%s: %+v", lang, l)
			}
		}
		if d := time.Since(start); d > firstLimit/2 {
			t.Errorf("%s: venta %v", lang, d)
		}
	}
	close(chain)
	for lang, b := range books {
		_, l := askWhole(t, b, `{"lang":"`+lang+`","form":"gvelv"}`)
		if len(l.Chain) != 1 || l.Chain[0].Word != "gvelfr" {
			t.Errorf("%s heilt: %+v", lang, l)
		}
	}
}

// slaaupp fær vita kva maal boki vil hava, so han kann svara fraa disken.
// Svara han berre med det han hadde der, spyr me att seinare.
func TestChainFromDisk(t *testing.T) {
	late := ""
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request) {
		if m := r.URL.Query().Get("maal"); m != "dansk,nynorsk" {
			t.Errorf("maal: %q", m)
		}
		io.WriteString(w, `{"kjeder":[{"maal":"nynorsk","steg":[`+
			`{"maal":"norrønt","ord":"gvelfr"}]}]`+late+`}`)
	}))
	defer s.Close()
	b := &Bibliotek{upphav: s.URL, klient: s.Client()}
	for _, want := range []bool{false, true} {
		var l atomic.Bool
		k := b.kjede(context.Background(), "gvelv",
			[]string{"dansk", "nynorsk"}, &l)
		if len(k) != 1 || k[0].Ord != "gvelfr" || l.Load() != want {
			t.Errorf("%+v, late %v", k, l.Load())
		}
		late = `,"late":true`
	}
}
