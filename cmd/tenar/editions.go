package main

// Verk som finst i fleire versjonar, stend som éin rygg paa hylla.
// Versjonen vel ein inne i boki, paa tittelbladet eller i
// innhaldslista. Kvar versjon hev framleis si eigi adressa, sin eigen
// leseplass og sine eigne kort.

import (
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"aasen/internal/drill"
)

var reVersjon = regexp.MustCompile(`^(.*), (\d+)\. versjon$`)

// Desse skifte namn millom versjonane so mykje at bretting ikkje er nok.
const hpStone = "harry potter and the philosophers stone"

var gamaltNamn = map[string]string{
	"gildet pa solhoug":     "gildet pa solhaug",
	"fru inger til osterad": "fru inger til ostrat",
	// Den amerikanske utgaava skifte namn.
	"harry potter and the philosopher’s stone":               hpStone,
	"harry potter 1 - harry potter and the sorcerer's stone": hpStone,
}

// verknamn er tittelen utan versjonen, og nummeret paa versjonen (0
// naar boki ikkje hev noko).
func (bk *hyllebok) verknamn() (string, int) {
	m := reVersjon.FindStringSubmatch(bk.Tittel)
	if m == nil {
		return bk.Tittel, 0
	}
	n, _ := strconv.Atoi(m[2])
	return m[1], n
}

// samla legg versjonane av same verket i hop i h.verk.
func (h *hylle) samla() {
	bolk := map[string][]*hyllebok{}
	var rekkja []string
	for _, bk := range h.bøker {
		t, _ := bk.verknamn()
		n := leiteform(rundS(t))
		if nytt := gamaltNamn[n]; nytt != "" {
			n = nytt
		}
		n = leiteform(bk.Forfattar) + "|" + n
		if bolk[n] == nil {
			rekkja = append(rekkja, n)
		}
		bolk[n] = append(bolk[n], bk)
	}
	// Umsetjingane (translations.go) gjeng inn i det fyrste dei høver til.
	for i := 0; i < len(rekkja); i++ {
		for j := i + 1; j < len(rekkja); j++ {
			a, b := bolk[rekkja[i]], bolk[rekkja[j]]
			if slices.ContainsFunc(a, func(x *hyllebok) bool {
				return slices.ContainsFunc(b, func(y *hyllebok) bool {
					return sameWork(x, y)
				})
			}) {
				bolk[rekkja[i]] = append(a, b...)
				rekkja = slices.Delete(rekkja, j, j+1)
				j = i // den nye kann høva til ei som er prøvd
			}
		}
	}
	for _, n := range rekkja {
		for _, bk := range bolk[n] {
			bk.work = workId(n)
		}
	}
	for _, n := range rekkja {
		h.verk = append(h.verk, verkAv(bolk[n]))
	}
}

// workId er merket telefonen fær. Det kjem av forfattaren og tittelen paa
// den fyrste av utgaavone.
func workId(key string) string {
	return strings.NewReplacer(" ", "-", "|", ".").Replace(key)
}

// verkAv er ryggen for ei gruppa versjonar. Hovudversjonen er den siste
// Ibsen sjølv laga, og elles kjem grunnboki fyre umsetjingane; han gjev namn, tjukkleik og lenkja. Aaret er det
// fyrste, for daa vart verket til.
func verkAv(bb []*hyllebok) *hyllebok {
	if len(bb) == 1 {
		return bb[0]
	}
	// Dei nummererte fyrst, so andre utgaavor.
	nr := func(bk *hyllebok) int {
		if _, n := bk.verknamn(); n > 0 {
			return n
		}
		if bk.DelOrd == "akt" {
			return 1
		}
		if bk.Original != "" {
			return 1001
		}
		return 1000
	}
	sort.SliceStable(bb, func(i, j int) bool {
		return nr(bb[i]) < nr(bb[j])
	})
	hovud := bb[0]
	for _, bk := range bb {
		if nr(bk) < 1000 {
			hovud = bk
		}
	}
	v := *hovud
	v.Tittel, _ = hovud.verknamn()
	v.Utgaavor, v.Maal, v.leit = bb, nil, nil
	for _, bk := range bb {
		bk.Utgaavor, bk.Utgaava = bb, bk.utgaavenamn()
		if bk.Aar > 0 && (v.Aar == 0 || bk.Aar < v.Aar) {
			v.Aar = bk.Aar
		}
		for _, m := range bk.Maal {
			v.Maal = leggTil(v.Maal, m)
		}
		v.leit = append(v.leit, bk.leit...)
	}
	// Er samlingi berre gjevi av maalet, svarar alle utgaavone.
	if v.Samling == samlingEtter(hovud.Maal) {
		v.Samling = samlingEtter(v.Maal)
	}
	for _, bk := range bb {
		bk.Samling = v.Samling
	}
	return &v
}

// utgaavenamn er «1. versjon, 1850», eller maalet og aaret utgaava kom.
func (bk *hyllebok) utgaavenamn() string {
	namn, aar := bk.Maala(), bk.Utgaava
	if _, n := bk.verknamn(); n > 0 {
		namn = strconv.Itoa(n) + ". versjon"
	}
	if aar == "" && bk.Aar > 0 {
		aar = strconv.Itoa(bk.Aar)
	}
	if aar == "" {
		return namn
	}
	return namn + ", " + aar
}

// Versjonar er «3 versjonar», eller tomt.
func (bk *hyllebok) Versjonar() string {
	if len(bk.Utgaavor) == 0 {
		return ""
	}
	return strconv.Itoa(len(bk.Utgaavor)) + " versjonar"
}

// sistLesi er versjonen lesaren sist valde eller las i, og staden i honom.
// Er versjonen vald og ikkje lesen, er staden nil. Hev lesaren gjort
// ingen av delane, er versjonen nil òg.
func (b *Bibliotek) sistLesi(bk *hyllebok) (*hyllebok, *lesestad) {
	if len(bk.Utgaavor) == 0 {
		if s := b.place(bk); s != nil {
			return bk, s
		}
		return nil, nil
	}
	valde := map[string]time.Time{}
	b.kort.Look(func(s *drill.State) {
		for _, u := range bk.Utgaavor {
			valde[u.Id] = s.Editions[u.Id]
		}
	})
	var beste *hyllebok
	var stad *lesestad
	var sist time.Time
	for _, u := range bk.Utgaavor {
		s, tid := b.place(u), valde[u.Id]
		if s != nil && s.Tid.After(tid) {
			tid = s.Tid
		}
		if tid.After(sist) {
			beste, stad, sist = u, s, tid
		}
	}
	return beste, stad
}

// shown er utgaava hylla syner av verket: den lesaren sist valde eller
// las i, elles hovudversjonen.
func (b *Bibliotek) shown(bk *hyllebok) *hyllebok {
	if u, _ := b.sistLesi(bk); u != nil {
		return u
	}
	return bk
}

// shownIds er id-ane til utgaavone hylla syner, av verk med fleire.
func (b *Bibliotek) shownIds() map[string]bool {
	ut := map[string]bool{}
	for _, bk := range b.hylla().verk {
		if len(bk.Utgaavor) > 0 {
			ut[b.shown(bk).Id] = true
		}
	}
	return ut
}
