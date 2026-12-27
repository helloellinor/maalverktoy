package main

// Ei umsetjing heiter oftast noko anna enn boki ho er av. Tvo bøker av
// same forfattaren er same verket naar den eine segjer at den andre er
// grunnboki (epub.Bok.Original), eller naar dei er paa kvart sitt maal og
// titlane er mest eins: «Naiv Super» og «Naïve Super».

import (
	"slices"
	"strings"
	"unicode"
)

// omdøypt er bøker som skifte namn i eit anna land med same maalet, slik
// bokstavar skriv deim. Umsetjingane nemner det fyrste namnet.
var omdøypt = map[string]string{
	"harrypotterandthesorcerersstone": "harrypotterandthephilosophersstone",
}

// bokstavar er teksten slik titlar vert jamførde: bokstavar og siffer.
func bokstavar(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return -1
	}, leiteform(rundS(s)))
}

// namni er det boki kann heita: tittelen og tittelen paa grunnmaalet, og
// baae utan undertittel.
func (bk *hyllebok) namni() []string {
	var ut []string
	t, _ := bk.verknamn()
	for _, s := range []string{t, bk.Original} {
		if nytt := gamaltNamn[leiteform(rundS(s))]; nytt != "" {
			s = nytt
		}
		heil := bokstavar(s)
		if fyrst := omdøypt[heil]; fyrst != "" {
			heil = fyrst
		}
		ut = leggTil(ut, heil)
		for _, skil := range []string{": ", ". "} {
			// Er det fyrste stykket stutt, kann mange bøker heita det.
			hovud, _, ok := strings.Cut(s, skil)
			if k := bokstavar(hovud); ok && len(k) >= 8 {
				ut = leggTil(ut, k)
			}
		}
	}
	return slices.DeleteFunc(ut, func(s string) bool { return s == "" })
}

// sameWork segjer um tvo bøker med ulik tittel er same verket.
func sameWork(a, b *hyllebok) bool {
	forf := bokstavar(a.Forfattar)
	if forf == "" || forf != bokstavar(b.Forfattar) {
		return false
	}
	if a.Original != "" || b.Original != "" {
		for _, n := range a.namni() {
			if slices.Contains(b.namni(), n) {
				return true
			}
		}
	}
	for _, m := range a.Maal {
		if slices.Contains(b.Maal, m) {
			return false
		}
	}
	return nearTitle(bokstavar(a.Tittel), bokstavar(b.Tittel))
}

// nearTitle: høgst éin bokstav av kvar aatte er ulik, og tali er dei
// same, so band 1 og band 2 vert ikkje det same.
func nearTitle(a, b string) bool {
	x, y := []rune(a), []rune(b)
	n := min(len(x), len(y))
	return n >= 8 && siffer(a) == siffer(b) && avstand(x, y) <= n/8
}

func siffer(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, s)
}

// avstand er kor mange bokstavar som lyt skiftast, leggjast til eller
// takast burt (Levenshtein).
func avstand(a, b []rune) int {
	rad := make([]int, len(b)+1)
	for j := range rad {
		rad[j] = j
	}
	for i, x := range a {
		skraa := rad[0]
		rad[0] = i + 1
		for j, y := range b {
			ny := skraa
			if x != y {
				ny = 1 + min(skraa, rad[j], rad[j+1])
			}
			skraa, rad[j+1] = rad[j+1], ny
		}
	}
	return rad[len(b)]
}
