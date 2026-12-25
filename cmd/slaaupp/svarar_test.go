package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// naobProve er ei uppdikta sida i same HTML-en som naob.no: ordet, det
// ho fører av former, og eit sitat.
func naobProve(ord, variant, form, sitat string) string {
	return `<div class="oppslagsord_og_ordklasse">` +
		`<span class="oppslagsord">` + ord + `</span>&#160;` +
		`<div class="ordklasseledd"> <span>substantiv</span> ` +
		`</div></div>` +
		`<span class="boeyningsform SubstBestEntall">` + form +
		`</span><div><span class="overskrift">VARIANT</span>` +
		`<span class="variant">` + variant + `</span></div>` +
		`<div class="kropp overskrift">BETYDNING OG BRUK</div>` +
		`<div class="betydning"><div class="inline-eske">ting av tre` +
		`</div><div class="sitatseksjon"><ul><li><div class="sitat">` +
		sitat + `</div></li></ul></div>` +
		`<span class="variant">paa ` + sitat + `</span></div>`
}

func TestNaobSvarar(t *testing.T) {
	h := naobProve("snurrefant", "snorrefant",
		"snurrefanten eller snurrefantet", "gvelva")
	for ord, vil := range map[string]bool{
		"snurrefant":    true,
		"Snurrefant":    true,
		"snorrefant":    true, // skrivemaate
		"snurrefanten":  true, // bøygd form
		"snurrefantet":  true, // tvo former i ruta
		"gvelva":        false,
		"fant":          false,
		"snurrefantene": false, // sida fører henne ikkje
	} {
		if naobSvarar(h, ord) != vil {
			t.Errorf("%s: vilde ha %v", ord, vil)
		}
	}
	lista := `<h1>Gvelva</h1><a href="/ordbok/gvelva">gvelva</a>`
	if !naobFeilLista(lista, "gvelva") ||
		naobFeilLista(lista, "gvelv") || naobFeilLista(h, "gvelva") {
		t.Error("ei lista som hev artikkelen, er ikkje svaret")
	}
	if naobSvarar("<h1>gvelva</h1> 3 treff", "gvelva") {
		t.Error("ei trefflista er ingen artikkel")
	}
}

// gøymd legg ei sida i ei tom buffermappa, so ingen spyr naob.no.
func gøymd(t *testing.T, namn, ord, tekst string) {
	t.Helper()
	sti, err := bufferFil(namn, ord)
	if err == nil {
		err = os.WriteFile(sti, []byte(tekst), 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func eigenBuffer(t *testing.T) {
	t.Setenv("SLAAUPP_WIKTIONARY", "/finst/ikkje")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
}

func TestSokNaob(t *testing.T) {
	eigenBuffer(t)
	h := naobProve("snurrefant", "snorrefant", "snurrefanten", "gvelva")
	gøymd(t, "naob", "gvelva", h)
	gøymd(t, "naob", "snurrefanten", h)

	s, err := sokNaob(context.Background(), "gvelva")
	if err != nil || len(s.Uppslag)+len(s.Bolkar) > 0 {
		t.Errorf("ordet i eit sitat gav %+v (%v)", s, err)
	}
	s, err = sokNaob(context.Background(), "snurrefanten")
	if err != nil || len(s.Uppslag) != 1 ||
		s.Uppslag[0].Lemma != "snurrefant" {
		t.Errorf("den bøygde formi gav %+v (%v)", s, err)
	}
}

func TestMaallekkenOrd(t *testing.T) {
	eigenBuffer(t)
	lister := map[string]string{}
	for _, l := range maallekkenListor {
		lister[l.buffer] = "=== A ===\n"
	}
	lister[maallekkenListor[1].buffer] = "*'''[[gvelv]]''' kvelving\n" +
		"*'''snurre(n)''' virvel; ein gvelv i lufti\n"
	mappa, err := bufferMappa()
	if err != nil {
		t.Fatal(err)
	}
	for f, tekst := range lister {
		if err := os.WriteFile(mappa+"/"+f, []byte(tekst),
			0o644); err != nil {
			t.Fatal(err)
		}
	}
	s, err := sokMaallekken(context.Background(), "gvelv")
	if err != nil {
		t.Fatal(err)
	}
	k, _ := tydingKjeld(s)
	if !slices.Equal(k.Linor,
		[]string{maallekkenListor[1].namn, "gvelv kvelving"}) {
		t.Errorf("lesaren fekk %q", k.Linor)
	}
	if len(s.Bolkar) != 2 || !s.Bolkar[1].Nemner {
		t.Errorf("ordboksida misste lina som nemner ordet: %+v", s)
	}
	if !finstLikt(maallekkenOrd("*'''snurre(n)''' virvel"), "snurren") {
		t.Error("parentesen i uppslagsordet vart ikkje løyst")
	}
}

// «gval» er ei form av det norske «gvo», og «gvo» er eit anna ord paa
// dansk. Det svenske «gvo» heiter «gval» i fleirtal.
func TestAndreSvar(t *testing.T) {
	artikkel := func(maal string) func(context.Context,
		string) (Svar, error) {
		return func(_ context.Context, ord string) (Svar, error) {
			u := Uppslag{Maal: maal, Lemma: ord}
			return Svar{Bolkar: []Bolk{{Yverskrift: ord}},
				Uppslag: []Uppslag{u}}, nil
		}
	}
	valde := []kjelde{{namn: "ordbokapi", sok: artikkel("bokmål")},
		{namn: "dansk", sok: artikkel("dansk")},
		{namn: "naob", sok: artikkel("NAOB")},
		{namn: "svenska", sok: func(_ context.Context,
			ord string) (Svar, error) {
			return Svar{Bolkar: []Bolk{{Yverskrift: ord}},
				Uppslag: []Uppslag{{Maal: "svensk", Lemma: ord,
					Former: map[slot][]string{
						fleirUb: {"gval"}}}}}, nil
		}}}
	prov := func(gjevar string) map[string]int {
		svar := []Svar{{Kjelde: "ordbokapi"}, {Kjelde: "dansk"},
			{Kjelde: "naob"}, {Kjelde: "svenska"}}
		for i := range svar {
			if svar[i].Kjelde == gjevar {
				svar[i].Bolkar = []Bolk{{Yverskrift: "gval"}}
				svar[i].Grunnformer = []string{"gvo"}
			}
		}
		ctx, stogg := context.WithTimeout(context.Background(),
			time.Second)
		defer stogg()
		andreSvar(ctx, valde, svar, "gval")
		tal := map[string]int{}
		for _, s := range svar {
			tal[s.Kjelde] = len(s.Uppslag)
		}
		return tal
	}
	if n := prov("ordbokapi"); n["dansk"] != 0 ||
		n["naob"] != 1 || n["svenska"] != 1 {
		t.Errorf("norsk grunnform: %v", n)
	}
	// Ibsen: den danske grunnformi gjeld paa norsk òg.
	if n := prov("dansk"); n["naob"] != 1 {
		t.Errorf("dansk grunnform: %v", n)
	}
}

// Alle homografane er med, i rekkja: ordklassa ein vil ha, kann vera sist.
func TestNaobHomografar(t *testing.T) {
	eigenBuffer(t)
	lista := "<h1>gvelva</h1>"
	for i := 11; i > 0; i-- {
		sti := fmt.Sprintf("gvelva_%d", i)
		lista += `<a href="/ordbok/` + sti + `">gvelva</a>`
		h := naobProve("gvelva", "", "", "")
		h = strings.Replace(h, "ting av tre", fmt.Sprint("nr ", i), 1)
		gøymd(t, "naob", sti, h)
	}
	gøymd(t, "naob", "gvelva", lista)
	s, err := sokNaob(context.Background(), "gvelva")
	if err != nil || len(s.Uppslag) != 11 {
		t.Fatalf("%d uppslag, vil ha 11 (%v)", len(s.Uppslag), err)
	}
	for i, u := range s.Uppslag {
		if vil := fmt.Sprint("nr ", i+1); u.Tydingar[0].Tekst != vil {
			t.Errorf("%q, vil ha %q", u.Tydingar[0].Tekst, vil)
		}
	}
}

// «gval» er verbet «gvo» i fortid. Namnordet «gvo» er eit anna ord, og
// skal ikkje faa ei fane.
func TestKlassaTilForma(t *testing.T) {
	gvo := func(context.Context, string) (Svar, error) {
		return Svar{Bolkar: []Bolk{{Yverskrift: "gvo"}},
			Uppslag: []Uppslag{
				{Maal: "NAOB", Klassa: klasseNamnord},
				{Maal: "NAOB", Klassa: klasseGjerningord}}}, nil
	}
	for _, d := range []struct {
		eigne []Uppslag
		vil   int
	}{
		{[]Uppslag{{Maal: "nynorsk", Klassa: klasseGjerningord}}, 1},
		{[]Uppslag{{Maal: "nynorsk", Klassa: klasseBiord}}, 0},
		{nil, 2}, // ingen veit klassa: daa er alle med
	} {
		svar := []Svar{{Kjelde: "ordbokapi", Uppslag: d.eigne,
			Bolkar:      []Bolk{{Yverskrift: "gval"}},
			Grunnformer: []string{"gvo"}}, {Kjelde: "naob"}}
		andreSvar(context.Background(), []kjelde{
			{namn: "ordbokapi"}, {namn: "naob", sok: gvo}},
			svar, "gval")
		if n := len(svar[1].Uppslag); n != d.vil {
			t.Errorf("%v: %d uppslag, vil ha %d", d.eigne, n, d.vil)
		}
		if d.vil == 0 && len(svar[1].Bolkar) > 0 {
			t.Error("eit tomt svar let etter seg liner")
		}
	}
}
