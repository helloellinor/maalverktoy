package main

// Bøygningi i tenaren, med dei stutte formene fraa internal/endings.

import (
	"slices"
	"strings"

	"aasen/internal/endings"
)

func (t SogaTabell) Endingar() string {
	return endings.Three(t.Klassa, t.Former)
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
	if len(t.Former) < 2 {
		return ""
	}
	var ut []string
	for _, f := range t.Former[:min(4, len(t.Former))] {
		ut = append(ut, endings.Bare(f))
	}
	return strings.Join(ut, ", ")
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
			if in != nil {
				f = in.All(f)
			} else if len(p.Radar) == 0 && r.hasBase() {
				x := endings.Of(t.Klassa, f[0], t.column(i))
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

// lead gjev formene i den fyrste spalta som bøygjer ordet i yverskrifti,
// og maalet hennar. «jente» skal ikkje faa «jentor» fraa landsmaalet.
func (t SogaTabell) lead(word string) ([]string, string) {
	rows := t.Radar
	if strings.HasPrefix(t.Klassa, "kjenneord") {
		// Attmed eit kjenneord stend gradbøygjingi.
		rows = slices.DeleteFunc(slices.Clone(rows),
			func(r SogaRad) bool {
				return r.Namn != "positiv" &&
					r.Namn != "komparativ" && r.Namn != "superlativ"
			})
	}
	var forms []string
	var lang string
	best := 0
	for i, m := range t.Spaltor {
		f := fyrsteFormer(rows, i)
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
			forms, lang, best = f, m, score
		}
	}
	return forms, lang
}
