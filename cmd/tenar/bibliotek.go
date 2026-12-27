package main

// Biblioteket: framsida med alle bøkene, Ibsen-stykka akt for akt,
// rollekorta, uppslaget og korta. Grammatikken er den same som før;
// han fær berre ei lenkje hit og uppslaget attaat.

import (
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"aasen/internal/article"
	"aasen/internal/bok"
	"aasen/internal/drill"
	"aasen/internal/epub"
	"aasen/internal/grunn"
	"aasen/internal/tei"
)

// grunnSti er stigen tenaren ligg under bak framdøra (-grunn), t.d.
// «/bibliotek», eller tom.
var grunnSti string

// base is the path the library lies under at one address: grunnSti at
// the shared one, and maybe nothing at its own (ownaddress.go). Inside,
// every link starts at the library's own root («/del/3»). It gets its
// base on the way out: in a page, a redirect or a list for the browser.
type base string

// veg set grunnstigen framfor ei lenkja i biblioteket. Alle lenkjor i
// malane gjeng gjenom henne; JS les grunnen fraa <meta name="grunn">.
// Det som ikkje byrjar med «/» («#shelf-1»), stend som det er.
func (g base) veg(format string, a ...any) string {
	sti := format
	if len(a) > 0 {
		sti = fmt.Sprintf(format, a...)
	}
	if sti != "" && !strings.HasPrefix(sti, "/") {
		return sti
	}
	return grunn.Veg(string(g), versioned(sti))
}

// vegAll is veg for each link in the list, in a new one.
func (g base) vegAll(links []string) []string {
	out := make([]string, len(links))
	for i, l := range links {
		out[i] = g.veg(l)
	}
	return out
}

// perBase makes what has links in it once for each base asked for.
func perBase[T any](build func(base) T) func(base) T {
	var mu sync.Mutex
	made := map[base]T{}
	return func(g base) T {
		mu.Lock()
		defer mu.Unlock()
		t, ok := made[g]
		if !ok {
			t = build(g)
			made[g] = t
		}
		return t
	}
}

// Bibliotek held bøkene og det som høyrer til lesaren.
type Bibliotek struct {
	verk   *Verk
	stykke []*tei.Stykke
	etter  map[string]*tei.Stykke // id -> stykke
	egne   *katalog               // lesaren sine eigne bøker
	ordbok string                 // slaaupp, med grunnstigen
	upphav string                 // tenaren med /kjede
	// modell er stykki og Grammatikken i den sams formi (model.go).
	// Dei eigne bøkene stend i katalogen; model finn alle.
	modell modellar
	kort   *kortstokk
	minne  *uppslagsminne
	quick  flights // lookup_now.go
	whole  flights
	first  flights
	// history er upphavet til telefonen (history.go).
	history flights
	ahead   *aheadWords // ordi i bøkene ein tek med (ahead.go)
	vising  *visingar   // korleis kvar tvimaalt bok vert synt
	pairs   pairs       // books beside their translation (pairs.go)
	plass   *leseplassar
	// inflections: the forms the reader wants to see (inflection.go)
	inflections *inflections
	pakkar      *pakkar // bokpakkone til /api/v1 (package.go)
	// dictionaries go to the phone whole (dictionaries.go), nil: none
	dictionaries *dictionaryFiles
	hyllebygg
	klient *http.Client
	// sogaminne held upphav, bøygning og sitat medan tenaren gjeng.
	sogaminne sogaMinne
	// capitals: skriv boki namnord med stor bokstav? (danish.go)
	capitals sync.Map
	// account: accountOwner, accountFriend, or "" without login
	account string

	// articles is the reading list (articles.go), nil: none
	articles *article.Store

	// excerpts are the pages readers have made for others (excerpts.go),
	// and reader is whose this library is among them.
	excerpts *excerptStore
	reader   string
}

func standardKortmappe() string {
	heim, err := os.UserHomeDir()
	if err != nil {
		return "kort"
	}
	return filepath.Join(heim, ".local", "share", "tenar")
}

func nyttBibliotek(verk *Verk, ibsen, ordbok, upphav,
	kortmappe string) *Bibliotek {
	b := &Bibliotek{
		verk:   verk,
		etter:  map[string]*tei.Stykke{},
		ordbok: ordbok,
		upphav: upphav,
		klient: &http.Client{Timeout: 30 * time.Second},
		modell: modellar{},
		pakkar: &pakkar{h: map[string]gøymdHovud{}},
		excerpts: openExcerpts(filepath.Join(kortmappe,
			"excerpts")),
		reader: accountOwner,
	}
	b.modell.leggGrammatikk(verk, kortmappe)
	stykke, err := tei.LesMappe(ibsen)
	switch {
	case err != nil:
		log.Printf("Ibsen: %v", err)
	case len(stykke) == 0:
		log.Printf("Ibsen: inkje i %s; hent med go run ./cmd/dracor",
			ibsen)
	}
	aarFraaDracor(stykke, filepath.Join(ibsen, "ibs.json"))
	b.stykke = stykke
	// Svari i minnet og stykki tek lengst, og kjem ikkje kvarandre ved.
	var side sync.WaitGroup
	side.Add(2)
	go func() { defer side.Done(); b.minne = lesMinne(kortmappe) }()
	go func() { defer side.Done(); b.ahead = newAhead(kortmappe) }()
	for _, s := range stykke {
		b.etter[s.Id] = s
	}
	b.modell.leggAlle(stykke, kortmappe)
	log.Printf("%d Ibsen-stykke frå %s", len(stykke), ibsen)
	b.loadOwn(kortmappe) // kort, vising: det kvar lesar hev for seg
	side.Wait()
	log.Printf("%d ord i uppslagsminnet", len(b.minne.ord))
	b.kort.Look(func(s *drill.State) {
		log.Printf("%d kort i %s", len(s.Info), kortmappe)
	})
	return b
}

// aarFraaDracor set aaret DraCor sjølv nyttar (yearNormalized). TEI-en
// fører prentingsaaret, og for stykke Ibsen ikkje gav ut, er det aaret
// etter at han døydde: Fjeldfuglen frå 1861 stod som 1909.
func aarFraaDracor(stykke []*tei.Stykke, sti string) {
	raatt, err := os.ReadFile(sti)
	if err != nil {
		return
	}
	var k struct {
		Plays []struct {
			Name string `json:"name"`
			Year int    `json:"yearNormalized"`
		} `json:"plays"`
	}
	if json.Unmarshal(raatt, &k) != nil {
		return
	}
	aar := map[string]int{}
	for _, p := range k.Plays {
		aar[p.Name] = p.Year
	}
	for _, s := range stykke {
		if a := aar[s.Id]; a > 0 {
			s.Aar = strconv.Itoa(a)
		}
	}
	tei.Sorter(stykke)
}

// bibliotekFunc er malfunksjonane bibliotekmalane treng attaat.
var bibliotekFunc = template.FuncMap{
	"pluss": func(a, b int) int { return a + b },
	"join":  strings.Join,
	// fyrst gjev fyrste rolla i ein replikk, eller ingen.
	"fyrst": func(v []string) string {
		if len(v) == 0 {
			return ""
		}
		return v[0]
	},
	// akttittel gjev tittelen paa akt nr n (fraa 1).
	"akttittel": func(s *tei.Stykke, n int) string {
		if n < 1 || n > len(s.Akter) || s.Akter[n-1].Tittel == "" {
			return s.Tittel
		}
		return s.Akter[n-1].Tittel
	},
	"partName": bok.PartName,
	"rund":     rundS,
	// kapitteltittel gjev tittelen paa kapittel nr n (fraa 1).
	"kapitteltittel": func(b *lesiBok, n int) string {
		if n < 1 || n > len(b.Kapittel) {
			return b.Tittel
		}
		return b.Kapittel[n-1].Namn()
	},
	// stuttKjelde gjev stuttnamnet i parentes: «… (HISe)» -> «HISe».
	"stuttKjelde": func(k string) string {
		i, j := strings.LastIndex(k, "("), strings.LastIndex(k, ")")
		if i >= 0 && j > i+1 {
			return k[i+1 : j]
		}
		return k
	},
	// stutt kortar ein tekst til n teikn, ved eit ordskil.
	"stutt": func(s string, n int) string {
		r := []rune(s)
		if len(r) <= n {
			return s
		}
		t := string(r[:n])
		if i := strings.LastIndex(t, " "); i > n/2 {
			t = t[:i]
		}
		return t + " …"
	},
}

type stykkeside struct {
	Topp toppdata
	S    *tei.Stykke
}

type aktside struct {
	Topp  toppdata
	S     *tei.Stykke
	Akt   tei.Akt
	Notar template.HTML
	Nr    int // fraa 1
	Førre int // 0: ingen
	Neste int
}

type rolleside struct {
	S         *tei.Stykke
	R         *tei.Rolle
	FyrstAkt  string
	FyrstAktN int // fraa 1
}

// ruter set upp vegane. mal lyt vera laga for same grunnen g.
func (b *Bibliotek) ruter(mux *http.ServeMux, mal *template.Template,
	g base) {
	vis := func(w http.ResponseWriter, namn string, data any) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := mal.ExecuteTemplate(w, namn, data); err != nil {
			log.Printf("mal %s: %v", namn, err)
		}
	}

	// Inkje ikon enno; eit tomt svar held konsollen fri for 404.
	mux.HandleFunc("GET /favicon.ico", func(w http.ResponseWriter,
		r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	mux.HandleFunc("GET /ibsen/{id}", func(w http.ResponseWriter,
		r *http.Request) {
		s, ok := b.etter[r.PathValue("id")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		vis(w, "stykke.html", stykkeside{b.topp(s.Id, -1), s})
	})

	mux.HandleFunc("GET /ibsen/{id}/{akt}", func(w http.ResponseWriter,
		r *http.Request) {
		s, ok := b.etter[r.PathValue("id")]
		n, err := strconv.Atoi(r.PathValue("akt"))
		if !ok || err != nil || n < 1 || n > len(s.Akter) {
			http.NotFound(w, r)
			return
		}
		side := aktside{Topp: b.topp(s.Id, n-1), S: s,
			Akt: s.Akter[n-1], Nr: n}
		if m := b.modell[s.Id]; m != nil {
			bb := m.Delar[n-1].Blokker
			side.Notar = epub.Sats(bb[len(side.Akt.Blokker):],
				m.Maal)
		}
		if n > 1 {
			side.Førre = n - 1
		}
		if n < len(s.Akter) {
			side.Neste = n + 1
		}
		vis(w, "akt.html", side)
	})

	mux.HandleFunc("GET /rolle/{id}/{rolle}", func(w http.ResponseWriter,
		r *http.Request) {
		s, ok := b.etter[r.PathValue("id")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		rolle, ok := s.Rolle[r.PathValue("rolle")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		side := rolleside{S: s, R: rolle}
		if rolle.FyrstAkt >= 0 {
			side.FyrstAkt = s.Akter[rolle.FyrstAkt].Tittel
			side.FyrstAktN = rolle.FyrstAkt + 1
		}
		vis(w, "rolle.html", side)
	})

	mux.HandleFunc("GET /ord", func(w http.ResponseWriter,
		r *http.Request) {
		q := r.URL.Query()
		ord := q.Get("ord")
		stad := ordstad{Bok: q.Get("bok"), Maal: q.Get("maal"),
			Blokk: q.Get("block"), Nr: -1}
		if n, err := strconv.Atoi(q.Get("nth")); err == nil {
			stad.Nr = n
		}
		shown, _ := strconv.Atoi(q.Get("shown"))
		side := b.lookUpNow(r.Context(), ord, stad.Bok, stad.Maal,
			shown)
		side.Rekkja = b.klasserekkja(ord, stad, side)
		if side.Late || side.Feil != "" {
			w.Header().Set("X-Late", "1") // bibliotek.js
		}
		vis(w, "ord.html", side)
	})

	if b.verk != nil {
		b.grammarRoutes(mux, vis, g)
	}
	b.hylleruter(mux, vis)
	b.articleRoutes(mux, vis, g)
	b.epubruter(mux, vis, g)
	b.sogaruter(mux, vis)
	b.kortruter(mux, vis)
	b.apiruter(mux)
	b.fraakoplaruter(mux, mal, g)
	b.soundRoutes(mux, vis)
	b.markRoutes(mux, g)
	b.allMarksRoutes(mux, vis, g)
	b.excerptRoutes(mux, vis)
}
