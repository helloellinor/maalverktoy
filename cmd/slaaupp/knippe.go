package main

import (
	"context"
	"slices"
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

// knippeSpurnader er kor mange ord éi nettkjelda fær i ein umgang.
const knippeSpurnader = 3

// knippeSpurnad er eitt ord til éi kjelda, og kven som vil hava svaret:
// ordbokapi svarar for baade nynorsk og bokmaal.
type knippeSpurnad struct {
	lemma string
	til   []knippeMaal
}

type knippeMaal struct {
	maal   string
	flid   int
	klassa ordklassa
}

// knippeRekkja er maali i den rekkja dei vert spurde.
var knippeRekkja = []string{"nynorsk", "bokmål", "svensk", "dansk",
	"islandsk", "føroysk"}

// knippeOrd gjev dei ordi kjelda skal spyrjast um, ordet sjølv fyrst.
func knippeOrd(kjelda, ord string, knippen []Knippe) []knippeSpurnad {
	var ut []knippeSpurnad
	for _, k := range knippen {
		if k.Uankra {
			continue // same strengen — fyrste umgangen tok honom alt.
		}
		for _, maal := range knippeRekkja {
			lemma := k.Fyrste(maal)
			if lemma == "" || strings.EqualFold(lemma, ord) ||
				!finst(knippeKjeldor[maal], kjelda) {
				continue
			}
			// Wiktionary svarar 429 etter eit titals ord, og daa misser
			// ordet vaart upphavet sitt. Dei islandske ordi er ikkje
			// verde det; ISLEX hev deim alt. Fraa disken er dei gratis.
			if kjelda == "wiktionary" && !wiktionaryGøymt(lemma) &&
				!wiktionaryHeil(lemma) {
				continue
			}
			i := slices.IndexFunc(ut, func(s knippeSpurnad) bool {
				return strings.EqualFold(s.lemma, lemma)
			})
			if i < 0 {
				i, ut = len(ut), append(ut, knippeSpurnad{lemma: lemma})
			}
			ut[i].til = append(ut[i].til, knippeMaal{maal, k.Flid,
				islexOrdklassa(k.Ordklasse)})
		}
	}
	return ut
}

// uppslag gjev kvart knippe sine uppslag: berre normerne som høyra til
// maalet ISLEX peika paa, og berre den ordklassa ISLEX sa. Sjaa Held.
func (s knippeSpurnad) uppslag(alle []Uppslag) []Uppslag {
	var ut []Uppslag
	for _, t := range s.til {
		for _, u := range alle {
			if !finst(knippeNormer[t.maal], u.Maal) ||
				t.klassa != klasseUkjend && u.Klassa != klasseUkjend &&
					u.Klassa != t.klassa {
				continue
			}
			u.Knippe = t.flid
			u.Kjelde += " ← ISLEX " + s.lemma
			ut = append(ut, u)
		}
	}
	return ut
}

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
	return utanSameord(ut), true
}

// utanSameord tek burt dei knippi som er same ordet vaart um att. Islandsk
// hev «hestur», «hross» og «klár», men «hest» er eitt ord, og det fyrste
// knippet hev alt fenge uppslagi. Svensk «bok» er framleis tvo: det eine
// er «bøk» hjaa oss.
func utanSameord(knippen []Knippe) []Knippe {
	var ut []Knippe
	for _, k := range knippen {
		if !slices.ContainsFunc(ut, k.sameord) {
			ut = append(ut, k)
		}
	}
	return ut
}

func (k Knippe) sameord(a Knippe) bool {
	if k.Ordklasse != a.Ordklasse {
		return false
	}
	for _, maal := range []string{"nynorsk", "bokmål", "svensk", "dansk"} {
		l := k.Fyrste(maal)
		if l == "" || !strings.EqualFold(l, a.Fyrste(maal)) {
			return false
		}
	}
	return true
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
//
// Dei andre ordbøkerne ligg paa nettet, og eitt uppslag skal ikkje verta
// til tjuge spurnader. Difor fær kvar kjelda eitt ord um gongen, kvart ord
// berre éin gong, og høgst knippeSpurnader i alt. Ei kjelda som nett hev
// nekta, fær fred, og det gjer alle naar ingen hev trykt paa ordet.
func knippeUmgangen(ctx context.Context, valde []kjelde, svar []Svar, ord string, knippen []Knippe) {
	var vent sync.WaitGroup
	paaFyrehand, _ := ctx.Value(prefetchKey{}).(bool)
	for i := range valde {
		spurnader := knippeOrd(valde[i].namn, ord, knippen)
		if valde[i].nett {
			// Det som ligg paa disken, kostar ingen ting.
			var disk, nett []knippeSpurnad
			for _, s := range spurnader {
				if valde[i].heil != nil && valde[i].heil(s.lemma) {
					disk = append(disk, s)
				} else {
					nett = append(nett, s)
				}
			}
			// Ei kjelda som var for sein i ein tidlegare umgang, spyr me
			// ikkje, og ikkje ei som svara med ein feil.
			if paaFyrehand || svar[i].Sein || svar[i].Feil != "" {
				nett = nil
			}
			spurnader = append(disk,
				nett[:min(len(nett), knippeSpurnader)]...)
		}
		vent.Add(1)
		go func() {
			defer vent.Done()
			for _, s := range spurnader {
				nytt, err := valde[i].spyr(ctx, s.lemma)
				if nytt.Sein || erSein(err) {
					svar[i].Sein = true
				}
				if err != nil {
					return
				}
				hentad := s.uppslag(nytt.Uppslag)
				if len(hentad) > 0 {
					svar[i].Uppslag = append(svar[i].Uppslag, hentad...)
					svar[i].Merknad = ""
				}
				if nytt.Sein {
					return
				}
			}
		}()
	}
	vent.Wait()

	// Til slutt: fest dei uppslagi fyrste umgangen gav til knippi sine.
	// Eit uppslag som ingen knippe kjennest ved stend att som uankra —
	// det skal ikkje smetta inn i ei tavla der det ikkje høyrer heime.
	knyt(svar, knippen)
}

// knyt fester kvart uppslag til det knippet som held lemmaet.
func knyt(svar []Svar, knippen []Knippe) {
	for i := range svar {
		for j := range svar[i].Uppslag {
			u := &svar[i].Uppslag[j]
			if u.Knippe != 0 {
				continue
			}
			for _, k := range knippen {
				if k.Flid != 0 && k.Held(u.Maal, u.Lemma, u.Klassa) {
					u.Knippe = k.Flid
					break
				}
			}
		}
	}
}
