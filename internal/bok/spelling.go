package bok

// Yverskrifter, titlar og namn i vanlege bokstavar. Gamle bøker og e-bøker
// hev deim ofte i versalar; her les ein deim som andre ord. Berre storleiken
// paa bokstavane skifter, aldri kor mange dei er, so plassane i teksten
// stend. Regelen stend i SPEC.md, og vectors/headings.json er døme paa
// honom, dei same som telefonen vert prøvd mot.

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const letterRun = `[\p{L}\p{M}]+`

var (
	rePiece = regexp.MustCompile(letterRun)
	// reToken er eit ord med talet i seg: «MP3», «3D».
	reToken = regexp.MustCompile(`[\p{L}\p{M}\p{Nd}]+`)
	// reWord er eit ord med bindestrekane sine, eller eit tal.
	reWord = regexp.MustCompile(letterRun + `(?:[-'’]` + letterRun +
		`)*|\p{N}+`)
	// Kapittel upp til 99, og aarstal; dei hev minst fire bokstavar.
	reNumeral = regexp.MustCompile(`^(M{1,3}(CM|CD|D?C{0,3}))?` +
		`(XC|XL|L?X{0,3})(IX|IV|V?I{0,3})$`)
)

func wordSet(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields(s) {
		m[w] = true
	}
	return m
}

var (
	// numeralWords er romartal som òg er ord: «i», «vi», «li», «liv».
	numeralWords = wordSet("I VI LI LIV")
	// counted er det eit slikt tal kann telja.
	counted = wordSet("kapittel kapitel kap del bok bog band bind akt " +
		"scene chapter part book volume act")
	// «17. mai» er ein dato, òg i «17. mai-feiring»; punktumet endar
	// ingen ting.
	months = wordSet("januar januari februar februari mars marts april " +
		"mai maj juni juli august augusti september oktober november " +
		"desember december")
)

// common: stend ordet so mange gonger so ofte med liten bokstav, er det
// ikkje eit namn, um det so hev stor bokstav ein stad.
const common = 10

// IsCaps segjer um teksten er i versalar.
func IsCaps(t string) bool {
	upper := 0
	for _, r := range t {
		if unicode.IsLower(r) {
			return false
		}
		if unicode.IsUpper(r) {
			upper++
		}
	}
	return upper > 1
}

func letterOrDigit(r rune) bool {
	return unicode.IsLetter(r) || unicode.Is(unicode.Nd, r)
}

// Like er teksten med dei store og smaa bokstavane dei same ordi hev i
// source, eller ok = false naar det ikkje er dei same ordi. source kann
// halda fram etter deim.
func Like(text, source string) (out string, ok bool) {
	var from []rune
	for _, r := range source {
		if letterOrDigit(r) {
			from = append(from, r)
		}
	}
	var s strings.Builder
	for _, r := range text {
		if letterOrDigit(r) {
			if len(from) == 0 {
				return "", false
			}
			r, from = from[0], from[1:]
		}
		s.WriteRune(r)
	}
	out = s.String()
	return out, strings.EqualFold(out, text) && Lengd(out) == Lengd(text)
}

// ordinary gjer versalar til vanlege bokstavar: som i source naar det er
// dei same ordi, og elles slik otherwise segjer. Annan tekst stend som han
// er prenta.
func ordinary(text, source string, otherwise func(string) string) string {
	if !IsCaps(text) {
		return text
	}
	if !IsCaps(source) {
		if s, ok := Like(text, source); ok {
			return s
		}
	}
	return otherwise(text)
}

// Name er eit namn i vanlege bokstavar.
func Name(text, source string) string {
	return ordinary(text, source, everyWord)
}

// everyWord set stor bokstav fyrst i kvart ord: namn, og yverskrifter paa
// engelsk.
func everyWord(text string) string {
	return replace(rePiece, text, func(a, z int) string {
		w := text[a:z]
		before, _ := utf8.DecodeLastRuneInString(text[:a])
		switch {
		case afterDigit(text, a): // «2nd»
			return lowered(w)
		case isNumeral(text, a, z):
			return w
		case utf8.RuneCountInString(w) == 1 && a > 0 &&
			(before == '\'' || before == '’'): // «KING'S»
			return lowered(w)
		}
		return firstOf(w, lowered(w))
	})
}

// firstOf er w med den fyrste bokstaven or cased.
func firstOf(cased, w string) string {
	_, a := utf8.DecodeRuneInString(cased)
	_, b := utf8.DecodeRuneInString(w)
	return cased[:a] + w[b:]
}

func replace(re *regexp.Regexp, text string,
	f func(a, z int) string) string {
	var s strings.Builder
	end := 0
	for _, m := range re.FindAllStringIndex(text, -1) {
		s.WriteString(text[end:m[0]])
		s.WriteString(f(m[0], m[1]))
		end = m[1]
	}
	s.WriteString(text[end:])
	return s.String()
}

// sentence set stor bokstav fyrst i setningi, og i ordi i names.
func sentence(text string, names map[string]string) string {
	end := 0
	first, number, day := true, false, false
	return replace(reWord, text, func(a, z int) string {
		w, gap := text[a:z], text[end:a]
		month, _, _ := strings.Cut(lowered(w), "-")
		between := strings.Trim(gap, " \u00a0")
		date := day && (between == "" || between == ".") &&
			months[month]
		// «1800-talet»; «Kapittel 1 - Huset» hev rom ikring
		joined := day && gap == "-"
		// «Kapittel 1: Huset», men «Huset: ei soga»
		starts := !date && !joined && (first ||
			!strings.Contains(gap, "..") &&
				strings.ContainsAny(gap, ".!?") ||
			number && strings.ContainsAny(gap, ":–—-\n"))
		end = z
		r, size := utf8.DecodeRuneInString(w)
		day = !unicode.IsLetter(r)
		number = day || !afterDigit(text, a) && isNumeral(text, a, z)
		if number {
			return w
		}
		first = false
		initial := size == len(w) && strings.HasPrefix(text[z:], ".")
		switch {
		case date && len(month) == len(w):
			return month
		case date:
			// Maanaden er liten, òg naar nokon heiter Mai. Det
			// som heng attaat, kann vera eit namn.
			return month + "-" + named(w[len(month)+1:], names)
		case afterDigit(text, a):
			return named(w, names)
		case starts || initial:
			return firstOf(w, named(w, names))
		}
		return named(w, names)
	})
}

// afterDigit segjer um ordet i a stend beint etter eit siffer.
func afterDigit(text string, a int) bool {
	r, _ := utf8.DecodeLastRuneInString(text[:a])
	return unicode.Is(unicode.Nd, r)
}

func named(w string, names map[string]string) string {
	if n, ok := names[lowered(w)]; ok {
		return n
	}
	return rePiece.ReplaceAllStringFunc(w, func(p string) string {
		if n, ok := names[lowered(p)]; ok {
			return n
		}
		return lowered(p)
	})
}

// namesIn er ordi boki skriv med stor bokstav inne i ei setning, etter det
// same ordet med smaa. Yverskrifter hev sin eigen skikk og tel ikkje.
func namesIn(b *Bok) map[string]string {
	out := map[string]string{}
	capital, small := map[string]int{}, map[string]int{}
	running(b, func(t string) {
		end := len(t)
		for _, m := range reWord.FindAllStringIndex(t, -1) {
			w := strings.ReplaceAll(t[m[0]:m[1]], "ſ", "s")
			inside := m[0] > end && strings.Trim(
				t[end:m[0]], " ,\u00a0") == ""
			end = m[1]
			low := lowered(w)
			r, _ := utf8.DecodeRuneInString(w)
			if w == low {
				small[low]++
			} else if inside && unicode.IsUpper(r) &&
				strings.ContainsFunc(w, unicode.IsLower) {
				if capital[low] == 0 {
					out[low] = w
				}
				capital[low]++
			}
		}
	})
	for low := range out {
		if small[low] >= common*capital[low] {
			delete(out, low)
		}
	}
	return out
}

// running gjev f kvart stykke laupande tekst i boki.
func running(b *Bok, f func(string)) {
	for i := range b.Delar {
		for _, bl := range b.Delar[i].Blokker {
			if bl.Slag == Yverskrift || bl.Slag == Talar {
				continue
			}
			if t := bl.Tekst(); !IsCaps(t) {
				f(t)
			}
		}
	}
}

// abbreviationsIn er ordi boki helst skriv i versalar, minst tvo gonger:
// «PDF». Berre ord etter eit ord med smaa bokstavar tel; «MERK:» fyrst i
// eit stykke er ein lapp.
func abbreviationsIn(b *Bok) map[string]bool {
	out := map[string]bool{}
	capitals, all := map[string]int{}, map[string]int{}
	running(b, func(t string) {
		counts := false
		for _, w := range reToken.FindAllString(t, -1) {
			w = strings.ReplaceAll(w, "ſ", "s")
			small := strings.ContainsFunc(w, unicode.IsLower)
			upper := strings.ContainsFunc(w, unicode.IsUpper)
			if low := lowered(w); counts {
				all[low]++
				if upper && !small && len([]rune(w)) > 1 {
					capitals[low]++
				}
			}
			counts = small
		}
	})
	for low, n := range capitals {
		if n > 1 && 2*n > all[low] {
			out[low] = true
		}
	}
	return out
}

// abbreviated er spelled med ordi i keep so som dei stend i text. Dei tvo
// er like lange, rune for rune.
func abbreviated(text, spelled string, keep map[string]bool) string {
	from, out := []rune(text), []rune(spelled)
	for _, m := range reToken.FindAllStringIndex(text, -1) {
		if w := text[m[0]:m[1]]; keep[lowered(w)] {
			a := utf8.RuneCountInString(text[:m[0]])
			copy(out[a:], from[a:a+utf8.RuneCountInString(w)])
		}
	}
	return string(out)
}

func isNumeral(text string, a, z int) bool {
	w := text[a:z]
	if !reNumeral.MatchString(w) || w[0] == 'M' && len(w) < 4 {
		return false
	}
	if !numeralWords[w] {
		return true
	}
	after := strings.TrimLeft(text[z:], " \u00a0")
	if after != "" && !strings.ContainsAny(after[:1], ".:)]-\n") &&
		!strings.HasPrefix(after, "–") &&
		!strings.HasPrefix(after, "—") {
		return false
	}
	other := func(r rune) bool { return !letterOrDigit(r) }
	before := text[strings.LastIndex(text[:a], "\n")+1 : a]
	before = strings.TrimFunc(before, other)
	before = before[strings.LastIndexFunc(before, other)+1:]
	if i := strings.IndexFunc(before, letterOrDigit); i > 0 {
		before = before[i:] // siste teiknet kann vera fleire byte
	}
	// «Haakon VI», men «Huset i» i enden av ei line
	return before == "" || counted[strings.ToLower(before)] ||
		(w == "I" || w == "VI") && !strings.HasPrefix(after, "\n")
}

// lowered er ordet med smaa bokstavar, like langt. Eit gresk ord endar
// med «ς».
func lowered(w string) string {
	in := []rune(w)
	out := make([]rune, len(in))
	for i, r := range in {
		out[i] = unicode.ToLower(r)
		if r == 'Σ' && i > 0 && unicode.IsLetter(in[i-1]) &&
			(i+1 == len(in) || !unicode.IsLetter(in[i+1])) {
			out[i] = 'ς'
		}
	}
	return string(out)
}

// Headings veit korleis yverskriftene i ei bok skal skrivast naar ingen
// ting anna segjer det: som ei setning, med namni boki sjølv hev; paa
// engelsk med stor bokstav i kvart ord. Stuttingane i boki stend.
type Headings struct {
	lang  string
	names map[string]string
	keep  map[string]bool
}

// NewHeadings les namni or boki, um noko i henne er i versalar.
func NewHeadings(b *Bok) *Headings {
	h := &Headings{lang: b.Maal}
	for i := range b.Delar {
		caps := IsCaps(b.Delar[i].Tittel)
		for _, bl := range b.Delar[i].Blokker {
			caps = caps || IsCaps(bl.Tekst())
		}
		if caps {
			h.names, h.keep = namesIn(b), abbreviationsIn(b)
			break
		}
	}
	return h
}

// Spell skriv teksten i vanlege bokstavar. source er dei same ordi fraa
// ein annan stad, og lang maalet naar det er eit anna enn i boki.
func (h *Headings) Spell(text, source, lang string) string {
	return ordinary(text, source, func(t string) string {
		if lang == "" {
			lang = h.lang
		}
		if l, _, _ := strings.Cut(lang, "-"); l == "en" {
			return abbreviated(t, everyWord(t), h.keep)
		}
		return abbreviated(t, sentence(t, h.names), h.keep)
	})
}
