package main

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
)

// Eit knippe er eitt ord paa tvers av maali.
//
// Fyrr spurde me kvar ordbok um den strengen brukaren skreiv. Slo ein upp
// det danske «bog», spurde me svensk og nynorsk um «bog» ogso — eit ord
// korkje svensk eller nynorsk hev i den tydingi. Den norske spalta skulde
// halda «bok». Ho stod tom, eller ho heldt eit heilt anna ord.
//
// ISLEX veit dette, og han veit det betre enn me trudde. Kvar artikkel
// der er ein *islandsk* uppslagsartikkel, og det er nett der homografarne
// alt er skilde fraa kvarandre:
//
//	dansk  «bog»  →  tvo artiklar:  bók,  ritning
//	svensk «bok»  →  tri artiklar:  bók,  beyki,  beykitré
//	dansk  «bøg»  →  tvo artiklar:  beyki, beykitré
//
// Ein islandsk artikkel er soleis nett det knippet me hava vantat: eitt
// ord, ikkje ein streng. Difor eitt knippe per artikkel, og ei tavla per
// knippe — i staden for ei tavla per ordklassa der tvo ulike ord stend i
// same rutenettet og tavla lyg um at dei er eitt.
//
// Merk kva ISLEX *ikkje* er. Han kodar umsetjing, ikkje skyldskap: det
// islandske «aka» vert nynorsk «køyra», aldri «ake». Og han hev inkje
// upphav i det heile — berre flid, ord, ordklasse, kjøn og tydingar.
// Skyldskapen les me or upphavet (upphav.go), aldri or ISLEX.
type Knippe struct {
	// Flid er ISLEX-nummeret. Det er samstundes nykelen som skil eitt
	// knippe fraa eit anna. Null tyder uankra — sjaa nedanfor.
	Flid int `json:"flid,omitempty"`
	// Islemma er den islandske uppslagsformi: sjølve namnet paa knippet.
	Islemma string `json:"islemma,omitempty"`
	// Ordklasse og Kjoen slik ISLEX skriv deim.
	Ordklasse string `json:"ordklasse,omitempty"`
	Kjoen     string `json:"kjoen,omitempty"`

	// Lemma er kva ordet heiter i kvart maal — «nynorsk»: «bok».
	//
	// Ei lista, ikkje ein streng: ISLEX gjev ofte fleire jamningar, og
	// den fyrste er ikkje alltid den rette. Uppslagi spyrja etter den
	// fyrste; dei hine stend att til aa kjenna att eit uppslag med.
	Lemma map[string][]string `json:"lemma,omitempty"`

	// Uankra segjer at ISLEX ikkje kjende ordet.
	//
	// Dette er ikkje ein sjeldan utveg. Mesta heile landsmaalstilfanget
	// stend utanfor ISLEX — «tilfang» finn ein ikkje der — og 2309 av
	// dei 54393 artiklarne hava ingi tyding i det heile. Daa fell me
	// attende paa den gamle framgangsmaaten: same strengen til alle. Men
	// det skal *synast* at me gjorde det, so tavla ikkje gjev seg ut for
	// aa vera ei jamføring ho ikkje er.
	Uankra bool `json:"uankra,omitempty"`
}

// knippeMaks er kor mange knippe eitt uppslag fær føra med seg.
//
// Svensk «bok» gjev tri. Fleire enn dette er ikkje uppslagsord lenger,
// men eit register, og kvart knippe kostar eit nytt uppslag i kvar
// ordbok som fører maalet.
const knippeMaks = 3

// knippeMaali er maali eit knippe kann halda lemma for, med ISLEX-koden
// sin. Islandsk fyrst — der er uppslagsordet sjølv.
func knippeMaali() []struct{ maal, kode string } {
	ut := []struct{ maal, kode string }{{"islandsk", "isl"}}
	for _, m := range islexMaal {
		ut = append(ut, struct{ maal, kode string }{m.namn, m.kode})
	}
	return ut
}

// knippeKodeFor gjev ISLEX-koden til eit maal eller ei norm.
//
// Aasen og NAOB er ikkje maal i ISLEX, og skal ikkje vera det heller.
// Landsmaalet og statsnynorsken er tvo *normer* yver same maalet, og det
// same er riksmaalet og bokmaalet; skilnaden millom deim ligg mesta all i
// bøygningi, ikkje i kva ord ein hev. Difor peikar normi paa maalet sitt,
// og fær si eigi spalta med si eigi bøygningsklassa.
func knippeKodeFor(maal string) string {
	switch maal {
	case "Aasen", "nynorsk":
		return "nno"
	case "NAOB", "bokmål":
		return "nob"
	case "islandsk", "norrønt":
		return "isl"
	}
	return islexKodeFor(maal)
}

// knippeNormer gjev normerne som høyra til eit maal. Dei fær kvar si
// spalta, og spyrja etter det same lemmaet.
var knippeNormer = map[string][]string{
	"nynorsk":  {"Aasen", "nynorsk"},
	"bokmål":   {"bokmål", "NAOB"},
	"svensk":   {"svensk"},
	"dansk":    {"dansk"},
	"islandsk": {"islandsk"},
	"føroysk":  {"føroysk"},
}

// knippeKjeldor segjer kva kjeldor som svara for kva maal. Ei kjelda som
// ikkje stend her fær ikkje eit nytt uppslag — ho vart alt spurd um
// ordet brukaren skreiv.
var knippeKjeldor = map[string][]string{
	"nynorsk":  {"ordbank", "ordbokapi", "aasen"},
	"bokmål":   {"ordbokapi", "naob"},
	"dansk":    {"dansk"},
	"svensk":   {"svenska"},
	"føroysk":  {"sprotin"},
	"islandsk": {"wiktionary"},
}

// Fyrste gjev det lemmaet me spyrja etter i eit maal.
func (k Knippe) Fyrste(maal string) string {
	if l := k.Lemma[knippeMaalNamn(maal)]; len(l) > 0 {
		return l[0]
	}
	return ""
}

// Held segjer um uppslaget høyrer til dette knippet. Det er dette som
// avgjer kva tavla det hamnar i.
//
// Baade lemmaet og ordklassa lyt stemma. Lemmaet aaleine held ikkje:
// spyr me nynorsk um «skrift» — det ISLEX seier «ritning» heiter — kjem
// baade namnordet skrift og gjerningsordet skrifta att, og daa stod «taka
// i skriftemaal» under skrifti i Bibelen. ISLEX segjer kva ordklassa
// artikkelen er, so det er ingen grunn til aa gjeta.
func (k Knippe) Held(maal, lemma string, klassa ordklassa) bool {
	if kl := islexOrdklassa(k.Ordklasse); kl != klasseUkjend && klassa != klasseUkjend && kl != klassa {
		return false
	}
	for _, l := range k.Lemma[knippeMaalNamn(maal)] {
		if strings.EqualFold(l, lemma) {
			return true
		}
	}
	return false
}

// knippeMaalNamn fører ei norm attende til maalet sitt, so Aasen og
// nynorsk lesa av same lemmaet.
func knippeMaalNamn(maal string) string {
	switch maal {
	case "Aasen":
		return "nynorsk"
	case "NAOB":
		return "bokmål"
	}
	return maal
}

// finnKnippe slær ordet upp i ISLEX og gjev eitt knippe per artikkel.
//
// Jamføringsmaalet kjem fyrst i leitingi. Slær ein upp «bog» med dansk
// som jamføringsmaal, er det den *danske* jamningi me leita etter — og
// ikkje den svenske «bog», som er noko anna.
//
// Andre verdien er falsk naar basen ikkje er bygd. Daa er det ikkje mykje
// aa gjera; me leggja fram eit uankra knippe og segja frå um det.
func finnKnippe(ord, jamfor string) ([]Knippe, bool) {
	base, ok := finnIslexBase()
	if !ok {
		return []Knippe{uankraKnippe(ord)}, false
	}

	// Jamføringsmaalet fyrst, so dei hine i si faste rekkja.
	rekkja := []string{}
	if k := knippeKodeFor(jamfor); k != "" {
		rekkja = append(rekkja, k)
	}
	for _, k := range islexSoekjemaal() {
		if !finst(rekkja, k) {
			rekkja = append(rekkja, k)
		}
	}

	sedd := map[int]bool{}
	var ut []Knippe
	for _, kode := range rekkja {
		for _, s := range skrivemaatar(ord) {
			alle, err := base.slaaUpp(kode, s)
			if err != nil {
				continue
			}
			for _, a := range alle {
				if sedd[a.Flid] {
					continue
				}
				sedd[a.Flid] = true
				if k, ja := knippeAv(a, ord); ja {
					ut = append(ut, k)
				}
			}
		}
		// Fann me noko i jamføringsmaalet, er det det me leita etter.
		// Held me fram gjenom alle seks maali, dreg me inn kvart ord
		// som tilfeldigvis vert skrive likt i eit anna maal.
		if len(ut) > 0 {
			break
		}
	}

	if len(ut) == 0 {
		return []Knippe{uankraKnippe(ord)}, true
	}
	// Det ordet ein slo upp skal koma fyrst.
	//
	// ISLEX gjev jamgode ord, og eit av deim kann vera eit anna ord i
	// vaart eige maal: «behov» hev islandsk þröng attaat, og þröng er
	// «trong» hjaa oss. Kom det knippet fyrst, stod «norrønt þröng» som
	// upphavet til «behov» — og det er det ikkje. Upphavet til «behov»
	// er behōf, og det er den sida ein skal sjaa fyrst.
	sort.SliceStable(ut, func(i, j int) bool {
		return knippeTreff(ut[i], jamfor, ord) < knippeTreff(ut[j], jamfor, ord)
	})
	if len(ut) > knippeMaks {
		ut = ut[:knippeMaks]
	}
	return ut, true
}

// knippeTreff segjer kor godt knippet svarar til uppslagsordet. Laagt
// tal er betre.
//
// Det held ikkje aa spyrja um ordet stend der i det heile. ISLEX-
// artikkelen «garður» fører «gard, gård, bondgård, hus» — «hus» stend
// der, men som det fjerde jamgode ordet, ikkje som det ordboki fyrst og
// fremst meiner. Slaar ein upp «hus», er det artikkelen som fører «hus»
// *fyrst* ein er ute etter. Difor tri steg og ikkje eit ja-eller-nei.
func knippeTreff(k Knippe, jamfor, ord string) int {
	lemma := k.Lemma[knippeMaalNamn(jamfor)]
	if len(lemma) > 0 && strings.EqualFold(lemma[0], ord) {
		return 0
	}
	for _, l := range lemma {
		if strings.EqualFold(l, ord) {
			return 1
		}
	}
	// Ikkje alle ord finst i jamføringsmaalet. Er det skrive likt i eit
	// anna maal, tel det med, men veg mindre.
	for _, alle := range k.Lemma {
		for _, l := range alle {
			if strings.EqualFold(l, ord) {
				return 2
			}
		}
	}
	return 3
}

// knippeAv byggjer knippet or ein ISLEX-artikkel.
//
// Lemmai vert lesne or den tydingi som ber ordet vaart, ikkje or heile
// artikkelen. «hús» er baade «mannvirki: hus» og «hylki: hylster», og
// skreiv me alle jamningarne i hop, vart knippet ei røys.
func knippeAv(a islexArtikkel, ord string) (Knippe, bool) {
	beste := islexBesteTyding(a, ord)
	if beste == nil {
		return Knippe{}, false
	}
	k := Knippe{
		Flid:      a.Flid,
		Islemma:   a.Ord,
		Ordklasse: a.Ordklasse,
		Kjoen:     a.Kjoen,
		Lemma:     map[string][]string{"islandsk": {a.Ord}},
	}
	for _, m := range islexMaal {
		for _, f := range islexFormerFor(*beste, m.kode) {
			// ISLEX gjev ofte ei umskriving — «ganga fet fyri fet» —
			// og det er ei setning, ikkje eit uppslagsord.
			if f = strings.TrimSpace(f); f == "" || strings.ContainsAny(f, " ·,") {
				continue
			}
			k.Lemma[m.namn] = append(k.Lemma[m.namn], f)
		}
	}
	return k, true
}

// uankraKnippe er knippet for eit ord ISLEX ikkje kjenner: same strengen
// i kvart maal, med eit merke paa at ingen hev sagt at det er rett.
func uankraKnippe(ord string) Knippe {
	k := Knippe{Uankra: true, Lemma: map[string][]string{}}
	for _, m := range knippeMaali() {
		k.Lemma[m.maal] = []string{ord}
	}
	return k
}

// knippeUmgangen spyr kvart maal um det ordet ISLEX seier er hans.
//
// Dette tok jamningUmgangen seg av fyrr, og gjorde det med tvo bremsor
// som baae var freistnader paa aa bøta for at me ikkje visste kva ord me
// heldt paa med: berre eitt ord per maal, og berre naar spalta alt var
// tom. Fylgdi var at «borð» sine fem føroyske jamningar vart til éi, og
// at eit maal med former alt aldri fekk sjaa sitt eige lemma.
//
// Knippet tek burt grunnen til baae. Kvart knippe er eitt ord, so tvo
// lemma i same maalet er tvo *tavlor* og ikkje ei røys i ei rute.
func knippeUmgangen(ctx context.Context, valde []kjelde, svar []Svar, ord string, knippen []Knippe) {
	var laas sync.Mutex
	var vent sync.WaitGroup

	for _, k := range knippen {
		if k.Uankra {
			continue // same strengen — fyrste umgangen tok honom alt.
		}
		for maal := range knippeNormer {
			lemma := k.Fyrste(maal)
			if lemma == "" || strings.EqualFold(lemma, ord) {
				continue
			}
			for i := range valde {
				if !finst(knippeKjeldor[maal], valde[i].namn) {
					continue
				}
				vent.Add(1)
				go func(i, flid int, maal, lemma string, kl ordklassa) {
					defer vent.Done()
					nytt, err := valde[i].sok(ctx, lemma)
					if err != nil {
						return
					}
					var hentad []Uppslag
					for _, u := range nytt.Uppslag {
						// Berre normerne som høyra til maalet ISLEX
						// peika paa. Slær me upp «køyra» hjaa
						// ordbokapi, kjem baade nynorsk og bokmaal
						// att, og bokmaalet sa ISLEX inkje um her.
						if !finst(knippeNormer[maal], u.Maal) {
							continue
						}
						// ... og berre den ordklassa ISLEX sa. Sjaa Held.
						if kl != klasseUkjend && u.Klassa != klasseUkjend && u.Klassa != kl {
							continue
						}
						u.Knippe = flid
						u.Kjelde += " ← ISLEX " + lemma
						hentad = append(hentad, u)
					}
					if len(hentad) == 0 {
						return
					}
					laas.Lock()
					svar[i].Uppslag = append(svar[i].Uppslag, hentad...)
					svar[i].Merknad = ""
					laas.Unlock()
				}(i, k.Flid, maal, lemma, islexOrdklassa(k.Ordklasse))
			}
		}
	}
	vent.Wait()

	// Til slutt: fest dei uppslagi fyrste umgangen gav til knippi sine.
	// Eit uppslag som ingen knippe kjennest ved stend att som uankra —
	// det skal ikkje smetta inn i ei tavla der det ikkje høyrer heime.
	knyt(svar, knippen, ord)
}

// knyt fester kvart uppslag til det knippet som held lemmaet.
// meldUbygdBase segjer fraa naar ISLEX-basen ikkje er bygd.
//
// Utan honom fell alt attende paa uankraKnippe, som ikkje veit anna enn
// at ordet vert skrive likt i alle seks maali. Daa fester ingi framand
// skrivemaate seg — dansk «bog» er ikkje «bok», færøysk «bók» er ikkje
// «bok» — og Held() svarar nei for kvart einaste framande uppslag.
// Ingen ting vert knytt, og tavlone lyt skilja ordi paa ordklassa og
// kjøn i staden for paa tyding.
//
// Det er ei *anna* tavla enn den ein trur ein les: kjøn er ikkje tyding,
// og dansk fælleskøn svarar korkje til hankjøn eller hokjøn hjaa oss, so
// dei danske tydingarne blanda seg. Aasen og ordbanken segja frå naar
// dataene deira vantar; dette gjorde det ikkje, og daa saag det ut som
// eit sorteringsval og ikkje som ein maskin som stend.
func meldUbygdBase(svar []Svar) {
	for i := range svar {
		if svar[i].Kjelde != "islex" {
			continue
		}
		melding := "ISLEX-basen er ikkje bygd (" + islexNedlastingStig + ")" +
			" — utan honom kann ikkje uppslagi knytast til same ordet paa" +
			" tvers av maali, og tavlone skilja paa ordklassa og kjøn i" +
			" staden for paa tyding. Set SLAAUPP_ISLEX, eller bygg basen."
		if svar[i].Merknad == "" {
			svar[i].Merknad = melding
		} else {
			svar[i].Merknad += "  " + melding
		}
		return
	}
}

// islexOflTilBase gjer ordklassekoden fraa ISLEX-API-en um til det ordet
// basen nyttar, so Held() kann lesa baae kjeldorne med same auga.
func islexOflTilBase(ofl string) string {
	switch f := strings.Fields(ofl); {
	case len(f) == 0:
		return ""
	case f[0] == "n":
		return "noun"
	case f[0] == "v":
		return "verb"
	case f[0] == "adj", f[0] == "lo":
		return "adjective"
	case f[0] == "ao", f[0] == "adv":
		return "adverb"
	}
	return ""
}

// framst segjer um ordet stend fyrst i ei av radorne. Stend det lenger
// ute, er artikkelen ikkje um *det* ordet — han nemner det berre millom
// fleire umsetjingar. Sjaa berOrdet i main.go; same skiljet.
func framst(radir []Jamningsrad, ord string) bool {
	for _, r := range radir {
		if len(r.Ord) > 0 && strings.EqualFold(strings.TrimSpace(r.Ord[0]), ord) {
			return true
		}
	}
	return false
}

// knippeAvJamning byggjer eit knippe or ein ISLEX-artikkel slik API-en
// gjev honom.
//
// Dette er same arbeidet som knippeAv gjer med basen, men paa det
// tilfanget me alt hev henta. Er ikkje basen bygd, er dette *einaste*
// staden knippi kann koma fraa — og utan knippe fell tavlone attende paa
// aa skilja ordi paa kjøn, som ikkje er tyding.
func knippeAvJamning(j Jamning, ord string) (Knippe, bool) {
	if j.Flid == 0 {
		return Knippe{}, false
	}
	k := Knippe{
		Flid:      j.Flid,
		Islemma:   j.Fletta,
		Ordklasse: islexOflTilBase(j.Ofl),
		Lemma:     map[string][]string{"islandsk": {j.Fletta}},
	}
	// Den tydingi som ber ordet vaart, ikkje heile artikkelen: «hús» er
	// baade hus og hylster, og skreiv me deim i hop vart knippet ei røys.
	radir := j.Maal
	for _, t := range j.Tydingar {
		if framst(t.Maal, ord) {
			radir = t.Maal
			break
		}
	}
	for _, r := range radir {
		for _, o := range r.Ord {
			// Ei umskriving — «<dei> diskuterer» — er ei setning og
			// ikkje eit uppslagsord.
			if o = strings.TrimSpace(o); o == "" || strings.ContainsAny(o, " ·,<>") {
				continue
			}
			k.Lemma[r.Namn] = append(k.Lemma[r.Namn], o)
		}
	}
	return k, true
}

// knippeOrSvaret sankar knippi or ISLEX-svaret.
//
// Dei artiklane der ordet stend *fyrst* koma fyrst: knyt tek det fyrste
// knippet som held, og daa skal «bók» vinna yver «ritning» naar ein slo
// upp «bok». Elles hadde boki ein les hamna i tavla for skrifti.
func knippeOrSvaret(svar []Svar, ord string) []Knippe {
	var fremst, resten []Knippe
	sedd := map[int]bool{}
	for i := range svar {
		for _, j := range svar[i].Jamningar {
			if sedd[j.Flid] {
				continue
			}
			k, ja := knippeAvJamning(j, ord)
			if !ja {
				continue
			}
			sedd[j.Flid] = true
			radir := j.Maal
			for _, t := range j.Tydingar {
				radir = append(radir, t.Maal...)
			}
			if framst(radir, ord) {
				fremst = append(fremst, k)
			} else {
				resten = append(resten, k)
			}
		}
	}
	return append(fremst, resten...)
}

func knyt(svar []Svar, knippen []Knippe, ord string) {
	// Knippi fraa basen fyrst — dei er lesne or heile artikkelen og veta
	// meir — og so dei me kann byggja or svaret me alt hev henta. Er
	// ikkje basen bygd, er det berre dei siste, og dei er nok til aa
	// binda dansk «bog» til same tavla som nynorsk «bok».
	alle := append(append([]Knippe{}, knippen...), knippeOrSvaret(svar, ord)...)
	if os.Getenv("SLAAUPP_DEBUG") != "" {
		for _, k := range alle {
			fmt.Fprintf(os.Stderr, "DBG knippe flid=%d isl=%q kl=%q dansk=%v nynorsk=%v\n", k.Flid, k.Islemma, k.Ordklasse, k.Lemma["dansk"], k.Lemma["nynorsk"])
		}
		for i := range svar {
			for _, u := range svar[i].Uppslag {
				if u.Maal == "dansk" {
					fmt.Fprintf(os.Stderr, "DBG dansk uppslag lemma=%q klassa=%v knippe=%d tomt=%v\n", u.Lemma, u.Klassa, u.Knippe, u.tomt())
				}
			}
		}
	}
	for i := range svar {
		for j := range svar[i].Uppslag {
			u := &svar[i].Uppslag[j]
			if u.Knippe != 0 {
				continue
			}
			for _, k := range alle {
				if k.Flid != 0 && k.Held(u.Maal, u.Lemma, u.Klassa) {
					u.Knippe = k.Flid
					break
				}
			}
		}
	}
}
