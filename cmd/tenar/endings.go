package main

// Bøygningi i tenaren, med dei stutte formene fraa internal/endings.

import (
	"cmp"
	"slices"
	"strings"

	"aasen/internal/endings"
)

func (t SogaTabell) Endingar() string {
	if t.asIs {
		return besideWord(t.Former)
	}
	return endings.Three(t.Klassa, t.Former, t.Alt)
}

// Base er ordet endingane høyrer til. Dei gjev berre meining attmed det:
// «-en» av «snik» er ikkje «snig-en».
func (t SogaTabell) Base() string {
	if len(t.Former) == 0 {
		return ""
	}
	return endings.Bare(t.Former[0])
}

// Whole er dei same formene heile, med grunnforma, til eit kort som hev eit
// anna ord øvst.
func (t SogaTabell) Whole() string {
	if t.asIs {
		return besideWord(t.Former)
	}
	return endings.Whole(t.Klassa, t.Former, t.Alt)
}

// hasBase segjer um rada er grunnforma. Vantar ho i ei spalta, stend
// formene heile der: «-i» segjer ingen ting utan «bok».
func (r SogaRad) hasBase() bool {
	switch r.Namn {
	case "eintal bunde", "fleirtal ubunde", "fleirtal bunde", "presens",
		"preteritum", "perfektum partisipp", "imperativ", "inkjekjøn",
		"bunde form", "fleirtal", "komparativ", "superlativ":
		return false
	}
	return true
}

// column er alle formene i spalta i.
func (t SogaTabell) column(i int) (forms []string) {
	for _, r := range t.Radar {
		if i < len(r.Ruter) {
			for _, f := range r.Ruter[i] {
				forms = append(forms, endings.Bare(f))
			}
		}
	}
	return forms
}

// Paradigme er bøygningi i eitt maal, ei form per rad. Grunnforma stend
// heil, og dei andre som endingar.
func (t SogaTabell) Paradigme() []Paradigme {
	var ut []Paradigme
	for i, m := range t.Spaltor {
		p := Paradigme{Maal: m}
		var in *endings.Stem
		for _, r := range t.Radar {
			if i >= len(r.Ruter) || len(r.Ruter[i]) == 0 {
				continue
			}
			f := r.Ruter[i]
			if t.asIs {
				f = f[:1]
			} else if in != nil {
				f = in.All(f)
			} else if len(p.Radar) == 0 && r.hasBase() {
				x := endings.Of(t.Klassa, cmp.Or(t.Heads[m], f[0]),
					t.column(i))
				in = &x
			}
			p.Radar = append(p.Radar, Formrad{r.Vis, f[0],
				strings.Join(slices.Compact(f[1:]), ", "), r.Ny})
		}
		if len(p.Radar) > 0 {
			ut = append(ut, p)
		}
	}
	return ut
}

// Short er kasusrutone som endingar. Den fyrste er ordet sjølv, og stend
// heil.
func (k Kasus) Short() []SogaRad {
	var forms []string
	for _, r := range k.Radar {
		for _, c := range r.Ruter {
			forms = append(forms, c...)
		}
	}
	in := endings.Of("", k.Ord, forms)
	ut := slices.Clone(k.Radar)
	for i := range ut {
		ut[i].Ruter = slices.Clone(ut[i].Ruter)
		for j, c := range ut[i].Ruter {
			if i > 0 || j > 0 {
				ut[i].Ruter[j] = in.All(c)
			}
		}
	}
	return ut
}

// besideRows er radene som stend attmed ordet.
func (t SogaTabell) besideRows() []SogaRad {
	if !strings.HasPrefix(t.Klassa, "kjenneord") {
		return t.Radar
	}
	// Attmed eit kjenneord stend gradbøygjingi.
	return slices.DeleteFunc(slices.Clone(t.Radar), func(r SogaRad) bool {
		return r.Namn != "positiv" && r.Namn != "komparativ" &&
			r.Namn != "superlativ"
	})
}

// lead gjev formene i den fyrste spalta som bøygjer ordet i yverskrifti,
// og maalet hennar. «jente» skal ikkje faa «jentor» fraa landsmaalet.
func (t SogaTabell) lead(word string) (forms []string,
	alt [][]string, lang string) {
	rows := t.besideRows()
	best := 0
	for i, m := range t.Spaltor {
		f, more := formsOf(rows, i)
		if len(f) == 0 {
			continue
		}
		score := 1
		if len(rows[0].Ruter) > i && len(rows[0].Ruter[i]) > 0 &&
			rows[0].hasBase() {
			score = 2
			if len(f) > 1 && slices.ContainsFunc(rows[0].Ruter[i],
				func(x string) bool {
					return strings.EqualFold(endings.Bare(x), word)
				}) {
				score = 3
			}
		}
		if score > best {
			forms, alt, lang, best = f, more, m, score
		}
	}
	return forms, alt, lang
}
