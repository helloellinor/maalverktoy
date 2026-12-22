package main

// Verk som finst i fleire versjonar, stend som éin rygg paa hylla.
// Versjonen vel ein inne i boki, paa tittelbladet eller i
// innhaldslista. Kvar versjon hev framleis si eigi adressa, sin eigen
// leseplass og sine eigne kort.

import (
	"regexp"
	"sort"
	"strconv"
)

var reVersjon = regexp.MustCompile(`^(.*), (\d+)\. versjon$`)

// Desse skifte namn millom versjonane so mykje at bretting ikkje er nok.
var gamaltNamn = map[string]string{
	"gildet pa solhoug":     "gildet pa solhaug",
	"fru inger til osterad": "fru inger til ostrat",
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
	for _, n := range rekkja {
		h.verk = append(h.verk, verkAv(bolk[n]))
	}
}

// verkAv er ryggen for ei gruppa versjonar. Hovudversjonen er den siste
// Ibsen sjølv laga; han gjev namn, tjukkleik og lenkja. Aaret er det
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

// tider er tiaari versjonane kom i.
func (bk *hyllebok) tider() []string {
	if len(bk.Utgaavor) == 0 {
		return []string{bk.tidAv()}
	}
	var ut []string
	for _, u := range bk.Utgaavor {
		ut = leggTil(ut, u.tidAv())
	}
	return ut
}

// sistLesi er versjonen lesaren sist hadde oppe, og staden i honom.
func (b *Bibliotek) sistLesi(bk *hyllebok) (*hyllebok, *lesestad) {
	alle := bk.Utgaavor
	if len(alle) == 0 {
		alle = []*hyllebok{bk}
	}
	var beste *hyllebok
	var stad *lesestad
	for _, u := range alle {
		s := b.plass.hent(u.Id)
		if s != nil && (stad == nil || s.Tid.After(stad.Tid)) {
			beste, stad = u, s
		}
	}
	return beste, stad
}
