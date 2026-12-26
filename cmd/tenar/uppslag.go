package main

// Uppslaget: eit trykt ord gjeng til slaaupp (/tyding) og, naar han
// finst, til /kjede for upphavet. Tenaren spør, ikkje nettlesaren, so
// det gjeng likt same kvar slaaupp ligg bak framdøra.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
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
	// Rekkja er ordklassone paa staden lesaren trykte, den likaste
	// fyrst (word_class.go).
	Rekkja []string `json:"-"`
	// Lemmas er grunnordi i ei dansk bok, det vanlegaste fyrst: det
	// norske ordet, og so det danske (danish.go).
	Lemmas []string `json:",omitempty"`
	// Chains er upphavet til kvar ordklassa, naar me veit det.
	Chains map[string][]Kjedeledd `json:",omitempty"`
}

// 3: berre uppslag som er ordet sjølv eller ei form av det.
// 4: smaaordi hev ordklassa.
// 5: alle ordklassor er med, og «òg» er ikkje bokstaven G.
// 6: danske bøker slær upp det danske ordet og det norske for det same.
const ordutgaave = 6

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
	Upphav   []string `json:"upphav"`
	Tal      int      `json:"tal"` // tydingar i alt, fyre kutt
}

// Kjedeledd er eitt steg i upphavet: maal og ord.
type Kjedeledd struct {
	Maal, Ord, Tyding string
}

// stuttTyding kortar ei tyding ved eit semikolon, so ho fær plass paa
// ei line: «bølgjerørsle som verkar på høyreorgana; høyrselsinntrykk».
func stuttTyding(t string) string {
	delar := strings.Split(t, ";")
	ut := strings.TrimSpace(delar[0])
	for _, d := range delar[1:] {
		d = strings.TrimSpace(d)
		if len([]rune(ut))+len([]rune(d)) > 64 {
			break
		}
		ut += "; " + d
	}
	return ut
}

// Rekkjefylgja paa kjeldone. Ibsen skreiv dansk-norsk: NAOB hev det
// maalet og siterer honom, og DanNet kuttar tydingane sine av. Aasen: hans
// eigi Ordbog fyrst.
var kjeldeRekkje = map[string][]string{
	"ibsen": {"naob", "ordbokapi", "dansk", "wiktionary", "ordbank",
		"svenska", "aasen"},
	"aasen": {"aasen", "ordbank", "ordbokapi", "naob", "maallekken",
		"wiktionary", "dansk"},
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
	fleireLinor    = 3
)

// rettOrd gjer det trykte ordet klart til uppslag: lang ſ vert s, og
// ein stor fyrstebokstav i eit elles lite ord vert liten (det stod
// fyrst i setningi).
func rettOrd(ord string) string {
	ord = strings.TrimSpace(strings.ReplaceAll(ord, "ſ", "s"))
	r := []rune(ord)
	if len(r) > 1 && unicode.IsUpper(r[0]) &&
		strings.ToLower(string(r[1:])) == string(r[1:]) {
		r[0] = unicode.ToLower(r[0])
	}
	return string(r)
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
// sida ordet stend paa, kva maal det er (maal).
func (b *Bibliotek) bokslag(bok, maal string) string {
	if _, ok := kjeldeRekkje[maal]; ok {
		return maal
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
		return b.slaaUppNorrønt(ctx, ord)
	}
	if isForeign(slag) {
		return b.lookUpForeign(ctx, ord, slag)
	}
	nykel := slag + "|" + ord
	gamal, finst := b.minne.hent(nykel)
	if finst && gamal.heil() {
		return gamal
	}
	side.Utg = ordutgaave
	var late atomic.Bool
	ny := nyForm[strings.ToLower(ord)]
	bylgjor := kandidatar(ord)
	if slag == "ibsen" && (ny == "" ||
		slices.Contains(danishVerbs, strings.ToLower(ord))) {
		lemmas, ok := b.danishLemmas(ctx, ord)
		if ok {
			// Endingane og sisteleden er prøvde. Dei gjev berre
			// feil ord no: «Catilina» er ikkje «lina».
			bylgjor = bylgjor[:1]
		}
		if b.lookUpDanish(ctx, &side, lemmas, &late) {
			side.Late = late.Load()
			b.minne.legg(nykel, side)
			return side
		}
	}
	var vent sync.WaitGroup
	vent.Add(1)
	go func() {
		defer vent.Done()
		side.Kjede = b.kjede(ctx, ord, kjedeMaal[slag])
	}()
	var nye []Ordkjelda
	if ny != "" && tavlemaal[slag] == "da" {
		vent.Add(1)
		go func() {
			defer vent.Done()
			// Svarar ingen her, stend me att med den gamle forma.
			nye, _ = b.tydingar(ctx, ny, tydingKjelder,
				&late)
		}()
	}
	form, k, err := b.fyrsteTreff(ctx, bylgjor, &late)
	vent.Wait()
	side.Late = late.Load()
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
	if slag == "aasen" && !explainedNorwegian(k) {
		// Aasen skriv sjølv paa dansk: «Omſtændighed» stend ikkje i
		// ei norsk ordbok fyrr me veit kva det heiter der.
		lemmas, _ := b.danishLemmas(ctx, ord)
		da := Ordside{Ord: side.Ord, Utg: side.Utg}
		if b.lookUpDanish(ctx, &da, lemmas, &late) &&
			explained(da.Kjelder, "") {
			da.Late = late.Load()
			b.minne.legg(nykel, da)
			return da
		}
	}
	side.Kjelder = ordna(k, kjeldeRekkje[slag])
	if form != ord {
		side.Form = form
		if len(side.Kjede) == 0 {
			side.Kjede = b.kjede(ctx, form, kjedeMaal[slag])
		}
	}
	b.minne.legg(nykel, side)
	return side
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
		if len(ut[i].Uppslag) == 0 {
			ut[i].Linor = append(slices.Clone(ut[i].Linor),
				k.Linor...)
		}
	}
	return ut
}

// slaaUppNorrønt spyr Zoëga, og hentar upphavet til grunnordet han
// fann. Upphavet stend under ǫ hjaa Wiktionary, der Zoëga skriv ö.
func (b *Bibliotek) slaaUppNorrønt(ctx context.Context,
	ord string) Ordside {
	side := Ordside{Ord: ord}
	gamal, finst := b.minne.hent("non|" + ord)
	if finst && gamal.heil() {
		return gamal
	}
	side.Utg = ordutgaave
	var late atomic.Bool
	k, err := b.tydingar(ctx, ord, norrønKjelder, &late)
	side.Late = late.Load()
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
	side.Kjede = b.kjede(ctx, grunn, kjedeMaal["non"])
	b.minne.legg("non|"+ord, side)
	return side
}

// fyrsteTreff spør um formene bylgja for bylgja: alle formene i ei
// bylgja samstundes, og den fyrste i rekkja som gav noko, vinn. Fyrst
// naar ei heil bylgja kom tom att, gjeng me vidare til den neste.
func (b *Bibliotek) fyrsteTreff(ctx context.Context,
	bylgjor [][]string, late *atomic.Bool) (string, []Ordkjelda, error) {
	var sist error
	for _, former := range bylgjor {
		svar := make([][]Ordkjelda, len(former))
		feil := make([]error, len(former))
		var vent sync.WaitGroup
		for i, f := range former {
			vent.Add(1)
			go func(i int, f string) {
				defer vent.Done()
				svar[i], feil[i] = b.tydingar(ctx, f,
					tydingKjelder, late)
			}(i, f)
		}
		vent.Wait()
		heilt := true
		for i := range former {
			if feil[i] != nil {
				sist = feil[i]
				continue
			}
			heilt = false
			if len(svar[i]) > 0 {
				return former[i], svar[i], nil
			}
		}
		if heilt {
			return "", nil, sist // ordboki svarar ikkje i det heile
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
	svar, err := b.klient.Do(req)
	if err != nil {
		return err
	}
	defer svar.Body.Close()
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
	adr := b.ordbok + "/tyding?ord=" + url.QueryEscape(ord) +
		"&kjelder=" + kjelder +
		"&frist=" + fmt.Sprint(tydingFrist)
	if err := b.hentJSON(ctx, adr, &svar); err != nil {
		return nil, err
	}
	if len(svar.Late) > 0 {
		late.Store(true)
	}
	return svar.Kjelder, nil
}

// ordna set kjeldone i rekkjefylgja for boki og kortar kvar av deim.
func ordna(k []Ordkjelda, rekkje []string) []Ordkjelda {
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
	for i := range k {
		// Eitt uppslag per ordklassa, grunnform og kjøn; ei ordbok kann
		// ha same ordet fraa fleire bøker.
		u := k[i].Uppslag[:0:0]
		sett, klassor := map[string]bool{}, map[string]bool{}
		for _, x := range k[i].Uppslag {
			n := x.Klassa + "|" + x.Lemma + "|" + x.Kjoen
			if !sett[n] && (len(u) < fleireUppslag ||
				!klassor[x.Klassa]) {
				sett[n], klassor[x.Klassa] = true, true
				u = append(u, x)
			}
		}
		for j := range u {
			u[j].Tal = len(u[j].Tydingar)
			if len(u[j].Tydingar) > fleireTydingar {
				u[j].Tydingar = u[j].Tydingar[:fleireTydingar]
			}
		}
		k[i].Uppslag = u
		k[i].Linor = reineLinor(k[i].Linor)
	}
	return k
}

// reineLinor tek burt liner som er meinte for terminalen: adresser og
// rettleiingar um bufferen. Formene stend i bøygningi.
func reineLinor(l []string) []string {
	var ut []string
	for _, s := range l {
		t := strings.TrimSpace(s)
		// Etter «upphav: ikkje lagra» kjem rettleiingi um aa lagra
		// DDO-sida i bufferen; ho høyrer til terminalen.
		if strings.HasPrefix(t, "upphav: ikkje") {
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
// berre i ein ny slaaupp (kjede.go); utan han vert det tomt.
func (b *Bibliotek) kjede(ctx context.Context, ord string,
	maal []string) []Kjedeledd {
	var svar struct {
		Kjeder []struct {
			Maal string `json:"maal"`
			Steg []struct {
				Maal   string `json:"maal"`
				Ord    string `json:"ord"`
				Tyding string `json:"tyding"`
			} `json:"steg"`
		} `json:"kjeder"`
	}
	adr := b.upphav + "/kjede?ord=" + url.QueryEscape(ord)
	if b.hentJSON(ctx, adr, &svar) != nil || len(svar.Kjeder) == 0 {
		return nil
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
