package epub

import "strings"

// maalmerke er ord som er vanlege i eitt av maali og sjeldsynte i dei
// hine. Ordet «er» er burte: det er baade norrønt, nynorsk og bokmål.
var maalmerke = map[string]string{
	"non": "ok ek þat þú sá né ef þeir hann þá mik sér",
	"nn":  "ikkje eg berre noko kva korleis heile mykje dei ho",
	"nb":  "ikke jeg bare noe hva hvordan hele mye de hun",
	"en":  "the and of is with that",
	"de":  "und der nicht ist das die",
	"la":  "est cum sed quod atque sunt",
	// Berre for sidor paa nettet (safari/rift/language.js). Dei lyt nemnast
	// i blant: dansk og bokmål er for like til aa gissa millom i ei bok.
	"da": "ikke jeg af noget hvad hvordan meget blev efter også de hun",
	"sv": "och inte jag att är som från också efter hon det",
	"fr": "les des est et une dans pas sont qui du",
	"nl": "het een van niet ik zijn en dat maar ook",
}

// Talar segjer um teksti greidt er i maalet: ho hev minst seks av dei ti
// merki. Eitt vanlegt ord er ikkje nok, for fransk hev «de» paa kvar line.
func Talar(tekst, maal string) bool {
	finst := map[string]bool{}
	for _, o := range strings.Fields(strings.ToLower(tekst)) {
		finst[strings.Trim(o, ".,;:!?«»“”\"'()–—")] = true
	}
	n := 0
	for _, o := range strings.Fields(maalmerke[maal]) {
		if finst[o] {
			n++
		}
	}
	return n >= 6
}

// Staving segjer kva staving ein norsk tekst hev: 1 for den gamle danske,
// -1 for den nye, og 0 naar han ikkje røper seg. Skiljet er «af» og «av»:
// «av» kom med rettskrivingi i 1907. Dei andre ordi duger ikkje, for
// «paa», «sig» og «nu» stod lenger, og sume utgaavor hev retta «paa».
func Staving(tekst string) int {
	n := 0
	for _, o := range strings.Fields(strings.ToLower(tekst)) {
		switch strings.Trim(o, ".,;:!?«»“”\"'()–—") {
		case "af":
			n++
		case "av":
			n--
		}
	}
	return max(-1, min(1, n))
}

// GjetMaal gjev maalet teksten er i, eller "" naar ingen ting talar
// for noko. Med blant vert berre dei maali prøvde.
func GjetMaal(tekst string, blant ...string) string {
	tal := map[string]int{}
	gresk, alle := 0, 0
	for _, o := range strings.Fields(strings.ToLower(tekst)) {
		o = strings.Trim(o, ".,;:!?«»“”\"'()–—")
		if o == "" {
			continue
		}
		alle++
		tal[o]++
		if r := []rune(o)[0]; r >= 0x370 && r < 0x400 ||
			r >= 0x1f00 && r < 0x2000 {
			gresk++
		}
	}
	if len(blant) == 0 {
		if gresk*2 > alle {
			return "grc"
		}
		blant = []string{"non", "nn", "nb", "en", "de", "la"}
	}
	best, mest := "", 0
	for _, m := range blant {
		n := 0
		for _, o := range strings.Fields(maalmerke[m]) {
			n += tal[o]
		}
		if n > mest {
			best, mest = m, n
		}
	}
	return best
}
