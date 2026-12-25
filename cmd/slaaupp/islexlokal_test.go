package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"aasen/internal/islex"
)

// prøveIslex byggjer ein liten base av uppdikta ord, gjenom same koden som
// cmd/tolkislex, og stengjer nettet.
func prøveIslex(t *testing.T) string {
	t.Helper()
	artikkel := func(id int, ord, doeme string, nno ...string) string {
		var jamn strings.Builder
		for _, n := range nno {
			fmt.Fprintf(&jamn,
				`<Equivalent language="nno" writtenForm="%s"/>`, n)
		}
		return fmt.Sprintf(`<LexicalEntry id="islex_%d">
<feat att="partOfSpeech" val="noun"/>
<Lemma><feat att="writtenForm" val="%s"/></Lemma>
<Sense>%s%s</Sense></LexicalEntry>`, id, ord, &jamn, doeme)
	}
	const doeme = `<SenseExample><text language="isl">x</text>` +
		`</SenseExample>`
	xml := "<Lexicon>" +
		artikkel(1, "aldinn", "", "gvelv") +
		artikkel(2, "bruni", doeme+doeme, "snurp", "gvelv") +
		artikkel(3, "gvelfur", doeme, "gvelv") +
		artikkel(4, "storgvelfur", "", "storgvelv") + "</Lexicon>"

	stig := filepath.Join(t.TempDir(), "islex.ndjson")
	var artiklar, indeks strings.Builder
	if _, err := islex.Write(strings.NewReader(xml), &artiklar,
		&indeks); err != nil {
		t.Fatal(err)
	}
	for s, tekst := range map[string]string{
		stig: artiklar.String(), stig + ".idx": indeks.String()} {
		if err := os.WriteFile(s, []byte(tekst), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("SLAAUPP_ISLEX", stig)

	gamal := islexKlient
	t.Cleanup(func() { islexKlient = gamal })
	islexKlient = &http.Client{Transport: stengt{t}}
	return stig
}

// Dei hine namni ISLEX hev paa tingen, er andre ord. Bøygningi og upphavet
// deira skal ikkje standa under ordet hjaa lesaren.
func TestSogaUtanIslex(t *testing.T) {
	prøveIslex(t)
	gamle := kjeldor
	t.Cleanup(func() { kjeldor = gamle })
	var spurde []string
	kjeldor = []kjelde{{namn: "ordbokapi", tittel: "O", sok: func(
		_ context.Context, ord string) (Svar, error) {
		spurde = append(spurde, ord)
		u := nyttUppslag("nynorsk", "O", ord, klasseNamnord, 1)
		u.leggTyding("ting av tre")
		return Svar{Bolkar: []Bolk{{Yverskrift: ord}},
			Uppslag: []Uppslag{*u}}, nil
	}}, {namn: "islex", tittel: "ISLEX", sok: sokIslex}}
	w := httptest.NewRecorder()
	sogaVeg(time.Minute)(w,
		httptest.NewRequest("GET", "/soga?quotes=0&ord=gvelv", nil))
	var s SogaSvar
	if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
		t.Fatal(err)
	}
	if len(s.Matriser) != 1 || len(spurde) != 1 {
		t.Errorf("spurde %v: %+v", spurde, s.Matriser)
	}
}

type stengt struct{ t *testing.T }

func (s stengt) RoundTrip(r *http.Request) (*http.Response, error) {
	s.t.Errorf("spurde nettet: %s", r.URL)
	return nil, http.ErrServerClosed
}

func TestIslexUtanNett(t *testing.T) {
	prøveIslex(t)
	for ord, skal := range map[string]string{
		// Dei som hev ordet fyrst, og av deim den mest bruka.
		"gvelv":     "gvelfur aldinn bruni",
		"Gvelfur":   "gvelfur",
		"storgvelv": "storgvelfur",
		"tullball":  "",
	} {
		svar, err := sokIslex(context.Background(), ord)
		if err != nil {
			t.Fatal(err)
		}
		var fekk []string
		for _, j := range svar.Jamningar {
			fekk = append(fekk, j.Fletta)
		}
		if f := strings.Join(fekk, " "); f != skal {
			t.Errorf("%s: %q, venta %q", ord, f, skal)
		}
	}
	// Knippet set upphavet, so det lyt vera kvardagsordet.
	if k, ja := finnKnippe("gvelv", "nynorsk"); !ja ||
		k[0].Islemma != "gvelfur" {
		t.Errorf("knippe: %+v", k)
	}
}

// ISLEX er lokal naar baade fila og indeksen er der.
func TestIslexErLokal(t *testing.T) {
	stig := prøveIslex(t)
	lokal := func() bool {
		valde, err := veljKjeldor("", true)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range valde {
			if k.namn == "islex" {
				return !k.nett
			}
		}
		return false
	}
	if !lokal() {
		t.Error("ikkje med i -utan-nett, endaa basen er der")
	}
	if err := os.Remove(stig + ".idx"); err != nil {
		t.Fatal(err)
	}
	if lokal() {
		t.Error("lokal utan indeks")
	}
}

// Dei islandske ordi or ISLEX skal ikkje senda nye spurnader til
// Wiktionary, men eit gøymt svar er fritt.
func TestKnippetSparerWiktionary(t *testing.T) {
	prøveIslex(t)
	eigenBuffer(t)
	var spurde []string
	valde := []kjelde{{namn: "wiktionary",
		sok: func(_ context.Context, ord string) (Svar, error) {
			spurde = append(spurde, ord)
			return Svar{}, nil
		}}}
	knippen, _ := finnKnippe("gvelv", "nynorsk")
	umgang := func() {
		knippeUmgangen(context.Background(), valde, make([]Svar, 1),
			"gvelv", knippen)
	}
	umgang()
	if len(spurde) > 0 {
		t.Errorf("spurde Wiktionary um %v", spurde)
	}
	gøymd(t, "wiktionary-tyding", "gvelfur", "{}")
	gøymd(t, "wiktionary", "gvelfur", "{}")
	umgang()
	if len(spurde) != 1 || spurde[0] != "gvelfur" {
		t.Errorf("spurde um %v, venta gvelfur", spurde)
	}
}

func TestUtanSameord(t *testing.T) {
	knippe := func(isl, klassa string, l ...string) Knippe {
		k := Knippe{Islemma: isl, Ordklasse: klassa,
			Lemma: map[string][]string{}}
		for i, m := range []string{"nynorsk", "bokmål", "svensk",
			"dansk"} {
			if l[i] != "" {
				k.Lemma[m] = []string{l[i]}
			}
		}
		return k
	}
	var fekk []string
	for _, k := range utanSameord([]Knippe{
		knippe("a", "noun", "gvelv", "gvelv", "gvälv", "gvælv"),
		knippe("same", "noun", "gvelv", "gvelv", "Gvälv", "gvælv"),
		knippe("klassa", "verb", "gvelv", "gvelv", "gvälv", "gvælv"),
		knippe("svensk", "noun", "gvelv", "gvelv", "snurp", "gvælv"),
		knippe("vantar", "noun", "gvelv", "gvelv", "gvälv", ""),
	}) {
		fekk = append(fekk, k.Islemma)
	}
	if f := strings.Join(fekk, " "); f != "a klassa svensk vantar" {
		t.Error(f)
	}
}

// Kvart ord éin gong til kvar kjelda, og eit tak. Ei kjelda som nekta,
// fær fred, og det same gjer alle naar ingen hev trykt paa ordet.
func TestKnippetErVarsamt(t *testing.T) {
	knippe := func(flid int, nn, nb string) Knippe {
		return Knippe{Flid: flid, Ordklasse: "noun",
			Lemma: map[string][]string{"nynorsk": {nn}, "bokmål": {nb}}}
	}
	knippen := []Knippe{knippe(1, "gvalv", "gvalv"),
		knippe(2, "snurp", "snorp"), knippe(3, "plupp", "plopp")}
	spurde := func(ctx context.Context, svar Svar) (string, []Svar) {
		var ut []string
		valde := []kjelde{{namn: "ordbokapi", nett: true,
			sok: func(_ context.Context, ord string) (Svar, error) {
				ut = append(ut, ord)
				var s Svar
				for _, m := range []string{"nynorsk", "bokmål"} {
					s.Uppslag = append(s.Uppslag, *nyttUppslag(m,
						"x", ord, klasseNamnord, 1))
				}
				return s, nil
			}}}
		eigiVakt(t, time.Second, time.Minute)
		alle := []Svar{svar}
		knippeUmgangen(ctx, valde, alle, "gvelv", knippen)
		return strings.Join(ut, " "), alle
	}
	bak := context.Background()
	fekk, svar := spurde(bak, Svar{})
	if fekk != "gvalv snurp snorp" {
		t.Errorf("spurde um %q", fekk)
	}
	// Nynorsk og bokmål fær kvar sitt av det eine svaret.
	if n := len(svar[0].Uppslag); n != 4 {
		t.Errorf("%d uppslag, venta 4: %+v", n, svar[0].Uppslag)
	}
	for namn, f := range map[string]func() (string, []Svar){
		"feil":  func() (string, []Svar) { return spurde(bak, Svar{Feil: "403"}) },
		"seint": func() (string, []Svar) { return spurde(bak, Svar{Sein: true}) },
		"paa fyrehand": func() (string, []Svar) {
			return spurde(withPrefetch(bak, true), Svar{})
		},
	} {
		if fekk, _ := f(); fekk != "" {
			t.Errorf("%s: spurde um %q", namn, fekk)
		}
	}
}
