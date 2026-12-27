// Package endings skriv bøygningi paa den stutte maaten ordbøkene hev:
// «kvinne -a, -er, -ene». Ei form stend heil berre naar stomnen sjølv
// skifter: «bok -a, bøker, bøkene». Framsida paa kortet, flisa Bøygning,
// svaret til telefonen og ordbøkene paa telefonen (cmd/tolkuib) brukar
// alle dei same reglane.
package endings

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const vowels = "aeiouyæøåäöáéíóúýǫǿœü"

// Bare er forma utan merket fyre infinitiven.
func Bare(f string) string {
	for _, p := range []string{"å ", "at ", "att "} {
		f = strings.TrimPrefix(f, p)
	}
	return f
}

// Stem er stomnen endingane i eitt paradigme vert sette til.
type Stem struct {
	base, stem string
	// loose: endingi kann byrja med ein konsonant («leve -de»). Elles er
	// det stomnen som skifter: «øyne» er ikkje «øy» med «-ne».
	loose bool
	// whole: smaaordi er ikkje stomn og ending: «de, dem», «min, mi».
	whole bool
}

// Of finn stomnen. forms er alle formene i paradigmet, for det er dei
// som syner kvar stomnen sluttar.
func Of(class, base string, forms []string) Stem {
	class, _, _ = strings.Cut(class, " · ") // «namnord · hankjøn»
	base = Bare(base)
	in := Stem{base: base, stem: base, loose: true,
		whole: SmallWord(class)}
	last, n := utf8.DecodeLastRuneInString(base)
	cut := base[:len(base)-n]
	if !strings.ContainsAny(strings.ToLower(cut), vowels) {
		return in // «tre», «gå», «be»
	}
	if class == "gjerningord" && shortVerb(cut, last, forms) {
		return in // «bergta» som «ta»
	}
	switch last {
	case 'e':
		// «kafe, kafeen» og «tee, tee-en»: e-en høyrer til stomnen.
		if slices.ContainsFunc(forms, func(f string) bool {
			return strings.HasPrefix(f, base+"e") ||
				strings.HasPrefix(f, base+"-")
		}) {
			return in
		}
	case 'a':
		// «jenta, jentor», men «sofa, sofaen».
		if !slices.ContainsFunc(forms, func(f string) bool {
			rest, ok := strings.CutPrefix(f, cut)
			return ok && !strings.HasPrefix(f, base) &&
				startsWithVowel(rest)
		}) {
			return in
		}
	case 'r', 'n', 'l', 's':
		// «hestr, hest» og «steinn, stein»: nominativen hev ending. Det
		// hev berre namnordi: «open» er ikkje «ope» med «-n».
		if class != "" && class != "namnord" ||
			!slices.Contains(forms, cut) {
			return in
		}
		in.stem = cut
		return in
	default:
		return in
	}
	in.stem, in.loose = cut, class == "gjerningord"
	return in
}

// strong er det som stend etter fyrste konsonantane i stutte verb: «t-ok»,
// «dr-og», «gj-ev», «s-å», «l-o», «tr-ådte». Ingi linne verb hev det.
var strong = []string{"ok", "ek", "eke", "og", "eg", "ege", "ev", "eve",
	"o", "å", "ådte", "ådt", "att", "add", "adde",
	"ett", "edd", "edde", "edt", "edte"}

// shortVerb segjer um verbet endar paa eit stutt verb, som «bergta» og
// «ikle». Daa høyrer den siste vokalen til stomnen. cut er ordet utan han.
func shortVerb(cut string, last rune, forms []string) bool {
	for _, cell := range forms {
		for f := range strings.SplitSeq(cell, " eller ") {
			rest, ok := strings.CutPrefix(Bare(f), cut)
			// «tilbad» er sterkt, men svensk «kallad» er linnt.
			if ok && (slices.Contains(strong, rest) ||
				last == 'e' && rest == "ad") {
				return true
			}
		}
	}
	return false
}

func startsWithVowel(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return strings.ContainsRune(vowels, unicode.ToLower(r))
}

// Short er endingi i forma f, eller heile forma naar stomnen skifter.
func (in Stem) Short(f string) string {
	if a, b, ok := strings.Cut(f, " eller "); ok {
		return in.Short(a) + " eller " + in.Short(b)
	}
	f = Bare(f)
	rest, ok := strings.CutPrefix(f, in.stem)
	switch {
	case f == in.base:
		return "–"
	case ok && !in.whole && strings.HasPrefix(rest, "-"):
		return rest // «VIP-en» hev streken sin sjølv
	case in.whole || !ok || rest == "" ||
		!in.loose && !startsWithVowel(rest):
		return f
	}
	return "-" + rest
}

// All er Short av kvar form.
func (in Stem) All(forms []string) []string {
	ut := make([]string, len(forms))
	for i, f := range forms {
		ut[i] = in.Short(f)
	}
	return ut
}

// Another er forma f paa ein stad der cell alt stend: «-er» og «-ar», men
// «tek» og «tar», aldri «tek» og «-r». Er ho den same, kjem cell att.
func (in Stem) Another(cell, f string) string {
	short := in.Short(f)
	if short == cell || strings.HasPrefix(cell, "-") ||
		strings.HasPrefix(cell, "–") {
		return short
	}
	return Bare(f)
}

// Er det fleire maatar enn ways paa ein stad, eller fleire teikn enn
// letters i alt, stend berre den vanlege der. Telefonen hev same grensa.
const (
	ways    = 2
	letters = 40
)

// Line set saman det som stend attmed ordet. Kvar stad hev den vanlege
// forma fyrst, og so dei andre: «-en, -er/-ar, -ene/-ane».
func Line(cells [][]string) string {
	line, usual := make([]string, len(cells)), make([]string, len(cells))
	fits := true
	for i, c := range cells {
		var own []string
		for _, f := range c {
			if !slices.Contains(own, f) {
				own = append(own, f)
			}
		}
		fits = fits && len(own) <= ways
		line[i], usual[i] = strings.Join(own, "/"), c[0]
	}
	all := strings.Join(line, ", ")
	if fits && utf8.RuneCountInString(all) <= letters {
		return all
	}
	return strings.Join(usual, ", ")
}

// Three er dei tri fyrste formene etter grunnforma, som paa framsida.
// alt[i] er dei andre maatane aa skriva forms[i] paa; nil naar ingen veit.
func Three(class string, forms []string, alt [][]string) string {
	line, _ := beside(class, forms, alt)
	return line
}

// Whole er dei same formene heile, med grunnforma fyrst.
func Whole(class string, forms []string, alt [][]string) string {
	_, line := beside(class, forms, alt)
	return line
}

func beside(class string, forms []string, alt [][]string) (short,
	whole string) {
	if len(forms) < 2 {
		return "", ""
	}
	in := Of(class, forms[0], forms)
	var cells, full [][]string
	for i, f := range forms[1:min(4, len(forms))] {
		cell, all := []string{in.Short(f)}, []string{Bare(f)}
		if i+1 < len(alt) {
			for _, a := range in.own(class, f, alt[0], alt[i+1]) {
				cell = append(cell, in.Another(cell[0], a))
				all = append(all, Bare(a))
			}
		}
		cells, full = append(cells, cell), append(full, all)
	}
	return Line(cells), Bare(forms[0]) + ", " + Line(full)
}

// own er dei av alt som er former av ordet sjølv. Ordbøkene legg ord som
// er skrivne likt, i same tabellen. bases er dei andre grunnformene der.
func (in Stem) own(class, first string, bases, alt []string) (ut []string) {
	class, _, _ = strings.Cut(class, " · ")
	for _, f := range alt {
		switch {
		case slices.ContainsFunc(bases, func(b string) bool {
			return Of(class, b, alt).fit(f) > in.fit(f)
		}): // «gjenta» er av «gjente», ikkje av «jente»
		case class == "namnord" && in.fit(first) == 0 && in.fit(f) > 0:
			// «bøker» er av boki, og «boker» av eit anna «bok»
		case (class == "kjenneord" || class == "biord") &&
			f == first+"e": // «finaste» er bunde form av «finast»
		default:
			ut = append(ut, f)
		}
	}
	return ut
}

// fit er lengdi paa stomnen naar f er han med ei ending, og elles 0.
func (in Stem) fit(f string) int {
	if s := in.Short(f); s != "–" && !strings.HasPrefix(s, "-") {
		return 0
	}
	return len(in.stem)
}

// SmallWord er klassone der same ordet kann vera tvo ulike i nynorsk og i
// bokmaal: «de» er «dykk» i det eine og «dei» i det andre.
func SmallWord(class string) bool {
	return class == "pronomen" || class == "determinativ"
}
