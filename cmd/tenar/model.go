package main

// Bøkene i den sams modellen (internal/bok): skodespel, Grammatikken og
// lesaren sine eigne bøker paa éi form. Herifraa fær blokkene id-ane
// sine, og herifraa hentar /api/v1 teksten.

import (
	"log"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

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
	if err := gjevIdar(b, mappe); err != nil {
		log.Printf("idar: %v", err)
	}
	m[b.Id] = b
}

func gjevIdar(b *bok.Bok, kortmappe string) error {
	if kortmappe != "" {
		kortmappe = filepath.Join(kortmappe, "ids")
	}
	return bok.GjevIdar(b, kortmappe)
}

// spellBook skriv tittelen og forfattaren i vanlege bokstavar, og gjev
// det som gjer det same med resten av boki naar blokkene hev fenge id.
func spellBook(e *epub.Bok, maal string) func(*bok.Bok) {
	raw := epubmodell(e, maal)
	h := bok.NewHeadings(raw)
	e.Tittel = h.FindTitle(raw)
	e.Undertittel = h.Spell(e.Undertittel, "", "")
	e.Forfattar = bok.Name(e.Forfattar, "")
	return func(b *bok.Bok) {
		b.SetKinds(len(e.Kapittel) > 0 && e.Kapittel[0].Cover)
		var raw, part string // bolken fyrr og etter
		for i := range e.Kapittel {
			k := &e.Kapittel[i]
			switch {
			case k.PartPage:
				raw = k.Bolk
				part = h.PartTitle(b, &b.Delar[i], raw)
				k.Bolk, k.Tittel = part, part
			case k.Bolk != "" && k.Bolk == raw:
				k.Bolk = part
			default:
				k.Bolk = h.Spell(k.Bolk, "", "")
			}
			if !k.PartPage {
				k.Tittel = h.PartTitle(b, &b.Delar[i], k.Tittel)
			}
			b.Delar[i].Tittel = k.Namn()
			b.Delar[i].Section = k.Bolk
			b.Delar[i].PartPage = k.PartPage
		}
		b.Ordinary(h)
		sections := make([]string, len(e.Kapittel))
		for i, k := range e.Kapittel {
			sections[i] = k.Bolk
		}
		b.LabelHeadings(sections)
	}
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
		notes := map[*tei.Note]*bok.Blokk{}
		for _, n := range a.Notes {
			notes[n] = noteBlock(n)
		}
		for j := range a.Blokker {
			d.Blokker = append(d.Blokker,
				stykkeblokk(&a.Blokker[j], notes))
		}
		for _, n := range a.Notes {
			d.Blokker = append(d.Blokker, notes[n])
		}
		b.Delar = append(b.Delar, d)
	}
	return b
}

// noteBlock er ei ordforklaring, som er paa bokmaal i alle stykki.
func noteBlock(n *tei.Note) *bok.Blokk {
	b := &bok.Blokk{Slag: bok.Note, Nr: n.Mark, Maal: "nb"}
	for _, r := range n.Runs {
		b.Bitar = append(b.Bitar,
			bok.Bit{T: r.Text, Kursiv: r.Italic, Feit: r.Bold})
	}
	b.Bitar = bok.Reins(b.Bitar)
	return b
}

// leggStykke legg stykket til.
func (m modellar) leggStykke(s *tei.Stykke, mappe string) {
	m.leggAlle([]*tei.Stykke{s}, mappe)
}

// leggAlle gjer det med mange, so mange um gongen som maskina hev kjernar.
func (m modellar) leggAlle(alle []*tei.Stykke, mappe string) {
	made := make([]*bok.Bok, len(alle))
	var wait sync.WaitGroup
	turn := make(chan struct{}, runtime.NumCPU())
	for i, s := range alle {
		wait.Add(1)
		go func() {
			defer wait.Done()
			turn <- struct{}{}
			made[i] = playModel(s, mappe)
			<-turn
		}()
	}
	wait.Wait()
	for _, b := range made {
		m[b.Id] = b
	}
}

// playModel er stykket i den sams formi, og gjev blokkene i TEI-en
// id-ane.
func playModel(s *tei.Stykke, mappe string) *bok.Bok {
	b := stykkemodell(s)
	if err := gjevIdar(b, mappe); err != nil {
		log.Printf("idar: %v", err)
	}
	h := bok.NewHeadings(b)
	b.Tittel = h.FindTitle(b)
	b.Ordinary(h)
	s.Tittel = b.Tittel
	s.Undertittel = h.Spell(s.Undertittel, "", "")
	s.Personar = h.Spell(s.Personar, "", "")
	for i, r := range s.Roller {
		r.Namn = b.Personar[i].Namn
	}
	for i := range s.Akter {
		a := &s.Akter[i]
		a.Tittel = b.Delar[i].Tittel
		for j := range a.Blokker {
			bl := b.Delar[i].Blokker[j]
			a.Blokker[j].Id, a.Blokker[j].Talar = bl.Id, bl.Talar
			if bl.Slag == bok.Yverskrift {
				a.Blokker[j].Tittel = bl.Tekst()
			}
		}
		for j, n := range a.Notes {
			n.Id = b.Delar[i].Blokker[len(a.Blokker)+j].Id
		}
	}
	return b
}

func stykkeblokk(b *tei.Blokk,
	notes map[*tei.Note]*bok.Blokk) *bok.Blokk {
	ut := &bok.Blokk{Slag: bok.Replikk, Kven: b.Kven, Talar: b.Talar}
	switch b.Slag {
	case tei.Scene:
		ut.Slag, ut.Nivaa = bok.Yverskrift, 3
		ut.Bitar = []bok.Bit{{T: b.Tittel}}
		return ut
	case tei.Anvisning:
		ut.Slag = bok.Anvisning
	case tei.Vers:
		ut.Slag, ut.Fyrst = bok.Vers, b.Fyrst
	default:
		ut.Nr = strconv.Itoa(b.Nr)
	}
	var bitar []bok.Bit
	for i, a := range b.Avsnitt {
		if i > 0 {
			bitar = append(bitar, bok.Bit{T: "\n"})
		}
		for _, x := range a.Bitar {
			if x.Note != nil {
				bitar = append(bitar, bok.Bit{Note: &bok.NoteRef{
					Mark: x.Note.Mark, Til: notes[x.Note]}})
				continue
			}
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
		if d.Tittel == tekst.TitlePage {
			// Fili hev heile bladet i eitt avsnitt.
			ut.Slag, ut.Blokker = bok.TitlePart, grammarTitle()
		} else {
			for j := range d.Blokker {
				ut.Blokker = append(ut.Blokker,
					grammatikkblokk(&d.Blokker[j]))
			}
		}
		b.Delar = append(b.Delar, ut)
	}
	return b
}

func (m modellar) leggGrammatikk(v *Verk, mappe string) {
	b := grammatikkmodell(v)
	m.legg(b, mappe)
	for i, d := range v.Delar {
		if b.Delar[i].Slag == bok.TitlePart {
			continue // tittelbladet er sett for seg, i del.html
		}
		for j := range d.Blokker {
			d.Blokker[j].Id = b.Delar[i].Blokker[j].Id
		}
	}
}

const grammarEdition = "Omarbeidet Udgave af " +
	"„Det norſke Folkeſprogs Grammatik“"

// grammarTitle er tittelbladet, med dei same linone som i del.html.
func grammarTitle() (ut []*bok.Blokk) {
	for _, l := range []struct {
		role bok.Role
		text string
	}{
		{bok.RoleAuthor, "Ivar Aaſen"},
		{bok.RoleTitle, "Norſk\nGrammatik"},
		{bok.RoleAbout, grammarEdition},
		{bok.RoleAbout, "Chriſtiania\n" +
			"P. T. Mallings Forlagsboghandel\n1864"},
		{bok.RolePublisher, "Elektroniſk utgåve · " +
			"Det Norſke Samlaget · Oslo 1997"},
	} {
		bl := &bok.Blokk{Slag: bok.Avsnitt, Role: l.role,
			Bitar: []bok.Bit{{T: l.text}}}
		if l.role == bok.RoleTitle {
			bl.Slag, bl.Nivaa = bok.Yverskrift, 1
		}
		ut = append(ut, bl)
	}
	return ut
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

func epubmodell(e *epub.Bok, maal string) *bok.Bok {
	b := &bok.Bok{Id: e.Id, Slag: "book", Tittel: e.Tittel,
		Forf: namnFram(e.Forfattar), Maal: maal,
		Kjelde: e.Kjelde}
	b.Aar, _ = strconv.Atoi(e.Aar)
	for i, k := range e.Kapittel {
		b.Delar = append(b.Delar, bok.Del{Id: delId(i),
			Tittel: k.Namn(), Blokker: k.Blokker,
			Rights: k.Rights})
	}
	return b
}
