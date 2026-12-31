package main

// Uppslaget: eit trykt ord gjeng til slaaupp (/tyding) og, naar han
// finst, til /kjede for upphavet. Tenaren spør, ikkje nettlesaren, so
// det gjeng likt same kvar slaaupp ligg bak framdøra.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
)

// Ordside er det uppslagsmalen fær.
type Ordside struct {
	Ord     string
	Kjelder []Ordkjelda
	Kjede   []Kjedeledd // upphavet, eldste sist; tom naar /kjede vantar
	Feil    string
	// Form er forma som gav treff naar ho ikkje er ordet sjølv:
	// lærkefuglen -> fugl, iaften -> aften, Bøiningsformer ->
	// bøjningsformer.
	Form string
	// Utg er utgaava av forma her. Eit gamalt svar i minnet vert spurt
	// um att, men gjeld naar ordbøkene ikkje svarar.
	Utg int
	// Late: ei ordbok rakk ikkje aa svara, eller sa 429 eller 5xx. Svaret
	// gjeld no, men neste gong spyr me att.
	Late bool `json:",omitempty"`
	// Pending er umgangen dette kom fraa, naar det kjem ein til
	// (lookup_now.go).
	Pending int `json:"-"`
	// Missing: ei ordbok me spurde, svara ikkje (ahead.go). Late er sant
	// òg naar me let vera aa spyrja.
	Missing bool `json:"-"`
	// Rekkja er ordklassone paa staden lesaren trykte, den likaste
	// fyrst (word_class.go).
	Rekkja []string `json:"-"`
	// Lemmas er grunnordi i ei dansk bok, det vanlegaste fyrst: det
	// danske ordet, og so det norske (danish.go).
	Lemmas []string `json:",omitempty"`
	// Heads er grunnordet i kvar ordklassa der. Norwegian er det norske
	// for det fyrste: det er det Upphavet og sitati er um.
	Heads     map[string]danishHead `json:",omitempty"`
	Norwegian string                `json:",omitempty"`
	// Chains er upphavet til kvar ordklassa, naar me veit det.
	Chains map[string][]Kjedeledd `json:",omitempty"`
	// History er upphavet og endingane etter ordklassa (history.go).
	History *wordHistory `json:",omitempty"`
	// Articles: dei danske artiklane er med. Berre for ordi i danske
	// bøker lesaren tek med (ahead.go).
	Articles bool `json:",omitempty"`
	// Stamp er naar svaret kom, i minnet til «Ta med» (since.go).
	Stamp int64 `json:",omitempty"`
}

// 3: berre uppslag som er ordet sjølv eller ei form av det.
// 4: smaaordi hev ordklassa.
// 5: alle ordklassor er med, og «òg» er ikkje bokstaven G.
// 6: danske bøker slær upp det danske ordet og det norske for det same.
// 7: eit ord i Grammatikken som ingi norsk ordbok forklaarar, vert slege
// upp som dansk.
// 8: ei tyding under den nye stavemaaten vinn yver eit tomt treff paa den
// gamle: «saaledes» fær det som stend under «således».
// 9: tydingi hjaa Wiktionary er med òg naar upphavet er det.
// 10: eit upphav som ikkje kom, er ikkje det same som inkje upphav, og
// kvar tyding er med, med dømi sine og namnet paa ordboki. Danske bøker
// hev det danske ordet og dei danske ordbøkene fyrst.
const ordutgaave = 10

// heil segjer um me kann bruka svaret utan aa spyrja att.
func (s Ordside) heil() bool { return s.Utg == ordutgaave && !s.Late }

// Ordkjelda er det éi ordbok sa, slik /tyding gjev det.
type Ordkjelda struct {
	Kjelde  string    `json:"kjelde"`
	Tittel  string    `json:"tittel"`
	Lenkja  string    `json:"lenkja"`
	Uppslag []Uppslag `json:"uppslag"`
	Linor   []string  `json:"linor"`
}

// Uppslag er eitt uppslagsord hjaa ei ordbok.
type Uppslag struct {
	Lemma    string   `json:"lemma"`
	Klassa   string   `json:"klassa"`
	Kjoen    string   `json:"kjoen"`
	Tydingar []string `json:"tydingar"`
	// Doeme er bruksdømi til kvar tyding, i same rekkja.
	Doeme  [][]string `json:"doeme,omitempty"`
	Upphav []string   `json:"upphav"`
	Tal    int        `json:"tal"` // tydingar i alt
	// Ordbok er «Nynorskordboka», der Kjelde berre er «ordbokapi».
	Ordbok string `json:"ordbok,omitempty"`
	// Berre nederlandsk (dutch.go). Homonym skil ord som er skrivne likt:
	// «bank» er ein benk og ein bank.
	Article string    `json:"article,omitempty"`
	Homonym int       `json:"homonym,omitempty"`
	Key     []formRow `json:"key,omitempty"`
	Table   []formRow `json:"table,omitempty"`

	chain []Kjedeledd
}

// Meaning er ei tyding med dømi lappen syner.
type Meaning struct {
	Text     string
	Examples []string
}

func (u Uppslag) Meanings() []Meaning {
	var ut []Meaning
	for i, t := range u.Tydingar[:min(len(u.Tydingar), fleireTydingar)] {
		m := Meaning{Text: t}
		if i < len(u.Doeme) {
			d := u.Doeme[i]
			m.Examples = d[:min(len(d), shownExamples)]
		}
		ut = append(ut, m)
	}
	return ut
}

// distinct er eitt uppslag per ordklassa, grunnform og kjøn, og høgst
// fleireUppslag av deim, men alltid eitt av kvar ordklassa. perBook gjeld
// det for kvar bok, og elles for heile kjelda: lappen hev lite rom. Den
// gamle danske ordboki er alltid for seg: ho forklaarar ordet for si tid.
func distinct(u []Uppslag, perBook bool) []Uppslag {
	var ut []Uppslag
	sett, tal := map[string]bool{}, map[string]int{}
	for _, x := range u {
		book := ""
		if perBook || x.Ordbok == historicalDanish {
			book = x.Ordbok
		}
		class := book + "|" + x.Klassa
		n := fmt.Sprint(class, "|", x.Lemma, "|", x.Kjoen, "|", x.Homonym)
		if !sett[n] && (tal[book] < fleireUppslag || !sett[class]) {
			sett[n], sett[class] = true, true
			tal[book]++
			ut = append(ut, x)
		}
	}
	return ut
}

// Shown er uppslagi lappen syner.
func (k Ordkjelda) Shown() []Uppslag { return distinct(k.Uppslag, false) }

// Several segjer um uppslagi er or fleire bøker, so kvart lyt ha namn.
func (k Ordkjelda) Several() bool {
	return slices.ContainsFunc(k.Uppslag, func(u Uppslag) bool {
		return u.Ordbok != k.Uppslag[0].Ordbok
	})
}

// Kjedeledd er eitt steg i upphavet: maal og ord.
type Kjedeledd struct {
	Maal, Ord, Tyding string
}

// Rekkjefylgja paa kjeldone: maalet boki er skrivi paa, fyrst. «ibsen» er
// alle utgaavor paa dansk. Der er dei norske til hjelp, og dei hine sist.
// Aasen skreiv dansk um norsk: hans eigi Ordbog fyrst, og so dei danske.
var kjeldeRekkje = map[string][]string{
	"ibsen": {"dansk", "naob", "ordbokapi", "ordbank", "wiktionary",
		"aasen", "maallekken", "svenska"},
	"aasen": {"aasen", "dansk", "ordbank", "ordbokapi", "naob",
		"maallekken", "wiktionary"},
	"nn": {"ordbokapi", "ordbank", "aasen", "naob", "maallekken",
		"wiktionary", "dansk"},
	"nb": {"naob", "ordbokapi", "ordbank", "dansk", "wiktionary",
		"svenska", "aasen"},
	"non": {"zoega"},
}

// Maal i /kjede som høver for boki, i den rekkjefylgja. /kjede gjev
// dei vanlege maali paa nynorsk og dei sjeldne med Wiktionary sitt
// engelske namn, so baae stend her.
var kjedeMaal = map[string][]string{
	"ibsen": {"dansk", "bokmål", "Danish", "Norwegian Bokmål",
		"nynorsk"},
	"aasen": {"nynorsk", "norrønt", "Norwegian Nynorsk", "Old Norse",
		"bokmål"},
	"nn": {"nynorsk", "norrønt", "Norwegian Nynorsk", "Old Norse",
		"bokmål"},
	"nb": {"bokmål", "dansk", "Norwegian Bokmål", "Danish",
		"norrønt"},
	"non": {"norrønt", "Old Norse"},
}

// Kor mykje kvar kjelda fær syna i panelet.
const (
	fleireUppslag  = 4 // og alltid minst eitt av kvar ordklassa
	fleireTydingar = 3
	shownExamples  = 2
	fleireLinor    = 3
)

// rettOrd gjer det trykte ordet klart til uppslag: lang ſ vert s, og
// ein stor fyrstebokstav i eit elles lite ord vert liten (det stod
// fyrst i setningi).
func rettOrd(ord string) string {
	ord = strings.Join(strings.Fields(strings.ReplaceAll(ord, "ſ", "s")),
		" ")
	r := []rune(ord)
	if len(r) > 1 && unicode.IsUpper(r[0]) &&
		strings.ToLower(string(r[1:])) == string(r[1:]) {
		r[0] = unicode.ToLower(r[0])
	}
	return string(r)
}

// isExpression segjer um det er fleire ord. Eit uttrykk vert slege upp slik
// det stend, og aldri som det siste ordet i det: «gikk i surr» er ikkje
// «surr».
func isExpression(ord string) bool { return strings.Contains(ord, " ") }

// Empty er det lappen segjer naar ingi ordbok hev noko aa syna.
func (s Ordside) Empty() string {
	switch {
	case s.Feil != "":
		return s.Feil
	case !isExpression(s.Ord) || len(s.Kjelder) > 0 || s.Pending > 0:
		return "–"
	case s.Late:
		return "Ingen av ordbøkene som svarte, har dette uttrykket."
	}
	return "Ingen av ordbøkene har dette uttrykket."
}

// bokmaalslag gjev ordbøkene til ei bok paa eit maal. Danske bøker fær
// dei same som Ibsen: ODS og Den Danske Ordbog fyrst.
func bokmaalslag(maal string) string {
	if maal == "da" {
		return "ibsen"
	}
	return maal
}

// bokslag gjev kva ordbøker som skal svara. I ei tvimaalt bok segjer
// sida ordet stend paa, kva maal det er (maal). Eit ord utan bok hev berre
// maalet sitt aa gaa etter.
func (b *Bibliotek) bokslag(bok, maal string) string {
	if _, ok := kjeldeRekkje[maal]; ok {
		return maal
	}
	if bok == "" && (maal == "da" || foreignChains[maal] != nil) {
		return bokmaalslag(maal)
	}
	if bok == "grammatik" {
		return "aasen"
	}
	if o := b.egne.syn(bok); o != nil {
		return bokmaalslag(o.Maal)
	}
	if kind, ok := b.articleKind(bok); ok {
		return kind
	}
	return "ibsen"
}

// unknownAlone segjer um eit ord utan bok er paa eit maal me ikkje slær
// upp i. bokslag kallar det dansk, og svaret vilde verta hugsa.
func unknownAlone(bok, maal string) bool {
	return bok == "" && maal != "" && maal != "da" &&
		kjeldeRekkje[maal] == nil && foreignChains[maal] == nil
}

// tydingKjelder er kjeldone panelet spør. islex og nb gjev ikkje
// tydingar (jamningar og sitat), og dei held svaret att: islex nær 20
// sekund, nb 14. Med deim ventar kvart uppslag paa tidsgrensa.
const tydingKjelder = "dansk,naob,ordbokapi,svenska,ordbank,aasen," +
	"maallekken,wiktionary"

// norrønKjelder: dei moderne ordbøkene svarar gjerne paa eit norrønt
// ord, men med eit anna ord («veit», «er»). Berre Zoëga fær svara. Han
// løyser sjølv upp bøygde former, so me spyr berre um ordet slik det
// stend.
const norrønKjelder = "zoega"

// tydingFrist er det lengste slaaupp fær bruka paa ei form. Ei kjelda
// som ikkje hev svara daa, er ikkje med.
const tydingFrist = 6000 // ms

func (b *Bibliotek) slaaUpp(ctx context.Context,
	ord, bok, maal string) Ordside {
	ord = rettOrd(ord)
	side := Ordside{Ord: ord}
	if ord == "" {
		return side
	}
	slag := b.bokslag(bok, maal)
	if slag == "non" {
		return b.slaaUppNorrønt(ctx, ord, wholeStage)
	}
	if isForeign(slag) {
		return b.lookUpForeign(ctx, ord, slag)
	}
	return b.lookUp(ctx, ord, slag, wholeStage)
}

// lookUp er slaaUpp for dei norske og danske bøkene. Fyre wholeStage spyr
// han berre um fyrste bylgja: seinare bylgjor er gissing, og daa skal alle
// ha svara fyrst. Er svaret tomt, lyt heile til.
func (b *Bibliotek) lookUp(ctx context.Context, ord, slag string,
	st stage) Ordside {
	quick := st != wholeStage
	side := Ordside{Ord: ord, Utg: ordutgaave}
	nykel := slag + "|" + ord
	gamal, finst := b.minne.hent(nykel)
	if finst && gamal.enough(ctx) {
		return gamal
	}
	var late atomic.Bool
	ny := nyForm[strings.ToLower(ord)]
	bylgjor := kandidatar(ord)
	whole := isExpression(ord)
	if whole {
		bylgjor = bylgjor[:1]
	}
	if slag == "ibsen" && !whole {
		lemmas, ok := b.danishLemmas(ctx, ord)
		lemmas = withNewForm(lemmas, ord, ny)
		if ok {
			// Endingane og sisteleden er prøvde. Dei gjev berre
			// feil ord no: «Catilina» er ikkje «lina».
			bylgjor = bylgjor[:1]
		}
		if b.lookUpDanish(ctx, &side, lemmas, st, &late) {
			if st == wholeStage && !late.Load() && !side.answers() &&
				!isPrefetch(ctx) {
				b.danishWiktionary(ctx, &side, lemmas, &late)
			}
			side.Late = late.Load() || quick
			side.Missing = late.Load()
			return b.keep(ctx, nykel, side, st)
		}
	}
	if quick {
		bylgjor = bylgjor[:1]
	}
	var vent sync.WaitGroup
	if st.chain {
		vent.Add(1)
		go func() {
			defer vent.Done()
			side.Kjede = b.kjede(ctx, ord, kjedeMaal[slag],
				&late)
		}()
	}
	var nye []Ordkjelda
	if ny != "" && tavlemaal[slag] == "da" {
		vent.Add(1)
		go func() {
			defer vent.Done()
			// Svarar ingen her, stend me att med den gamle forma,
			// og spyr att sidan.
			var err error
			nye, err = b.tydingar(ctx, ny, st.sources, &late)
			if err != nil {
				late.Store(true)
			}
		}()
	}
	form, k, err := b.fyrsteTreff(ctx, bylgjor, st.sources, &late)
	vent.Wait()
	side.Late, side.Missing = late.Load() || quick, late.Load()
	if len(k) == 0 && len(nye) > 0 {
		form, err = ny, nil
	}
	k = slaaSaman(nye, k)
	if err != nil {
		if finst {
			return gamal
		}
		side.Feil = "Ordboki svarar ikkje."
		return side
	}
	if quick && len(k) == 0 {
		return side
	}
	if slag == "aasen" && !whole && !explainedNorwegian(k) {
		// Aasen skriv sjølv paa dansk: «Omſtændighed» stend ikkje i
		// ei norsk ordbok fyrr me veit kva det heiter der.
		lemmas, _ := b.danishLemmas(ctx, ord)
		da := Ordside{Ord: side.Ord, Utg: side.Utg}
		if b.lookUpDanish(ctx, &da, lemmas, st, &late) &&
			explained(da.Kjelder, "") {
			da.Late = late.Load() || quick
			da.Missing = late.Load()
			return b.keep(ctx, nykel, da, st)
		}
	}
	if slag == "ibsen" || slag == "nb" {
		k = bokmaalEntriesFirst(k)
	}
	side.Kjelder = ordna(k, kjeldeRekkje[slag])
	if form != ord && form != "" {
		side.Form = form
		if len(side.Kjede) == 0 && st.chain {
			side.Kjede = b.kjede(ctx, form, kjedeMaal[slag],
				&late)
			side.Late, side.Missing = late.Load() || quick,
				late.Load()
		}
	}
	return b.keep(ctx, nykel, side, st)
}

// keep hugsar ikkje det fyrste umgangen fann: NAOB kann gjeva ei anna
// grunnform um eit bil. Det som er slege upp paa fyrehand, hev sitt eige
// minne. Svaret er det lesaren skal faa.
func (b *Bibliotek) keep(ctx context.Context, nykel string, s Ordside,
	st stage) Ordside {
	if st != firstStage && !st.ahead {
		return b.remember(ctx, nykel, s)
	}
	return s
}

// slaaSaman legg svari um tvo former av same ordet i hop, dei i a fyrst.
func slaaSaman(a, b []Ordkjelda) []Ordkjelda {
	ut := slices.Clone(a)
	for _, k := range b {
		i := slices.IndexFunc(ut, func(x Ordkjelda) bool {
			return x.Kjelde == k.Kjelde
		})
		if i < 0 {
			ut = append(ut, k)
			continue
		}
		ut[i].Uppslag = append(slices.Clone(ut[i].Uppslag),
			k.Uppslag...)
		if !explained(ut[i:i+1], "") {
			ut[i].Linor = append(slices.Clone(ut[i].Linor),
				k.Linor...)
		}
	}
	return ut
}

// slaaUppNorrønt spyr Zoëga, og hentar upphavet til grunnordet han
// fann. Upphavet stend under ǫ hjaa Wiktionary, der Zoëga skriv ö.
func (b *Bibliotek) slaaUppNorrønt(ctx context.Context,
	ord string, st stage) Ordside {
	side := Ordside{Ord: ord}
	gamal, finst := b.minne.hent("non|" + ord)
	if finst && gamal.enough(ctx) {
		return gamal
	}
	side.Utg = ordutgaave
	var late atomic.Bool
	k, err := b.tydingar(ctx, ord, norrønKjelder, &late)
	if err != nil {
		if finst {
			return gamal
		}
		side.Feil = "Ordboki svarar ikkje."
		return side
	}
	side.Kjelder = ordna(k, kjeldeRekkje["non"])
	grunn := ord
	if len(k) > 0 && len(k[0].Uppslag) > 0 {
		grunn = strings.ReplaceAll(k[0].Uppslag[0].Lemma, "ö", "ǫ")
	}
	if grunn != ord {
		side.Form = grunn
	}
	if !st.ahead {
		side.Kjede = b.kjede(ctx, grunn, kjedeMaal["non"], &late)
	}
	side.Late, side.Missing = late.Load(), late.Load()
	return b.keep(ctx, "non|"+ord, side, st)
}

// fyrsteTreff spør um formene bylgja for bylgja: alle formene i ei
// bylgja samstundes, og den fyrste i rekkja som gav ei tyding, vinn. Den
// danske ordlista hev «saaledes» som berre eit namn, og tydingi stend
// under «således». Hev ingi av deim ei tyding, vinn den fyrste som gav
// noko. Fyrst naar ei heil bylgja kom tom att, gjeng me vidare til den
// neste: der er formene gissing. Difor gissar me ikkje naar ei av formene
// ikkje fekk svar; det kunde vera ho som var rett.
func (b *Bibliotek) fyrsteTreff(ctx context.Context,
	bylgjor [][]string, kjelder string,
	late *atomic.Bool) (string, []Ordkjelda, error) {
	var sist error
	for _, former := range bylgjor {
		svar := make([][]Ordkjelda, len(former))
		feil := make([]error, len(former))
		var vent sync.WaitGroup
		for i, f := range former {
			vent.Add(1)
			go func(i int, f string) {
				defer vent.Done()
				svar[i], feil[i] = b.tydingar(ctx, f, kjelder,
					late)
			}(i, f)
		}
		vent.Wait()
		best := -1
		for i := range former {
			if feil[i] != nil {
				sist = feil[i]
				late.Store(true) // spyr att neste gong
				continue
			}
			if explained(svar[i], "") {
				return former[i], svar[i], nil
			}
			if best < 0 && len(svar[i]) > 0 {
				best = i
			}
		}
		if best >= 0 {
			return former[best], svar[best], nil
		}
		if sist != nil {
			return "", nil, sist
		}
	}
	return "", nil, nil
}

func (b *Bibliotek) hentJSON(ctx context.Context, adr string,
	ut any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", adr, nil)
	if err != nil {
		return err
	}
	passPrefetch(req)
	svar, err := b.klient.Do(req)
	if err != nil {
		return err
	}
	defer svar.Body.Close()
	if svar.StatusCode == http.StatusNotFound {
		return fmt.Errorf("%s: %w", adr, fs.ErrNotExist)
	}
	if svar.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", adr, svar.Status)
	}
	return json.NewDecoder(svar.Body).Decode(ut)
}

// tydingar set late naar ei av kjeldone ikkje rakk aa svara.
func (b *Bibliotek) tydingar(ctx context.Context, ord, kjelder string,
	late *atomic.Bool) ([]Ordkjelda, error) {
	var svar struct {
		Kjelder []Ordkjelda `json:"kjelder"`
		Late    []string    `json:"late"`
	}
	frist := int64(tydingFrist)
	if d, ok := ctx.Deadline(); ok { // med tid til aa senda svaret
		frist = min(frist, time.Until(d).Milliseconds()-100)
	}
	if isPrefetch(ctx) {
		kjelder = withoutWiktionary(kjelder)
	}
	adr := b.ordbok + "/tyding?ord=" + url.QueryEscape(ord) +
		"&kjelder=" + kjelder + "&frist=" + fmt.Sprint(max(frist, 100))
	whole := wholeBookOf(ctx)
	switch {
	case whole == nil:
	case whole.danish:
		adr += "&articles=later"
	default:
		adr += "&articles=0"
	}
	if err := b.hentJSON(ctx, adr, &svar); err != nil {
		return nil, err
	}
	if whole != nil && whole.danish {
		// Artiklane kjem, men ikkje no: det er ikkje ein feil.
		n := len(svar.Late)
		svar.Late = slices.DeleteFunc(svar.Late,
			func(k string) bool { return k == "dansk" })
		if len(svar.Late) < n {
			whole.pending.Store(true)
		}
	}
	if len(svar.Late) > 0 {
		late.Store(true)
	}
	return svar.Kjelder, nil
}

// ordna set kjeldone i rekkjefylgja for boki. Alle tydingane er med;
// lappen vel sjølv kva han syner (Shown).
func ordna(k []Ordkjelda, rekkje []string) []Ordkjelda {
	sortSources(k, rekkje)
	for i := range k {
		u := distinct(k[i].Uppslag, true)
		for j := range u {
			u[j].Tal = len(u[j].Tydingar)
		}
		k[i].Uppslag = u
		k[i].Linor = reineLinor(k[i].Linor)
	}
	return k
}

func sortSources(k []Ordkjelda, rekkje []string) {
	plass := map[string]int{}
	for i, n := range rekkje {
		plass[n] = i + 1
	}
	rang := func(n string) int {
		if p := plass[n]; p > 0 {
			return p
		}
		return len(rekkje) + 1
	}
	sort.SliceStable(k, func(i, j int) bool {
		return rang(k[i].Kjelde) < rang(k[j].Kjelde)
	})
}

// reineLinor tek burt liner som er meinte for terminalen: adresser og
// rettleiingar um bufferen. Formene stend i bøygningi.
func reineLinor(l []string) []string {
	var ut []string
	for _, s := range l {
		t := strings.TrimSpace(s)
		// Etter «opphav: ikkje lagra» (fyrr «upphav») kjem rettleiingi um aa lagra
		// DDO-sida i bufferen; ho høyrer til terminalen.
		if strings.HasPrefix(t, "opphav: ikkje") ||
			strings.HasPrefix(t, "upphav: ikkje") {
			break
		}
		if t == "" || strings.HasPrefix(s, "  ") ||
			strings.HasPrefix(t, "artikkel:") ||
			strings.HasPrefix(t, "former:") ||
			strings.Contains(t, "http") {
			continue
		}
		ut = append(ut, t)
		if len(ut) == fleireLinor {
			break
		}
	}
	return ut
}

// kjede hentar upphavet fraa /kjede, um tenaren hev det. Han finst
// berre i ein ny slaaupp (kjede.go); utan han vert det tomt. late vert
// sett naar han finst, men ikkje svara: daa veit me ikkje um ordet hev
// noko upphav. Paa fyrehand spyr me ikkje (remember).
func (b *Bibliotek) kjede(ctx context.Context, ord string,
	maal []string, late *atomic.Bool) []Kjedeledd {
	if isPrefetch(ctx) {
		return nil
	}
	var svar struct {
		Kjeder []struct {
			Maal string `json:"maal"`
			Steg []struct {
				Maal   string `json:"maal"`
				Ord    string `json:"ord"`
				Tyding string `json:"tyding"`
			} `json:"steg"`
		} `json:"kjeder"`
		Late bool `json:"late"` // berre det slaaupp hev paa disken
	}
	adr := b.upphav + "/kjede?ord=" + url.QueryEscape(ord) +
		"&maal=" + url.QueryEscape(strings.Join(maal, ","))
	if err := b.hentJSON(ctx, adr, &svar); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			late.Store(true)
		}
		return nil
	}
	if svar.Late {
		late.Store(true)
	}
	val := -1
	for _, m := range maal {
		for i, k := range svar.Kjeder {
			if k.Maal == m && len(k.Steg) > 0 && val < 0 {
				val = i
			}
		}
	}
	if val < 0 {
		return nil
	}
	var ut []Kjedeledd
	for _, s := range svar.Kjeder[val].Steg {
		ut = append(ut, Kjedeledd{s.Maal, s.Ord, s.Tyding})
	}
	return ut
}
