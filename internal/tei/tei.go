// Package tei les eit skodespel i TEI P5 slik DraCor gjev det ut
// (Ibsen-korpuset «ibs», teksten fraa HISe): rollelista, aktene,
// replikkane med talaren sin, og sceneanvisningane.
//
// Ingen ting her er skrive for hand. Rollekortet er rekna ut or
// castList og or kvar <sp who>, so det segjer det teksten segjer.
package tei

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// Stykke er eitt skodespel.
type Stykke struct {
	Id          string // DraCor-namnet, t.d. «et-dukkehjem»
	Tittel      string
	Undertittel string // «SKUESPIL I TRE AKTER»
	Aar         string // fyrste prenting, elles uroppføring
	Stad        string // <set>: kvar handlinga gjeng fyre seg

	// Kjelda og lisensen, slik teiHeader fører deim.
	Kjelde    string // «Henrik Ibsens skrifter, digital utgave (HISe)»
	KjeldeURL string
	Grunnlag  string // «Hovedtekst, tekstgrunnlag: 1. utg. 1879»
	Utgjevar  string // «University of Oslo, Center for Ibsen Studies»
	Lisens    string // «CC BY-NC 4.0»
	LisensURL string
	Utgaave   string // «Henrik Ibsens skrifter, bind 7»

	// Personar er yverskrifta paa rollelista, «Personerne».
	Personar string
	Roller   []*Rolle          // i rekkjefylgja fraa rollelista
	Rolle    map[string]*Rolle // id -> rolle
	Akter    []Akt
	// Replikkar er tal paa replikkar i heile stykket.
	Replikkar int
}

// Rolle er éin person eller éin flokk i rollelista.
type Rolle struct {
	Id        string
	Namn      string // <role>, eller persName naar rollelista vantar
	Skildring string // <roleDesc>
	Replikkar int    // kor mange <sp> rolla er med i
	Ord       int    // ord i replikkane, utan anvisningane
	// Fyrst er den fyrste replikken rolla har.
	FyrstAkt     int // indeks i Akter
	FyrstReplikk int // Blokk.Nr
	FyrstTekst   string
}

// Akt er eit toppnivaa-<div> i <body>: ein akt, ein prolog, eller
// heile stykket naar det ikkje er delt.
type Akt struct {
	Tittel  string
	Blokker []Blokk
	Notes   []*Note // ordforklaringane, i rekkjefylgja merki stend i
}

// Slag paa blokker.
const (
	Scene     = "scene"
	Replikk   = "replikk"
	Anvisning = "anvisning"
	Vers      = "vers"
)

// Blokk er ein scenetittel, ein replikk, ei anvisning som stend for seg,
// eller ei verslina i ein prolog.
type Blokk struct {
	Id      string // den varige id-en til blokki (internal/bok)
	Slag    string
	Tittel  string   // scenetittelen
	Nr      int      // replikknummeret i stykket, fraa 1
	Kven    []string // rolle-id-ar fraa <sp who>
	Talar   string   // <speaker> slik teksten skriv det
	Fyrst   bool     // verslina opnar strofa
	Avsnitt []Avsnitt
}

// Avsnitt er eit <p>, ei verslina <l>, eller ei anvisning inne i ein
// replikk.
type Avsnitt struct {
	Vers      bool
	Anvisning bool
	Bitar     []Bit
}

// Bit er eit stykke tekst med same merking.
type Bit struct {
	Tekst     string
	Anvisning bool  // (til budet; tar portemonæen frem)
	Uthevd    bool  // <emph>
	Note      *Note // eit merke; daa er Tekst tom
}

// Tekst er replikken som rein tekst, utan anvisningane. Verslinor
// vert skilde med « / ».
func (b Blokk) Tekst() string {
	var ut []string
	sep := " "
	for _, a := range b.Avsnitt {
		if a.Anvisning {
			continue
		}
		if a.Vers {
			sep = " / "
		}
		if t := a.tekst(); t != "" {
			ut = append(ut, t)
		}
	}
	return strings.Join(ut, sep)
}

func (a Avsnitt) tekst() string {
	var s strings.Builder
	for _, bit := range a.Bitar {
		if !bit.Anvisning {
			s.WriteString(bit.Tekst)
		}
	}
	return strings.Join(strings.Fields(s.String()), " ")
}

// Finn gjev replikken med nummer nr, og akten han stend i.
func (s *Stykke) Finn(nr int) (*Blokk, int, bool) {
	for ai := range s.Akter {
		bl := s.Akter[ai].Blokker
		for bi := range bl {
			if bl[bi].Slag == Replikk && bl[bi].Nr == nr {
				return &bl[bi], ai, true
			}
		}
	}
	return nil, 0, false
}

// RolleNamn gjev namnet paa rolla, eller id-en naar rolla er ukjend.
func (s *Stykke) RolleNamn(id string) string {
	if r, ok := s.Rolle[id]; ok {
		return r.Namn
	}
	return id
}

// LesFil les eitt stykke; id-en er filnamnet utan .xml.
func LesFil(sti string) (*Stykke, error) {
	f, err := os.Open(sti)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	id := strings.TrimSuffix(filepath.Base(sti), ".xml")
	s, err := Les(id, f)
	if err == nil {
		err = s.readNotes(sti)
	}
	return s, err
}

// LesMappe les alle .xml i mappa, eldste stykket fyrst.
func LesMappe(mappe string) ([]*Stykke, error) {
	filer, err := filepath.Glob(filepath.Join(mappe, "*.xml"))
	if err != nil {
		return nil, err
	}
	ut := make([]*Stykke, len(filer))
	feil := make([]error, len(filer))
	var vent sync.WaitGroup
	tur := make(chan struct{}, runtime.NumCPU())
	for i, f := range filer {
		vent.Add(1)
		go func() {
			defer vent.Done()
			tur <- struct{}{}
			ut[i], feil[i] = LesFil(f)
			<-tur
		}()
	}
	vent.Wait()
	for i, err := range feil {
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filer[i], err)
		}
	}
	Sorter(ut)
	return ut, nil
}

// Sorter ordnar stykka etter aar, so etter tittel.
func Sorter(ut []*Stykke) {
	sort.SliceStable(ut, func(i, j int) bool {
		if ut[i].Aar != ut[j].Aar {
			return ut[i].Aar < ut[j].Aar
		}
		return ut[i].Tittel < ut[j].Tittel
	})
}

// Les tolkar eitt TEI-dokument.
func Les(id string, r io.Reader) (*Stykke, error) {
	rot, err := lesTre(r)
	if err != nil {
		return nil, err
	}
	tei := rot.fyrst("TEI")
	if tei == nil {
		return nil, fmt.Errorf("inkje <TEI>")
	}
	s := &Stykke{Id: id, Rolle: map[string]*Rolle{}}
	hovud := tei.fyrst("teiHeader")
	s.hovud(hovud)
	s.Aar = aar(tei)

	tekst := tei.fyrst("text")
	if tekst == nil {
		return nil, fmt.Errorf("inkje <text>")
	}
	if front := tekst.fyrst("front"); front != nil {
		s.front(front)
	}
	s.personar(hovud.finn("listPerson"))

	body := tekst.fyrst("body")
	if body == nil {
		return nil, fmt.Errorf("inkje <body>")
	}
	s.kropp(body)
	s.tel()
	return s, nil
}

// hovud les titlar, kjelda og lisens or teiHeader.
func (s *Stykke) hovud(h *node) {
	if ts := h.finn("titleStmt"); ts != nil {
		s.Tittel = ts.fyrst("title").tekstav()
	}
	if p := h.finn("publicationStmt"); p != nil {
		s.Utgjevar = p.fyrst("publisher").tekstav()
	}
	for _, b := range h.alle("bibl", nil) {
		switch b.attr["type"] {
		case "digitalSource":
			s.digital(b)
		case "originalSource":
			s.original(b)
		}
	}
}

func (s *Stykke) digital(b *node) {
	s.Kjelde = b.fyrst("name").tekstav()
	if u := b.fyrst("idno"); u != nil && u.attr["type"] == "URL" {
		s.KjeldeURL = u.tekstav()
	}
	if l := b.finn("licence"); l != nil {
		s.Lisens = l.tekstav()
		s.LisensURL = l.attr["target"]
	}
}

func (s *Stykke) original(b *node) {
	for _, t := range b.alle("title", nil) {
		if t.attr["type"] == "sub" {
			s.Grunnlag = strings.TrimSuffix(t.tekstav(), ".")
		}
	}
	s.Utgaave = b.fyrst("edition").tekstav()
}

// front les undertittelen, staden og rollelista.
func (s *Stykke) front(f *node) {
	for _, tp := range f.alle("titlePart", nil) {
		if tp.attr["type"] == "sub" && s.Undertittel == "" {
			s.Undertittel = tp.tekstav()
		}
	}
	if set := f.finn("set"); set != nil {
		s.Stad = set.tekstav()
	}
	for _, d := range f.born {
		if d.namn == "div" {
			s.prolog(d)
		}
	}
	cl := f.finn("castList")
	if cl == nil {
		return
	}
	s.Personar = cl.fyrst("head").tekstav()
	for _, ci := range cl.alle("castItem", nil) {
		id := strings.TrimPrefix(ci.attr["sameAs"], "#")
		r := &Rolle{
			Id:        id,
			Namn:      ci.fyrst("role").tekstav(),
			Skildring: ci.fyrst("roleDesc").tekstav(),
		}
		if r.Namn == "" {
			r.Namn = ci.tekstav()
		}
		s.leggTil(r)
	}
}

// prolog les eit dikt som stend fyre rollelista. Ingen i stykket segjer
// det fram, so kvar lina er si eigi blokk.
func (s *Stykke) prolog(d *node) {
	a := Akt{Tittel: d.fyrst("head").tekstav()}
	var strofor func(*node)
	strofor = func(n *node) {
		fyrst := true
		for _, c := range n.born {
			switch c.namn {
			case "lg":
				strofor(c)
				fyrst = true
			case "l":
				a.Blokker = append(a.Blokker, Blokk{Slag: Vers,
					Fyrst: fyrst, Avsnitt: []Avsnitt{avsnitt(c, true)}})
				fyrst = false
			}
		}
	}
	strofor(d)
	if len(a.Blokker) > 0 {
		s.Akter = append(s.Akter, a)
	}
}

// personar tek med dei i listPerson som ikkje stend i rollelista,
// men som talar likevel.
func (s *Stykke) personar(lp *node) {
	if lp == nil {
		return
	}
	for _, p := range lp.born {
		if p.namn != "person" && p.namn != "personGrp" {
			continue
		}
		id := p.attr["id"]
		if _, ok := s.Rolle[id]; ok || id == "" {
			continue
		}
		namn := p.fyrst("persName").tekstav()
		if namn == "" {
			namn = p.fyrst("name").tekstav()
		}
		s.leggTil(&Rolle{Id: id, Namn: namn})
	}
}

// kropp deler <body> i akter: kvart toppnivaa-<div> er ein akt, og
// laus tekst utanfor ein div vert ein akt utan tittel.
func (s *Stykke) kropp(body *node) {
	var laus Akt
	for _, b := range body.born {
		if b.namn != "div" {
			s.blokk(b, &laus)
			continue
		}
		if len(laus.Blokker) > 0 {
			s.Akter = append(s.Akter, laus)
			laus = Akt{}
		}
		a := Akt{Tittel: b.fyrst("head").tekstav()}
		s.div(b, &a, true)
		s.Akter = append(s.Akter, a)
	}
	if len(laus.Blokker) > 0 {
		s.Akter = append(s.Akter, laus)
	}
}

func (s *Stykke) leggTil(r *Rolle) {
	if r.Id == "" {
		r.Id = fmt.Sprintf("rolle%d", len(s.Roller)+1)
	}
	if _, ok := s.Rolle[r.Id]; ok {
		return
	}
	r.FyrstAkt = -1
	s.Roller = append(s.Roller, r)
	s.Rolle[r.Id] = r
}

// aar gjev aaret stykket vart prenta, elles uroppført, elles skrive.
func aar(tei *node) string {
	ev := map[string]string{}
	if so := tei.fyrst("standOff"); so != nil {
		for _, e := range so.alle("event", nil) {
			v := e.attr["when"]
			if v == "" {
				v = e.attr["notBefore"]
			}
			if len(v) >= 4 {
				ev[e.attr["type"]] = v[:4]
			}
		}
	}
	for _, t := range []string{"print", "premiere", "written"} {
		if v := ev[t]; v != "" {
			return v
		}
	}
	return ""
}

// div les eit <div>. Den yvste er akten; dei under vert scenetitlar.
func (s *Stykke) div(d *node, a *Akt, yvst bool) {
	for _, b := range d.born {
		switch {
		case b.namn == "head" && !yvst:
			a.Blokker = append(a.Blokker,
				Blokk{Slag: Scene, Tittel: b.tekstav()})
		case b.namn == "head":
		case b.namn == "div":
			s.div(b, a, false)
		default:
			s.blokk(b, a)
		}
	}
}

func anvisning(t string) Avsnitt {
	return Avsnitt{Anvisning: true,
		Bitar: []Bit{{Tekst: t, Anvisning: true}}}
}

func (s *Stykke) blokk(b *node, a *Akt) {
	switch b.namn {
	case "sp":
		a.Blokker = append(a.Blokker, s.replikk(b))
	case "stage":
		if t := b.tekstav(); t != "" {
			a.Blokker = append(a.Blokker, Blokk{Slag: Anvisning,
				Avsnitt: []Avsnitt{anvisning(t)}})
		}
	case "p", "lg", "l":
		// Tekst utan talar: lat han staa som ei anvisning.
		if t := b.tekstav(); t != "" {
			av := Avsnitt{Bitar: []Bit{{Tekst: t}}}
			a.Blokker = append(a.Blokker, Blokk{Slag: Anvisning,
				Avsnitt: []Avsnitt{av}})
		}
	}
}

func (s *Stykke) replikk(sp *node) Blokk {
	s.Replikkar++
	bl := Blokk{Slag: Replikk, Nr: s.Replikkar,
		Talar: sp.fyrst("speaker").tekstav()}
	for _, w := range strings.Fields(sp.attr["who"]) {
		bl.Kven = append(bl.Kven, strings.TrimPrefix(w, "#"))
	}
	leggTil := func(av Avsnitt) { bl.Avsnitt = append(bl.Avsnitt, av) }
	for _, c := range sp.born {
		switch c.namn {
		case "p", "ab":
			leggTil(avsnitt(c, false))
		case "l":
			leggTil(avsnitt(c, true))
		case "lg":
			strofe(c, leggTil)
		case "stage":
			leggTil(anvisning(c.tekstav()))
		}
	}
	return bl
}

// strofe les linone i ei <lg>, og anvisningane og tali millom deim. Ei
// <lg> kann hava fleire i seg.
func strofe(lg *node, leggTil func(Avsnitt)) {
	for _, c := range lg.born {
		switch c.namn {
		case "lg":
			strofe(c, leggTil)
		case "l":
			leggTil(avsnitt(c, true))
		case "stage", "head":
			leggTil(anvisning(c.tekstav()))
		}
	}
}

// tel fyller ut rollekorta: replikkar, ord, og fyrste replikken.
func (s *Stykke) tel() {
	for ai, a := range s.Akter {
		for _, b := range a.Blokker {
			if b.Slag == Replikk {
				s.telReplikk(ai, b)
			}
		}
	}
}

func (s *Stykke) telReplikk(ai int, b Blokk) {
	tekst := b.Tekst()
	ord := 0
	for _, a := range b.Avsnitt {
		if !a.Anvisning {
			ord += len(strings.Fields(a.tekst()))
		}
	}
	for _, id := range b.Kven {
		if _, ok := s.Rolle[id]; !ok {
			s.leggTil(&Rolle{Id: id, Namn: b.Talar})
		}
		r := s.Rolle[id]
		r.Replikkar++
		r.Ord += ord
		if r.FyrstAkt < 0 {
			r.FyrstAkt = ai
			r.FyrstReplikk = b.Nr
			r.FyrstTekst = tekst
		}
	}
}
