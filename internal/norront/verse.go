package norront

import (
	"strings"
	"unicode"
)

// A stanza is sung on beats, and the beats are tied together by stave
// rhyme: stressed words that begin with the same sound. All vowels rhyme
// with each other; sp, st and sk only with themselves.
//
// Eddic lines come in twos, bound by one sound. In ljóðaháttr every third
// line stands alone and has the rhyme within itself. Scan works the rhyme
// out from the sounds and a rough weight of each word. When two answers
// are as good as each other it gives none: a blank is honest, a wrong
// mark teaches the wrong thing.

// Beat is a stressed place in a line. The numbers count letters (runes)
// from the start of the line, and the end is not included.
type Beat struct {
	Start, End           int // the vowel under the beat
	StaveStart, StaveEnd int // the rhyming letters; equal when none
}

// weight is how readily a word takes a beat.
type weight int

const (
	light  weight = iota // pronouns, particles, auxiliaries
	medium               // finite verbs, light adverbs, possessives
	heavyW               // nouns, adjectives and everything else
)

type token struct {
	word   Word
	at     int // where in the line it starts
	weight weight
	stave  string // the class it rhymes in
	letter int    // how many letters make the stave
}

// Scan gives the beats for every line of every stanza of one poem.
func Scan(stanzas [][]string) [][][]Beat {
	read := make([][][]token, len(stanzas))
	for i, lines := range stanzas {
		for _, l := range lines {
			read[i] = append(read[i], tokens(l))
		}
	}
	triples := inTriples(read)
	out := make([][][]Beat, len(stanzas))
	for i, lines := range read {
		out[i] = scanStanza(lines, triples)
	}
	return out
}

// inTriples says whether the poem as a whole is in ljóðaháttr: which way
// of dividing the stanzas finds rhyme in the larger share of its units.
func inTriples(poem [][][]token) bool {
	var found, units [2]int
	for _, lines := range poem {
		for way, layout := range layouts(len(lines)) {
			units[way] += len(layout)
			found[way] += rhymes(lines, layout)
		}
	}
	return found[1]*units[0] > found[0]*units[1]
}

// layouts gives the two plain ways to divide n lines, in twos and in
// ljóðaháttr, as the number of lines in each unit. A way that does not
// come out even is nil.
func layouts(n int) (ways [2][]int) {
	if n > 0 && n%2 == 0 {
		for i := 0; i < n; i += 2 {
			ways[0] = append(ways[0], 2)
		}
	}
	if n%3 == 0 {
		for i := 0; i < n; i += 3 {
			ways[1] = append(ways[1], 2, 1)
		}
	}
	return ways
}

func rhymes(lines [][]token, layout []int) (n int) {
	at := 0
	for _, size := range layout {
		if staveOf(lines[at:at+size]) != "" {
			n++
		}
		at += size
	}
	return n
}

func scanStanza(lines [][]token, triples bool) [][]Beat {
	twos, threes := [][]int{}, extended(len(lines))
	if l := layouts(len(lines))[0]; l != nil {
		twos = append(twos, l)
	}
	use, other := twos, threes
	if triples {
		use, other = threes, twos
	}
	units, all := bestUnits(lines, use)
	if !all {
		if u, ok := bestUnits(lines, other); ok || len(use) == 0 {
			units = u
		}
	}
	out := make([][]Beat, len(lines))
	for _, u := range units {
		unit := lines[u.at : u.at+u.size]
		stave := staveOf(unit)
		for i, l := range unit {
			out[u.at+i] = beats(l, stave, u.size == 1)
		}
	}
	return out
}

// extended gives every way to divide n lines in ljóðaháttr where a pair
// is followed by one to three full lines.
func extended(n int) (ways [][]int) {
	if n == 0 {
		return [][]int{nil}
	}
	for full := 1; full <= 3 && full+2 <= n; full++ {
		head := []int{2, 1, 1, 1}[:1+full]
		for _, rest := range extended(n - 2 - full) {
			ways = append(ways, append(append([]int{}, head...), rest...))
		}
	}
	return ways
}

type unit struct{ at, size int }

// bestUnits finds the layout where most lines are bound by rhyme. When
// several are as good, only the units they agree on are given. all says
// whether every line is bound.
func bestUnits(lines [][]token, ways [][]int) (out []unit, all bool) {
	best := -1
	for _, way := range ways {
		at, bound := 0, 0
		var units []unit
		for _, size := range way {
			if staveOf(lines[at:at+size]) != "" {
				bound += size
			}
			units = append(units, unit{at, size})
			at += size
		}
		switch {
		case bound > best:
			best, out = bound, units
		case bound == best:
			out = common(out, units)
		}
	}
	return out, best == len(lines)
}

func common(a, b []unit) (out []unit) {
	in := map[unit]bool{}
	for _, u := range b {
		in[u] = true
	}
	for _, u := range a {
		if in[u] {
			out = append(out, u)
		}
	}
	return out
}

// staveOf finds the sound that binds a unit, or "" when none stands out.
func staveOf(unit [][]token) string {
	best, bestScore, tie := "", 0, false
	seen := map[string]bool{}
	for _, l := range unit {
		for _, t := range l {
			if t.weight == light || seen[t.stave] {
				continue
			}
			seen[t.stave] = true
			switch s := score(unit, t.stave); {
			case s > bestScore:
				best, bestScore, tie = t.stave, s, false
			case s == bestScore:
				tie = true
			}
		}
	}
	if tie {
		return ""
	}
	return best
}

// score weighs one sound in a unit; 0 means it cannot bind it. The first
// line of a pair has one or two staves and the second has one. A line on
// its own has two or three.
func score(unit [][]token, stave string) int {
	var number, weights [2]int
	for i, l := range unit {
		for _, t := range l {
			if t.weight == light || t.stave != stave {
				continue
			}
			number[i]++
			if len(unit) == 1 {
				weights[0] += int(t.weight)
			} else if int(t.weight) > weights[i] {
				weights[i] = int(t.weight)
			}
		}
	}
	if len(unit) == 1 {
		if number[0] < 2 || number[0] > 3 {
			return 0
		}
		return weights[0]
	}
	if number[0] < 1 || number[0] > 2 || number[1] != 1 {
		return 0
	}
	return weights[0] + weights[1]
}

// beats places the beats in one line: two, or up to three in a full
// line. Where the words do not say which, only the staves are given.
func beats(l []token, stave string, full bool) []Beat {
	var staves, heavy, some []token
	for _, t := range l {
		if t.weight == light {
			continue
		}
		some = append(some, t)
		if t.weight == heavyW {
			heavy = append(heavy, t)
		}
		if stave != "" && t.stave == stave {
			staves = append(staves, t)
		}
	}
	covers := func(set []token) bool {
		if len(set) != 2 && !(full && len(set) == 3) {
			return false
		}
		n := 0
		for _, t := range set {
			if stave != "" && t.stave == stave {
				n++
			}
		}
		return n == len(staves)
	}
	use := staves
	switch {
	case covers(heavy):
		use = heavy
	case covers(some):
		use = some
	}
	var out []Beat
	for _, t := range use {
		b := Beat{}
		b.Start, b.End = t.vowel(Primary)
		if stave != "" && t.stave == stave {
			b.StaveStart, b.StaveEnd = t.at, t.at+t.letter
		}
		out = append(out, b)
	}
	// a compound alone in its line has a beat on each part
	if len(some) == 1 && len(use) == 1 && !full {
		if from, to := use[0].vowel(Secondary); to > 0 {
			out = append(out, Beat{Start: from, End: to})
		}
	}
	return out
}

// vowel finds the vowel of the first syllable with this stress.
func (t token) vowel(s Stress) (from, to int) {
	at := t.at
	for _, syl := range t.word.Syllables {
		for _, x := range syl.Sounds {
			n := len([]rune(x.Letters))
			if x.Vowel && syl.Stress == s {
				return at, at + n
			}
			at += n
		}
	}
	return 0, 0
}

// tokens reads the words of a line. Words that cannot be read are left
// out, and so are those whose letters do not match the line one by one.
func tokens(line string) (out []token) {
	letters := []rune(line)
	for i := 0; i < len(letters); {
		if !unicode.IsLetter(letters[i]) {
			i++
			continue
		}
		from := i
		for i < len(letters) && unicode.IsLetter(letters[i]) {
			i++
		}
		w, ok := Read(string(letters[from:i]))
		if !ok || len([]rune(w.Spelling)) != i-from {
			continue
		}
		t := token{word: w, at: from, weight: weightOf(w.Spelling)}
		t.stave, t.letter = staveClass(w)
		out = append(out, t)
	}
	return out
}

func staveClass(w Word) (class string, letters int) {
	s := w.Syllables[0].Sounds
	switch {
	case s[0].Vowel:
		return "vowel", len([]rune(s[0].Letters))
	case s[0].Letters == "hv":
		return "h", 1
	case s[0].Letters == "s" && strings.Contains("ptk", s[1].Letters):
		return "s" + s[1].Letters, 2
	}
	return s[0].Letters, 1
}

// StaveOf names the sound a word rhymes with: words with the same name
// rhyme. It is "" for a word that cannot be read.
func StaveOf(word string) string {
	w, ok := Read(word)
	if !ok {
		return ""
	}
	class, _ := staveClass(w)
	return class
}

func weightOf(word string) weight {
	if w, ok := weights[word]; ok {
		return w
	}
	return heavyW
}
