// tenar er ein lokal lesetenar for verket: heile teksten blir tolka ein
// gong ved oppstart, og kvar del er ei side.
package main

import (
	"context"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"aasen/internal/grunn"
	"aasen/internal/tekst"
)

//go:embed malar/*.html
var malar embed.FS

//go:embed statisk
var statisk embed.FS

type Verk struct {
	Tittel   string
	Delar    []tekst.Del
	Paragraf map[string]int // §-nummer -> del
	SisteP   string
	Stutt    []Forkorting // forkortingane boka forklarar
}

func main() {
	inn := flag.String("inn", "bøker/grammatik-sats.json", "blokker med ſ sett inn")
	adr := flag.String("adr", ":8064", "adresse å lytte på (:8064 tek imot frå heile nettet ditt)")
	// Bak framdøra ligg tenaren under ein stig, t.d. /bibliotek; tom
	// grunn er det same som før. Med -adr 127.0.0.1:8064 naar berre
	// framdøra (og denne maskina) tenaren.
	grunnFlagg := flag.String("grunn", "",
		"stigen tenaren ligg under bak framdøra, t.d. /bibliotek")
	ibsen := flag.String("ibsen", "bøker/ibsen",
		"mappa med Ibsen-stykka (go run ./cmd/dracor)")
	// slaaupp med grunnstigen sin, t.d. http://127.0.0.1:8091/ordbok
	ordbok := flag.String("ordbok", "http://127.0.0.1:8091",
		"adressa til slaaupp, med grunnstigen hans")
	upphav := flag.String("upphav", "",
		"tenaren med /kjede (upphav); tom: same som -ordbok")
	// Desse er lesaren sine eigne bøker; mappone er utanfor git.
	epubMappe := flag.String("epub", "bøker/epub,bøker/vesaas",
		"mappone med .epub- og .md-bøker, med komma imillom")
	kortmappe := flag.String("kort", standardKortmappe(),
		"mappa korta og svarloggen ligg i")
	dictionaries := flag.String("dictionaries", "bøker/nedlasta/uib",
		"the folder with ordbok-nn.db and the others (cmd/tolkuib)")
	fyll := flag.String("fyll", "",
		"slaa upp alle ordi i denne boki, so ho kann lesast utan nett")
	login := loginFlags() // the login, auth.go
	flag.Parse()
	grunnSti = grunn.Rein(*grunnFlagg)
	login.start(*kortmappe)
	if *upphav == "" {
		*upphav = *ordbok
	}

	rå, err := os.ReadFile(*inn)
	if err != nil {
		log.Fatalf("kunne ikkje lese teksten: %v", err)
	}
	var blokker []tekst.Blokk
	if err := json.Unmarshal(rå, &blokker); err != nil {
		log.Fatalf("kunne ikkje tolke %s: %v", *inn, err)
	}

	delar := tekst.DelOpp(tekst.Klassifiser(blokker))
	indeks := tekst.ParagrafIndeks(delar)
	verk := Verk{
		Tittel:   "Norſk Grammatik",
		Delar:    delar,
		Paragraf: indeks,
		SisteP:   høgste(indeks),
		Stutt:    forkortingar(delar),
	}
	log.Printf("%d delar, %d paragrafar tolka frå %s", len(verk.Delar), len(indeks), *inn)

	mal := perBase(func(g base) *template.Template {
		return template.Must(template.New("").Funcs(template.FuncMap{
			// Alle lenkjor gjeng gjenom veg, so grunnstigen kjem med.
			"veg": g.veg,
			"rom": sats(g, indeks),
			// Teiknet etter eit overskriftsnummer. Malen og
			// registeret maa hente det frå same staden, elles stod
			// «1. Præſens kort» i teksten og «1) Præſens kort» i
			// ryggen.
			"skil": tekst.Skiljeteikn,
			// Punktum etter overskrifter. Boka set punktum etter
			// kvar overskrift - «Tredie Afdeling.»,
			// «Bøiningsformer.» - og tolkinga strauk det bort saman
			// med nummeret, av di det same punktumet skilde
			// nummeret frå tittelen. Vi set det attende ved satsen
			// i staden for aa lagre det, so teksten i boka er den
			// boka har.
			"punktum": func(s string) string {
				s = strings.TrimSpace(s)
				if s == "" {
					return s
				}
				r := []rune(s)
				if strings.ContainsRune(".!?:;»", r[len(r)-1]) {
					return s
				}
				return s + "."
			},
		}).Funcs(bibliotekFunc).ParseFS(malar, "malar/*.html"))
	})

	// Biblioteket er framsida no; tittelbladet til grammatikken
	// ligg paa /del/0, som før.
	b := nyttBibliotek(&verk, *ibsen, *ordbok, *upphav, *kortmappe)
	b.finnEpub(*epubMappe, *kortmappe)
	b.openArticles()
	b.dictionaries = newDictionaryFiles(*dictionaries)
	if *fyll != "" {
		go b.fyll(context.Background(), *fyll)
	}

	owner := perBase(func(g base) http.Handler {
		mux := http.NewServeMux()
		mux.HandleFunc("GET /statisk/", serveAsset)
		b.ruter(mux, mal(g), g)
		return mux
	})

	for _, u := range adresser(*adr) {
		log.Printf("les på %s", u)
	}
	if grunnSti != "" {
		log.Printf("alle vegar under %s/", grunnSti)
	}
	writeOnStop()
	låst := login.lock(b, owner, mal, *kortmappe)
	err = http.ListenAndServe(*adr, grunn.Handler(grunnSti,
		logRequests(compress(låst), newAPILog(
			filepath.Join(*kortmappe, "api.log")))))
	if err != nil {
		log.Fatal(err)
	}
}

// Boka kryssviser seg sjølv 556 gonger med «§ N». Det er hennar eige
// lenkjeverk, og det er dette som gjer at ein kan lesa henne utan
// sidetal - so vi gjer tilvisingane om til lenkjer.
//
// Berre den reine forma blir lenkja. Dei tjue tilfella av «§ 34, 35»
// har eit tal til bakom kommaet, men eit lause tal er ikkje sikkert
// nok til aa lenkje paa, so der blir berre det fyrste ei lenkje.
// Tilvisingar til §§ som ikkje finst i teksten (169 og 196) staar att
// som vanleg tekst i staden for aa bli daude lenkjer.
var reTilvis = regexp.MustCompile(`§[\s\p{Zs}]*\d+(?:[\s\p{Zs}]*,[\s\p{Zs}]*\d+)*`)

// Tala inne i ei tilvising. «§ 112, 180» viser til to paragrafar, og begge
// skal vera til aa klikke paa - før stod berre det fyrste som lenkje, og
// dei 21 tilfella med komma i verket gøymde halvparten av tilvisingane
// sine bak ein tekst som saag klikkbar ut, men ikkje var det.
var reTal = regexp.MustCompile(`\d+`)

// tilvisMal er lenkja kring eit §-nummer; adressa kjem fraa veg.
const tilvisMal = `<a class="tilvis" href="%s">%s</a>`

// sats set setningsromma og lenkjer tilvisingane. Han skriv HTML og
// lyt difor sjølv sleppe teksten gjennom escape.
func sats(g base, indeks map[string]int) func(string) template.HTML {
	return func(s string) template.HTML {
		s = tekst.Setningsrom(s)
		treff := reTilvis.FindAllStringIndex(s, -1)
		if treff == nil {
			return template.HTML(template.HTMLEscapeString(s))
		}
		var b strings.Builder
		slutt := 0
		for _, t := range treff {
			ord := s[t[0]:t[1]]
			b.WriteString(template.HTMLEscapeString(s[slutt:t[0]]))
			// Kvart tal for seg. Teiknet «§» og komma imellom staar att som
			// vanleg tekst, so tilvisinga les seg som ei eining.
			indre := 0
			for _, tt := range reTal.FindAllStringIndex(ord, -1) {
				b.WriteString(template.HTMLEscapeString(ord[indre:tt[0]]))
				nr := ord[tt[0]:tt[1]]
				if _, finst := indeks[nr]; finst {
					adr := g.veg("/paragraf/%s", nr)
					fmt.Fprintf(&b, tilvisMal, adr,
						template.HTMLEscapeString(nr))
				} else {
					b.WriteString(template.HTMLEscapeString(nr))
				}
				indre = tt[1]
			}
			b.WriteString(template.HTMLEscapeString(ord[indre:]))
			slutt = t[1]
		}
		b.WriteString(template.HTMLEscapeString(s[slutt:]))
		return template.HTML(b.String())
	}
}

// høgste gjev det største §-nummeret, til hjelpeteksten i hoppfeltet.
func høgste(indeks map[string]int) string {
	beste := 0
	for nr := range indeks {
		if n, err := strconv.Atoi(nr); err == nil && n > beste {
			beste = n
		}
	}
	return strconv.Itoa(beste)
}

// adresser gjev dei nettadressene tenaren kan naaast paa, so ein kan
// opne sida paa telefonen over same nettet.
func adresser(adr string) []string {
	_, port, err := net.SplitHostPort(adr)
	if err != nil {
		return []string{"http://" + adr}
	}
	ut := []string{"http://localhost:" + port}
	vert, _, _ := net.SplitHostPort(adr)
	if vert != "" && vert != "0.0.0.0" && vert != "::" {
		return ut
	}
	adrs, err := net.InterfaceAddrs()
	if err != nil {
		return ut
	}
	for _, a := range adrs {
		ip, ok := a.(*net.IPNet)
		if !ok || ip.IP.IsLoopback() || ip.IP.To4() == nil {
			continue
		}
		ut = append(ut, "http://"+ip.IP.String()+":"+port+"  (telefon o.l. paa same nettet)")
	}
	return ut
}

// Tittelblad seier om denne bolken opnar verket. Daa set vi sjølve
// tittelbladet i staden for aa la dei tre linjene - forfattar, verk,
// stad - staa som lause overskrifter.
func (d sidedata) Tittelblad() bool { return d.Aktiv.Id == 0 }

// tittelord er orda tittelarket alt syner. Vi kan ikkje samanlikne heile
// blokker: sideskifta i kjelda slaar linjene saman til lange remser, og
// kva som hamnar i kva remse skiftar med klassifiseringa.
var tittelord = map[string]bool{
	"Ivar": true, "Aaſen": true, "Norſk": true, "Grammatik": true,
	"Chiſtiania": true, "Chriſtiania": true, "1864": true,
	"Føreord": true, "(1997)": true, "Innhald": true, "Fortale": true,
	"Elektroniſk": true, "utgåve": true, "Det": true, "Norſke": true,
	"Samlaget": true, "Oslo": true, "1997": true,
}

// berreTittelord seier om blokka ikkje inneheld anna enn det arket syner.
func berreTittelord(t string) bool {
	felt := strings.Fields(t)
	if len(felt) == 0 {
		return false
	}
	for _, o := range felt {
		if !tittelord[o] {
			return false
		}
	}
	return true
}

// Vis er blokkene som skal setjast. Paa tittelbladet hoppar vi over dei
// linjene tittelarket alt har synt.
func (d sidedata) Vis() []tekst.Blokk {
	if !d.Tittelblad() {
		return d.Aktiv.Blokker
	}
	b := d.Aktiv.Blokker
	hopp := 0
	for hopp < len(b) && berreTittelord(b[hopp].Tekst()) {
		hopp++
	}
	return b[hopp:]
}
