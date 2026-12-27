package main

// Is a book in old spelling? The phone looks words up by itself in
// today's dictionaries. An old form can be another word there (bog, sig),
// so for such a book it asks the library first.
//
// The text decides, by words that today's spelling does not have. The
// year can't: it is often the year of the work, and the edition may be
// modernised. Nor do «hv-», «-ede» and capitals inside a sentence tell:
// modern Bokmål is full of them (hvor, allerede, names).

import (
	"strings"
	"unicode"

	"aasen/internal/bok"
)

// spellingSign is how a language shows its old spelling: the words, and
// how many of them in 10,000 make a book old, or worth a look. Besides
// them, «aa» for «å» counts in all three.
type spellingSign struct {
	words       map[string]bool
	unsure, old float64
}

func signs(unsure, old float64, words string) spellingSign {
	s := spellingSign{map[string]bool{}, unsure, old}
	for _, w := range strings.Fields(words) {
		s.words[w] = true
	}
	return s
}

// «da» is both Danish and Norwegian in the old Danish spelling. Today's
// Danish still has af, hvad and efter, so they say nothing there.
var spellingSigns = map[string]spellingSign{
	"da": signs(5, 20, "skulde vilde"),
	"nb": signs(10, 40, "af hvad hvorledes efter nu mig dig sig op bog "+
		"sprog noget nogen blev bleven skulde vilde"),
	"nn": signs(10, 40, "um hev upp yver ogso skulde vilde "+
		"vori noken komi teki funni falli slegi gali einannen "+
		"denna dessa stoga"),
}

// fewWords is what a shorter text is counted as, so that two old words
// in a short article don't make it old.
const fewWords = 2000

// oldWords is how many words in 10,000 are in old spelling. Blocks in
// another language than the book's are left out, and so are words with a
// capital: names keep their old spelling.
func oldWords(m *bok.Bok) float64 {
	sign, ok := spellingSigns[m.Maal]
	if !ok {
		return 0
	}
	all, old := 0, 0
	for _, d := range m.Delar {
		for _, bl := range d.Blokker {
			if bl.Maal != "" && bl.Maal != m.Maal {
				continue
			}
			for _, w := range reOrd.FindAllString(bl.Tekst(), -1) {
				all++
				if unicode.IsUpper([]rune(w)[0]) {
					continue
				}
				if sign.words[w] || strings.Contains(w, "aa") {
					old++
				}
			}
		}
	}
	return float64(old) * 1e4 / float64(max(all, fewWords))
}

// isOldSpelling judges what oldWords counted. unsure: some old words, but
// too few, so somebody should look and write old or new in books.txt.
func isOldSpelling(lang string, rate float64) (old, unsure bool) {
	sign, ok := spellingSigns[lang]
	if !ok {
		return false, false
	}
	return rate >= sign.old, rate >= sign.unsure && rate < sign.old
}
