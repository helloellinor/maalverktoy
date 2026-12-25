package main

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"aasen/internal/ordindex"
	"aasen/internal/spraakbanken"
)

// prøveSvensk skriv ei fil med uppdikta ord.
func prøveSvensk(t *testing.T) {
	t.Helper()
	eigenBuffer(t)
	var artiklar, indeks strings.Builder
	w := ordindex.New(&artiklar)
	legg := func(bok string, a spraakbanken.Article, former ...string) {
		for _, f := range append(former, a.Word) {
			w.Add(bok, f)
		}
		if err := w.Article(a); err != nil {
			t.Fatal(err)
		}
	}
	legg(spraakbanken.Forms, spraakbanken.Article{Word: "Gvälvat",
		Pos: spraakbanken.ProperNoun}, "gvälvats")
	legg(spraakbanken.Forms, spraakbanken.Article{Word: "gvälva",
		Pos: "verb"}, "gvälvats", "gvälvat")
	legg(spraakbanken.Dalin, spraakbanken.Article{Word: "gvelfva",
		Pos: "verb", Gram: "v. a. 1.", Senses: []spraakbanken.Sense{
			{Text: "Göra rund.", Examples: []string{"G. ett tak."}},
			{Examples: []string{"G. in."}}}}, "gvälva")
	legg(spraakbanken.Dalin, spraakbanken.Article{Word: "snurf",
		Pos: "substantiv", Gram: "m. 2.",
		Senses: []spraakbanken.Sense{{Text: "Virvel."}}})
	legg(spraakbanken.Soederwall, spraakbanken.Article{Word: "gvälwer",
		Pos:    "substantiv",
		Senses: []spraakbanken.Sense{{Text: "valf."}}}, "gwelffwer")
	if err := w.Finish(&indeks); err != nil {
		t.Fatal(err)
	}
	stig := filepath.Join(t.TempDir(), "s.ndjson")
	for s, tekst := range map[string]string{
		stig: artiklar.String(), stig + ".idx": indeks.String()} {
		if err := os.WriteFile(s, []byte(tekst), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("SLAAUPP_SVENSK", stig)
}

func TestSvenskeGrunnformer(t *testing.T) {
	prøveSvensk(t)
	for ord, vil := range map[string][]string{
		"gvälvats": {"gvälva", "Gvälvat"}, // namnet sist
		"Gvälvat":  {"gvälva"},
		"gvälva":   nil,
		"finst":    nil,
	} {
		if f := svenskeGrunnformer(ord); !slices.Equal(f, vil) {
			t.Errorf("%s: %q", ord, f)
		}
	}
	t.Setenv("SLAAUPP_SVENSK", filepath.Join(t.TempDir(), "vantar"))
	if f := svenskeGrunnformer("gvälvats"); f != nil {
		t.Errorf("utan fila: %q", f)
	}
	if _, err := sokDalin(context.Background(), "snurf"); err == nil {
		t.Error("vil ha ei melding um at fila vantar")
	}
}

func TestDalinOgSoederwall(t *testing.T) {
	prøveSvensk(t)
	sok := func(kjelda, ord string) []Uppslag {
		valde, err := veljKjeldor(kjelda, true)
		if err != nil {
			t.Fatal(err)
		}
		svar := spyrAlle(context.Background(), valde, ord)
		andreSvar(context.Background(), valde, svar, ord)
		return svar[0].Uppslag
	}
	u := sok("dalin", "snurf")
	if len(u) != 1 || u[0].Maal != "svensk" || u[0].Kjoen != "hankjøn" {
		t.Errorf("snurf: %+v", u)
	}
	// Forma er ny og skrivemaaten i boki gamall.
	u = sok("dalin", "gvälvat")
	if len(u) != 1 || u[0].Lemma != "gvelfva" || u[0].Kjoen != "" ||
		len(u[0].Tydingar) != 2 ||
		!slices.Equal(u[0].Tydingar[0].Doeme, []string{"G. ett tak."}) {
		t.Errorf("gvälvat: %+v", u)
	}
	u = sok("soederwall", "gwelffwer")
	if len(u) != 1 || u[0].Maal != "gamalsvensk" ||
		u[0].Lemma != "gvälwer" {
		t.Errorf("gwelffwer: %+v", u)
	}

	vanlege, err := veljKjeldor("", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range vanlege {
		if k.namn == "dalin" || k.namn == "soederwall" {
			t.Error(k.namn, "er med i eit vanlegt uppslag")
		}
	}
}

// Ei kjelda som sjølv finn grunnformi, laaner ikkje, og umgangen held seg
// til dei kjeldone han hev lov til aa spyrja.
func TestEigneGrunnformer(t *testing.T) {
	prøveSvensk(t)
	var spurde []string
	valde := []kjelde{
		{namn: "laanar", sok: func(context.Context, string) (Svar, error) {
			return Svar{Bolkar: []Bolk{{Yverskrift: "x"}},
				Grunnformer: []string{"gvelv"}}, nil
		}},
		{namn: "svenska", nett: true, grunnformer: svenskeGrunnformer,
			sok: func(_ context.Context, ord string) (Svar, error) {
				spurde = append(spurde, ord)
				if ord != "gvälva" {
					return Svar{}, nil
				}
				// Svensk ordbok fører ikkje formene.
				return Svar{Bolkar: []Bolk{{Yverskrift: ord}},
					Uppslag: []Uppslag{{Maal: "svensk",
						Lemma: ord}}}, nil
			}},
	}
	ctx := context.Background()
	svar := spyrAlle(ctx, valde, "gvälvat")
	andreUmgangen(ctx, valde, svar, "gvälvat",
		func(kjelde, _ string) bool { return kjelde != "svenska" })
	if !slices.Equal(spurde, []string{"gvälvat"}) {
		t.Errorf("spurde %q utan lov", spurde)
	}
	andreSvar(ctx, valde, svar, "gvälvat")
	if !slices.Equal(spurde, []string{"gvälvat", "gvälva"}) ||
		len(svar[1].Uppslag) != 1 {
		t.Errorf("spurde %q, fekk %+v", spurde, svar[1])
	}
}
