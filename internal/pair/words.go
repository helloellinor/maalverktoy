package pair

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var reWord = regexp.MustCompile(`\d+|\p{L}+|[?!]`)

func wordsOf(s string) []string {
	return reWord.FindAllString(strings.ToLower(s), -1)
}

// folder makes Norwegian and English spelling of the same word meet.
var folder = strings.NewReplacer("å", "a", "ø", "o", "æ", "a",
	"ï", "i", "é", "e", "sk", "sh", "k", "c", "v", "w")

func isLetter(w string) bool {
	r, _ := utf8.DecodeRuneInString(w)
	return unicode.IsLetter(r)
}

func isNumber(s string) bool { return s[0] >= '0' && s[0] <= '9' }

// alike says that a and b look like each other, folded and in runes:
// their longest common subsequence is most of both.
func alike(a, b []rune) bool {
	if 8*min(len(a), len(b)) < 3*(len(a)+len(b)) {
		return false
	}
	prev, cur := make([]int, len(b)+1), make([]int, len(b)+1)
	for _, x := range a {
		for j, y := range b {
			if x == y {
				cur[j+1] = prev[j] + 1
			} else {
				cur[j+1] = max(cur[j], prev[j+1])
			}
		}
		prev, cur = cur, prev
	}
	return 8*prev[len(b)] >= 3*(len(a)+len(b))
}

// table is, for each word on one side, how likely each word on the
// other is to stand for it.
type table []map[int]float64

func newTable(n int) table {
	t := make(table, n)
	for i := range t {
		t[i] = map[int]float64{}
	}
	return t
}

func (t table) flip(n int) table {
	u := newTable(n)
	for i, m := range t {
		for j, v := range m {
			u[j][i] = v
		}
	}
	return u
}

// vocabulary is the words of one side, and how common each is.
type vocabulary struct {
	word  []string
	share []float64
}

// vocab numbers the words of the units, and puts the numbers in them.
func vocab(uu []*unit) (v vocabulary) {
	at := map[string]int{}
	n := 0.
	for _, u := range uu {
		for _, w := range u.words {
			k, ok := at[w]
			if !ok {
				k = len(v.word)
				at[w] = k
				v.word = append(v.word, w)
				v.share = append(v.share, 0)
			}
			u.ix = append(u.ix, k)
			v.share[k]++
			n++
		}
	}
	for i := range v.share {
		v.share[i] /= n
	}
	return v
}

// lexicon is what the two texts teach about each other's words. It
// starts with numbers, names and words that look alike.
type lexicon struct {
	a, b   vocabulary
	like   table // a -> b
	ab, ba table
}

func newLexicon(a, b []*unit) *lexicon {
	l := &lexicon{a: vocab(a), b: vocab(b)}
	l.like = newTable(len(l.a.word))
	same := map[string]int{}
	type word struct {
		at int
		r  []rune
	}
	begins := map[rune][]word{}
	for j, w := range l.b.word {
		same[w] = j
		if r := []rune(folder.Replace(w)); len(r) > 3 && !isNumber(w) {
			begins[r[0]] = append(begins[r[0]], word{j, r})
		}
	}
	for i, w := range l.a.word {
		if j, ok := same[w]; ok && (!isLetter(w) || len(w) > 3) {
			l.like[i][j] = 0.5
		}
		r := []rune(folder.Replace(w))
		if len(r) < 4 || isNumber(w) {
			continue
		}
		for _, o := range begins[r[0]] {
			if alike(r, o.r) {
				l.like[i][o.at] = 0.5
			}
		}
	}
	l.ab, l.ba = l.like, l.like.flip(len(l.b.word))
	return l
}

// learn finds which words turn up in each other's rows (IBM model 1).
func (l *lexicon) learn(rows []row) {
	var ab, ba [][2][]int
	for _, r := range rows {
		if len(r.a) == 0 || len(r.b) == 0 {
			continue
		}
		a, b := numbers(r.a), numbers(r.b)
		ab = append(ab, [2][]int{a, b})
		ba = append(ba, [2][]int{b, a})
	}
	na, nb := len(l.a.word), len(l.b.word)
	l.ab = learned(ab, na, nb, l.like)
	l.ba = learned(ba, nb, na, l.like.flip(nb))
}

func learned(rows [][2][]int, from, to int, like table) table {
	t := newTable(from)
	chance := 1 / float64(to) // no word explains it
	for _, r := range rows {
		for _, x := range r[0] {
			for _, y := range r[1] {
				t[x][y] = chance + like[x][y]*0.4
			}
		}
	}
	for range 6 {
		c := newTable(from)
		for i := range c {
			for y, v := range like[i] {
				c[i][y] = v
			}
		}
		for _, r := range rows {
			for _, y := range r[1] {
				z := chance
				for _, x := range r[0] {
					z += t[x][y]
				}
				for _, x := range r[0] {
					c[x][y] += t[x][y] / z
				}
			}
		}
		for i := range c {
			z := 0.5
			for _, v := range c[i] {
				z += v
			}
			for y, v := range c[i] {
				if v/z < 1e-5 {
					delete(c[i], y)
				} else {
					c[i][y] = v / z
				}
			}
		}
		t = c
	}
	return t
}
