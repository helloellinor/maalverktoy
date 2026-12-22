package norront

import "strings"

// Stress is how strongly a syllable is said.
type Stress int

const (
	Unstressed Stress = iota
	Secondary         // the first syllable of a later part of a compound
	Primary           // the first syllable of the word
)

// Syllable is the sounds between two breaks.
type Syllable struct {
	Sounds []Sound
	Stress Stress
}

// Word is a word read aloud.
type Word struct {
	Spelling  string // lower case, composed letters
	Syllables []Syllable
}

// Read gives the sounds of one word. ok is false when the word has
// letters Old Norse does not have, or no vowel.
func Read(word string) (w Word, ok bool) {
	w.Spelling = clean(word)
	for i, part := range split(w.Spelling) {
		sounds, ok := readPart([]rune(part))
		if !ok {
			return Word{}, false
		}
		syl := syllables(sounds)
		if len(syl) == 0 {
			return Word{}, false
		}
		syl[0].Stress = Secondary
		if i == 0 {
			syl[0].Stress = Primary
		}
		w.Syllables = append(w.Syllables, syl...)
	}
	return w, len(w.Syllables) > 0
}

// IPA writes the word with stress marks, long marks and syllable breaks.
func (w Word) IPA() string {
	var b strings.Builder
	for i, s := range w.Syllables {
		switch {
		case s.Stress == Primary:
			b.WriteString("ˈ")
		case s.Stress == Secondary:
			b.WriteString("ˌ")
		case i > 0:
			b.WriteString(".")
		}
		for _, x := range s.Sounds {
			b.WriteString(x.IPA)
		}
	}
	return b.String()
}

// syllables divides a part before the consonant that opens the next
// syllable: ta-la, vit-ra, sys-tir. Of three or more consonants a stop
// takes an r or l with it: al-dre-gi. A long consonant is one sound and
// is held at the end of its syllable: fall-a. Barnes (2.1.4) divides
// right before the vowel instead, kall-a and far-a, to count length; for
// saying the word, the consonant goes with the vowel it opens.
func syllables(sounds []Sound) []Syllable {
	var out []Syllable
	from, last := 0, -1
	for i, s := range sounds {
		if !s.Vowel {
			continue
		}
		if last >= 0 {
			cut := opening(sounds[:i], last+1)
			out = append(out, Syllable{Sounds: sounds[from:cut]})
			from = cut
		}
		last = i
	}
	if last < 0 {
		return nil
	}
	return append(out, Syllable{Sounds: sounds[from:]})
}

// opening finds where the next syllable begins, among the consonants
// from start to the end of sounds. A vowel follows them.
func opening(sounds []Sound, start int) int {
	end := len(sounds)
	n := end - start
	if n == 0 || heavy(sounds[end-1]) {
		return end
	}
	if n > 2 {
		stop, liquid := sounds[end-2].Letters, sounds[end-1].Letters
		if liquid == "r" && strings.Contains("pbtdkgf", stop) ||
			liquid == "l" && strings.Contains("pbkgf", stop) {
			return end - 2
		}
	}
	return end - 1
}

// heavy is a consonant that is written or said as two. It closes the
// syllable before it.
func heavy(s Sound) bool {
	return s.Key == doubled || s.Key == "ng" || s.Key == "x" ||
		s.Key == "z"
}

var composed = strings.NewReplacer(
	"a\u0301", "á", "e\u0301", "é", "i\u0301", "í", "o\u0301", "ó",
	"u\u0301", "ú", "y\u0301", "ý", "ø\u0301", "ǿ", "o\u0328", "ǫ",
	"æ\u0301", "æ", "ǽ", "æ", "œ", "ǿ", "’", "", "'", "")

func clean(word string) string {
	return composed.Replace(strings.ToLower(strings.TrimSpace(word)))
}
