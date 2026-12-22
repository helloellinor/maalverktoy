package main

// Stonga øvst, den same paa kvar side: vegen attende til biblioteket,
// kvar ein er, og kor langt ein er komen. Knappen med namnet paa delen
// opnar innhaldslista i rifta (plass.js).

import "strconv"

type toppdata struct {
	Bok      *hyllebok
	Del      int // indeks i Bok.Delar; -1 paa tittelbladet
	Stad     *lesestad
	Forfalne int
	Oob      bool   // htmx byter ut bitane kvar for seg
	Reiskap  string // siste § i Grammatikken, som hev reiskapen sin her
}

// topp er stonga paa ei side i boki id.
func (b *Bibliotek) topp(id string, del int) toppdata {
	return toppdata{Bok: b.anyBook(id), Del: del,
		Stad: b.plass.hent(id), Forfalne: b.kort.forfalne()}
}

// Topp er stonga i Grammatikken. Sidone der er dei same for alle
// lesarar, so ho veit korkje um kort eller bokmerke.
func (d sidedata) Topp() toppdata {
	return toppdata{Bok: d.Verk.Bok, Del: d.Aktiv.Id, Oob: d.Oob,
		Reiskap: d.Verk.SisteP}
}

func (t toppdata) No() *bokdel {
	if t.Del < 0 || t.Bok == nil || t.Del >= len(t.Bok.Delar) {
		return nil
	}
	return &t.Bok.Delar[t.Del]
}

// Teljing er «akt 3 av 5».
func (t toppdata) Teljing() string {
	return t.Bok.DelOrd + " " + strconv.Itoa(t.Del+1) + " av " +
		strconv.Itoa(len(t.Bok.Delar))
}

// lesen er kor mange prosent av del i som er lesne, etter bokmerket paa
// tittelbladet og etter sida ein er paa elles.
func (t toppdata) lesen(i int) int {
	del, brok := t.Del, 0.0
	if del < 0 {
		if t.Stad == nil {
			return 0
		}
		del, brok = t.Stad.Del, t.Stad.Brok
	}
	switch {
	case i < del:
		return 100
	case i == del:
		return int(100 * brok)
	}
	return 0
}

// toppbit er ein bit av framgangslina, og ei rad i innhaldslista.
type toppbit struct {
	*bokdel
	Lesen int
	No    bool
	Fyrst bool // fyrste i bolken sin
}

func (t toppdata) Bitar() []toppbit {
	if t.Bok == nil {
		return nil
	}
	ut := make([]toppbit, len(t.Bok.Delar))
	bolk := ""
	for i := range t.Bok.Delar {
		d := &t.Bok.Delar[i]
		ut[i] = toppbit{bokdel: d, Lesen: t.lesen(i), No: i == t.Del,
			Fyrst: d.Bolk != bolk}
		bolk = d.Bolk
	}
	return ut
}

// Mange: ei lang liste vert sett tettare, so rifta held seg stutt.
func (t toppdata) Mange() bool { return len(t.Bok.Delar) > 8 }

// Rutor: kapitli heiter berre 1, 2, 3 …, og stend i rutor i staden for
// kvar si line.
func (t toppdata) Rutor() bool {
	for _, d := range t.Bok.Delar {
		if !d.Tal {
			return false
		}
	}
	return true
}
