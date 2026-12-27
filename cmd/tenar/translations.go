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

// heileNamnet er tittelen til jamføring.
func heileNamnet(s string) string {
	if nytt := gamaltNamn[leiteform(rundS(s))]; nytt != "" {
		s = nytt
	}
	s = bokstavar(s)
	if fyrst := omdøypt[s]; fyrst != "" {
		return fyrst
	}
	return s
}

// sameTitle segjer um tvo titlar er dei same. Den eine kann hava ein
// undertittel som den andre vantar; hev baae ein, lyt dei vera eins.
func sameTitle(a, b string) bool {
	x, y := heileNamnet(a), heileNamnet(b)
	if x == "" || y == "" {
		return false
	}
	utan := func(s, heil string) bool {
		for _, skil := range []string{": ", ". "} {
			if h, _, ok := strings.Cut(s, skil); ok &&
				heileNamnet(h) == heil {
				return true
			}
		}
		return false
	}
	return x == y || utan(a, y) || utan(b, x)
}

// sameWork segjer um tvo bøker med ulik tittel er same verket.
func sameWork(a, b *hyllebok) bool {
	forf := bokstavar(a.Forfattar)
	if forf == "" || forf != bokstavar(b.Forfattar) {
		return false
	}
	s, _ := a.verknamn()
	t, _ := b.verknamn()
	if sameTitle(a.Original, t) || sameTitle(s, b.Original) ||
		sameTitle(a.Original, b.Original) {
		return true
	}
	for _, m := range a.Maal {
		if slices.Contains(b.Maal, m) {
			return false
		}
	}
	return nearTitle(bokstavar(s), bokstavar(t))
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
