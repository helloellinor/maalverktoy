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

// Three er dei tri fyrste formene etter grunnforma, som paa framsida.
func Three(class string, forms []string) string {
	if len(forms) < 2 {
		return ""
	}
	in := Of(class, forms[0], forms)
	return strings.Join(in.All(forms[1:min(4, len(forms))]), ", ")
}

// SmallWord er klassone der same ordet kann vera tvo ulike i nynorsk og i
// bokmaal: «de» er «dykk» i det eine og «dei» i det andre.
func SmallWord(class string) bool {
	return class == "pronomen" || class == "determinativ"
}
