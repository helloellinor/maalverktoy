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
	"sort"
	"strings"
	"sync"
)

// sogaSvar er det me les av /soga i slaaupp.
type sogaSvar struct {
	Ord    string `json:"ord"`
	Upphav []struct {
		Klassa string  `json:"klassa"`
		Rot    sogaRot `json:"rot"`
		Linor  []struct {
			Maal    string `json:"maal"`
			Kjelda  string `json:"kjelda"`
			Tekst   string `json:"tekst"`
			TilRoti bool   `json:"til_roti"`
		} `json:"linor"`
	} `json:"upphav"`
	Matriser []sogaMatrise `json:"matriser"`
	Sitat    []Sitat       `json:"sitat"`
}

type sogaMatrise struct {
	Klassa   string `json:"klassa"`
	Kolonnor []struct {
		Maal  string `json:"maal"`
		Vis   string `json:"vis"`
		Lemma string `json:"lemma"`
	} `json:"kolonnor"`
	Radar []struct {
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
	Former  []string  `json:"former"` // fyrste spalta, fyrste forma
	// Sideformer: dei andre formene i kvar spalta, under tabellen, so
	// kvar rute held seg til eitt ord.
	Sideformer []SogaLina `json:"sideformer,omitempty"`
	Kasus      *Kasus     `json:"kasus,omitempty"`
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
}

const (
	sogaSitat = 12 // per ordklassa; eitt prikk i flisa for kvart
	sogaFrist = "8000"
)

type sogaMinne struct {
	sync.Mutex
	ord map[string]Soga
}

func (b *Bibliotek) soga(ctx context.Context, ord string) (Soga, bool) {
	b.sogaminne.Lock()
	if s, ok := b.sogaminne.ord[ord]; ok {
		b.sogaminne.Unlock()
		return s, true
	}
	b.sogaminne.Unlock()
	var svar sogaSvar
	adr := b.ordbok + "/soga?frist=" + sogaFrist + "&ord=" +
		url.QueryEscape(ord)
	if b.hentJSON(ctx, adr, &svar) != nil {
		return Soga{}, false
	}
	s := byggSoga(svar)
	b.sogaminne.Lock()
	if b.sogaminne.ord == nil {
		b.sogaminne.ord = map[string]Soga{}
	}
	b.sogaminne.ord[ord] = s
	b.sogaminne.Unlock()
	return s, true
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
		if t := boygning(m); len(t.Radar) > 0 {
			t.Kasus = kasus[m.Klassa]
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
		if len(rad.Ruter) > 0 && len(rad.Ruter[0]) > 0 {
			t.Former = append(t.Former, rad.Ruter[0][0])
		}
	}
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
// fyrst - og nokre andre med aarstal og forfattar, eldste fyrst og jamt
// spreidde yver tidi. Lange sitat fær ikkje plass paa ei flis; dei vert
// verande i slaaupp.
func veljSitat(alle []Sitat) (*Sitat, []Sitat) {
	stutt := func(s Sitat) bool {
		return s.Aar != "" && s.Forfattar != "" &&
			len([]rune(s.Tekst)) <= 140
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
	var ut []Sitat
	for _, st := range alle {
		if fram != nil && st == *fram {
			continue
		}
		if stutt(st) {
			ut = append(ut, st)
		}
	}
	if fram == nil && len(ut) > 0 {
		f := ut[0]
		fram, ut = &f, ut[1:]
	}
	sort.SliceStable(ut, func(i, j int) bool {
		return ut[i].Aar < ut[j].Aar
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
	finn := func(r *http.Request) (Soga, bool) {
		q := r.URL.Query()
		side := b.slaaUpp(r.Context(), q.Get("ord"), q.Get("bok"),
			q.Get("maal"))
		if isForeign(b.bokslag(q.Get("bok"), q.Get("maal"))) {
			return foreignSoga(side), side.Feil == ""
		}
		ord := side.Ord
		if side.Form != "" {
			ord = side.Form
		}
		if ord == "" {
			return Soga{}, false
		}
		s, ok := b.soga(r.Context(), strings.ToLower(ord))
		if b.bokslag(q.Get("bok"), q.Get("maal")) == "non" {
			s = berreNorrønt(s, strings.ToLower(ord))
		}
		return s, ok
	}
	mux.HandleFunc("GET /soga", func(w http.ResponseWriter,
		r *http.Request) {
		if s, ok := finn(r); ok {
			vis(w, "soga.html", s)
		}
	})
	mux.HandleFunc("GET /soga.json", func(w http.ResponseWriter,
		r *http.Request) {
		s, ok := finn(r)
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type",
			"application/json; charset=utf-8")
		json.NewEncoder(w).Encode(s)
	})
}
