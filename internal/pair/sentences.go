package pair

import (
	"regexp"
	"slices"

	"aasen/internal/bok"
)

var reEnd = regexp.MustCompile(`[.!?:]["”’»]?\s+`)

// sentences cuts the paragraphs in uu at the end of each sentence.
func sentences(uu []*unit) (all []*unit) {
	for _, u := range uu {
		if !u.prose {
			all = append(all, u)
			continue
		}
		from, word, at := 0, 0, u.at
		cut := func(to int) {
			t := u.text[from:to]
			n := len(wordsOf(t))
			s := &unit{id: u.id, at: at, text: t, prose: true,
				size: len([]rune(t)), ix: u.ix[word : word+n]}
			all = append(all, s)
			from, word, at = to, word+n, at+bok.Lengd(t)
		}
		for _, m := range reEnd.FindAllStringIndex(u.text, -1) {
			if m[1] < len(u.text) {
				cut(m[1])
			}
		}
		cut(len(u.text))
	}
	return all
}

// worth is the score of a and b as one row.
func (l *lexicon) worth(a, b []*unit, ratio float64) float64 {
	one := func(uu []*unit) []*unit {
		return []*unit{{size: int(sizeOf(uu)), ix: numbers(uu)}}
	}
	c := cutter{a: one(a), b: one(b), l: l, ratio: ratio, doubt: doubt}
	c.prepare()
	return c.score(piece{0, 0, 1, 1})
}

// crosses says that a sentence or three at the edge between two rows fit
// better on the other side of it. Then the translator moved a paragraph
// break, and the rows are one.
func (l *lexicon) crosses(p, q row, ratio float64) bool {
	pa, pb := sentences(p.a), sentences(p.b)
	qa, qb := sentences(q.a), sentences(q.b)
	now := l.worth(pa, pb, ratio) + l.worth(qa, qb, ratio)
	for _, n := range []int{-3, -2, -1, 1, 2, 3} {
		if x, y := move(pa, qa, n); x != nil &&
			l.worth(x, pb, ratio)+l.worth(y, qb, ratio) > now {
			return true
		}
		if x, y := move(pb, qb, n); x != nil &&
			l.worth(pa, x, ratio)+l.worth(qa, y, ratio) > now {
			return true
		}
	}
	return false
}

// move takes n units over the edge between x and y, or gives nil when
// that leaves one side empty.
func move(x, y []*unit, n int) ([]*unit, []*unit) {
	all := join(x, y)
	k := len(x) + n
	if k <= 0 || k >= len(all) {
		return nil, nil
	}
	return all[:k], all[k:]
}

func join(x, y []*unit) []*unit {
	return append(append([]*unit(nil), x...), y...)
}

// joinCrossed makes one row of two when a sentence crosses between them.
func (l *lexicon) joinCrossed(rows []row, ratio float64) (all []row) {
	for i, r := range rows {
		if i > 0 && r.both() && rows[i-1].both() &&
			l.crosses(rows[i-1], r, ratio) {
			last := &all[len(all)-1]
			last.a, last.b = join(last.a, r.a), join(last.b, r.b)
			continue
		}
		all = append(all, r)
	}
	return all
}

// steps cuts a row with more than one paragraph on a side further: the
// paragraphs of the side with most of them, level with the sentences on
// the other that say the same. nil when a step would be empty on one
// side; then the row is best left whole.
func (l *lexicon) steps(r row, ratio float64) (all []Step) {
	if !r.both() || len(r.a)+len(r.b) == 2 {
		return nil
	}
	a, b := r.a, r.b
	if len(a) >= len(b) {
		b = sentences(b)
	} else {
		a = sentences(a)
	}
	c := cutter{a: a, b: b, l: l, ratio: ratio, doubt: doubt}
	for _, p := range c.cut(6, 3) {
		if p.na*p.nb == 0 {
			return nil
		}
		if p.a > 0 {
			x, y := a[p.a], b[p.b]
			all = append(all, Step{indexOf(r.a, x.id), x.at,
				indexOf(r.b, y.id), y.at})
		}
	}
	return unmixed(all, len(r.a), len(r.b))
}

// unmixed takes out the steps that would put a piece of one block
// together with another block: a reader can then set each step as whole
// blocks, or as a piece of one.
func unmixed(steps []Step, a, b int) []Step {
	mixed := func(k int) (drop int, is bool) {
		from, to := Step{}, Step{a, 0, b, 0}
		if k > 0 {
			from = steps[k-1]
		}
		if k < len(steps) {
			to = steps[k]
		}
		for s := 0; s < 4; s += 2 {
			last := to[s]
			if to[s+1] == 0 {
				last--
			}
			if last > from[s] && from[s+1] > 0 {
				return k - 1, true
			}
			if last > from[s] && to[s+1] > 0 {
				return k, true
			}
		}
		return 0, false
	}
	for k := 0; k <= len(steps); k++ {
		if drop, is := mixed(k); is {
			steps = slices.Delete(steps, drop, drop+1)
			k = -1
		}
	}
	return steps
}

func indexOf(uu []*unit, id string) int {
	for i, u := range uu {
		if u.id == id {
			return i
		}
	}
	return 0
}
