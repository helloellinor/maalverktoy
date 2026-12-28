package main

// Lesaren sine eigne bøker: kvar .epub og .md i -epub-mappone vert ei
// bok i biblioteket, med eit kapittel per side. Dei ligg utanfor git
// (bøker/epub/ og bøker/vesaas/ er i .gitignore); ingenting av teksten
// skal til GitHub. Venene ser dei ikkje (friendView i auth.go).

import (
	"html/template"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"aasen/internal/bok"
	"aasen/internal/epub"
)

// finnEpub finn bøkene i mappone (med komma imillom). Dei som er nye
// eller endra, vert rekna inn i katalogen medan tenaren alt svarar.
func (b *Bibliotek) finnEpub(mappor, kortmappe string) {
	var alle []string
	for _, m := range strings.Split(mappor, ",") {
		if m = strings.TrimSpace(m); m != "" {
			alle = append(alle, m)
		}
	}
	b.egne = nyKatalog(alle, kortmappe, func(id string) bool {
		return b.etter[id] != nil
	})
	go func() {
		b.egne.rekn()
		b.hylla() // ferdig fyrr nokon spyr
		b.egne.makeCovers()
		b.reknHovud()
		b.makePairs()
	}()
}

// isoMaal gjer dei lange kodane um til dei stutte.
var isoMaal = map[string]string{"eng": "en", "nob": "nb", "nno": "nn",
	"dan": "da", "swe": "sv", "ger": "de", "deu": "de", "fre": "fr",
	"fra": "fr", "dut": "nl", "nld": "nl"}

// merkeAv er maalkoden i EPUB-en, stutt og utan land: «nb» for «no-NB».
func merkeAv(bk *epub.Bok) string {
	merke, resten, _ := strings.Cut(strings.ToLower(bk.Maal), "-")
	if m, ok := isoMaal[merke]; ok {
		merke = m
	}
	switch merke + "-" + resten {
	case "no-nn", "no-nb":
		return resten
	}
	return merke
}

// maalAv gjev maalet boki er paa. Norsk i den gamle danske stavingi er
// «da», som Ibsen hjaa oss: daa svarar dei danske ordbøkene fyrst, og dei
// gamle formene vert sette um til nye.
//
// Aaret duger ikkje til dette. Mange gamle bøker er gjevne ut paa nytt i
// ny staving, so teksti lyt svara. Eit fyreord i ny staving skal ikkje
// avgjera for heile boki, so kvart kapittel røystar med lengdi si.
func maalAv(bk *epub.Bok) string {
	maal := merktMaal(bk)
	if maal != "nb" {
		return maal
	}
	n := 0
	for _, k := range bk.Kapittel {
		n += epub.Staving(k.Tekst) * ordtal(k.Tekst)
	}
	if n > 0 {
		return "da"
	}
	return maal
}

// danskNorskBok segjer um ei bok paa «da» er norsk i gamal staving.
func danskNorskBok(bk *epub.Bok, maal string) bool {
	return maal == "da" && merkeAv(bk) != "da"
}

// merkNyStaving set «nb» paa kapitli i ei slik bok som er i ny staving:
// innleiingi og merknadene til den som gav ho ut.
func merkNyStaving(bk *epub.Bok) {
	for _, k := range bk.Kapittel {
		if epub.Staving(k.Tekst) >= 0 {
			continue
		}
		for _, bl := range k.Blokker {
			if bl.Maal == "" {
				bl.Maal = "nb"
			}
		}
	}
}

// kapittelmaal er maalet kapitlet er paa: det blokkene segjer, naar dei
// er samde, og elles maalet til boki.
func kapittelmaal(k *epub.Kapittel, bokmaal string) string {
	if len(k.Blokker) == 0 || k.Blokker[0].Maal == "" {
		return bokmaal
	}
	maal := k.Blokker[0].Maal
	for _, bl := range k.Blokker {
		if bl.Maal != maal {
			return bokmaal
		}
	}
	return maal
}

// merktMaal gjev maalet etter merket, som «nn», «nb», «da» eller «en». Det
// styrer orddelingi og kva ordbøker som svarar.
//
// Segjer EPUB-en sjølv kva maal det er, gjeld det. Mange norske bøker
// segjer berre «no», og daa avgjer teksti. Ho avgjer òg naar merket er
// framandt og teksti greidt er norsk: merket er stundom berre det
// programmet som laga fili, stod paa.
func merktMaal(bk *epub.Bok) string {
	merke := merkeAv(bk)
	switch merke {
	case "nn", "nb", "da", "sv":
		return merke
	}
	var t strings.Builder
	for _, k := range bk.Kapittel {
		if t.Len() > 200000 {
			break
		}
		t.WriteString(k.Tekst + "\n")
	}
	tekst := t.String()
	switch merke {
	case "no", "nor":
		if epub.GjetMaal(tekst, "nb", "nn") == "nn" {
			return "nn"
		}
		return "nb"
	case "", "und", "mul", "zxx":
		if m := epub.GjetMaal(tekst, "nb", "nn", "en", "de"); m != "" {
			return m
		}
		return "nb"
	}
	if m := epub.GjetMaal(tekst, "nb", "nn"); epub.Talar(tekst, m) {
		return m
	}
	return merke
}

var reInitial = regexp.MustCompile(`\.(\p{Lu})`)

// namnFram snur «Ibsen, Henrik» til «Henrik Ibsen». Filene skriv namni
// ulikt, so «J.K.» vert «J. K.», og eit skiljeteikn som heng att bak
// namnet, gjeng burt; elles fær same forfattaren tvo hyllor.
func namnFram(s string) string {
	s = reInitial.ReplaceAllString(strings.TrimRight(s, " ,;"), ". $1")
	if i := strings.Index(s, ", "); i > 0 && !strings.Contains(s[i+2:],
		",") {
		return s[i+2:] + " " + s[:i]
	}
	return s
}

type bokside struct {
	Topp      toppdata
	B         *epub.Bok // utan kapittel
	Forfattar string
	Maal      string
}

// coverside er umslaget: ei sida for seg, eller fyrste kapitlet naar
// boki sjølv hev umslaget der.
type coverside struct {
	Topp      toppdata
	B         *epub.Bok
	Forfattar string
	Blokk     string  // blokka biletet er i; tomt: sida er ikkje i boki
	Neste     *bokdel // nil: ingen
	Src       string  // adressa til biletet
}

// Ratio er breiddi av umslaget naar høgdi er 1.
func (s coverside) Ratio() float64 {
	return float64(s.B.Cover.Width) / float64(s.B.Cover.Height)
}

func coversrc(o *oversyn) string {
	if o.Hovud.Trimmed {
		return o.coverLink(coverFront)
	}
	return "/bok/" + o.Hovud.Id + "/img/" +
		url.PathEscape(o.Hovud.Cover.Src)
}

type kapittelside struct {
	Topp      toppdata
	B         *lesiBok
	Forfattar string
	Maal      string
	K         epub.Kapittel
	Notar     template.HTML // dei som stend i andre kapittel
	Nr        int           // fraa 1
	Førre     int           // 0: ingen
	Neste     int
	// Berre for tvimaalte kapittel: visingi, vali, og kvar i Bitar
	// fyrste paret stend (veljaren kjem rett fyre det).
	Vising    string
	Val       []visval
	FyrstePar int
}

func (b *Bibliotek) epubruter(mux *http.ServeMux,
	vis func(http.ResponseWriter, string, any), g base) {
	mux.HandleFunc("GET /bok/{id}", func(w http.ResponseWriter,
		r *http.Request) {
		o := b.egne.syn(r.PathValue("id"))
		if o == nil {
			http.NotFound(w, r)
			return
		}
		bk := &o.Hovud
		vis(w, "bok.html", bokside{Topp: b.topp(bk.Id, -1), B: bk,
			Forfattar: namnFram(bk.Forfattar), Maal: o.Maal})
	})
	mux.HandleFunc("GET /bok/{id}/cover", func(w http.ResponseWriter,
		r *http.Request) {
		o := b.egne.syn(r.PathValue("id"))
		if o == nil || o.Hovud.Cover == nil {
			http.NotFound(w, r)
			return
		}
		t := b.topp(o.Hovud.Id, -1)
		if t.Bok.Cover == "" { // umslaget er fyrste kapitlet
			http.Redirect(w, r, g.veg(t.Bok.Delar[0].Lenkja),
				http.StatusFound)
			return
		}
		t.Cover = true
		vis(w, "cover.html", coverside{Topp: t, B: &o.Hovud,
			Forfattar: namnFram(o.Hovud.Forfattar),
			Neste:     &t.Bok.Delar[0], Src: coversrc(o)})
	})
	mux.HandleFunc("GET /bok/{id}/{nr}", func(w http.ResponseWriter,
		r *http.Request) {
		bk := b.egne.les(r.PathValue("id"))
		n, err := strconv.Atoi(r.PathValue("nr"))
		if bk == nil || err != nil || n < 1 || n > len(bk.Kapittel) {
			http.NotFound(w, r)
			return
		}
		if k := &bk.Kapittel[n-1]; k.Cover {
			o := b.egne.syn(bk.Id)
			s := coverside{Topp: b.topp(bk.Id, n-1),
				B: &o.Hovud, Src: coversrc(o),
				Forfattar: namnFram(bk.Forfattar),
				Blokk:     k.Coverblokk()}
			if n < len(bk.Kapittel) {
				s.Neste = &s.Topp.Bok.Delar[n]
			}
			vis(w, "cover.html", s)
			return
		}
		side := kapittelside{Topp: b.topp(bk.Id, n-1), B: bk,
			Forfattar: namnFram(bk.Forfattar),
			K:         bk.Kapittel[n-1], Nr: n}
		side.Topp.Other = b.besides(bk, n, b.vising.columns(bk.Id))
		side.Maal = kapittelmaal(&side.K, bk.Modell.Maal)
		side.Notar = epub.Sats(notarUtanfor(bk.Modell, n-1),
			side.Maal)
		if side.K.Bitar != nil {
			side.Vising = b.vising.hent(bk.Id)
			side.Val = visval3(side.K.Maal, side.Vising)
			for side.K.Bitar[side.FyrstePar].Par == nil {
				side.FyrstePar++
			}
		}
		if n > 1 {
			side.Førre = n - 1
		}
		if n < len(bk.Kapittel) {
			side.Neste = n + 1
		}
		vis(w, "kapittel.html", side)
	})
	mux.HandleFunc("GET /bok/{id}/img/{name}", b.bilete)
	b.thumbrute(mux)
	b.visingrute(mux, g)
	b.pairRoutes(mux, vis)
}

// notarUtanfor er notone del nr i viser til, men som stend i andre
// delar, t.d. bak i boki. Sida lyt hava deim med seg.
func notarUtanfor(m *bok.Bok, i int) (ut []*bok.Blokk) {
	sett := map[string]bool{}
	for _, bl := range m.Delar[i].Blokker {
		bl.Notemerke(func(n *bok.NoteRef) {
			if n.Block != "" && n.Part != m.Delar[i].Id &&
				!sett[n.Block] {
				sett[n.Block] = true
				ut = append(ut, n.Til)
			}
		})
	}
	return ut
}

// bilete sender eit bilete or boki, eller or ein lagra artikkel.
func (b *Bibliotek) bilete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !b.egne.hev(id) {
		if b.articles != nil {
			b.articlePicture(w, r)
		} else {
			http.NotFound(w, r)
		}
		return
	}
	raatt, slag, err := epub.OpnaBilete(b.egne.etter[id].fil.Stig,
		r.PathValue("name"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	sendBilete(w, raatt, slag)
}

// pictureDay er kor lenge nettlesaren held paa eit bilete naar adressa
// ikkje segjer kva utgaava det er.
const pictureDay = "private, max-age=86400"

func sendBilete(w http.ResponseWriter, raatt []byte, slag string) {
	sendPicture(w, raatt, slag, pictureDay)
}

func sendPicture(w http.ResponseWriter, raatt []byte, slag, keep string) {
	// Ei teikning (svg) kann hava skript i seg. Opnar nokon henne for
	// seg sjølv, skal det ikkje koma nokon veg.
	w.Header().Set("Content-Security-Policy",
		"default-src 'none'; style-src 'unsafe-inline'; sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", keep)
	w.Header().Set("Content-Type", slag)
	w.Write(raatt)
}
