package main

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"aasen/internal/grunn"
)

//go:embed web
var webFiler embed.FS

// standardTenar er porten tenaren tek naar ein ikkje segjer noko anna.
// Bok-tenaren i cmd/tenar hev :8064 etter aarstalet paa Norsk Grammatik;
// ordboki tek :8073 etter Norsk Ordbog 1873. So kann dei tvo staa uppe
// samstundes utan aa slaast um porten.
const standardTenar = ":8073"

// tenarAdresse er ei flagg-verdi som toler aa staa aaleine. Go-flagg med
// strengverdi et alltid ordet etter seg, so «-t bok» vilde sett adressa
// til «bok». IsBoolFlag segjer frae um at flagget kann koma utan verdi;
// daa fær Set strengen «true», og me byter honom ut med standardporten.
// Vil ein ha ein annan port, skriv ein han fast: «-t=:9000».
type tenarAdresse string

func (a *tenarAdresse) String() string { return string(*a) }

func (a *tenarAdresse) IsBoolFlag() bool { return true }

// standardAdresse let deg setja porten ein gong for alle i skalprofilen
// din, som dei andre SLAAUPP_-variablane.
func standardAdresse() string {
	if a := os.Getenv("SLAAUPP_TENAR"); a != "" {
		return a
	}
	return standardTenar
}

func (a *tenarAdresse) Set(v string) error {
	if v == "true" || v == "" {
		*a = tenarAdresse(standardAdresse())
		return nil
	}
	*a = tenarAdresse(v)
	return nil
}

// Tenaren er den same soknaden som i terminalen — same kjeldor, same
// tabell — berre teikna som HTML.
//
// Uppslaget kjem som ein hendingsstraum og ikkje som eitt svar: sida fær
// ei melding for kvar kjelda som svarar, so ho kann syna kva ho ventar
// paa. Difor treng ho ikkje noko rammeverk — femti liner rein JS gjer
// det htmx gjorde, og litt til.
//
// Alle adressor i sida er rekna fraa sida sjølv, so ho veit ikkje um
// stigen bak framdøra (-grunn), og treng det ikkje.
func vegar(tid time.Duration) (*http.ServeMux, error) {
	// Ingen ANSI-fargar i HTML. Kjeldorne bakar merkingi inn i strengerne
	// naar dei byggja bolkarne sine, so dette lyt setjast fyrr fyrste kall.
	tty = false

	mal, err := template.New("").Funcs(template.FuncMap{
		"lenkja": lenkja,
		// revers snur ei liste. Upphavskjeda er lagra med næraste
		// forfaderen fyrst, men skal teiknast med den eldste ytst.
		"revers": func(v []Rotsteg) []Rotsteg {
			ut := make([]Rotsteg, len(v))
			for i, s := range v {
				ut[len(v)-1-i] = s
			}
			return ut
		},
		"joina": func(v []string) string { return strings.Join(v, " · ") },
		// formene deler ei bøygningsrute i dei einskilde formerne, so
		// kvar av dei kann faa si eigi lina. Spaltebreiddi vert daa den
		// lengste formi og ikkje summen av deim — sjaa Formrad.
		"formene": func(s string) []string {
			s = strings.ReplaceAll(s, " / ", " · ")
			var ut []string
			for _, f := range strings.Split(s, " · ") {
				if f = strings.TrimSpace(f); f != "" {
					ut = append(ut, f)
				}
			}
			return ut
		},
	}).ParseFS(webFiler, "web/*.html")
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()

	// Skriftfilone. Sida hev berre teikna malar til no, so det fanst
	// ingen ting som serverte ei fil — og skrifti kom aldri fram.
	// Filone ligg i same embed-treet som malarne og fylgjer difor
	// binæren; verktøyet skal sjaa likt ut same kvar det gjeng, og gaa
	// utan nett.
	filer, err := fs.Sub(webFiler, "web")
	if err != nil {
		return nil, err
	}
	for _, namn := range []string{"garamond.woff2", "garamond-kursiv.woff2"} {
		fil := namn
		mux.HandleFunc("GET /"+fil, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "font/woff2")
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			http.ServeFileFS(w, r, filer, fil)
		})
	}

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if err := mal.ExecuteTemplate(w, "sida.html", nil); err != nil {
			log.Println("mal:", err)
		}
	})

	// Tydingane som JSON, for lesaren (cmd/tenar). Sjaa tydingsvar.go.
	mux.HandleFunc("GET /tyding", tydingVeg(tid))
	// Kva ord eit gamalt dansk ord er. Sjaa danish.go.
	mux.HandleFunc("GET /danish", danishRoute(tid))
	// Engelske ord og andre, for lesaren. Sjaa wiktionary_cache.go.
	mux.HandleFunc("GET /wiktionary", wiktionaryRoute(tid))
	// Upphav, bøygning og sitat som JSON, for lesaren. Sjaa sogasvar.go.
	mux.HandleFunc("GET /soga", sogaVeg(tid))
	// Sitati som kjem etterpaa. Sjaa quotes.go.
	mux.HandleFunc("GET /quotes", quotesVeg(tid))

	mux.HandleFunc("GET /sok", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")

		ord := strings.TrimSpace(r.URL.Query().Get("ord"))
		if ord == "" {
			return // tomt felt gjev tomt svar, ikkje ei feilmelding
		}

		utanNett := r.URL.Query().Get("utan-nett") != ""
		jamfor := strings.TrimSpace(r.URL.Query().Get("jamfor"))
		valde, err := veljKjeldor("", utanNett)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		ctx, stogg := context.WithTimeout(r.Context(), tid)
		defer stogg()
		ctx = articlesParam(ctx, r.URL.Query())

		knippen, _ := finnKnippe(ord, jamfor)
		svar := spyrAlle(ctx, valde, ord)
		andreUmgangen(ctx, valde, svar, ord, nil)
		knippeUmgangen(ctx, valde, svar, ord, knippen)
		norroentUmgangen(ctx, valde, svar, ord)

		matriser := byggMatriser(ord, jamfor, sankaUppslag(svar), knippen)
		upphav := byggEtymologiar(ctx, ord, svar)
		sitat := sankaSitat(svar)
		var jamningar []Jamning
		for i := range svar {
			jamningar = append(jamningar, svar[i].Jamningar...)
		}
		if err := mal.ExecuteTemplate(w, "svar.html", sidedata{
			Ord:      ord,
			Bolkar:   byggKlassebolkar(upphav, matriser, sitat, jamningar),
			Matriser: matriser,
			Upphav:   upphav,
			Sitat:    sitat,
			Svar:     svar,
		}); err != nil {
			log.Println("mal:", err)
		}
	})

	// Rotkjeda som JSON for Ordsoga og lesaren (kjede.go).
	mux.HandleFunc("GET /kjede", kjedeVeg)

	// Straumen segjer kva me ventar paa medan me ventar.
	//
	// Eit uppslag tek tvo til tri sekund, og eit hjul som snurrar fortel
	// ikkje kvifor. Her fær sida ei melding for kvar kjelda som svarar,
	// med tidi henne tok, og ei til naar andre umgangen tek til. Daa ser
	// ein med ein gong kven som held dei hine att.
	mux.HandleFunc("GET /strom", func(w http.ResponseWriter, r *http.Request) {
		ord := strings.TrimSpace(r.URL.Query().Get("ord"))
		if ord == "" {
			http.Error(w, "inkje ord", http.StatusBadRequest)
			return
		}
		spylar, kann := w.(http.Flusher)
		if !kann {
			http.Error(w, "tenaren kann ikkje strøyma", http.StatusInternalServerError)
			return
		}

		utanNett := r.URL.Query().Get("utan-nett") != ""
		jamfor := strings.TrimSpace(r.URL.Query().Get("jamfor"))
		valde, err := veljKjeldor("", utanNett)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}

		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		var laas sync.Mutex
		send := func(slag string, kropp any) {
			raatt, feil := json.Marshal(kropp)
			if feil != nil {
				return
			}
			laas.Lock()
			defer laas.Unlock()
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", slag, raatt)
			spylar.Flush()
		}

		// Kjoen og Klassa fylgja med kvar kjelda som svarar, ikkje fyrst
		// naar sida er sett saman. Fargen paa ordet er kjoenet, og
		// kjoenet veit fyrste kjelda som svarar — ordbanken kjenner
		// «bok» som hokjoen lenge fyre nokon hev skrivi ei tyding.
		// Ventar ein paa heile svaret, stend ordet svart i eit sekund
		// endaa svaret laag klaart etter tjuge millisekund.
		type melding struct {
			Namn   string `json:"namn"`
			Tittel string `json:"tittel"`
			Ms     int64  `json:"ms,omitempty"`
			Treff  bool   `json:"treff"`
			Feil   string `json:"feil,omitempty"`
			Kjoen  string `json:"kjoen,omitempty"`
			Klassa string `json:"klassa,omitempty"`
		}
		// fyrsteMerke gjev kjoenet og ordklassa kjelda ber.
		//
		// Eit uppslag med kjoen vinn yver eit utan, kva rekkja i svaret
		// enn segjer. NAOB fører «høne» som gjerningord fyrst og
		// namnord etterpaa; tok me det fyrste, sa me at ordet var eit
		// gjerningord, og so kom kjoenet fraa ei onnor kjelda og
		// dementerte det. Kjoenet er den sterkare upplysningi — det
		// finst berre paa namnord, og det er det fargen er.
		fyrsteMerke := func(s Svar) (string, string) {
			var klassa string
			for i := range s.Uppslag {
				u := &s.Uppslag[i]
				if u.Klassa == klasseUkjend {
					continue
				}
				// normkjoen: kjeldone skriva «hokjønn», «Fem.», «f» —
				// klienten kjenner berre den eine normerte forma.
				if k := normkjoen(u.Kjoen); k != "" {
					return k, u.Klassa.namn()
				}
				if klassa == "" {
					klassa = u.Klassa.namn()
				}
			}
			return "", klassa
		}
		var byrjing []melding
		for _, k := range valde {
			byrjing = append(byrjing, melding{Namn: k.namn, Tittel: k.tittel})
		}
		send("byrja", byrjing)

		ctx, stogg := context.WithTimeout(r.Context(), tid)
		defer stogg()
		ctx = articlesParam(ctx, r.URL.Query())

		naar := func(s Svar) {
			kjoen, klassa := fyrsteMerke(s)
			send("kjelda", melding{
				Namn: s.Kjelde, Tittel: s.Tittel, Ms: s.Millisekund,
				Treff: len(s.Bolkar) > 0, Feil: s.Feil,
				Kjoen: kjoen, Klassa: klassa,
			})
		}

		raske, attpaa := delAttpaa(valde)
		grunnformer := make(chan []string, 1)
		seinare := make(chan []Svar, 1)
		go func() {
			seinare <- spyrAttpaa(ctx, attpaa, ord, grunnformer,
				naar)
		}()

		knippen, _ := finnKnippe(ord, jamfor)

		// teikn sender sida. Ho kjem fleire gonger, og skriptet let
		// kortet lesaren ser paa, standa.
		teikn := func(hending string, svar []Svar, matriser []Matrise,
			upphav []Etymologi, ventar bool) bool {
			var jamningar []Jamning
			for i := range svar {
				jamningar = append(jamningar, svar[i].Jamningar...)
			}
			sitat := sankaSitat(svar)
			var bygg strings.Builder
			feil := mal.ExecuteTemplate(&bygg, "svar.html", sidedata{
				Ord: ord,
				Bolkar: byggKlassebolkar(upphav, matriser, sitat,
					jamningar),
				Matriser: matriser,
				Upphav:   upphav,
				Sitat:    sitat,
				Svar:     svar,
				Ventar:   ventar,
			})
			if feil != nil {
				log.Println("mal:", feil)
				send("steg", "det gjekk gale: "+feil.Error())
				return false
			}
			send(hending, bygg.String())
			return true
		}

		fyrst := nyFyrst(ctx, raske, ord, func(svar []Svar) {
			matriser := byggMatriser(ord, jamfor, sankaUppslag(svar),
				knippen)
			if hevKort(matriser) {
				teikn("early", svar, matriser, nil, true)
			}
		})
		svar := spyrAlleMed(ctx, raske, ord, func(s Svar) {
			naar(s)
			fyrst.svara(s)
		})
		grunnformer <- alleGrunnformer(svar)

		send("steg", "slær upp att under grunnformerne")
		andreUmgangen(ctx, raske, svar, ord, nil)
		send("steg", "spyr kvart maal um sitt eige ord")
		knippeUmgangen(ctx, raske, svar, ord, knippen)
		norroentUmgangen(ctx, raske, svar, ord)

		send("steg", "set saman sida")
		matriser := byggMatriser(ord, jamfor, sankaUppslag(svar), knippen)
		upphav := byggEtymologiar(ctx, ord, svar)
		gjekk := teikn("ferdig", svar, matriser, upphav, len(attpaa) > 0)
		if !gjekk {
			stogg()
		}
		// Vent alltid: naar me gjeng ut herifraa, er w ikkje vaar.
		sist := <-seinare
		if gjekk && len(attpaa) > 0 {
			alle := append(slices.Clone(svar), sist...)
			teikn("quotes", iRekkja(valde, alle...), matriser, upphav,
				false)
		}
	})
	return mux, nil
}

func køyrTenar(adresse, grunnSti string, tid time.Duration) error {
	mux, err := vegar(tid)
	if err != nil {
		return err
	}
	tenar := &http.Server{
		Addr:              adresse,
		Handler:           grunn.Handler(grunnSti, markPrefetch(mux)),
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Println("ordbank:", ordbankMelding())
	log.Println("aasen:", aasenMelding())
	log.Println("islex:", islexMelding())
	log.Println("wiktionary:", wiktionaryMelding())
	log.Println("wiktionary, nederlandsk:", dutchNotice())
	log.Println("svensk:", svenskMelding())
	fmt.Printf("slaaupp lyder paa http://%s\n", adresse)
	openArticles()
	go varmZoega()
	go warmDanish()
	if folder, err := bufferMappa(); err == nil {
		later.open(filepath.Join(folder, "wiktionary-later.json"))
		laterArticles.open(filepath.Join(folder, "ordnet-later.json"))
	}
	return tenar.ListenAndServe()
}

// urlRe finn nakne nettadressor i ei lina — dei danske artikkellenkjone
// er skrivne som rein tekst, og paa ei nettsida skal dei kunna klikkast.
var urlRe = regexp.MustCompile(`https?://[^\s<>"]+`)

// lenkja gjer nettadressor um til <a>. Alt anna vert rømt fyrst, so ei
// ordboksglosa med « < » i seg ikkje kann verta til merking.
func lenkja(s string) template.HTML {
	var b strings.Builder
	sist := 0
	for _, p := range urlRe.FindAllStringIndex(s, -1) {
		b.WriteString(tilvisingar(s[sist:p[0]]))
		adr := s[p[0]:p[1]]
		b.WriteString(`<a href="` + template.HTMLEscapeString(adr) + `" rel="noreferrer">`)
		b.WriteString(template.HTMLEscapeString(adr) + `</a>`)
		sist = p[1]
	}
	b.WriteString(tilvisingar(s[sist:]))
	return template.HTML(b.String())
}

// tilvisingar gjer krysstilvisingarne i ordboksteksti til peikarar ein
// kann klikka paa, og merkjer dei kodarne me ikkje kann tyda.
//
// «sm o s I behov» og «jamfør bo» er det same slaget utsegn: dei segja at
// dette ordet heng i hop med eit anna. Det er ei *lenkja*, og ei lenkja
// skal sjaa ut som ei lenkja — ikkje som tri bokstavar midt i ei setning.
// Kva «sm» tyder veit me ikkje, og det skal me ikkje lata som heller: han
// stend att som ein kode, med hjelperaad um at me ikkje kjenner honom.
func tilvisingar(s string) string {
	var b strings.Builder
	sist := 0
	for _, p := range tilvisingRe.FindAllStringSubmatchIndex(s, -1) {
		b.WriteString(kodemerk(s[sist:p[0]]))
		formel := s[p[2]:p[3]]
		ord := strings.TrimSpace(s[p[4]:p[5]])
		reint := ord
		for _, h := range []string{"III ", "II ", "I "} {
			reint = strings.TrimPrefix(reint, h)
		}
		b.WriteString(`<span class="tilvis">` + kodemerk(formel) +
			` <a href="/?ord=` + template.HTMLEscapeString(url.QueryEscape(reint)) + `">` +
			template.HTMLEscapeString(ord) + `</a></span>`)
		sist = p[1]
	}
	b.WriteString(kodemerk(s[sist:]))
	return b.String()
}

// kodemerk rømer teksti og set <abbr> kring dei stutte kodarne me ikkje
// kann tyda, so lesaren ser at det er ein kode og ikkje eit ord.
func kodemerk(s string) string {
	rømt := template.HTMLEscapeString(s)
	return ukjendKode.ReplaceAllString(rømt,
		`$1<abbr class="kode" title="forkorting me ikkje kann tyda">$2</abbr>$3`)
}

// sidedata er det malarne fær aa arbeida med.
type sidedata struct {
	Ord      string
	Bolkar   []Klassebolk
	Matriser []Matrise
	Upphav   []Etymologi
	Sitat    []Sitat
	Svar     []Svar
	// Ventar: sitati fraa Wikiquote er ikkje komne endaa.
	Ventar bool
}

// Klassebolk er alt sida hev aa segja um ordet i éi ordklassa.
//
// Upphavet og bøygningi høyra i hop. Det er same ordet dei tala um, og
// stend dei kvar for seg — fyrst alle upphavi, so alle bøygningarne — lyt
// lesaren halda ordklassa i hovudet medan han flyt yver sida. Difor ein
// bolk per ordklassa, med si eigi farga og si eigi ramma.
type Klassebolk struct {
	Klassa string
	// Upphav er alle etymologiane som høyra til ordklassa.
	//
	// Dei er fleire av di byggEtymologiar deler finare enn matrisone:
	// tydingane er delte etter ordklassa aaleine, medan upphavet er
	// delt etter ordklassa *og* kjøn — «bok» hev éin for hokjønet og
	// éin for inkjekjønet. Fyrr laga kvar av deim sin eigen bolk, og
	// daa stod det tome bolkar paa sida med eit upphav og ingen ting
	// anna i.
	Upphav []Etymologi
	// Matriser er ei tavla per *ord* i klassa, ikkje ei per klassa.
	// Ordklassa held ikkje som skiljemerke: «bog» er tri ord, og tvo av
	// deim er namnord. Sjaa knippe.go.
	Matriser  []*Matrise
	Sitat     []Sitat
	Jamningar []Jamning
}

// Matrise gjev den fyrste tavla i bolken. Kjøns- og bøygningsmerket paa
// yverskrifti vert lese or henne.
func (b Klassebolk) Matrise() *Matrise {
	if len(b.Matriser) == 0 {
		return nil
	}
	return b.Matriser[0]
}

// Kjoen gjev kjønsmerket for bolken, um bolken er kjønsdelt.
func (b Klassebolk) Kjoen() *Kjoensmerke {
	_, kjoen, funne := strings.Cut(b.Klassa, " · ")
	if !funne {
		// Bolken er ikkje kjønsdelt — ordet hev berre eitt kjøn, og
		// daa stend det i tabellen i staden for i tittelen. Men merket
		// skal fram like fullt: eit namnord *hev* eit kjøn, og lesaren
		// skal sjaa det utan aa leita etter ei rad.
		kjoen = kjoenAvMatrise(b.Matrise())
		if kjoen == "" {
			return nil
		}
	}
	m, ja := merkeFor(kjoen)
	if !ja {
		return nil
	}
	// Ljodparet og tonelaget vert lesne ut or bøygningi i bolken, ikkje
	// slegne upp i eit bord: ei ordbok som ikkje segjer kjønet fær
	// klassa si like vel, so lenge ho gjev formerne.
	if fyrste := b.Matrise(); fyrste != nil {
		m.Ljodpar = ljodparAvMatrise(*fyrste, kjoen)
		if tonelagSkil(kjoen) && len(fyrste.Kolonnor) > 0 {
			if t, ja := tonelagAv(fyrste.Kolonnor[0].Lemma); ja {
				m.Tone = &t
			}
		}
	}
	return &m
}

// finstTal segjer um talet alt stend i lista.
func finstTal(v []int, n int) bool {
	for _, x := range v {
		if x == n {
			return true
		}
	}
	return false
}

// normlemma gjev det lemmaet norma skal døma etter: Aasens eige um han
// hev ordet, elles det fyrste. Skilnaden tel — Aasen skriv «Klokka», dei
// moderne ordbøkerne «klokke», og linn mot sterk hokjøn heng paa den
// utljoden.
func normlemma(m Matrise) string {
	for _, k := range m.Kolonnor {
		if k.Maal == "Aasen" && k.Lemma != "" {
			return k.Lemma
		}
	}
	if len(m.Kolonnor) > 0 {
		return m.Kolonnor[0].Lemma
	}
	return ""
}

// kjoenAvMatrise les kjønet or kjøn-radi i tabellen. Fyrste rute som
// nemner eit kjøn me kjenner vinn — spaltone stend i rekkjefylgd med
// Aasen fyrst.
func kjoenAvMatrise(m *Matrise) string {
	if m == nil {
		return ""
	}
	for _, r := range m.Radar {
		if r.Namn != "kjøn" {
			continue
		}
		for _, c := range r.Ruter {
			for _, bit := range strings.Split(c.Tekst, " · ") {
				if _, ja := merkeFor(strings.TrimSpace(bit)); ja {
					return normkjoen(strings.TrimSpace(bit))
				}
			}
		}
	}
	return ""
}

// ljodparAvMatrise gjev sjølvljodparet for ein bolk.
//
// Veit me kjønet, er det norma som svarar. Merket er ei utsegn um kva
// *klassa* ordet høyrer til, og klassa er Aasens: slaar ein upp «sol»,
// skal merket segja i·e (Soli, Bøker), ikkje a·e etter ordbanken sitt
// statsnynorske «sola». Skilnaden millom deim er nett det verktøyet er
// til for aa syna, og eit merke som fylgde ordbanken vilde ha viska
// honom ut.
//
// Veit me ikkje kjønet, les me klassa ut or dei formerne me hev. Det er
// ringare, men det er noko: ei ordbok som gjev «huset» og «husi» hev sagt
// at ordet er inkjekjøn, um ho so aldri skreiv ordet.
func ljodparAvMatrise(m Matrise, kjoen string) Sjolvljodpar {
	// Formerne fyrst, normi etterpaa.
	//
	// Fyrr slo me upp i Aasens bord (§169) fyrst, og tok det svaret um
	// det fanst. Bordet veit kva endingi *skal* vera, men det veit ikkje
	// kva ordboki hev skrivi — og daa vart den bundne fleirtalsformi
	// staaande tom, av di bordet ikkje inneheld henne. Ordbøkerne ligg
	// her; me skal lesa deim, ikkje rekna oss fram til dei same
	// endingarne paa ny. Normi er reserven, for ord der formerne vantar.
	rad := func(namn string) []Rute {
		for _, r := range m.Radar {
			if r.Namn == namn {
				return r.Ruter
			}
		}
		return nil
	}
	ub, bu := rad("eintal ubunde"), rad("eintal bunde")
	fub, fbu := rad("fleirtal ubunde"), rad("fleirtal bunde")
	fyrst := func(v []Rute, i int) string {
		if i < len(v) {
			return strings.TrimSpace(strings.SplitN(v[i].Tekst, " · ", 2)[0])
		}
		return ""
	}
	// Jamføringsmaalet fyrst. Merket skal lesast av det maalet
	// samanlikningi er ankra i, ikkje av den spalta som tilfeldigvis
	// hev flest former: med landsmaalet som anker er «bok» eit sterkt
	// hokjønsord — «boki, bøker» — endaa statsnynorsken skriv «boka».
	var best, anker Sjolvljodpar
	for i := range m.Kolonnor {
		grunn := fyrst(ub, i)
		if grunn == "" {
			grunn = m.Kolonnor[i].Lemma
		}
		u := &Uppslag{Lemma: grunn, Kjoen: kjoen, Former: map[slot][]string{}}
		for s, v := range map[slot]string{
			eintUb: grunn, eintBu: fyrst(bu, i),
			fleirUb: fyrst(fub, i), fleirBu: fyrst(fbu, i),
		} {
			if v != "" {
				u.Former[s] = []string{v}
			}
		}
		p := sjolvljodparAv(u)
		if p.Tom() {
			continue
		}
		if m.Jamfor != "" && m.Kolonnor[i].Maal == m.Jamfor && anker.Tom() {
			anker = p
		}
		// Reserven lyt vera same maalet. «hatt» hev ingi form hjaa
		// Aasen, og den fullaste spalta var daa den islandske: det stod
		// «-inn, -ar, hattarnir» yver eit norskt ord. Ei ending fraa eit
		// anna maal er ikkje ei ending i dette.
		if sameMaal(m.Jamfor, m.Kolonnor[i].Maal) && fyllnad(p) > fyllnad(best) {
			best = p
		}
	}
	// Ankerspalta hev ikkje alltid heile rekkja — Aasen fører «Boki» men
	// ikkje fleirtalet. Daa fyller me ut av Aasens eige bord (§169) for
	// det kjønet, og *ikkje* av ei anna spalta: ei ending fraa
	// statsnynorsken i landsmaalslina er ikkje landsmaal.
	if !anker.Tom() {
		// Bunde fleirtal er ikkje ein del av Aasens firdeling, og
		// ankerspalta hev det sjeldan. Det kann difor koma fraa ei onnor
		// spalta i same maalet — det er ei ordbok som hev sagt det, og
		// ikkje me som hev rekna det ut.
		if anker.BundeFleirtalEnding == "" && anker.BundeFleirtal == "" {
			anker.BundeFleirtalEnding = best.BundeFleirtalEnding
			anker.BundeFleirtal = best.BundeFleirtal
		}
		if anker.FleirtalEnding == "" || anker.EintalEnding == "" {
			norm := normLjodpar(kjoen, normlemma(m))
			if anker.EintalEnding == "" {
				anker.Eintal, anker.EintalEnding = norm.Eintal, norm.EintalEnding
			}
			if anker.FleirtalEnding == "" {
				anker.Fleirtal, anker.FleirtalEnding = norm.Fleirtal, norm.FleirtalEnding
			}
		}
		return anker
	}
	if !best.Tom() {
		return best
	}
	if kjoen != "" {
		return normLjodpar(kjoen, normlemma(m))
	}
	return Sjolvljodpar{}
}

// maalfamilie samlar normerne som er same maalet. Landsmaal, nynorsk,
// bokmaal og riksmaal er fire normer yver *eitt* maal — dei skil seg i
// bøygning, ikkje i kva maal dei er — og ei form fraa den eine er
// framleis norsk. Svensk er det ikkje.
var maalfamilie = map[string]string{
	"Aasen": "norsk", "landsmål": "norsk", "nynorsk": "norsk",
	"bokmål": "norsk", "NAOB": "norsk", "riksmål": "norsk",
}

func sameMaal(a, b string) bool {
	if a == "" {
		return true
	}
	fa, fb := maalfamilie[a], maalfamilie[b]
	if fa == "" {
		fa = a
	}
	if fb == "" {
		fb = b
	}
	return fa == fb
}

// fyllnad tel kor mange slottar paret hev fyllt.
//
// Me tek den fullaste lesingi og ikkje den fyrste. Spaltone hava ikkje
// like mange former: landsmaalsspalta kann ha den bundne eintalsformi og
// ingi fleirtalsform, og daa stod mynsteret att som eit halvt svar —
// «eint. bu. -i» og ingen ting meir — endaa spalta attmed hadde heile
// rekkja.
func fyllnad(p Sjolvljodpar) int {
	n := 0
	for _, v := range []string{p.EintalEnding, p.FleirtalEnding,
		p.BundeFleirtalEnding + p.BundeFleirtal} {
		if v != "" {
			n++
		}
	}
	return n
}

// klasseteikn er teiknet for dei ordklassone som ikkje hev kjøn.
// Kjønsteikni er astronomiske (♂ ♀ ⚲ ⚥); desse er ikkje det, av di dei
// ikkje er kjøn, og skal ikkje sjaa ut som um dei var.
var klasseteikn = map[string]string{
	"gjerningord": "◆", // det som hender
	"kjenneord":   "◇", // det som skildrar
	"bindeord":    "&", // det som bind
	"framsetjing": "·", // det som stend fyre
	"maatesord":   "»", // det som segjer korleis
	"biord":       "»", // det same, med Aasen sitt namn
	"stadord":     "◊", // det som stend i staden for
	"utropsord":   "!",
	"talord":      "#",
}

// klassemerkeFor gjev teiknet for ei ordklassa. Ei klassa me ikkje hev
// eit teikn til fær ein prikk: bobla skal staa der like fullt, av di ei
// tom plass der merket skulde vori les seg som um me ikkje veit kva
// ordklassa det er — og det veit me.
func klassemerkeFor(namn string) string {
	if t, ja := klasseteikn[namn]; ja {
		return t
	}
	return "•"
}

// klassenamn tek kjønet av ein bolknykel: «namnord · hokjøn» → «namnord».
func klassenamn(k string) string {
	namn, _, _ := strings.Cut(k, " · ")
	return namn
}

// Kjoensmerke gjev merket for det eine ordet tavla handlar um.
//
// Bolken kann bera fleire ord: ISLEX bind «hus» og «gard» i hop av di
// dei svarar til same islandske ordet, og daa stod merket til det
// fyrste yver baae — «hus» fekk «gardane» som bunden fleirtalsform.
// Merket høyrer til tavla, ikkje til bolken.
func (m Matrise) Kjoensmerke() *Kjoensmerke {
	// Kjøn høyrer namnordi til. Eit kjenneord *hev* ikkje kjøn — det
	// samsvarar med kjønet aat det ordet det skildrar, og «slemt» er
	// inkjekjønsformi av «slem», ikkje eit inkjekjønsord. Kjeldorne
	// fører like fullt eit kjøn paa den formi, og las me det, svara
	// merket ⚲ paa eit anna spursmaal enn det som vart stelt: kva slag
	// ord er dette.
	//
	// Difor spyr me ordklassa fyrst og kjønet berre naar ho er namnord.
	// Eit gjerningord hev ikkje kjøn, men det hev ei ordklassa, og ho
	// er like mykje svaret paa kvifor ordet bøyer seg som det gjer.
	if namn := klassenamn(m.Klasse); namn != "" && namn != "namnord" {
		return &Kjoensmerke{Kjoen: namn, Form: klassemerkeFor(namn)}
	}
	kjoen := kjoenAvMatrise(&m)
	if kjoen == "" {
		return nil
	}
	merke, ja := merkeFor(kjoen)
	if !ja {
		return nil
	}
	merke.Ljodpar = ljodparAvMatrise(m, kjoen)
	if tonelagSkil(kjoen) && len(m.Kolonnor) > 0 {
		if t, ja := tonelagAv(m.Kolonnor[0].Lemma); ja {
			merke.Tone = &t
		}
	}
	return &merke
}

// Ordklassa er bolknamnet utan kjønet — det stend i merket.
func (b Klassebolk) Ordklassa() string {
	namn, _, _ := strings.Cut(b.Klassa, " · ")
	return namn
}

// Tidslinje gjev sitati i bolken ordna etter aarstal, eldst fyrst. Dei
// udaterte stend sist — dei kann ikkje plasserast, men dei er like fullt
// bruksdøme.
func (b Klassebolk) Tidslinje() []Sitat {
	ut := append([]Sitat(nil), b.Sitat...)
	sort.SliceStable(ut, func(i, j int) bool {
		ai, aj := ut[i].Aar, ut[j].Aar
		if (ai == "") != (aj == "") {
			return aj == ""
		}
		return ai < aj
	})
	return ut
}

// Tom segjer at bolken ikkje hev noko aa syna.
//
// Ein bolk kann sitja att tom naar spaltone hans er sila burt — ISLEX
// og Wiktionary hava ikkje eigi spalta i tydingsnettet lenger, og ei
// matrisa som berre hadde deim vert ei tom eska med ei yverskrift yver.
// Slikt skal ikkje teiknast.
func (b Klassebolk) Tom() bool {
	for _, e := range b.Upphav {
		if !e.Tom() {
			return false
		}
	}
	// Bøygning aaleine held ikkje. Tavla i dokka vert henta or det
	// kortet ein hev valt, og eit knippe utan kort kann ingen velja —
	// so bøygningi der er ikkje til aa naa. Bolken vilde stade att som
	// ei yverskrift med tomrom under.
	for _, m := range b.Matriser {
		if m.Tydingsnett() != nil {
			return false
		}
	}
	return true
}

// byggKlassebolkar samlar upphav og matrisor under kvar si ordklassa.
func byggKlassebolkar(upphav []Etymologi, matriser []Matrise, sitat []Sitat, jamningar []Jamning) []Klassebolk {
	var orden []string
	sedd := map[string]bool{}
	leggTil := func(k string) {
		if !sedd[k] {
			sedd[k], orden = true, append(orden, k)
		}
	}
	for _, m := range matriser {
		leggTil(m.Klasse)
	}
	// Ein etymologi lagar ikkje bolk aaleine. Finst det ingi tyding og
	// ingi bøygning i klassa, er det ikkje ein bolk — det er ei rot som
	// høyrer til ein annan bolk.
	for _, e := range upphav {
		if sedd[e.Klassa] {
			continue
		}
		if hovudklassa(e.Klassa) == e.Klassa && !harHovudklassa(sedd, e.Klassa) {
			leggTil(e.Klassa)
		}
	}

	// Er det berre éi ordklassa, hev etymologien ikkje fenge namn — daa
	// høyrer han til den einaste bolken som finst.
	if len(upphav) == 1 && upphav[0].Klassa == "" && len(orden) > 0 {
		if orden[0] == "" && len(orden) > 1 {
			orden = orden[1:]
		}
		upphav[0].Klassa = orden[0]
	}

	teki := make([]bool, len(upphav))
	var ut []Klassebolk
	for _, k := range orden {
		if k == "" {
			continue
		}
		b := Klassebolk{Klassa: k}
		for i := range matriser {
			if matriser[i].Klasse == k {
				b.Matriser = append(b.Matriser, &matriser[i])
			}
		}
		// Kvar etymologi høyrer til éin bolk og berre éin: helst den
		// som ber same nykelen, elles den som ber ordklassa hans. Elles
		// stod hokjøns-roti baade i «namnord» og i «namnord · hokjøn».
		for i, e := range upphav {
			if teki[i] {
				continue
			}
			if e.Klassa == k {
				b.Upphav, teki[i] = append(b.Upphav, e), true
			}
		}
		for i, e := range upphav {
			if !teki[i] && hovudklassa(e.Klassa) == k {
				b.Upphav, teki[i] = append(b.Upphav, e), true
			}
		}
		ut = append(ut, b)
	}

	// Tome bolkar ut — men ikkje den siste. Er alt tomt, hev ordet
	// berre bøygning og ingi tyding, og daa er bøygningi det me hev.
	var med []Klassebolk
	for _, b := range ut {
		if !b.Tom() {
			med = append(med, b)
		}
	}
	if len(med) > 0 {
		ut = med
	}

	// Sitati fylgja ordklassa si. Dei som ikkje veit kva klassa dei høyra
	// til — og det er dei fleste, av di faa kjeldor segja det — stend i
	// den fyrste bolken heller enn aa verta gjentekne i kvar.
	for _, j := range jamningar {
		lagt := false
		for i := range ut {
			if ut[i].Klassa == j.Klassa {
				ut[i].Jamningar, lagt = append(ut[i].Jamningar, j), true
				break
			}
		}
		if !lagt && len(ut) > 0 {
			ut[0].Jamningar = append(ut[0].Jamningar, j)
		}
	}

	for _, c := range sitat {
		lagt := false
		for i := range ut {
			if ut[i].Klassa == c.Klassa {
				ut[i].Sitat, lagt = append(ut[i].Sitat, c), true
				break
			}
		}
		if !lagt && len(ut) > 0 {
			ut[0].Sitat = append(ut[0].Sitat, c)
		}
	}

	// Jamningarne inn i same tabellen som bøygningi, so maali stend i
	// same spaltone.
	for i := range ut {
		sameinJamningar(ut[i].Matrise(), ut[i].Jamningar)
	}
	return ut
}

// Framheva gjev sitatet som skal standa stort yver uppslaget.
func (s sidedata) Framheva() *Sitat {
	if c, ja := veljSitat(s.Sitat); ja {
		return &c
	}
	return nil
}

// SitatEtterMaal grupperer sitati, so malen slepp aa telja sjølv.
func (s sidedata) SitatEtterMaal() []sitatbolk {
	var ut []sitatbolk
	for _, c := range s.Sitat {
		if len(ut) == 0 || ut[len(ut)-1].Maal != c.Maal {
			ut = append(ut, sitatbolk{Maal: c.Maal})
		}
		ut[len(ut)-1].Sitat = append(ut[len(ut)-1].Sitat, c)
	}
	return ut
}

type sitatbolk struct {
	Maal  string
	Sitat []Sitat
}

// Funne segjer um noko som helst vart funne — daa slepp malen aa telja
// sjølv.
func (s sidedata) Funne() bool {
	for _, v := range s.Svar {
		if len(v.Bolkar) > 0 {
			return true
		}
	}
	return false
}

// hovudklassa tek kjønet av ein bolknykel: «namnord · inkjekjøn» vert
// «namnord». Upphavet er delt etter kjøn, bolkane er det ikkje.
func hovudklassa(k string) string {
	if i := strings.Index(k, " · "); i > 0 {
		return k[:i]
	}
	return k
}

// harHovudklassa segjer um det alt finst ein bolk med same ordklassa.
func harHovudklassa(sedd map[string]bool, k string) bool {
	for s := range sedd {
		if hovudklassa(s) == hovudklassa(k) {
			return true
		}
	}
	return false
}
