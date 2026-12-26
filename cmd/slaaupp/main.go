// slaaupp slær eit ord upp i alle ordbøkerne me hava, i eitt einaste kall.
//
// Fire kjeldor vert spurde samstundes:
//
//	aasen       Norsk Ordbog 1873, tolka  (lokalt, verktoy/tolkaasen)
//	ordbank     Norsk ordbank (nn)        (lokalt, or oslo-bergen-tagger)
//	ordbokapi   Nynorskordboka, Bokmaalsordboka, NorskOrdbok  (nett)
//	maallekken  Dataordlista m.fl. paa ivaraasen.no           (nett)
//	islex       ISLEX, jamningar i alle dei nordiske maali    (nett)
//
// Bruk:
//
//	slaaupp tilfang
//	slaaupp -berre aasen,ordbank tilfang
//	slaaupp -utan-nett greida
//	slaaupp -json tilfang
//
// Ei kjelda som ikkje finst eller ikkje svarar stoggar ikkje dei hine — ho
// melder frå um seg sjølv og dei andre gjeva svar som fyrr.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// Bolk er eitt uppslag innanfor ei kjelda: ei yverskrift og linorne under.
type Bolk struct {
	Yverskrift string   `json:"yverskrift"`
	Linor      []string `json:"linor,omitempty"`
}

// Svar er alt ei einskild kjelda hev å segja um ordet.
type Svar struct {
	Kjelde  string `json:"kjelde"`
	Tittel  string `json:"tittel"`
	Bolkar  []Bolk `json:"bolkar,omitempty"`
	Merknad string `json:"merknad,omitempty"` // t.d. «ikkje funne», med framlegg
	Feil    string `json:"feil,omitempty"`

	// Grunnformer er dei lemmai kjelda løyste ordet attende til. Dei vert
	// ikkje skrivne ut for seg, men lånte til dei kjeldorne som kom tome
	// att — sjaa andreUmgangen.
	Grunnformer []string `json:"grunnformer,omitempty"`

	// Uppslag er dei strukturerte fakta kjelda kann leggja inn i
	// samanlikningsmatrisa. Sjaa matrise.go.
	Uppslag []Uppslag `json:"uppslag,omitempty"`

	// Norroentformer er dei norrøne formerne kjelda kjenner. Aasen skriv
	// deim i etymon-feltet sitt, og dei er nykelen til norrønt-kolonna:
	// slær ein upp «hus», stend ordet under «hús» hjaa Wiktionary.
	Norroentformer []string `json:"norroent,omitempty"`

	// Jamningar er dei nordiske sidestykki ISLEX kjenner. Dei er ordna
	// etter ordklassa og ikkje etter kjelda, og difor kann sida setja
	// deim inn i bolken dei høyra til. Sjaa islex.go.
	Jamningar []Jamning `json:"jamningar,omitempty"`

	// Lenkja er adressa til artikkelen hjaa kjelda sjølv. Verktøyet er
	// ein lesar: ein skal alltid kunna gaa dit og sjaa etter sjølv.
	Lenkja string `json:"lenkja,omitempty"`

	// Millisekund er kor lenge kjelda brukte. Utan det er eit tregt
	// uppslag berre tregt, og ein veit ikkje kven som held dei hine att.
	Millisekund int64 `json:"millisekund,omitempty"`
}

// kjelde bind namnet paa ei ordbok til soknaden hennar.
type kjelde struct {
	namn   string
	tittel string
	nett   bool
	// kviler segjer at kjelda ikkje vert spurd med det fyrste. Ho er
	// ikkje teki burt — ho stend i lista og kann kallast fram med
	// `-berre <namn>` — men ho er ikkje med i eit vanlegt uppslag.
	kviler string // grunnen, tom naar kjelda er i bruk
	sok    func(context.Context, string) (Svar, error)
}

// kjeldor stend i den rekkjefylgdi dei skal skrivast ut i: fyrst norskt —
// Aasen som domar, so formsamlingi, so dei moderne ordbøkerne og Mållekken
// — og sidan grannemaali, som er jamføring og ikkje fasit.
var kjeldor = []kjelde{
	{namn: "aasen", tittel: "Norsk Ordbog 1873", nett: false, sok: sokAasen},
	{namn: "ordbank", tittel: "Norsk ordbank (nn)", nett: false, sok: sokOrdbank},
	{namn: "ordbokapi", tittel: "ordbokapi.org", nett: true, sok: sokOrdbokapi},
	{namn: "naob", tittel: "NAOB", nett: true, sok: sokNaob},
	{namn: "maallekken", tittel: "Mållekken", nett: true, sok: sokMaallekken},
	// Nasjonalbiblioteket gjev sitat frå 400 bøker, men dei er ikkje
	// utvalde av nokon — det er det korpuset gjev, og eit tilfeldigt
	// bruksdøme er ikkje det same som eit sitat ein hev valt. Kvilar til
	// me hev ei sikting. `slaaupp -berre nb <ord>` naar du vil ha deim.
	{namn: "nb", tittel: "Nasjonalbiblioteket", nett: true,
		kviler: "kvilar — sitati er ikkje utvalde; kall deim fram med -berre nb",
		sok:    sokNb},
	{namn: "wikiquote", tittel: "Wikiquote", nett: true, sok: sokWikiquote},
	{namn: "svenska", tittel: "Svenska Akademien", nett: true, sok: sokSvenska},
	{namn: "dansk", tittel: "Danske ordbøker", nett: false, sok: sokDansk},
	{namn: "islex", tittel: "ISLEX — nordisk jamning", nett: true, sok: sokIslex},
	// Sprotin er den einaste kjelda som gjev føroysk som eit *maal* og
	// ikkje som ei jamning: heile kasusparadigmet, nummererte tydingar
	// og bruksdøme. ISLEX gav oss ordet; Sprotin gjev oss artikkelen.
	{namn: "sprotin", tittel: "Føroysk orðabók (Sprotin)", nett: true, sok: sokSprotin},
	{namn: "wiktionary", tittel: "Wiktionary", nett: true, sok: sokWiktionary},
}

func main() {
	berre := flag.String("berre", "", "berre desse kjeldorne, skilde med komma — sjaa lista nedanfor")
	utanNett := flag.Bool("utan-nett", false, "hopp yver kjeldor som krev nettsamband")
	somJSON := flag.Bool("json", false, "skriv svaret som JSON i staden for lesande tekst")
	berreFormer := flag.Bool("former", false, "skriv berre samanlikningsmatrisa")
	berreUpphav := flag.Bool("upphav", false, "skriv berre etymologien, med det norrøne ordet øvst")
	berreSitat := flag.Bool("sitat", false, "skriv berre sitati, ordna etter maal og aarstal")
	tenar := flag.String("tenar", "", "køyr som vevtenar paa denne adressa, t.d. :8080")
	var kortTenar tenarAdresse
	flag.Var(&kortTenar, "t", "køyr som vevtenar paa "+standardTenar+"; «-t=:9000» vel ein annan port")
	ddoMot := flag.String("ddo-mottak", "", "tak imot DDO-sidor fraa nettlesaren paa denne adressa, t.d. :8123")
	jamfor := flag.String("jamfor", "Aasen", "kva maal samanlikningi er ankra i — spaltor med anna upphav vert merkte")
	tid := flag.Duration("tid", 20*time.Second, "tidsgrense for nettkjeldorne")
	flag.Usage = bruk
	flag.Parse()

	if *ddoMot != "" {
		if err := ddoMottak(*ddoMot); err != nil {
			fmt.Fprintln(os.Stderr, "slaaupp:", err)
			os.Exit(1)
		}
		return
	}

	// -t er stuttforma. Segjer ein baae, raar den lange, av di han er
	// den som ber ei uttrykkjeleg adressa.
	adresse := string(kortTenar)
	if *tenar != "" {
		adresse = *tenar
	}
	if adresse != "" {
		if err := køyrTenar(adresse, *tid); err != nil {
			fmt.Fprintln(os.Stderr, "slaaupp:", err)
			os.Exit(1)
		}
		return
	}

	ord := strings.TrimSpace(strings.Join(flag.Args(), " "))
	if ord == "" {
		bruk()
		os.Exit(2)
	}

	valde, err := veljKjeldor(*berre, *utanNett)
	if err != nil {
		fmt.Fprintln(os.Stderr, "slaaupp:", err)
		os.Exit(2)
	}

	ctx, stogg := context.WithTimeout(context.Background(), *tid)
	defer stogg()

	byrja := time.Now()
	// ISLEX fyrst. Uppslaget er lokalt og kostar ei binærsøking i ei
	// sortert indeksfil, so det kann gjerast fyre nokon spyr nettet — og
	// daa veit me kva *ord* me held paa med, ikkje berre kva streng.
	knippen, _ := finnKnippe(ord, *jamfor)
	svar := spyrAlle(ctx, valde, ord)
	fyrste := time.Since(byrja)
	andreUmgangen(ctx, valde, svar, ord)
	knippeUmgangen(ctx, valde, svar, ord, knippen)
	norroentUmgangen(ctx, valde, svar, ord)
	heile := time.Since(byrja)

	tabell := formTabell(ord, *jamfor, sankaUppslag(svar), knippen)

	switch {
	case *somJSON:
		skrivJSON(ord, svar)
	case *berreFormer:
		skrivBerreTabell(ord, tabell)
	case *berreSitat:
		skrivSitat(ord, sankaSitat(svar))
	case *berreUpphav:
		skrivUpphav(ord, byggEtymologiar(ctx, ord, svar))
	default:
		skrivTekst(ord, svar, tabell, sankaSitat(svar))
		// Kor lang tid det tok, og kva som tok henne. Ei sida som berre
		// stend og ventar fortel ingen ting; tvo tal fortel alt.
		fmt.Printf("  %s\n\n", dim(fmt.Sprintf(
			"%d ms i alt — %d ms paa fyrste umgangen, %d ms paa andre uppslagi",
			heile.Milliseconds(), fyrste.Milliseconds(),
			(heile-fyrste).Milliseconds())))
	}

	// Utgangskoden segjer um ordet vart funne nokon stad i det heile, so
	// verktøyet kann nyttast i eit skalprogram: `slaaupp -utan-nett x || …`
	for _, s := range svar {
		if len(s.Bolkar) > 0 {
			return
		}
	}
	os.Exit(1)
}

// spyrAlle spør kjeldorne samstundes. Ei kjelda som ryk melder frå um seg
// sjølv i Feil-feltet; ho stoggar ikkje dei hine.
func spyrAlle(ctx context.Context, valde []kjelde, ord string) []Svar {
	return spyrAlleMed(ctx, valde, ord, nil)
}

// spyrAlleMed er det same, men melder frå kvar gong ei kjelda er ferdig.
// Vevsida nyttar det til aa syna kva ho ventar paa, i staden for ein
// spinnar som ikkje segjer noko.
func spyrAlleMed(ctx context.Context, valde []kjelde, ord string, naar func(Svar)) []Svar {
	svar := make([]Svar, len(valde))
	var vent sync.WaitGroup
	for i, k := range valde {
		vent.Add(1)
		go func(i int, k kjelde) {
			defer vent.Done()
			byrja := time.Now()
			s, err := k.sok(ctx, ord)
			s.Millisekund = time.Since(byrja).Milliseconds()
			s.Kjelde, s.Tittel = k.namn, k.tittel
			if s.Lenkja == "" {
				s.Lenkja = kjeldeLenkje(k.tittel, ord)
			}
			if err != nil {
				s.Feil = err.Error()
			}
			svar[i] = s
			if naar != nil {
				naar(s)
			}
		}(i, k)
	}
	vent.Wait()
	return svar
}

// grunnformMaks er kor mange grunnformer andre umgangen fær prøva. Fleire
// enn dette er sjeldan upplysande, og kvar av deim kostar eit nytt uppslag.
const grunnformMaks = 3

// andreUmgangen gjev dei kjeldorne som kom tome att ein ny sjanse.
//
// Slær ein upp «boki», finn ordbanken at grunnformi er «bok» — men Aasen,
// som berre kjenner uppslagsformerne sine, kjem tomhendt. Daa laaner me
// grunnformi or ordbanken og spyr Aasen ein gong til. Det er nett dette
// steget som gjer at ein slepp aa tenkja paa bøygning fyrr ein slær upp.
// kjeldemaal segjer kva maal ei kjelda skriv. Berre dei kjeldorne som
// hava eitt einaste maal stend her: ordbokapi og Wiktionary spenna yver
// fleire, og for deim er det ikkje eitt sidestykke aa slaa upp.
var kjeldemaal = map[string]string{
	"dansk":   "dansk",
	"svenska": "svensk",
	"sprotin": "føroysk",
}

// berOrdet segjer um ein ISLEX-artikkel ber det ordet me slo upp.
//
// ISLEX svarar med kvar artikkel der strengen dukkar upp i eit eller
// anna maal, og dei er ikkje alle um ordet vaart. «bok» gjev fire:
// «bók» (boki ein les), «beyki» og «beykitré» (treet) — og «ritning»,
// som ikkje ber ordet i det heile. Han kom med av di dansk «bog» stend
// som ei av umsetjingarne hans.
func berOrdet(j Jamning, ord string) bool {
	radir := append([]Jamningsrad{}, j.Maal...)
	for _, t := range j.Tydingar {
		radir = append(radir, t.Maal...)
	}
	// Ordet lyt standa *fyrst* i radi si. Stend det lenger ute, er
	// artikkelen ikkje um ordet vaart — han berre nemner det millom
	// fleire umsetjingar. «ritning» fører «skrift · bok · Bibelen» paa
	// nynorsk: «bok» er ei av tri maatar aa segja skrifti paa, og det
	// gjer ikkje artikkelen til ein artikkel um boki ein les. «bók»
	// fører «bok» fyrst, og det gjer han.
	for _, r := range radir {
		if len(r.Ord) == 0 {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(r.Ord[0]), ord) {
			return true
		}
	}
	return false
}

// jamningsformer samlar sidestykki ISLEX kjenner, ordna etter maal.
//
// Dette er den einaste staden me *veit* kva som er det same ordet paa
// tvers av maali — ISLEX heng jamningarne inni tydingane sine. «bok»
// gjev «bók → dansk bog» og «beyki → dansk bøg», og baae er rette: det
// eine er boki ein les, det andre treet.
//
// Berre dei artiklane som ber ordet tel med. Tok me jamningarne aat
// «ritning» med og, spurde me dei danske ordbøkerne um «skrift»,
// «skrifte» og «bibel» — umsetjingar av eit anna ord, ikkje andre
// skrivemaatar av vaart.
func jamningsformer(svar []Svar, ord string) map[string][]string {
	ut := map[string][]string{}
	sedd := map[string]bool{}
	leggTil := func(radir []Jamningsrad) {
		for _, r := range radir {
			for _, o := range r.Ord {
				o = strings.TrimSpace(o)
				if o == "" || strings.ContainsAny(o, " ·") {
					continue // fleirordssamband er ikkje uppslagsord
				}
				nykel := r.Namn + "\x00" + strings.ToLower(o)
				if sedd[nykel] {
					continue
				}
				sedd[nykel] = true
				ut[r.Namn] = append(ut[r.Namn], o)
			}
		}
	}
	for i := range svar {
		for _, j := range svar[i].Jamningar {
			if !berOrdet(j, ord) {
				continue
			}
			leggTil(j.Maal)
			for _, t := range j.Tydingar {
				leggTil(t.Maal)
			}
		}
	}
	return ut
}

func andreUmgangen(ctx context.Context, valde []kjelde, svar []Svar, ord string) {
	var grunn []string
	sedd := map[string]bool{strings.ToLower(ord): true}
	for _, s := range svar {
		for _, g := range s.Grunnformer {
			l := strings.ToLower(g)
			if g == "" || sedd[l] {
				continue
			}
			sedd[l] = true
			grunn = append(grunn, g)
		}
	}
	if len(grunn) > grunnformMaks {
		grunn = grunn[:grunnformMaks]
	}
	jamning := jamningsformer(svar, ord)
	if len(grunn) == 0 && len(jamning) == 0 {
		return
	}

	var vent sync.WaitGroup
	for i := range valde {
		if len(svar[i].Bolkar) > 0 || svar[i].Feil != "" {
			continue
		}
		// Kjelda skriv eitt maal, og ordet kann heita noko anna der.
		// «bok» finst ikkje i dei danske ordbøkerne, men «bog» gjer
		// det, og det er den artikkelen ein er ute etter. Grunnformi
		// aaleine hjelper ikkje: ho er *vaar* skrivemaate.
		freistar := grunn
		if m := kjeldemaal[valde[i].namn]; m != "" {
			for _, f := range jamning[m] {
				if !sedd[strings.ToLower(f)] {
					freistar = append(freistar, f)
				}
			}
		}
		if len(freistar) == 0 {
			continue
		}
		vent.Add(1)
		go func(i int, freistar []string) {
			defer vent.Done()
			for _, g := range freistar {
				nytt, err := valde[i].sok(ctx, g)
				if err != nil || len(nytt.Bolkar) == 0 {
					continue
				}
				for _, b := range nytt.Bolkar {
					b.Yverskrift = dim("← "+g+":  ") + b.Yverskrift
					svar[i].Bolkar = append(svar[i].Bolkar, b)
				}
				// Uppslagi vart kasta her. Daa fekk lesaren
				// grunnformi i teksten, men kolonna i matrisa
				// stod tom — det var *ho* han slo upp for.
				svar[i].Uppslag = append(svar[i].Uppslag, nytt.Uppslag...)
				svar[i].Merknad = ""
			}
		}(i, freistar)
	}
	vent.Wait()
}

// sankaUppslag samlar alle uppslagi frå alle kjeldorne i éi liste.
func sankaUppslag(svar []Svar) []Uppslag {
	var ut []Uppslag
	for i := range svar {
		ut = append(ut, svar[i].Uppslag...)
	}
	return ut
}

// norroentUmgangen hentar norrønt-kolonna under den norrøne skrivemaaten.
//
// Slær ein upp «hus», finn Wiktionary inkje norrønt — det norrøne ordet
// heiter «hús», med aksent. Aasen veit kva forma er; ho stend i etymon-
// feltet hans. Me laaner henne difor og spyr Wiktionary ein gong til,
// men tek berre dei norrøne og islandske uppslagi med attende.
func norroentUmgangen(ctx context.Context, valde []kjelde, svar []Svar, ord string) {
	// Finst kolonna alt, er det inkje aa gjera.
	for i := range svar {
		for _, u := range svar[i].Uppslag {
			if u.Maal == "norrønt" && len(u.Former) > 0 {
				return
			}
		}
	}

	var kandidatar []string
	sedd := map[string]bool{strings.ToLower(ord): true}
	for i := range svar {
		for _, f := range svar[i].Norroentformer {
			l := strings.ToLower(f)
			if f == "" || sedd[l] {
				continue
			}
			sedd[l] = true
			kandidatar = append(kandidatar, f)
		}
	}
	if len(kandidatar) == 0 {
		return
	}

	for i := range valde {
		if valde[i].namn != "wiktionary" {
			continue
		}
		for _, k := range kandidatar[:min(len(kandidatar), 2)] {
			nytt, err := valde[i].sok(ctx, k)
			if err != nil {
				continue
			}
			for _, u := range nytt.Uppslag {
				if u.Maal == "norrønt" || u.Maal == "islandsk" {
					svar[i].Uppslag = append(svar[i].Uppslag, u)
				}
			}
		}
		return
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func bruk() {
	fmt.Fprintf(os.Stderr, `slaaupp — slær eit ord upp i alle ordbøkerne paa ein gong.

Bruk:
  slaaupp [flagg] <ord>

Kjeldor:
  aasen       Norsk Ordbog 1873, tolka (lokalt)
  ordbank     Norsk ordbank, nynorsk fullformliste (lokalt)
  ordbokapi   Nynorskordboka, Bokmaalsordboka, NorskOrdbok (nett)
  naob        Det Norske Akademis ordbok (nett, bufra)
  maallekken  Dataordlista, Uppnorskingsordlista, Norskdansk-lista (nett)
  nb          nynorske sitat or Nasjonalbiblioteket (nett, bufra) — KVILAR
  wikiquote   kjende sitat paa nn, no, da, sv, is (nett, bufra)
  svenska     SAOL og Svensk ordbok, med bruksdøme (nett)
  dansk       Den Danske Ordbog og ODS, uppslagsord og former (lokalt)
  islex       ISLEX, jamningar i alle dei nordiske maali (nett, bufra)
  wiktionary  nordiske og germanske maal, med bruksdøme (nett)

  Ei kjelda som KVILAR er ikkje med i eit vanlegt uppslag. Ho stend her,
  og -berre <namn> kallar henne fram.

Flagg:
`)
	flag.PrintDefaults()
	fmt.Fprintf(os.Stderr, `
Umgjevnadsvariablar:
  SLAAUPP_AASEN     stig til aasen-tolka.ndjson
  SLAAUPP_ORDBANK   stig til fullform_nn.txt.xz
  SLAAUPP_TENAR     adressa «-t» tek naar han stend aaleine (standard :8073)

Døme:
  slaaupp tilfang
  slaaupp -berre aasen greida
  slaaupp -utan-nett -json ordbok
  slaaupp -former bok
  slaaupp -t
  slaaupp -t=:9000
  slaaupp -tenar :8080
`)
}

// veljKjeldor tolkar -berre og -utan-nett til den lista soknaden skal køyra.
func veljKjeldor(berre string, utanNett bool) ([]kjelde, error) {
	ynskte := map[string]bool{}
	if berre != "" {
		for _, n := range strings.Split(berre, ",") {
			n = strings.TrimSpace(n)
			if n == "" {
				continue
			}
			kjend := false
			for _, k := range kjeldor {
				if k.namn == n {
					kjend = true
					break
				}
			}
			if !kjend {
				return nil, fmt.Errorf("ukjend kjelda %q", n)
			}
			ynskte[n] = true
		}
	}

	var ut []kjelde
	for _, k := range kjeldor {
		if len(ynskte) > 0 && !ynskte[k.namn] {
			continue
		}
		// Ei kvilande kjelda er berre med naar ho vert nemnd med namn.
		if k.kviler != "" && !ynskte[k.namn] {
			continue
		}
		if utanNett && k.nett {
			continue
		}
		ut = append(ut, k)
	}
	if len(ut) == 0 {
		return nil, fmt.Errorf("ingi kjelda att å spyrja")
	}
	return ut, nil
}

// ---- utskrift ----

// tty segjer um me skriv til ein skjerm; berre daa nyttar me fargar.
var tty = func() bool {
	fi, err := os.Stdout.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}()

func farga(kode, s string) string {
	if !tty {
		return s
	}
	return "\x1b[" + kode + "m" + s + "\x1b[0m"
}

func feit(s string) string  { return farga("1", s) }
func dim(s string) string   { return farga("2", s) }
func gronn(s string) string { return farga("32", s) }
func raud(s string) string  { return farga("31", s) }

// skrivBerreTabell er `-former`: samanlikningi aaleine, inkje anna.
func skrivBerreTabell(ord string, tabell []string) {
	fmt.Println()
	fmt.Println("  " + feit(ord))
	fmt.Println()
	if len(tabell) == 0 {
		fmt.Println("  " + dim("ingi form aa samanlikna — trengst minst tvo maal"))
		fmt.Println()
		return
	}
	for _, l := range tabell {
		fmt.Println(strings.TrimRight("  "+l, " "))
	}
	fmt.Println()
}

func skrivTekst(ord string, svar []Svar, tabell []string, sitat []Sitat) {
	fmt.Println()
	fmt.Println("  " + feit(ord))

	if s, ja := veljSitat(sitat); ja {
		skrivStortSitat(s)
	}

	// Tabellen stend fyrst: det er han ein er ute etter naar ein vil sjaa
	// kva formerne gjera paa tvers av maali.
	if len(tabell) > 0 {
		fmt.Println()
		for _, l := range tabell {
			fmt.Println(strings.TrimRight("  "+l, " "))
		}
	}

	for _, s := range svar {
		fmt.Println()
		merke := gronn("●")
		switch {
		case s.Feil != "":
			merke = raud("●")
		case len(s.Bolkar) == 0:
			merke = dim("○")
		}
		tid := ""
		if s.Millisekund >= 100 {
			tid = "  " + dim(fmt.Sprintf("%d ms", s.Millisekund))
		}
		fmt.Printf("  %s %s%s\n", merke, feit(s.Tittel), tid)
		if s.Lenkja != "" {
			fmt.Println("      " + dim(s.Lenkja))
		}

		switch {
		case s.Feil != "":
			fmt.Println("      " + raud(s.Feil))
		case len(s.Bolkar) == 0:
			m := s.Merknad
			if m == "" {
				m = "ikkje funne"
			}
			for _, l := range strings.Split(m, "\n") {
				fmt.Println("      " + dim(l))
			}
		default:
			for _, b := range s.Bolkar {
				fmt.Println("      " + feit(b.Yverskrift))
				for _, l := range b.Linor {
					fmt.Println("        " + l)
				}
			}
		}
	}
	fmt.Println()
}

// skrivSitat er `-sitat`: alle sitati, ordna etter maal og so etter aar.
func skrivSitat(ord string, sitat []Sitat) {
	fmt.Println()
	fmt.Println("  " + feit(ord))
	if s, ja := veljSitat(sitat); ja {
		skrivStortSitat(s)
	}
	if len(sitat) == 0 {
		fmt.Println()
		fmt.Println("  " + dim("ingi sitat i nokor kjelda"))
		fmt.Println()
		return
	}
	sisteMaal := ""
	for _, s := range sitat {
		if s.Maal != sisteMaal {
			fmt.Println()
			fmt.Println("  " + feit(s.Maal))
			sisteMaal = s.Maal
		}
		aar := s.Aar
		if aar == "" {
			aar = "—"
		}
		kjelda := s.Forfattar
		if s.Verk != "" {
			if kjelda != "" {
				kjelda += ", "
			}
			kjelda += s.Verk
		}
		fmt.Printf("    %s  %s%s%s\n", dim(fmt.Sprintf("%-5s", aar)),
			dim("«"), avkort(s.Tekst, 96), dim("»"))
		if kjelda != "" {
			fmt.Printf("           %s\n", dim(avkort(kjelda, 90)))
		}
	}
	fmt.Println()
}

// skrivUpphav er `-upphav`: det norrøne ordet stort, med kasusbøygningi
// si, og maali under som vegar dit.
func skrivUpphav(ord string, alle []Etymologi) {
	if len(alle) == 0 {
		alle = []Etymologi{{Ord: ord}}
	}
	for _, e := range alle {
		if e.Klassa != "" {
			fmt.Println()
			fmt.Println("  " + dim("── "+e.Klassa+" "+strings.Repeat("─", max(0, 40-len(e.Klassa)))))
		}
		skrivEinEtymologi(e)
	}
}

func skrivEinEtymologi(e Etymologi) {
	fmt.Println()
	if e.Tom() {
		fmt.Println("  " + feit(e.Ord))
		fmt.Println()
		fmt.Println("  " + dim("ingi kjelda segjer noko um upphavet"))
		fmt.Println()
		return
	}

	if !e.Rot.Tom() {
		skrivRotkjeda(e.Rot)
		fmt.Println()
	} else {
		fmt.Println("  " + feit(e.Ord))
		fmt.Println("  " + dim("ingi kjelda peikar paa eit kjeldeord"))
		fmt.Println()
	}

	// Maali under, med ei pil for dei som peika paa det norrøne ordet.
	breidd := 0
	for _, l := range e.Linor {
		if n := utf8.RuneCountInString(maalmerke(l)); n > breidd {
			breidd = n
		}
	}
	wikt := false
	for _, l := range e.Linor {
		pil := dim("·")
		if l.TilRoti {
			pil = gronn("↑")
		}
		if l.Kjelda == "Wiktionary" {
			wikt = true
		}
		namn := maalmerke(l)
		fmt.Printf("  %s %s%s  %s\n", pil,
			dim(namn), strings.Repeat(" ", breidd-utf8.RuneCountInString(namn)),
			avkort(l.Tekst, max(30, skjermBreidd()-breidd-8)))
	}
	if wikt || e.Rot.harWiktionary() {
		fmt.Println()
		fmt.Println("  " + dim("⌁ = Wiktionary, ikkje ordboki sjølv — lausaste kjelda me hava"))
	}
	fmt.Println()
}

// maalmerke er namnet paa maalet i upphavslista, med ei stjerna for dei
// utsegni som eigenleg kjem frå Wiktionary og ikkje frå ordboki.
func maalmerke(l Upphavslina) string {
	if l.Kjelda == "Wiktionary" {
		return l.Maal + " ⌁"
	}
	return l.Maal
}

// skrivRotkjeda teiknar soga vassrett: den eldste til venstre, rotordet
// til høgre, alle paa same grunnlina.
//
// Fyrr laag kassarne inni kvarandre, ein pr. lina, og daa vart rotordet —
// det ein er ute etter — skuva tri liner ned av forfedrarne sine. Soga
// gjeng ikkje nedetter; ho gjeng utetter. Tvo liner held: maalnamni paa
// den eine, ordi paa den andre.
func skrivRotkjeda(r Rot) {
	type lekk struct {
		maal, merke, ord string
		breidd           int
	}
	var lekkjer []lekk
	// Hovudlina er den greini flest kjeldor stø. Skildest kjeldorne, stend
	// sidesogone under kjeda for seg — sjaa skrivGreiner.
	hovud := r.Hovudlina()
	for i := len(hovud) - 1; i >= 0; i-- {
		e := hovud[i]
		m := e.Maal
		if e.BerreWiktionary {
			m += " ⌁"
		}
		lekkjer = append(lekkjer, lekk{maal: m, ord: e.Ord})
	}
	lekkjer = append(lekkjer, lekk{maal: r.Maal, merke: kjeldemerke(r.Kjeldor, false), ord: stort(r.Ord)})

	for i := range lekkjer {
		l := &lekkjer[i]
		l.breidd = synBreidd(l.maal)
		if n := synBreidd(l.ord); n > l.breidd {
			l.breidd = n
		}
	}

	const skil = "  ›  "
	skilBreidd := synBreidd(skil)
	sum := 2
	for i, l := range lekkjer {
		sum += l.breidd
		if i > 0 {
			sum += skilBreidd
		}
	}

	// Rotmerket paa den siste kann vera langt; det stend etter ordet og
	// treng ikkje reknast med i spaltebreiddi.
	if sum > skjermBreidd()-4 {
		// Fær ikkje plass paa ei lina: skriv kjeda som ei setning.
		var namn []string
		for _, l := range lekkjer {
			namn = append(namn, dim(l.maal)+" "+l.ord)
		}
		fmt.Println("  " + strings.Join(namn, dim(skil)))
		skrivGreiner(r, "    ")
		skrivRotmerknad(r, "    ")
		return
	}

	var yver, under strings.Builder
	yver.WriteString("  ")
	under.WriteString("  ")
	innrykk := 2
	for i, l := range lekkjer {
		if i > 0 {
			yver.WriteString(strings.Repeat(" ", skilBreidd))
			under.WriteString(dim(skil))
			innrykk += skilBreidd
		}
		yver.WriteString(dim(l.maal) + strings.Repeat(" ", l.breidd-synBreidd(l.maal)))
		if i == len(lekkjer)-1 {
			yver.WriteString(l.merke)
			under.WriteString(feit(l.ord))
			break
		}
		under.WriteString(l.ord + strings.Repeat(" ", l.breidd-synBreidd(l.ord)))
		innrykk += l.breidd
	}
	fmt.Println(strings.TrimRight(yver.String(), " "))
	fmt.Println(strings.TrimRight(under.String(), " "))
	skrivGreiner(r, strings.Repeat(" ", innrykk))
	skrivRotmerknad(r, strings.Repeat(" ", innrykk))
}

// synBreidd tel kor breidt eit ord *synest*, ikkje kor mange kodepunkt
// det hev. Ei attskapt form som «*ǵʰh₂éns» ber kombinerande teikn som
// ikkje tek plass paa skjermen, og tel ein deim med, vert spaltone skeive.
func synBreidd(s string) int {
	n := 0
	for _, r := range s {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		n++
	}
	return n
}

// skrivRotmerknad skriv det som heng under rotordet: kjøn, tyding og
// kasusskjemaet.
// skrivGreiner skriv dei sidesogone som ikkje kom med i hovudlina.
//
// Ordbøkerne er ikkje alltid samde um kva som ligg attum eit ord, og
// fyrr tok me den lengste kjeda og kasta resten. Men usemja er sjølve
// upplysningi: ho segjer at spørsmaalet ikkje er avgjort.
func skrivGreiner(r Rot, innrykk string) {
	for _, g := range r.Greiner() {
		var namn []string
		for _, s := range g.Steg {
			m := s.Maal
			if s.BerreWiktionary {
				m += " ⌁"
			}
			namn = append(namn, dim(m)+" "+s.Ord)
		}
		fmt.Println(innrykk + dim("elles, frå "+g.Fraa+": ") + strings.Join(namn, dim(" › ")))
	}
}

func skrivRotmerknad(r Rot, innrykk string) {
	var merke []string
	if r.Kjoen != "" {
		merke = append(merke, r.Kjoen)
	}
	if r.Tyding != "" {
		merke = append(merke, r.Tyding)
	}
	if len(merke) > 0 {
		fmt.Println(innrykk + dim(avkort(strings.Join(merke, " — "), 84)))
	}
	if len(r.Eldre) == 0 && r.Vidare != "" {
		fmt.Println(innrykk + dim("← "+avkort(r.Vidare, 78)))
	}
	if len(r.Former) > 0 {
		fmt.Println()
		skrivNorroentSkjemaInn(innrykk, r.Former)
	}
}

// kjeldemerke segjer kven som stend attum eit lekk i kjeda.
func kjeldemerke(kjeldor []string, berreWiktionary bool) string {
	switch {
	case berreWiktionary:
		return "  " + dim("⌁ berre Wiktionary")
	case len(kjeldor) > 0:
		return "  " + dim(strings.Join(kjeldor, " · "))
	}
	return ""
}

// stort spreider bokstavane, so uppslagsordet fær tyngd i ein terminal
// der ein ikkje kann gjera skrifti større.
func stort(s string) string {
	return strings.Join(strings.Split(s, ""), " ")
}

// skrivNorroentSkjema set kasustabellen upp i fire kolonnor.
func skrivNorroentSkjema(radar []Formrad) { skrivNorroentSkjemaInn("      ", radar) }

func skrivNorroentSkjemaInn(innrykk string, radar []Formrad) {
	// Kvar rute er ei liste av former. Spaltebreiddi er lengdi paa den
	// lengste *formi*, ikkje paa alle formerne i ruta til saman — elles
	// ville «bókar · bǿkr» gjera heile spalta dubbelt so breid som ho
	// treng aa vera, og tabellen renna ut yver skjermkanten.
	hovud := []string{"", "eintal ub.", "eintal bu.", "fleirtal ub.", "fleirtal bu."}
	rader := [][][]string{}
	rader = append(rader, ruteradAv(hovud))
	for _, r := range radar {
		rader = append(rader, append([][]string{{r.Namn}}, r.Celler...))
	}

	breidd := make([]int, len(hovud))
	for _, rad := range rader {
		for j, rute := range rad {
			if j >= len(breidd) {
				continue
			}
			for _, f := range rute {
				if n := synBreidd(f); n > breidd[j] {
					breidd[j] = n
				}
			}
		}
	}

	for i, rad := range rader {
		hogd := 1
		for _, rute := range rad {
			if len(rute) > hogd {
				hogd = len(rute)
			}
		}
		for lina := 0; lina < hogd; lina++ {
			var b strings.Builder
			b.WriteString(innrykk)
			for j, rute := range rad {
				c := ""
				if lina < len(rute) {
					c = rute[lina]
				}
				fyll := strings.Repeat(" ", breidd[j]-synBreidd(c))
				if i == 0 || j == 0 || lina > 0 {
					b.WriteString(dim(c) + fyll)
				} else {
					b.WriteString(c + fyll)
				}
				b.WriteString("   ")
			}
			fmt.Println(strings.TrimRight(b.String(), " "))
		}
	}
}

// ruteradAv gjer ei rad med enkle strengar til ei rad med ruter.
func ruteradAv(v []string) [][]string {
	ut := make([][]string, len(v))
	for i, s := range v {
		ut[i] = []string{s}
	}
	return ut
}

// skrivStortSitat set eitt sitat fram, med luft kring og kjelda under.
// Det er den eine linja ein tek med seg frå uppslaget.
func skrivStortSitat(s Sitat) {
	breidd := max(46, min(skjermBreidd()-12, 84))
	fmt.Println()
	// Sitatteikni heng utanfyre satsen: opningsteiknet stend ei rida
	// til venstre for teksten, so venstrekanten i sjølve teksten er
	// rein. Det er slik ei bok set eit innrykt sitat, og det er difor
	// auga finn byrjingi paa lina med ein gong.
	linor := bryt(s.Tekst, breidd)
	for i, l := range linor {
		fyre, etter := "      ", ""
		if i == 0 {
			fyre = "     " + dim("«")
		}
		if i == len(linor)-1 {
			etter = dim("»")
		}
		fmt.Println(fyre + feit(l) + etter)
	}
	var kjelda []string
	if s.Forfattar != "" {
		kjelda = append(kjelda, s.Forfattar)
	}
	if s.Verk != "" {
		kjelda = append(kjelda, s.Verk)
	}
	if s.Aar != "" {
		kjelda = append(kjelda, s.Aar)
	}
	if len(kjelda) > 0 {
		fmt.Println()
		fmt.Println("      " + dim("— "+avkort(strings.Join(kjelda, ", "), breidd-2)))
	}
	fmt.Println()
}

// bryt deler ei linja paa ordgrensor.
func bryt(s string, breidd int) []string {
	var ut []string
	var no []string
	n := 0
	for _, o := range strings.Fields(s) {
		l := utf8.RuneCountInString(o)
		if n > 0 && n+1+l > breidd {
			ut = append(ut, strings.Join(no, " "))
			no, n = nil, 0
		}
		no = append(no, o)
		n += l + 1
	}
	if len(no) > 0 {
		ut = append(ut, strings.Join(no, " "))
	}
	return ut
}

func skrivJSON(ord string, svar []Svar) {
	ut := struct {
		Ord  string `json:"ord"`
		Svar []Svar `json:"svar"`
	}{ord, svar}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(ut); err != nil {
		fmt.Fprintln(os.Stderr, "slaaupp:", err)
		os.Exit(1)
	}
}
