package main

// Bøkene i den sams modellen (internal/bok): skodespel, Grammatikken og
// lesaren sine eigne bøker paa éi form. Herifraa fær blokkene id-ane
// sine, og herifraa hentar /api/v1 teksten.

import (
	"log"
	"path/filepath"
	"strconv"
	"strings"

	"aasen/internal/bok"
	"aasen/internal/epub"
	"aasen/internal/tei"
	"aasen/internal/tekst"
)

// modellar held bøkene etter id.
type modellar map[string]*bok.Bok

// blokkstad er kvar ei blokk stend.
type blokkstad struct {
	Del int
	Bl  *bok.Blokk
}

// finn gjev blokki med denne id-en.
func (m modellar) finn(bokId, id string) (blokkstad, bool) {
	if b := m[bokId]; b != nil && id != "" {
		for i := range b.Delar {
			for _, bl := range b.Delar[i].Blokker {
				if bl.Id == id {
					return blokkstad{i, bl}, true
				}
			}
		}
	}
	return blokkstad{}, false
}

// legg gjev blokkene id og legg boki til. Idtavlone ligg i mappa ids
// attmed korti; dei er sams for alle som les her.
func (m modellar) legg(b *bok.Bok, mappe string) {
	if mappe != "" {
		mappe = filepath.Join(mappe, "ids")
	}
	if err := bok.GjevIdar(b, mappe); err != nil {
		log.Printf("idar: %v", err)
	}
	m[b.Id] = b
}

func delId(i int) string { return "a" + strconv.Itoa(i+1) }

// delNr er plassen til delen med denne id-en, fraa 0, eller -1.
func delNr(id string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(id, "a"))
	if err != nil {
		return -1
	}
	return n - 1
}

// ---- Skodespel ------------------------------------------------------

func stykkemodell(s *tei.Stykke) *bok.Bok {
	b := &bok.Bok{Id: s.Id, Slag: "play", Tittel: s.Tittel,
		Forf: "Henrik Ibsen", Maal: "da", Kjelde: s.Kjelde}
	b.Aar, _ = strconv.Atoi(s.Aar)
	for _, r := range s.Roller {
		b.Personar = append(b.Personar, bok.Person{Id: r.Id,
			Namn: r.Namn, Skildring: r.Skildring,
			Replikkar: r.Replikkar, Ord: r.Ord})
	}
	for i, a := range s.Akter {
		d := bok.Del{Id: delId(i), Tittel: a.Tittel}
		for j := range a.Blokker {
			d.Blokker = append(d.Blokker, stykkeblokk(&a.Blokker[j]))
		}
		b.Delar = append(b.Delar, d)
	}
	return b
}

// leggStykke legg stykket til, og gjev blokkene i TEI-en id-ane.
func (m modellar) leggStykke(s *tei.Stykke, mappe string) {
	b := stykkemodell(s)
	m.legg(b, mappe)
	for i, a := range s.Akter {
		for j := range a.Blokker {
			a.Blokker[j].Id = b.Delar[i].Blokker[j].Id
		}
	}
}

func stykkeblokk(b *tei.Blokk) *bok.Blokk {
	ut := &bok.Blokk{Slag: bok.Replikk, Kven: b.Kven, Talar: b.Talar}
	switch b.Slag {
	case tei.Scene:
		ut.Slag, ut.Nivaa = bok.Yverskrift, 3
		ut.Bitar = []bok.Bit{{T: b.Tittel}}
		return ut
	case tei.Anvisning:
		ut.Slag = bok.Anvisning
	default:
		ut.Nr = strconv.Itoa(b.Nr)
	}
	var bitar []bok.Bit
	for i, a := range b.Avsnitt {
		if i > 0 {
			bitar = append(bitar, bok.Bit{T: "\n"})
		}
		for _, x := range a.Bitar {
			bitar = append(bitar, bok.Bit{
				T:   strings.ReplaceAll(x.Tekst, "\n", " "),
				Anv: x.Anvisning, Kursiv: x.Uthevd})
		}
	}
	ut.Bitar = bok.Reins(bitar)
	return ut
}

// ---- Grammatikken ---------------------------------------------------

func grammatikkmodell(v *Verk) *bok.Bok {
	b := &bok.Bok{Id: grammatikkId, Slag: "grammar", Tittel: v.Tittel,
		Forf: "Ivar Aasen", Maal: "da", Aar: 1864}
	for i, d := range v.Delar {
		ut := bok.Del{Id: delId(i), Tittel: d.Tittel}
		for j := range d.Blokker {
			ut.Blokker = append(ut.Blokker,
				grammatikkblokk(&d.Blokker[j]))
		}
		b.Delar = append(b.Delar, ut)
	}
	return b
}

func (m modellar) leggGrammatikk(v *Verk, mappe string) {
	b := grammatikkmodell(v)
	m.legg(b, mappe)
	for i, d := range v.Delar {
		for j := range d.Blokker {
			d.Blokker[j].Id = b.Delar[i].Blokker[j].Id
		}
	}
}

func grammatikkblokk(b *tekst.Blokk) *bok.Blokk {
	ut := &bok.Blokk{Slag: bok.Avsnitt, Nr: nummerteikn(b),
		Inn: b.IMerknad, Bitar: stumpar(b.Stumpar)}
	if n := tekst.Overskriftsnivå(b.Slag); n > 0 {
		ut.Slag, ut.Nivaa = bok.Yverskrift, n
		t := b.Tittel
		if b.Undertittel != "" {
			t += "\n" + b.Undertittel
		}
		ut.Bitar = []bok.Bit{{T: t}}
		return ut
	}
	switch b.Slag {
	case tekst.Merknad:
		ut.Slag = bok.Merknad
	case tekst.Oppsett:
		ut.Slag = bok.Tabell
		for _, r := range b.Tabell.Rader {
			var rad []bok.Celle
			for i, c := range r.Celler {
				celle := bok.Celle{Bitar: stumpar(c)}
				n := b.Tabell.Spenn(len(r.Celler), i)
				if n > 1 {
					celle.Spenn = n
				}
				rad = append(rad, celle)
			}
			ut.Rader = append(ut.Rader, rad)
		}
	}
	return ut
}

// nummerteikn er nummeret slik det stend prenta: «§ 112», «a)», «II.».
func nummerteikn(b *tekst.Blokk) string {
	switch {
	case b.Nummer == "" || b.Slag == tekst.Oppslag:
		return b.Nummer
	case b.Slag == tekst.Paragraf:
		return "§ " + b.Nummer
	case b.Slag == tekst.Listepunkt, b.Slag == tekst.Underpunkt:
		return b.Nummer + ")"
	case b.Slag == tekst.Døme:
		return b.Nummer + ","
	}
	return b.Nummer + tekst.Skiljeteikn(b.Nummer)
}

func stumpar(st []tekst.Stump) []bok.Bit {
	var ut []bok.Bit
	for _, s := range st {
		ut = append(ut, bok.Bit{T: s.Tekst, Kursiv: s.Kursiv,
			Feit: s.Feit})
	}
	return bok.Reins(ut)
}

// ---- Lesaren sine eigne bøker ---------------------------------------

func epubmodell(e *epub.Bok) *bok.Bok {
	b := &bok.Bok{Id: e.Id, Slag: "book", Tittel: e.Tittel,
		Forf: namnFram(e.Forfattar), Maal: maalAv(e),
		Kjelde: e.Kjelde}
	b.Aar, _ = strconv.Atoi(e.Aar)
	for i, k := range e.Kapittel {
		b.Delar = append(b.Delar, bok.Del{Id: delId(i),
			Tittel: k.Namn(), Blokker: k.Blokker})
	}
	return b
}
