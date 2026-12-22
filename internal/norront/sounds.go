// Package norront turns normalised Old Norse spelling into sounds: the
// reconstructed Old West Norse of about 1200.
//
// The rules follow Michael Barnes, A New Introduction to Old Norse I
// (2008), 2.1. Three things here are ours and not his: f is voiceless
// before s, t and k, syllables are divided for speaking (see
// syllables), and the Norwegian likenesses in the key.
package norront

// Sound is one letter, or a group of letters read as one, in a word.
type Sound struct {
	Letters string // as spelled, in lower case
	Key     string // the entry in the key, see Lookup
	IPA     string
	Vowel   bool
}

// Entry is one line of the key: the letters, their sound and what to do
// with a Norwegian mouth. Rule is Nynorsk, for the reader.
type Entry struct {
	Key     string
	Letters string
	IPA     string
	Rule    string
}

const long = "ː"

// The key. A hyphen shows where in the word the letter stands.
var entries = []Entry{
	{"a", "a", "ɑ", "Kort, som i «takk»"},
	{"á", "á", "ɑː", "Lang, som i «far»"},
	{"e", "e", "e", "Kort. Same lyden som i «tre»"},
	{"é", "é", "eː", "Lang, som i «tre»"},
	{"i", "i", "i", "Kort. Same lyden som i «is»"},
	{"í", "í", "iː", "Lang, som i «is»"},
	{"o", "o", "o", "Kort. Same lyden som å i «båt»"},
	{"ó", "ó", "oː", "Lang, som å i «båt»"},
	{"u", "u", "u", "Kort, som o i «ost»"},
	{"ú", "ú", "uː", "Lang, som o i «bok»"},
	{"y", "y", "y", "Kort. Same lyden som i «lys»"},
	{"ý", "ý", "yː", "Lang, som i «lys»"},
	{"ø", "ø", "ø", "Kort. Same lyden som i «søt»"},
	{"ǿ", "ǿ", "øː", "Lang, som i «søt»"},
	{"æ", "æ", "æː", "Alltid lang, som i «ære»"},
	{"ǫ", "ǫ", "ɔ", "Open og kort, som å i «åtte»"},
	{"au", "au", "ɑu", "a og u i eitt drag, som i engelsk «now»"},
	{"ei", "ei", "ei", "e og i i eitt drag"},
	{"ey", "ey", "ey", "e og y i eitt drag, nær «øy»"},

	{"þ", "þ", "θ", "Som th i engelsk «thing»"},
	{"ð", "ð", "ð", "Som th i engelsk «this»"},
	{"f", "f-", "f", "Fremst i ordet eller i eit ordledd: f"},
	{"-f-", "-f-", "v", "Inni og sist i ordet: v"},
	{"ft", "ft", "f", "Framfor s, t og k: f"},
	{"g", "g-", "ɡ", "Hard fremst i ordet og etter n, " +
		"òg framfor e, i og y"},
	{"-g-", "-g-", "ɣ", "Mjuk: tunga stengjer ikkje heilt"},
	{"gt", "gt", "x", "Framfor s og t: kvass, som ch i tysk «ach»"},
	{"ng", "ng", "ŋɡ", "Som ng i «lang», men g-en høyrest etterpå"},
	{"nk", "nk", "ŋ", "n framfor k, som i «bank»"},
	{"h", "h", "h", "Høyrest alltid, òg framfor j, l, n og r"},
	{"hv", "hv", "hw", "h og så engelsk w. Nynorsk kv"},
	{"v", "v", "w", "Som engelsk w"},
	{"j", "j", "j", "Som i «ja»"},
	{"k", "k", "k", "Hard, òg framfor e, i og y"},
	{"kt", "kt", "k", "Framfor s og t: k, eller som ch i tysk «ach»"},
	{"p", "p", "p", "Som i «på»"},
	{"pt", "pt", "p", "Framfor s og t: p, eller f"},
	{"r", "r", "r", "Rulla. rs, rn, rt og rd smeltar ikkje saman"},
	{"-r", "-r", "r", "Rull rett på, utan vokal imellom"},
	{"s", "s", "s", "Alltid kvass. sj er s + j, sk er s + k"},
	{"b", "b", "b", "Som i «bu»"},
	{"d", "d", "d", "Høyrest alltid, òg sist i ordet"},
	{"l", "l", "l", "Som i «liv»"},
	{"m", "m", "m", "Som i «mor»"},
	{"n", "n", "n", "Som i «no»"},
	{"t", "t", "t", "Som i «tid»"},
	{"x", "x", "xs", "To lydar: ch som i tysk «ach», og så s"},
	{"z", "z", "ts", "To lydar: t og s"},
	{doubled, "tt", "tː", "Dobbel skrift: hald lyden lenge"},
}

// doubled is the key of every doubled consonant; they share one rule.
const doubled = "tt"

var entryOf = func() map[string]Entry {
	m := map[string]Entry{}
	for _, e := range entries {
		m[e.Key] = e
	}
	return m
}()

// Key gives every entry, in the order to show them.
func Key() []Entry { return append([]Entry(nil), entries...) }

// Lookup gives the entry for a key.
func Lookup(key string) (Entry, bool) {
	e, ok := entryOf[key]
	return e, ok
}

// Entry gives the key's line for this sound. A doubled consonant brings
// its own letters and IPA to the shared rule.
func (s Sound) Entry() Entry {
	e := entryOf[s.Key]
	if len([]rune(s.Letters)) == 2 && !s.Vowel {
		e.Letters, e.IPA = s.Letters, s.IPA
	}
	return e
}

const (
	pureVowels = "aáeéiíoóuúyýøǿæǫ"
	consonants = "bdfghjklmnprstvxzðþ"
)

// readPart reads one part of a compound, or a whole simple word, into
// sounds. ok is false when a letter is not Old Norse.
func readPart(part []rune) (out []Sound, ok bool) {
	at := func(i int) rune {
		if i < 0 || i >= len(part) {
			return 0
		}
		return part[i]
	}
	seenVowel := false
	for i := 0; i < len(part); {
		c, next := at(i), at(i+1)
		two := string([]rune{c, next})
		n, key, ipa, vowel := 1, string(c), "", false
		switch {
		case two == "au" || two == "ei" || two == "ey":
			n, key, vowel = 2, two, true
		case isOne(c, pureVowels):
			vowel = true
		case !isOne(c, consonants):
			return nil, false
		case c == 'g' && next == 'g' && isOne(at(i+2), "st"):
			n, key = 2, "gt"
		case c == next:
			n, ipa, key = 2, entryOf[key].IPA+long, doubled
		case two == "ng" || two == "hv":
			n, key = 2, two
		case two == "nk":
			key = "nk"
		case c == 'f' && i > 0 && isOne(next, "stk"):
			key = "ft"
		case c == 'f' && i > 0:
			key = "-f-"
		case c == 'g' && i > 0 && at(i-1) != 'n':
			key = "-g-"
			if isOne(next, "st") {
				key = "gt"
			}
		case (c == 'k' || c == 'p') && isOne(next, "st"):
			key += "t"
		case c == 'r' && next == 0 && seenVowel &&
			isOne(at(i-1), consonants):
			key = "-r"
		}
		if ipa == "" {
			ipa = entryOf[key].IPA
		}
		out = append(out, Sound{string(part[i : i+n]), key, ipa, vowel})
		seenVowel = seenVowel || vowel
		i += n
	}
	return out, true
}

// isOne says whether c is one of the letters.
func isOne(c rune, letters string) bool {
	for _, l := range letters {
		if c == l {
			return true
		}
	}
	return false
}
