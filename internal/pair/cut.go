package pair

import "math"

// cutter cuts two lists of units into rows, in order. Nothing changes
// places; a unit without a partner gets a row of its own.
type cutter struct {
	a, b  []*unit
	l     *lexicon
	ratio float64     // how much longer b is than a
	doubt float64     // the share of words that nothing explains
	like  [][]float64 // only for chapters (chapters.go)

	ab, ba [][][]float32 // explain, saved
	near   nearby
}

// piece is na units from a on the one side, nb from b on the other.
type piece struct{ a, b, na, nb int }

const (
	firstDoubt = 0.9 // before anything is learnt
	doubt      = 0.6
	skipCost   = 6
	// hopeless is a pair far too long or short to be worth reading.
	hopeless = 16
)

func sizeOf(uu []*unit) (n float64) {
	for _, u := range uu {
		n += float64(u.size)
	}
	return n
}

func wordCount(uu []*unit) (n float64) {
	for _, u := range uu {
		n += float64(len(u.ix))
	}
	return n
}

// nearby is the part of the lexicon that a cutter needs, as plain rows of
// numbers: looking words up in the maps takes most of the time.
type nearby struct {
	a, b   [][]int32 // the words of each unit, numbered anew
	n      int       // how many different words b has
	ab, ba []float32 // [a*n+b]
}

func renumber(uu []*unit) (words [][]int32, order []int) {
	at := map[int]int32{}
	words = make([][]int32, len(uu))
	for i, u := range uu {
		words[i] = make([]int32, len(u.ix))
		for k, w := range u.ix {
			j, ok := at[w]
			if !ok {
				j = int32(len(order))
				at[w] = j
				order = append(order, w)
			}
			words[i][k] = j
		}
	}
	return words, order
}

func (l *lexicon) near(a, b []*unit) (t nearby) {
	var x, y []int
	t.a, x = renumber(a)
	t.b, y = renumber(b)
	t.n = len(y)
	t.ab = make([]float32, len(x)*len(y))
	t.ba = make([]float32, len(x)*len(y))
	for i, w := range x {
		m := l.ab[w]
		for j, o := range y {
			t.ab[i*t.n+j] = float32(m[o])
		}
	}
	for j, o := range y {
		m := l.ba[o]
		for i, w := range x {
			t.ba[i*t.n+j] = float32(m[w])
		}
	}
	return t
}

// explain is how well unit i of a explains each word of unit j of b, and
// the other way.
func (c *cutter) explain(i, j int) ([]float32, []float32) {
	if c.ab[i][j] == nil {
		t := &c.near
		x := make([]float32, len(t.b[j]))
		y := make([]float32, len(t.a[i]))
		for r, w := range t.a[i] {
			at := int(w) * t.n
			ab, ba := t.ab[at:at+t.n], t.ba[at:at+t.n]
			for k, e := range t.b[j] {
				x[k] += ab[e]
				y[r] += ba[e]
			}
		}
		c.ab[i][j], c.ba[i][j] = x, y
	}
	return c.ab[i][j], c.ba[i][j]
}

func (c *cutter) score(p piece) float64 {
	if c.like != nil {
		return c.chapterScore(p)
	}
	a, b := c.a[p.a:p.a+p.na], c.b[p.b:p.b+p.nb]
	x, y := sizeOf(a), sizeOf(b)
	var s float64
	switch {
	case p.na*p.nb == 0:
		return -skipCost - min(x+y, 300)*0.01
	case p.na == 1 && p.nb == 1:
		s = -0.1
	case min(p.na, p.nb) == 1:
		s = -1 - 0.25*float64(max(p.na, p.nb)-2)
	default:
		s = -4 - 0.25*float64(p.na+p.nb-4)
	}
	z := (y - x*c.ratio) / math.Sqrt(6.8*(x+y)/2+30)
	if z*z/2 > hopeless {
		return -1e4
	}
	return s + c.gain(p, wordCount(a), wordCount(b))/2 - z*z/2
}

// gain is how much better the sides explain each other than chance does.
func (c *cutter) gain(p piece, na, nb float64) (g float64) {
	d := c.doubt
	for j := p.b; j < p.b+p.nb; j++ {
		for k, w := range c.b[j].ix {
			t := float32(0)
			for i := p.a; i < p.a+p.na; i++ {
				x, _ := c.explain(i, j)
				t += x[k]
			}
			g += math.Log(d + (1-d)*float64(t)/na/c.l.b.share[w])
		}
	}
	for i := p.a; i < p.a+p.na; i++ {
		for k, w := range c.a[i].ix {
			t := float32(0)
			for j := p.b; j < p.b+p.nb; j++ {
				_, y := c.explain(i, j)
				t += y[k]
			}
			g += math.Log(d + (1-d)*float64(t)/nb/c.l.a.share[w])
		}
	}
	return g
}

// shapes are the sizes a row can have: one with up to most, and a few
// with up to mixed.
func shapes(most, mixed int) (all [][2]int) {
	all = [][2]int{{1, 1}, {1, 0}, {0, 1}}
	for k := 2; k <= most; k++ {
		all = append(all, [2]int{k, 1}, [2]int{1, k})
	}
	for a := 2; a <= mixed; a++ {
		for b := 2; b <= mixed; b++ {
			if min(a, b) <= 3 {
				all = append(all, [2]int{a, b})
			}
		}
	}
	return all
}

// cut finds the best rows for the whole of both lists at once. It only
// looks near the diagonal.
func (c *cutter) cut(most, mixed int) (rows []piece) {
	n, m := len(c.a), len(c.b)
	all := shapes(most, mixed)
	c.prepare()
	long := float64(max(n, m))
	band := max(25, 0.25*long)
	best := make([][]float64, n+1)
	from := make([][][2]int, n+1)
	for i := range best {
		best[i], from[i] = make([]float64, m+1), make([][2]int, m+1)
		for j := range best[i] {
			best[i][j] = math.Inf(-1)
		}
	}
	best[0][0] = 0
	for i := 0; i <= n; i++ {
		x := float64(i) / float64(max(n, 1))
		for j := 0; j <= m; j++ {
			y := float64(j) / float64(max(m, 1))
			if math.Abs(x-y)*long > band {
				continue
			}
			for _, h := range all {
				a, b := i-h[0], j-h[1]
				if a < 0 || b < 0 || math.IsInf(best[a][b], -1) {
					continue
				}
				v := best[a][b] + c.score(piece{a, b, h[0], h[1]})
				if v > best[i][j] {
					best[i][j], from[i][j] = v, h
				}
			}
		}
	}
	for i, j := n, m; i > 0 || j > 0; {
		h := from[i][j]
		i, j = i-h[0], j-h[1]
		rows = append(rows, piece{i, j, h[0], h[1]})
	}
	reverse(rows)
	return rows
}

func (c *cutter) prepare() {
	if c.like != nil {
		return
	}
	c.near = c.l.near(c.a, c.b)
	c.ab = make([][][]float32, len(c.a))
	c.ba = make([][][]float32, len(c.a))
	for i := range c.ab {
		c.ab[i] = make([][]float32, len(c.b))
		c.ba[i] = make([][]float32, len(c.b))
	}
}
