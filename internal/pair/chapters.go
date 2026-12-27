package pair

import "math"

// likeness is how alike each chapter of a is to each of b: a cosine over
// names, numbers and words that look alike. Words that stand in few
// chapters weigh more.
func (l *lexicon) likeness(a, b []*unit) [][]float64 {
	x, y := weights(a, len(l.a.word)), weights(b, len(l.b.word))
	all := make([][]float64, len(x))
	for i := range x {
		all[i] = make([]float64, len(y))
		for j := range y {
			s := 0.
			for w, v := range x[i] {
				top := 0.
				for o := range l.like[w] {
					top = max(top, min(v, y[j][o]))
				}
				s += top
			}
			all[i][j] = 2 * s / (total(x[i]) + total(y[j]) + 2)
		}
	}
	return all
}

func total(m map[int]float64) (n float64) {
	for _, v := range m {
		n += v
	}
	return n
}

func weights(uu []*unit, words int) []map[int]float64 {
	in := make([]float64, words) // so many chapters have the word
	all := make([]map[int]float64, len(uu))
	for i, u := range uu {
		all[i] = map[int]float64{}
		for _, w := range u.ix {
			all[i][w]++
		}
		for w := range all[i] {
			in[w]++
		}
	}
	for _, m := range all {
		for w, v := range m {
			rare := math.Log(float64(len(uu)+1) / in[w])
			m[w] = (1 + math.Log(v)) * rare
		}
	}
	return all
}

func (c *cutter) chapterScore(p piece) float64 {
	a, b := c.a[p.a:p.a+p.na], c.b[p.b:p.b+p.nb]
	x, y := sizeOf(a)*c.ratio, sizeOf(b)
	if p.na*p.nb == 0 {
		return -3 - min(x+y, 2000)/500
	}
	like := 0.
	for i, u := range a {
		for j, v := range b {
			w := float64(u.size)*c.ratio + float64(v.size)
			like += c.like[p.a+i][p.b+j] * w /
				(x*float64(p.nb) + y*float64(p.na) + 1)
		}
	}
	z := math.Log((y+20)/(x+20)) / 0.15
	return 40*like - min(z*z/2, 30) - 1.5*float64(p.na+p.nb-2) - 2
}
