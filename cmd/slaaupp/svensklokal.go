package main

// Svensk paa disken, fraa Språkbanken Text (CC BY 4.0): Dalin (1850–53),
// Söderwall (gamalsvensk) og formlista or SALDO. Fila er laga av
// cmd/tolksvensk.
//
// Dalin og Söderwall kviler: kva plass dei skal ha millom dei svenske
// ordbøkene, er ikkje avgjort. Formlista er i bruk: svenska.se kjenner
// berre grunnformene, og fyrr visste berre Wiktionary at «flyttat» er
// «flytta».

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"slices"
	"strings"

	"aasen/internal/spraakbanken"
)

const (
	svenskNedlastingStig = "bøker/nedlasta/svensk/svensk-tolka.ndjson"
	// Rangen i matrisa; dei er berre med naar dei er kalla med namn.
	rangDalin      = rangSvensk + 1
	rangSoederwall = rangSvensk + 2
)

func finnSvenskBase() (islexbase, bool) {
	if s := os.Getenv("SLAAUPP_SVENSK"); s != "" {
		return islexBaseVed(heimStig(s))
	}
	s, ok := finnOppover(svenskNedlastingStig)
	if !ok {
		return islexbase{}, false
	}
	return islexBaseVed(s)
}

func svenskMelding() string {
	if b, ja := finnSvenskBase(); ja {
		return b.ndjson
	}
	return "vantar; køyr cmd/tolksvensk, eller set SLAAUPP_SVENSK"
}

func svenskPaaDisk(bok, ord string) ([]spraakbanken.Article, error) {
	b, ja := finnSvenskBase()
	if !ja {
		return nil, feilVantar("dei svenske ordbøkene",
			svenskNedlastingStig,
			"køyr cmd/tolksvensk, eller set SLAAUPP_SVENSK")
	}
	stader, err := b.finnStader(bok, strings.ToLower(ord))
	if err != nil {
		return nil, err
	}
	return lesLinor[spraakbanken.Article](b.ndjson, stader)
}

// svenskeGrunnformer gjev grunnformene ei svensk form kann koma av, namn
// sist. Er ordet sjølv ei grunnform, er det ikkje med. Utan formlista
// er svaret tomt.
func svenskeGrunnformer(ord string) []string {
	alle, err := svenskPaaDisk(spraakbanken.Forms, ord)
	if err != nil {
		return nil
	}
	namn := func(a spraakbanken.Article) int {
		if a.Pos == spraakbanken.ProperNoun {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(alle, func(a, b spraakbanken.Article) int {
		return cmp.Compare(namn(a), namn(b))
	})
	var ut []string
	for _, a := range alle {
		if !jamnt(a.Word, ord) && !finst(ut, a.Word) {
			ut = append(ut, a.Word)
		}
	}
	return ut
}

func sokDalin(_ context.Context, ord string) (Svar, error) {
	return svenskSvar(spraakbanken.Dalin, "svensk", "Dalin", rangDalin, ord)
}

func sokSoederwall(_ context.Context, ord string) (Svar, error) {
	return svenskSvar(spraakbanken.Soederwall, "gamalsvensk", "Söderwall",
		rangSoederwall, ord)
}

func svenskSvar(bok, maal, namn string, rang int, ord string) (Svar, error) {
	alle, err := svenskPaaDisk(bok, ord)
	if err != nil {
		return Svar{}, err
	}
	// Uppslagsordet sjølv fyrst, og so dei ordi formi er ein skrivemaate av.
	slices.SortStableFunc(alle, func(a, b spraakbanken.Article) int {
		steg := func(a spraakbanken.Article) int {
			if jamnt(a.Word, ord) {
				return 0
			}
			return 1
		}
		return cmp.Compare(steg(a), steg(b))
	})
	var svar Svar
	for _, a := range alle {
		yver := a.Word
		for _, m := range []string{a.Gram, a.Usage, a.Etym} {
			if m != "" {
				yver += " · " + m
			}
		}
		bolk := Bolk{Yverskrift: yver}
		u := nyttUppslag(maal, namn, a.Word, lesKlassa(a.Pos), rang)
		if u.Klassa == klasseNamnord {
			u.Kjoen = svenskKjoenAv(a.Gram)
		}
		for i, s := range a.Senses {
			nr := fmt.Sprint(i + 1)
			// Tydingi vantar naar boki berre gjev døme.
			tekst := cmp.Or(s.Text, "(berre døme)")
			bolk.Linor = append(bolk.Linor,
				nr+". "+avkort(tekst, 300))
			doeme := s.Examples[:min(len(s.Examples), svenskaMaksDøme)]
			for _, d := range doeme {
				bolk.Linor = append(bolk.Linor,
					"     "+dim("· ")+avkort(d, 160))
			}
			u.Tydingar = append(u.Tydingar, Tyding{Nr: nr,
				Tekst: tekst, Doeme: doeme, Kjelde: namn})
		}
		svar.Bolkar = append(svar.Bolkar, bolk)
		svar.Uppslag = append(svar.Uppslag, *u)
	}
	if len(svar.Bolkar) == 0 {
		svar.Merknad = "ikkje funne"
	}
	return svar, nil
}

// svenskKjoenAv les kjønet or «n. 5.»; Dalin skil enno millom hankjøn og
// hokjøn.
func svenskKjoenAv(gram string) string {
	fyrste, _, _ := strings.Cut(gram, " ")
	switch fyrste {
	case "m.":
		return "hankjøn"
	case "f.":
		return "hokjøn"
	case "n.":
		return "inkjekjøn"
	}
	return ""
}
