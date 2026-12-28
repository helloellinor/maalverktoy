package main

// Soga: upphav, bøygning og sitat for eit ord, henta fraa slaaupp sitt
// /soga. Lesaren syner dei som flisar paa skrivebordet kring arket:
// kvar flis er eit blad papir med éin ting paa, og ingen av dei rullar.
// /soga gjev flisene som HTML; /soga.json gjev same tilfanget som JSON,
// so andre lesarar (telefonen) kann taka det med seg.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"aasen/internal/endings"
)

// sogaSvar er det me les av /soga i slaaupp.
type sogaSvar struct {
	Ord    string `json:"ord"`
	Upphav []struct {
		Klassa string      `json:"klassa"`
		Rot    sogaRot     `json:"rot"`
		Linor  []sogaLinor `json:"linor"`
	} `json:"upphav"`
	Matriser []sogaMatrise `json:"matriser"`
	Sitat    []Sitat       `json:"sitat"`
	Late     []string      `json:"late"` // ordbøker som ikkje rakk det
}

type sogaLinor struct {
	Maal    string `json:"maal"`
	Kjelda  string `json:"kjelda"`
	Tekst   string `json:"tekst"`
	TilRoti bool   `json:"til_roti"`
}

type sogaKolonna struct {
	Maal  string `json:"maal"`
	Vis   string `json:"vis"`
	Lemma string `json:"lemma"`
	// Tables er dei heile maatane aa bøygja ordet paa (inflection.go).
	Tables []wholeTable `json:"tables"`
}

type sogaMatrise struct {
	Klassa   string        `json:"klassa"`
	Kolonnor []sogaKolonna `json:"kolonnor"`
	Radar    []struct {
		Namn  string `json:"namn"`
		Bolk  string `json:"bolk"`
		Ruter []struct {
			Tekst string `json:"tekst"`
		} `json:"ruter"`
	} `json:"radar"`
}

type sogaRot struct {
	Maal   string `json:"maal"`
	Ord    string `json:"ord"`
	Kjoen  string `json:"kjoen"`
	Tyding string `json:"tyding"`
	Former []struct {
		Namn   string     `json:"namn"`
		Celler [][]string `json:"celler"`
	} `json:"former"`
	Eldre []sogaSteg `json:"eldre"`
}

type sogaSteg struct {
	Maal  string     `json:"maal"`
	Ord   string     `json:"ord"`
	Berre bool       `json:"berre_wiktionary"`
	Eldre []sogaSteg `json:"eldre"`
}

// Sitat er eit bruksdøme med kjelda.
type Sitat struct {
	Maal      string `json:"maal"`
	Tekst     string `json:"tekst"`
	Forfattar string `json:"forfattar"`
	Verk      string `json:"verk"`
	Aar       string `json:"aar"`
	Slag      string `json:"slag"`
	Klassa    string `json:"klassa,omitempty"`
}

// Soga er det flisene og /soga.json fær.
type Soga struct {
	Ord      string       `json:"ord"`
	Upphav   []SogaUpphav `json:"upphav"`
	Boygning []SogaTabell `json:"boygning"`
	Fram     *Sitat       `json:"fram,omitempty"` // det store sitatet
	Sitat    []Sitat      `json:"sitat"`          // dei andre, etter aar
	SitatTal int          `json:"sitat_tal"`      // alle slaaupp fann
	// Pending: det kjem fleire sitat, og bibliotek.js hentar deim.
	Pending bool `json:"-"`
	Late    bool `json:"-"` // ei ordbok vantar; neste gong spyr me att
}

// SogaUpphav er stomnen fraa ordet i dag og ned til det eldste
// ordbøkene veit um, for éi ordklassa.
type SogaUpphav struct {
	Klassa string     `json:"klassa"`
	Ord    string     `json:"ord"`    // grunnforma i dag: «hjem»
	Idag   string     `json:"idag"`   // «nynorsk · bokmål»
	Stamme []SogaLedd `json:"stamme"` // roti fyrst, so eldre
	Notar  []SogaLina `json:"notar"`  // det ordbøkene segjer attaat
}

// SogaLedd er eitt steg paa stomnen.
type SogaLedd struct {
	Maal  string `json:"maal"`
	Ord   string `json:"ord"`
	Glose string `json:"glose,omitempty"`
	Tid   string `json:"tid,omitempty"`
	// Svak: berre Wiktionary hev steget. Det vert sett stillare.
	Svak bool `json:"svak,omitempty"`
}

// SogaLina er kva éi ordbok segjer um upphavet.
type SogaLina struct {
	Kjelda string `json:"kjelda"`
	Tekst  string `json:"tekst"`
}

// SogaTabell er bøygningi i ei ordklassa, eit maal per spalta.
type SogaTabell struct {
	Klassa  string    `json:"klassa"`
	Spaltor []string  `json:"spaltor"` // «nynorsk», «bokmål»
	Radar   []SogaRad `json:"radar"`
	Former  []string  `json:"former"` // spalta som høver med ordet
	// Alt[i] er dei andre formene i rada til Former[i]. nil: ingi rad
	// hev fleire.
	Alt  [][]string `json:"alt,omitempty"`
	Lang string     `json:"-"` // maalet i Former
	// Tables er dei heile tabellane i kvar spalta, etter namnet hennar.
	Tables map[string][]wholeTable `json:"-"`
	// Heads er infinitivane endingane vert rekna ut av, naar tabellen
	// berre hev formene lesaren vil ha: «å kasta» stend for «kaste».
	Heads map[string]string `json:"-"`
	// Sideformer: dei andre formene i kvar spalta, under tabellen, so
	// kvar rute held seg til eitt ord.
	Sideformer []SogaLina `json:"sideformer,omitempty"`
	Kasus      *Kasus     `json:"kasus,omitempty"`
	// Table er heile bøygningi, naar Radar berre er dei vanlegaste formene
	// (dutch.go).
	Table []formRow `json:"table,omitempty"`
	// asIs: formene stend heile, og ikkje som endingar.
	asIs bool
}

// SogaRad er ei rad i ein tabell. Ruter[i] er formene i spalta i,
// den vanlegaste fyrst.
type SogaRad struct {
	Namn  string     `json:"namn"`
	Vis   string     `json:"-"` // «eintal», «bunde»
	Inn   bool       `json:"-"` // bunde-rada vert dregi inn
	Ny    bool       `json:"-"` // ny bolk: strek over
	Ruter [][]string `json:"ruter"`
}

// Kasus er den norrøne bøygningi av roti.
type Kasus struct {
	Ord   string    `json:"ord"`
	Radar []SogaRad `json:"radar"`
}

// Tidene maala vart tala, um lag. Dei stend ved stega paa stomnen.
var maaltid = map[string]string{
	"norrønt":         "800–1350",
	"gamalnorsk":      "1050–1350",
	"gammeldansk":     "1100–1500",
	"gammalsvensk":    "1225–1526",
	"urnordisk":       "200–800",
	"urgermansk":      "ca. 500 f.Kr.–200",
	"urindoeuropeisk": "ca. 4500–2500 f.Kr.",
	"mellomlågtysk":   "1200–1600",

	"mellomnederlandsk": "1150–1500",
	"gamalnederlandsk":  "ca. 500–1150",
}

const (
	sogaSitat = 30  // per ordklassa; ein blar i deim, eitt um gongen
	quoteMax  = 300 // teikn; lengre er eit avsnitt, og fyller lappen
	sogaFrist = "8000"
	// sogaVent er kor lenge eit svar der ei ordbok vantar, fær standa.
	sogaVent = time.Minute
)

// sogaPost er det me hugsar um eit ord.
type sogaPost struct {
	svar  sogaSvar
	sitat bool      // sitati som kjem etterpaa, er med
	til   time.Time // ei ordbok vantar: spyr att etter dette
}

type sogaMinne struct {
	sync.Mutex
	ord map[string]sogaPost
}

func (m *sogaMinne) hent(ord string) (sogaPost, bool) {
	m.Lock()
	defer m.Unlock()
	p, ok := m.ord[ord]
	return p, ok && (p.til.IsZero() || time.Now().Before(p.til))
}

func (m *sogaMinne) legg(ord string, p *sogaPost, late []string) {
	p.til = time.Time{}
	if len(late) > 0 {
		p.til = time.Now().Add(sogaVent)
	}
	m.Lock()
	defer m.Unlock()
	if m.ord == nil {
		m.ord = map[string]sogaPost{}
	}
	m.ord[ord] = *p
}

// soga hentar upphavet, bøygningi og sitati. Sitati fraa Wikiquote tek
// lengst tid; utan quotes ventar me ikkje paa deim, og Pending segjer at
// det kjem fleire.
func (b *Bibliotek) soga(ctx context.Context, ord, dict string,
	quotes bool) (Soga, bool) {
	sporsmaal := "?quotes=0&frist=" + sogaFrist + "&ord=" +
		url.QueryEscape(ord)
	p, ok := b.sogaminne.hent(ord)
	if !ok {
		var n sogaPost
		err := b.hentJSON(ctx, b.ordbok+"/soga"+sporsmaal, &n.svar)
		if err != nil {
			return Soga{}, false
		}
		p = n
		b.sogaminne.legg(ord, &p, p.svar.Late)
	}
	if quotes && !p.sitat {
		var fleire sogaSvar
		err := b.hentJSON(ctx, b.ordbok+"/quotes"+sporsmaal, &fleire)
		if err == nil {
			p.sitat = true
			p.svar.Sitat = medSitat(p.svar.Sitat, fleire.Sitat)
			b.sogaminne.legg(ord, &p, append(fleire.Late,
				p.svar.Late...))
		}
	}
	s := byggSoga(p.svar.forBook(dict))
	s.Pending = !quotes && !p.sitat
	s.Late = !p.til.IsZero()
	return s, true
}

// medSitat legg dei nye sist, so det store sitatet ikkje skifter medan
// nokon les det.
func medSitat(alle, nye []Sitat) []Sitat {
	ut := slices.Clone(alle)
	for _, n := range nye {
		if !slices.ContainsFunc(ut, func(s Sitat) bool {
			return s.Maal == n.Maal &&
				strings.EqualFold(s.Tekst, n.Tekst)
		}) {
			ut = append(ut, n)
		}
	}
	return ut
}

// smallWord er klassone der same ordet kann vera tvo ulike i nynorsk og i
// bokmaal: «de» er «dykk» i det eine og «dei» i det andre.
func smallWord(class string) bool {
	return endings.SmallWord(class)
}

// danishSmallWord segjer um eit smaaord berre hev danske former: «min»
// er ei form av «jeg» der, og ikkje hjaa oss.
func (m sogaMatrise) danishSmallWord() bool {
	danish := false
	for _, r := range m.Radar {
		if r.Bolk != "bøygning" {
			continue
		}
		for i, c := range r.Ruter {
			if i >= len(m.Kolonnor) || c.Tekst == "" {
				continue
			}
			if m.Kolonnor[i].Maal != "dansk" {
				return false
			}
			danish = true
		}
	}
	return danish && smallWord(m.Klassa)
}

// forBook set bokmaalsformene fyrst i danske og bokmaalsbøker, og lèt
// upphavet til smaaordi fylgja bokmaalet. svar er i minnet, so det vert
// ikkje rørt.
func (svar sogaSvar) forBook(dict string) sogaSvar {
	if dict != "ibsen" {
		svar.Matriser = slices.DeleteFunc(slices.Clone(svar.Matriser),
			sogaMatrise.danishSmallWord)
	}
	if dict != "ibsen" && dict != "nb" {
		return svar
	}
	svar.Matriser = slices.Clone(svar.Matriser)
	for i, m := range svar.Matriser {
		svar.Matriser[i] = m.bokmaalFirst()
	}
	all := svar.Upphav
	svar.Upphav = slices.Clone(all)
	for i := range svar.Upphav {
		u := &svar.Upphav[i]
		norse := ""
		lines := slices.DeleteFunc(slices.Clone(u.Linor),
			func(l sogaLinor) bool {
				return l.Maal == "nynorsk" || l.Maal == "Aasen"
			})
		for _, l := range lines {
			m := norseIn.FindStringSubmatch(l.Tekst)
			if m != nil && norse == "" {
				norse = m[1]
			}
		}
		if !smallWord(u.Klassa) || u.Rot.Maal != "norrønt" ||
			foldNorse(norse) == foldNorse(u.Rot.Ord) {
			continue
		}
		if norse == "" {
			// Berre nynorsken hev svara: me ventar paa dei hine.
			if len(svar.Late) > 0 && len(lines) < len(u.Linor) {
				u.Rot = sogaRot{}
			}
			continue
		}
		// Ordboki segjer ei onnor rot enn nynorsken. Kanskje ei onnor
		// klassa veit meir um henne.
		u.Linor, u.Rot = lines, sogaRot{Maal: "norrønt", Ord: norse}
		for _, x := range all {
			if x.Rot.Maal == "norrønt" &&
				foldNorse(x.Rot.Ord) == foldNorse(norse) {
				u.Rot = x.Rot
				break
			}
		}
	}
	return svar
}

// bokmaalEntriesFirst gjer det same med uppslagi: Bokmålsordboka svarar
// fyrst i kvar ordklassa. Klassone stend der dei stod.
func bokmaalEntriesFirst(k []Ordkjelda) []Ordkjelda {
	for i := range k {
		u := slices.Clone(k[i].Uppslag)
		done := map[string]bool{}
		for _, e := range k[i].Uppslag {
			class := e.Klassa
			if done[class] {
				continue
			}
			done[class] = true
			var at []int
			var first, rest []Uppslag
			for j, x := range u {
				if x.Klassa != class {
					continue
				}
				at = append(at, j)
				if x.Ordbok == "Bokmålsordboka" {
					first = append(first, x)
				} else {
					rest = append(rest, x)
				}
			}
			for n, x := range append(first, rest...) {
				u[at[n]] = x
			}
		}
		k[i].Uppslag = u
	}
	return k
}

// bokmaalFirst flyter spalta med bokmaalet fremst.
func (m sogaMatrise) bokmaalFirst() sogaMatrise {
	at := slices.IndexFunc(m.Kolonnor, func(k sogaKolonna) bool {
		return k.Maal == "bokmål"
	})
	if at < 1 {
		return m
	}
	m.Kolonnor = toFront(m.Kolonnor, at)
	m.Radar = slices.Clone(m.Radar)
	for i := range m.Radar {
		m.Radar[i].Ruter = toFront(m.Radar[i].Ruter, at)
	}
	return m
}

func toFront[T any](l []T, at int) []T {
	if at >= len(l) {
		return l
	}
	return slices.Concat(l[at:at+1], l[:at], l[at+1:])
}

func byggSoga(svar sogaSvar) Soga {
	s := Soga{Ord: svar.Ord, SitatTal: len(svar.Sitat)}
	kasus := map[string]*Kasus{}
	sett := map[string]bool{}
	for _, e := range svar.Upphav {
		if e.Rot.Ord == "" || sett[e.Klassa] {
			continue
		}
		sett[e.Klassa] = true
		u := SogaUpphav{Klassa: e.Klassa}
		rot := SogaLedd{Maal: e.Rot.Maal, Ord: e.Rot.Ord,
			Tid: maaltid[e.Rot.Maal]}
		var idag []string
		for _, l := range e.Linor {
			if g := glose(l.Tekst); g != "" && rot.Glose == "" {
				rot.Glose = g
			}
			if l.Maal == "nynorsk" || l.Maal == "bokmål" {
				idag = leggTil(idag, l.Maal)
			}
			if !strings.HasPrefix(l.Tekst,
				e.Rot.Maal+" "+e.Rot.Ord) {
				u.Notar = append(u.Notar,
					SogaLina{l.Kjelda, l.Tekst})
			}
		}
		u.Idag = strings.Join(idag, " · ")
		u.Stamme = append(u.Stamme, rot)
		for st := e.Rot.Eldre; len(st) > 0; st = st[0].Eldre {
			u.Stamme = append(u.Stamme, SogaLedd{
				Maal: st[0].Maal, Ord: st[0].Ord,
				Tid: maaltid[st[0].Maal], Svak: st[0].Berre})
		}
		if k := kasusAv(e.Rot); k != nil {
			kasus[e.Klassa] = k
		}
		s.Upphav = append(s.Upphav, u)
	}
	for _, m := range svar.Matriser {
		if t := boygning(m); len(t.Radar) > 0 && !t.ubøygd() {
			t.Kasus = kasus[m.Klassa]
			t.Former, t.Alt, t.Lang = t.lead(svar.Ord)
			s.Boygning = append(s.Boygning, t)
		}
	}
	// Grunnforma øvst paa stomnen: fyrste forma i bøygningi av same
	// klassa, so «hjemmet» vert «hjem».
	for i := range s.Upphav {
		s.Upphav[i].Ord = svar.Ord
		for _, t := range s.Boygning {
			if t.Klassa == s.Upphav[i].Klassa && len(t.Former) > 0 {
				s.Upphav[i].Ord = t.Former[0]
			}
		}
	}
	s.Fram, s.Sitat = veljSitat(svar.Sitat)
	return s
}

// berreNorrønt tek burt alt som høyrer til dei moderne maali. Slaaupp
// leitar etter likskap, so «maðr» gav «mare» og ein hest til stamfar.
// Att stend det der det norrøne ordet sjølv er roti.
func berreNorrønt(s Soga, ord string) Soga {
	ut := Soga{Ord: ord}
	for _, u := range s.Upphav {
		if len(u.Stamme) == 0 || u.Stamme[0].Ord != ord ||
			u.Stamme[0].Maal != "norrønt" {
			continue
		}
		u.Ord, u.Idag = "", "" // stomnen byrjar i det norrøne
		ut.Upphav = append(ut.Upphav, u)
	}
	for _, t := range s.Boygning {
		if t.Kasus != nil && t.Kasus.Ord == ord {
			ut.Boygning = append(ut.Boygning,
				SogaTabell{Klassa: t.Klassa, Kasus: t.Kasus})
		}
	}
	return ut
}

func leggTil(l []string, s string) []string {
	for _, x := range l {
		if x == s {
			return l
		}
	}
	return append(l, s)
}

// glose finn tydingi i ‘…’ i ei upphavsline.
func glose(s string) string {
	a := strings.Index(s, "‘")
	if a < 0 {
		return ""
	}
	b := strings.Index(s[a:], "’")
	if b < 0 {
		return ""
	}
	return s[a : a+b+len("’")]
}

// kasusAv gjev den norrøne bøygningi av roti, um slaaupp hadde henne.
func kasusAv(r sogaRot) *Kasus {
	if len(r.Former) == 0 {
		return nil
	}
	k := &Kasus{Ord: r.Ord}
	for _, f := range r.Former {
		vis := f.Namn
		if len([]rune(vis)) > 4 {
			vis = string([]rune(vis)[:3]) + "."
		}
		k.Radar = append(k.Radar, SogaRad{Namn: f.Namn, Vis: vis,
			Ruter: f.Celler})
	}
	return k
}

// formsOf er formene i spalta i: den fyrste i kvar rad, og dei andre. alt
// er nil naar ingi rad hev fleire.
func formsOf(radar []SogaRad, i int) (first []string, alt [][]string) {
	some := false
	for _, r := range radar {
		if i >= len(r.Ruter) || len(r.Ruter[i]) == 0 {
			continue
		}
		f := r.Ruter[i]
		more := []string{} // [] og ikkje null i svaret til telefonen
		for _, x := range f[1:] {
			if x != f[0] {
				more = leggTil(more, x)
			}
		}
		some = some || len(more) > 0
		first, alt = append(first, f[0]), append(alt, more)
	}
	if !some {
		alt = nil
	}
	return first, alt
}

// ubøygd er eit smaaord med same formi yveralt («tri», «hans»). Ein
// tabell yver det segjer ingen ting.
func (t SogaTabell) ubøygd() bool {
	switch t.Klassa {
	case "pronomen", "determinativ", "biord":
	default:
		return false
	}
	for i := range t.Spaltor {
		ulike := map[string]bool{}
		for _, r := range t.Radar {
			if i < len(r.Ruter) {
				for _, f := range r.Ruter[i] {
					ulike[strings.ToLower(f)] = true
				}
			}
		}
		if len(ulike) > 1 {
			return false
		}
	}
	return true
}

// only er tabellen med berre den eine spalta.
func (t SogaTabell) only(lang string) SogaTabell {
	at := slices.Index(t.Spaltor, lang)
	ut := SogaTabell{Klassa: t.Klassa, Spaltor: []string{lang},
		Lang: lang}
	if at < 0 {
		return ut
	}
	for _, r := range t.Radar {
		if at < len(r.Ruter) && len(r.Ruter[at]) > 0 {
			r.Ruter = r.Ruter[at : at+1 : at+1]
			ut.Radar = append(ut.Radar, r)
		}
	}
	ut.Former, ut.Alt = formsOf(ut.Radar, 0)
	for _, l := range t.Sideformer {
		if l.Kjelda == lang {
			ut.Sideformer = append(ut.Sideformer, l)
		}
	}
	return ut
}

// about er tabellen (or only) naar han bøygjer word, og elles ein tom. Tvo
// ord kann liggja i same tabellen: «å, ås», «åen, åsen». Daa er kvart av
// deim paa sin faste plass i rutone, og me tek det som er word. Er rutone
// ulike lange, tek me formene som byrjar med word: «køre, kører», «køreren».
// Lèt dei seg ikkje skilja, veit me ikkje kva former som er hennar.
func (t SogaTabell) about(word string) SogaTabell {
	if len(t.Radar) == 0 || !t.Radar[0].hasBase() {
		return t // utan grunnform kann me ikkje sjaa det
	}
	cell := t.Radar[0].Ruter[0]
	at := slices.IndexFunc(cell, func(f string) bool {
		return sameDanish(f, word)
	})
	if at == 0 && len(cell) == 1 {
		return t
	}
	none := SogaTabell{Klassa: t.Klassa}
	if at < 0 {
		return none
	}
	paired := !slices.ContainsFunc(t.Radar, func(r SogaRad) bool {
		return len(r.Ruter[0]) != len(cell)
	})
	ut := SogaTabell{Klassa: t.Klassa, Spaltor: t.Spaltor, Lang: t.Lang}
	for _, r := range t.Radar {
		own := r.Ruter[0]
		if paired {
			own = own[at : at+1]
		} else {
			own = slices.DeleteFunc(slices.Clone(own), func(f string) bool {
				return baseOf(f, cell) != at
			})
		}
		if len(own) == 0 && at == 0 {
			own = r.Ruter[0][:1] // den fyrste er av det fyrste ordet
		} else if len(own) == 0 {
			return none
		}
		r.Ruter = [][]string{own}
		ut.Radar = append(ut.Radar, r)
	}
	ut.Former, ut.Alt = formsOf(ut.Radar, 0)
	return ut
}

// baseOf er plassen til den lengste grunnforma som f byrjar med, elles -1:
// «køreren» er av «kører», um «køre» høver òg.
func baseOf(f string, bases []string) int {
	at := -1
	for i, b := range bases {
		if strings.HasPrefix(foldDanish(f), foldDanish(b)) &&
			(at < 0 || len(foldDanish(b)) > len(foldDanish(bases[at]))) {
			at = i
		}
	}
	return at
}

// sameDanish segjer um f er det danske ordet word, i gamal staving òg.
func sameDanish(f, word string) bool {
	return foldDanish(f) == foldDanish(word)
}

func foldDanish(s string) string {
	return strings.ReplaceAll(strings.ToLower(endings.Bare(s)), "aa", "å")
}

// without er tabellen utan spalta lang. word er ordet i yverskrifti.
func (t SogaTabell) without(lang, word string) SogaTabell {
	at := slices.Index(t.Spaltor, lang)
	if at < 0 {
		return t
	}
	ut := t
	ut.Spaltor = slices.Delete(slices.Clone(t.Spaltor), at, at+1)
	ut.Radar, ut.Sideformer = nil, nil
	for _, r := range t.Radar {
		if at < len(r.Ruter) {
			r.Ruter = slices.Delete(slices.Clone(r.Ruter), at, at+1)
		}
		if slices.ContainsFunc(r.Ruter, func(c []string) bool {
			return len(c) > 0
		}) {
			ut.Radar = append(ut.Radar, r)
		}
	}
	for _, l := range t.Sideformer {
		if l.Kjelda != lang {
			ut.Sideformer = append(ut.Sideformer, l)
		}
	}
	if len(ut.Radar) > 0 && t.Lang == lang {
		ut.Former, ut.Alt, ut.Lang = ut.lead(word)
	}
	return ut
}

// with legg spaltone i b attum dei i t, rad for rad etter namnet. t er
// fremst, so formene er hennar.
func (t SogaTabell) with(b SogaTabell) SogaTabell {
	lang := t.Spaltor[0]
	old := slices.Index(b.Spaltor, lang) // den same spalta ein gong til
	drop := func(n int) bool { return n == old }
	ut := SogaTabell{Klassa: b.Klassa, Former: t.Former, Alt: t.Alt,
		Kasus: b.Kasus, Tables: b.Tables,
		Lang: lang, Spaltor: []string{lang},
		Sideformer: slices.Clone(t.Sideformer)}
	for i, n := range b.Spaltor {
		if !drop(i) {
			ut.Spaltor = append(ut.Spaltor, n)
		}
	}
	for _, l := range b.Sideformer {
		if l.Kjelda != lang {
			ut.Sideformer = append(ut.Sideformer, l)
		}
	}
	add := func(r SogaRad, own []string, rest [][]string) {
		r.Ruter = [][]string{own}
		for i := range b.Spaltor {
			switch {
			case drop(i):
			case i < len(rest):
				r.Ruter = append(r.Ruter, rest[i])
			default:
				r.Ruter = append(r.Ruter, nil)
			}
		}
		ut.Radar = append(ut.Radar, r)
	}
	row := func(rr []SogaRad, name string) *SogaRad {
		i := slices.IndexFunc(rr, func(r SogaRad) bool {
			return r.Namn == name
		})
		if i < 0 {
			return nil
		}
		return &rr[i]
	}
	for _, r := range t.Radar {
		var rest [][]string
		if x := row(b.Radar, r.Namn); x != nil {
			rest = x.Ruter
		}
		add(r, r.Ruter[0], rest)
	}
	for _, r := range b.Radar {
		if row(t.Radar, r.Namn) == nil {
			add(r, nil, r.Ruter)
		}
	}
	return ut
}

// boygning tek bøygningsradene or ei matrise og legg dei upp for ein
// liten tabell: «eintal ubunde» vert «eintal», «eintal bunde» vert
// «bunde» dregi inn, og ein ny bolk (fleirtal) fær strek over seg.
func boygning(m sogaMatrise) SogaTabell {
	t := SogaTabell{Klassa: m.Klassa}
	for _, k := range m.Kolonnor {
		namn := k.Vis
		if namn == "" {
			namn = k.Maal
		}
		t.Spaltor = append(t.Spaltor, namn)
		if len(k.Tables) > 0 {
			if t.Tables == nil {
				t.Tables = map[string][]wholeTable{}
			}
			t.Tables[namn] = k.Tables
		}
	}
	fyrr := ""
	for _, r := range m.Radar {
		if r.Bolk != "bøygning" {
			continue
		}
		rad := SogaRad{Namn: r.Namn, Vis: r.Namn}
		tom := true
		for _, c := range r.Ruter {
			var former []string
			for _, f := range strings.Split(c.Tekst, " · ") {
				if f = strings.TrimSpace(f); f != "" {
					former = append(former, f)
				}
			}
			rad.Ruter = append(rad.Ruter, former)
			tom = tom && len(former) == 0
		}
		if tom {
			continue
		}
		ord := strings.Fields(r.Namn)
		if len(ord) == 2 && ord[1] == "ubunde" {
			rad.Vis = ord[0]
		} else if len(ord) == 2 && ord[1] == "bunde" {
			rad.Vis, rad.Inn = "bunde", true
		}
		// Strek berre mellom eintal og fleirtal; verbformene er
		// kvar for seg og fær ingen.
		bunden := len(ord) == 2 &&
			(ord[1] == "ubunde" || ord[1] == "bunde")
		rad.Ny = bunden && fyrr != "" && ord[0] != fyrr
		if len(ord) > 0 {
			fyrr = ord[0]
		}
		t.Radar = append(t.Radar, rad)
	}
	t.Former, t.Alt, t.Lang = t.lead("")
	for i, namn := range t.Spaltor {
		// Dei formene som alt stend i tabellen, skal ikkje koma att.
		synt := map[string]bool{}
		for _, r := range t.Radar {
			if i < len(r.Ruter) && len(r.Ruter[i]) > 0 {
				synt[r.Ruter[i][0]] = true
			}
		}
		var side []string
		for _, r := range t.Radar {
			if i >= len(r.Ruter) || len(r.Ruter[i]) < 2 {
				continue
			}
			for _, f := range r.Ruter[i][1:] {
				if !synt[f] {
					side = leggTil(side, f)
				}
			}
		}
		if len(side) > 0 {
			t.Sideformer = append(t.Sideformer,
				SogaLina{namn, strings.Join(side, ", ")})
		}
	}
	return t
}

// veljSitat gjev det store sitatet - ein sentens eller ei verselina
// fyrst - og dei andre, eldste fyrst og jamt spreidde yver tidi. Dei utan
// aarstal kjem sist: Aasen og Haavamaal skal ogso koma fram.
func veljSitat(alle []Sitat) (*Sitat, []Sitat) {
	stutt := func(s Sitat) bool {
		return s.Aar != "" && s.Forfattar != "" &&
			len([]rune(s.Tekst)) <= 140
	}
	fits := func(s Sitat) bool {
		return s.Tekst != "" && len([]rune(s.Tekst)) <= quoteMax
	}
	var fram *Sitat
	for i := range alle {
		if (alle[i].Slag == "sentens" || alle[i].Slag == "dikt") &&
			stutt(alle[i]) {
			f := alle[i]
			fram = &f
			break
		}
	}
	if i := slices.IndexFunc(alle, stutt); fram == nil && i >= 0 {
		f := alle[i]
		fram = &f
	}
	var ut []Sitat
	for _, st := range alle {
		if fram != nil && st == *fram {
			continue
		}
		if fits(st) {
			ut = append(ut, st)
		}
	}
	if fram == nil && len(ut) > 0 {
		f := ut[0]
		fram, ut = &f, ut[1:]
	}
	sort.SliceStable(ut, func(i, j int) bool {
		a, b := ut[i].Aar, ut[j].Aar
		return a != "" && (b == "" || a < b)
	})
	return fram, spreidde(ut)
}

// spreidde tek høgst sogaSitat fraa kvar ordklassa, jamt or rekkja.
func spreidde(alle []Sitat) []Sitat {
	tal := map[string]int{}
	for _, s := range alle {
		tal[s.Klassa]++
	}
	var ut []Sitat
	nr := map[string]int{}
	for _, s := range alle {
		i, n := nr[s.Klassa], tal[s.Klassa]
		nr[s.Klassa]++
		// Ta med nr i um han opnar ein ny tolvtepart av rekkja.
		if n <= sogaSitat || i*sogaSitat/n != (i-1)*sogaSitat/n ||
			i == 0 {
			ut = append(ut, s)
		}
	}
	return ut
}

func (b *Bibliotek) sogaruter(mux *http.ServeMux,
	vis func(http.ResponseWriter, string, any)) {
	finn := func(r *http.Request, quotes bool) (Soga, bool) {
		q := r.URL.Query()
		side := b.lookUpNow(r.Context(), q.Get("ord"), q.Get("bok"),
			q.Get("maal"), 1) // grunnforma lyt vera den rette
		return b.sogaOf(r.Context(), side,
			b.bokslag(q.Get("bok"), q.Get("maal")), quotes)
	}
	mux.HandleFunc("GET /soga", func(w http.ResponseWriter,
		r *http.Request) {
		quotes := r.URL.Query().Get("quotes") != ""
		if s, ok := finn(r, quotes); ok {
			if s.Late {
				w.Header().Set("X-Late", "1") // bibliotek.js
			}
			vis(w, "soga.html", s.chosen(b.inflections.get()))
		}
	})
	mux.HandleFunc("GET /soga.json", func(w http.ResponseWriter,
		r *http.Request) {
		s, ok := finn(r, true)
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type",
			"application/json; charset=utf-8")
		json.NewEncoder(w).Encode(s)
	})
}
