package main

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// Matrisa er den tette visingi: maali som kolonnor, fakta som radar. Vil
// ein sjaa kva «bok» gjer paa tvers av maali, er det dette biletet ein er
// ute etter — ikkje sju bolkar under kvarandre.
//
// Kjeldorne legg kvar sine fakta inn i eit Uppslag. Fleire kjeldor kunna
// fylla same kolonna: svensk bøygning kjem frå SAOL og svenske tydingar
// frå SO, men lesaren skal sjaa éi svensk kolonna, ikkje tvo.

// Kolonnerangen segjer kva rekkjefylgd maali stend i. Aasen fyrst av di
// han er domaren, so dei norske norm-ordbøkerne, so NAOB — det store
// historiske verket for den dansk-norske sida — og til slutt grannemaali
// og dei gamle stigi.
//
// Alle kjeldor visa hit; skal ei kolonna flyttast, er det éin stad.
const (
	rangAasen    = 0
	rangNynorsk  = 10
	rangBokmaal  = 20
	rangNaob     = 30
	rangSvensk   = 40
	rangDansk    = 50
	rangNorroent = 60
	rangIslandsk = 70
	rangFoeroysk = 80
	rangFinsk    = 90
)

// Uppslag er alt me veit um eitt ord i eitt maal, frå éi kjelda.
type Uppslag struct {
	Maal     string // kolonna: «Aasen», «nynorsk», «svensk», …
	Kjelde   string // kven som sa det — vert vist naar ein peikar paa cella
	Lemma    string
	Homograf int
	Klassa   ordklassa
	rang     int

	// Knippe er ISLEX-flid'en til det ordet uppslaget høyrer til, eller
	// null naar ingen kjenner det att. Sjaa knippe.go: det er dette som
	// skil «bok» (skrift) fraa «bok» (tre), av di ISLEX alt hev skilt
	// deim paa den islandske sida.
	Knippe int

	// Tables er dei heile tabellane, naar ordet hev fleire: «blokk» er
	// «-a, -er, -ene» eller «-en, -ar, -ane». Former hev alt i hop.
	Tables []Table

	Kjoen    string
	Tydingar []Tyding
	// Doeme er dei dømi som ikkje høyrer til nokor einskild tyding.
	// Ei kjelda som *veit* kva tyding eit døme høyrer til, skal leggja
	// det paa tydingi og ikkje her.
	Doeme  []string
	Lenkja string
	Former map[slot][]string

	// Upphavet varierer med tydingi. «Bok» som skrift og «bok» som tre
	// hava kvar sin etymologi, og ei kolonna som berre held det fyrste
	// ho fann, lyg um det andre. Difor ei liste, merkt med homografen ho
	// høyrer til.
	Upphav []Upphavslekk

	// Sitat er dømi med kjelda paa: forfattar, verk og aar. Dei er det
	// beste materialet til aa sjaa korleis ei form verkeleg vart nytta.
	Sitat []Sitat
}

// Upphavslekk er ein etymologi og kva homograf han høyrer til.
type Upphavslekk struct {
	Homograf int    `json:"homograf,omitempty"`
	Tekst    string `json:"tekst"`
}

// Sitat er eit bruksdøme med kjelda. Aar er streng av di sume kjeldor
// skriva «1865» og andre «1865–70».
type Sitat struct {
	Maal      string `json:"maal"`
	Tekst     string `json:"tekst"`
	Forfattar string `json:"forfattar,omitempty"`
	Verk      string `json:"verk,omitempty"`
	Aar       string `json:"aar,omitempty"`

	// Slag skil sjangrane. Ein «sentens» er ei linja ein redaktør hev
	// valt ut til aa staa yver uppslagsordet — Svensk ordbok hev ein for
	// dei fleste orda sine, og det er den slags linja ein hugsar. Eit
	// «dikt» er ei verselinja. Eit «sitat» er eit vanlegt bruksdøme.
	Slag string `json:"slag,omitempty"`

	// Klassa er ordklassa uppslaget sitatet kom frå hadde. Ho lyt fylgja
	// med, so sitati kann standa i same bolken som bøygningi dei høyra
	// til, og ikkje verta gjentekne under kvar ordklassa.
	Klassa string `json:"klassa,omitempty"`

	// Samling er namnet paa sitatsamlingi, um sitatet kjem or ei. Det
	// høyrer daa til ordet, og ikkje til ei tyding i ei ordbok.
	Samling string `json:"collection,omitempty"`
}

func nyttUppslag(maal, kjelde, lemma string, klassa ordklassa, rang int) *Uppslag {
	return &Uppslag{
		Maal: maal, Kjelde: kjelde, Lemma: lemma,
		Klassa: klassa, rang: rang,
		Former: map[slot][]string{},
	}
}

func (u *Uppslag) legg(s slot, form string) {
	form = strings.TrimSpace(form)
	if s == slotUkjend || form == "" {
		return
	}
	for _, f := range u.Former[s] {
		if strings.EqualFold(f, form) {
			return
		}
	}
	u.Former[s] = append(u.Former[s], form)
}

// leggTyding legg ei tyding utan døme. Kjeldor som kjenner dømi sine
// skal bruka leggTydingMed i staden.
func (u *Uppslag) leggTyding(t string) { u.leggTydingMed(t) }

// leggTydingMed legg ei tyding med dømi som høyra til henne.
func (u *Uppslag) leggTydingMed(tekst string, doeme ...string) *Tyding {
	if strings.TrimSpace(tekst) == "" && len(doeme) == 0 {
		return nil
	}
	ny := nyTyding(tekst, doeme...)
	ny.Homograf = u.Homograf
	ny.Kjelde = u.Kjelde
	if i := finnTyding(u.Tydingar, ny.Tekst); i >= 0 {
		for _, d := range ny.Doeme {
			u.Tydingar[i].leggDoeme(d)
		}
		return &u.Tydingar[i]
	}
	u.Tydingar = append(u.Tydingar, ny)
	return &u.Tydingar[len(u.Tydingar)-1]
}

// leggHeilTyding legg ei ferdig tyding inn med alt ho ber: nummeret,
// merki, dømi, sitati og — viktigast — kven som sa henne.
func (u *Uppslag) leggHeilTyding(t Tyding) {
	if t.tom() {
		return
	}
	if t.Kjelde == "" {
		t.Kjelde = u.Kjelde
	}
	if i := finnTyding(u.Tydingar, t.Tekst); i >= 0 && u.Tydingar[i].Kjelde == t.Kjelde {
		for _, d := range t.Doeme {
			u.Tydingar[i].leggDoeme(d)
		}
		for _, c := range t.Sitat {
			u.Tydingar[i].Sitat = append(u.Tydingar[i].Sitat, c)
		}
		return
	}
	u.Tydingar = append(u.Tydingar, t)
}

func (u *Uppslag) leggDoeme(d string) {
	if d = strings.TrimSpace(d); d != "" && !finst(u.Doeme, d) {
		u.Doeme = append(u.Doeme, d)
	}
}

// leggUpphav legg til ein etymologi um han ikkje alt stend der.
func (u *Uppslag) leggUpphav(tekst string) {
	tekst = utvidStuttform(strings.TrimSpace(tekst))
	if tekst == "" {
		return
	}
	for _, e := range u.Upphav {
		if strings.EqualFold(e.Tekst, tekst) {
			return
		}
	}
	u.Upphav = append(u.Upphav, Upphavslekk{Homograf: u.Homograf, Tekst: tekst})
}

// utanGaasaugo tek av sitatteikni kjelda alt hev sett kring teksten.
//
// Kvar ordbok gjer sitt: NAOB skriv rett fram, Wikiquote legg «» kring,
// somme legg " " og somme dei krokute “ ”. Set me vaare eigne utanpaa
// utan aa sjaa etter, fær me «« … »» eller «" … "». Teksten skal koma
// naken hit; teikni set me sjølve, éin gong, der han vert vist.
//
// Ho gjeng i rundar, av di eit sitat kann ha tvo lag: «"..."».
func utanGaasaugo(s string) string {
	par := [][2]string{{"«", "»"}, {"\u201c", "\u201d"}, {"\"", "\""}, {"\u00bb", "\u00ab"}}
	for {
		fyre := s
		s = strings.TrimSpace(s)
		for _, p := range par {
			if len(s) > len(p[0])+len(p[1]) &&
				strings.HasPrefix(s, p[0]) && strings.HasSuffix(s, p[1]) {
				s = s[len(p[0]) : len(s)-len(p[1])]
			}
		}
		if s == fyre {
			return strings.TrimSpace(s)
		}
	}
}

func (u *Uppslag) leggSitat(s Sitat) {
	s.Tekst = utanGaasaugo(s.Tekst)
	if s.Tekst == "" {
		return
	}
	s.Maal = u.Maal
	for _, g := range u.Sitat {
		if strings.EqualFold(g.Tekst, s.Tekst) {
			return
		}
	}
	u.Sitat = append(u.Sitat, s)
}

// upphavMaks er kor mange ulike etymologiar ei celle fær visa. Fleire enn
// tri er ikkje til aa lesa i ein tabell; resten stend i den fulle
// utskrifti under kvar kjelda.
const upphavMaks = 3

// upphavTekst skriv upphavet ut.
//
// Eit ord kann hava fleire etymologiar — «bok» som skrift og «bok» som tre
// er ikkje same ordet — og daa skal cella visa baae, merkte med kvar sin
// homograf. Men homografnummeri er ordboki sitt eige system: Nynorskordboka
// si «bok 1» er ikkje naudsynleg Norsk Ordbok si. Difor vert berre den
// fyrste etymologien per nummer teken med, og nummeret vert berre sett paa
// naar det verkeleg er fleire aa skilja millom.
func (u *Uppslag) upphavTekst() string {
	sedd := map[int]bool{}
	var valde []Upphavslekk
	for _, e := range u.Upphav {
		if sedd[e.Homograf] {
			continue
		}
		sedd[e.Homograf] = true
		valde = append(valde, e)
	}
	// Er nokon nummererte, er dei unummererte (Wiktionary og liknande)
	// berre ei attgjeving av det same og kann sløppast.
	if len(valde) > 1 {
		var berreNummer []Upphavslekk
		for _, e := range valde {
			if e.Homograf > 0 {
				berreNummer = append(berreNummer, e)
			}
		}
		if len(berreNummer) > 0 {
			valde = berreNummer
		}
	}

	sort.SliceStable(valde, func(i, j int) bool { return valde[i].Homograf < valde[j].Homograf })

	var b []string
	for i, e := range valde {
		if i >= upphavMaks {
			b = append(b, "…")
			break
		}
		if len(valde) > 1 && e.Homograf > 0 {
			b = append(b, homografMerke(e.Homograf)+" "+e.Tekst)
		} else {
			b = append(b, e.Tekst)
		}
	}
	return strings.Join(b, " · ")
}

func (u *Uppslag) tomt() bool {
	return len(u.Former) == 0 && len(u.Tydingar) == 0 && len(u.Doeme) == 0 &&
		len(u.Upphav) == 0 && len(u.Sitat) == 0 && u.Kjoen == ""
}

func finst(v []string, s string) bool {
	for _, x := range v {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}

// ---- matrisa ----

type Rute struct {
	Tekst  string `json:"tekst"`
	Kjelde string `json:"kjelde,omitempty"`
	Lang   bool   `json:"lang,omitempty"` // skal klippast av og kunna foldast ut
	// Merke er ein liten lapp inne i ruta, t.d. «riksmål» der ei rute
	// dekkjer tvo spaltor.
	Merke string `json:"merke,omitempty"`
	// Kolspenn er kor mange spaltor ruta dekkjer. 0 og 1 tyder ei.
	Kolspenn int `json:"kolspenn,omitempty"`
}

type Kolonne struct {
	Maal string `json:"maal"`
	// Vis er det spalta heiter i hovudet. I ein bøygningstabell deler
	// spaltone resultati etter *maal*, og daa skal NAOB heita riksmaal —
	// det er maalet han fører. I brukspalta deler dei etter *kjelda*, og
	// der er NAOB namnet paa boki og skal standa som det er.
	Vis string `json:"vis,omitempty"`
	// Kjelda er namnet paa ordboki — «Bokmålsordboka», «Den Danske
	// Ordbog», «Svensk ordbok». I brukspalta er det kjelda som deler
	// resultati, ikkje maalet, og daa skal boki heita det ho heiter, paa
	// sitt eige maal.
	Kjelda string `json:"kjelda,omitempty"`
	Lenkja string `json:"lenkja,omitempty"`
	Lemma  string `json:"lemma"`
	Merke  string `json:"merke,omitempty"` // homografteiknet
	// Rot er kva ordet i denne spalta kjem av, og Framand segjer at det
	// er ei anna rot enn den jamføringsmaalet hev. Sjaa merkFramande.
	Rot     string `json:"rot,omitempty"`
	Framand bool   `json:"framand,omitempty"`

	// Tydingar er spalta sine eigne tydingar, med dømi og sitati sine.
	// Dei stend her og ikkje berre som radar i tabellen, av di ei rad
	// tvers yver ti spaltor slit bandet millom tyding og døme: rad
	// «tyding 1» og rad «døme 1» kjenner ikkje kvarandre. Bruk() les
	// difor herifraa.
	Tydingar []Tyding `json:"tydingar,omitempty"`

	// Tables er dei heile maatane aa bøygja ordet paa, naar det er
	// fleire. Rutone i Radar hev alle formene i hop.
	Tables []Table `json:"tables,omitempty"`
}

type MRad struct {
	Namn  string `json:"namn"`
	Bolk  string `json:"bolk"` // «bøygning», «um ordet», «tyding», «døme»
	Ruter []Rute `json:"ruter"`
}

type Matrise struct {
	Klasse   string    `json:"klassa"`
	Kolonnor []Kolonne `json:"kolonnor"`
	Radar    []MRad    `json:"radar"`
	// Utelatne er dei spaltone me tok ut av samanlikningi, med grunnen.
	// Dei stend som ei lina under tabellen — ingen ting skal kverva utan
	// at det vert sagt frå.
	Utelatne []string `json:"utelatne,omitempty"`
	// Aaleine segjer at berre éi kjelda kjenner ordet i denne bolken.
	// Daa er tabellen ei ordgrein og ikkje ei jamføring, og skal syna
	// seg fram som det.
	Aaleine bool `json:"aaleine,omitempty"`

	// Jamfor er maalet samanlikningi er ankra i. Merket og mynsteret
	// skal lesast av *det* maalet: slær ein upp med landsmaalet som
	// anker, er «bok» eit sterkt hokjønsord med -i og -er, endaa
	// statsnynorsken skriv «boka».
	Jamfor string `json:"jamfor,omitempty"`

	// Knippe er det ordet tabellen handlar um. Han er tom naar ingen
	// ISLEX-artikkel kjennest ved lemmaet — sjaa knippe.go.
	Knippe *Knippe `json:"knippe,omitempty"`
}

// Tittel er namnet paa tabellen: kva ord han handlar um, ikkje berre kva
// ordklassa. Er knippet ankra, stend det islandske uppslagsordet der, av
// di det er *det* som skil dei tvo «bok»-ordi fraa kvarandre.
func (m Matrise) Tittel() string {
	if m.Knippe == nil || m.Knippe.Uankra || m.Knippe.Islemma == "" {
		return ""
	}
	return m.Knippe.Islemma
}

// Islenkja er adressa til den islandske artikkelen knippet er ankra i.
//
// Det islandske ordet er ikkje ei tyding men ein nykel: det er han som
// segjer at «bog» og «bok» er same ordet. Daa skal ein kunna gaa dit og
// sjaa etter sjølv.
func (m Matrise) Islenkja() string {
	if m.Tittel() == "" {
		return ""
	}
	// Adressa er bygd paa artikkelnummeret og ikkje paa ordet: nummeret
	// er det som skil dei tvo «bók»-artiklane fraa kvarandre, og eit
	// ordsøk hadde ført til ei liste og ikkje til artikkelen. Utan
	// maalkode syner sida alle maali paa ein gong.
	return fmt.Sprintf("https://islex.arnastofnun.is/is/ord/%d", m.Knippe.Flid)
}

// Jamføringsmaalet er det maalet samanlikningi er ankra i.
//
// Ei matrise som berre stiller upp ord med same skrivemaaten, lyg um
// falske vener. Islandsk «kar» er ein bil, ikkje eit kjerald; svensk
// «glas» kjem frå lågtysk der Aasen fører det norrøne «gler». Skal
// spaltone tyda noko, lyt dei jamførast med ei — og landsmaalet er det
// naturlege ankeret i dette verktøyet.
const jamfoerVanleg = "Aasen"

// jamfoerbare er dei maali ein kann ankra samanlikningi i.
var jamfoerbare = []string{"Aasen", "nynorsk", "bokmål", "NAOB", "svensk", "dansk",
	"islandsk", "føroysk"}

// byggMatriser slær saman uppslagi og set upp ei matrise per ord.
//
// Per *ord*, ikkje per ordklassa. Det var ordklassa fyrr, og daa hamna
// tvo ulike ord i same rutenettet so snart dei var av same slaget: slo
// ein upp «bog» med dansk som jamføringsmaal, stod boki, skrifti og
// bogen paa dyret i ein og same tabellen, og tabellen sa dermed at dei
// var eitt ord med mange former. Knippet skil deim — sjaa knippe.go.
func byggMatriser(ord, jamfor string, alle []Uppslag, knippen []Knippe) []Matrise {
	if jamfor == "" {
		jamfor = jamfoerVanleg
	}
	// Steg 1: slaa saman uppslag som høyra til same kolonna.
	//
	// Nykelen er maalet og ordklassa — ikkje homografen. Ordbanken deler
	// «bok» i tvo artiklar, Nynorskordboka i éin, Aasen i tvo andre; skulle
	// kvar av deim faa si kolonna, vart det seks norske kolonnor og ingi
	// samanlikning. I staden fær nynorsk éi kolonna, og formerne og
	// tydingarne frå alle artiklarne stend samla der. Vil ein sjaa kva som
	// høyrer til kva, stend det uavkorta under «alt frå kvar kjelda».
	//
	// Kjønet er med i nykelen naar det skil tvo ord — sjaa bolkinndeling.
	type nykel struct {
		knippe int
		maal   string
		bolk   string
	}
	iBolk := bolkinndeling(alle)
	samla := map[nykel]*Uppslag{}
	var orden []nykel
	sortert := append([]Uppslag(nil), alle...)
	sort.SliceStable(sortert, func(i, j int) bool {
		return sortert[i].Homograf < sortert[j].Homograf
	})
	for i := range sortert {
		u := sortert[i]
		if u.Klassa == klasseUkjend || u.tomt() {
			continue
		}
		// Det norrøne skjemaet stend i upphavsruta, der det høyrer heime
		// — soga um ordet. Ei norrøn kolonna i bøygningstabellen med er
		// same kunnskapen ein gong til, og han et høgd.
		if u.Maal == "norrønt" {
			continue
		}
		// Kjønet deler bolken berre naar ingen hev sagt at det er eitt
		// ord. Inne i eit ankra knippe *hev* ISLEX sagt det, og daa er
		// ulikt kjøn ei upplysning og ikkje eit skilje: dansk «bog» er
		// felleskjøn og nynorsk «bok» hokjøn, og nett den skilnaden er
		// det ein kjem for aa sjaa. Delte me paa honom, stod dei tvo i
		// kvar si tavla og kunde ikkje jamførast.
		bolk := iBolk(u)
		if u.Knippe != 0 {
			bolk = u.Klassa.namn()
		}
		n := nykel{u.Knippe, u.Maal, bolk}
		f := samla[n]
		if f == nil {
			kopi := u
			kopi.Former = map[slot][]string{}
			for s, v := range u.Former {
				kopi.Former[s] = append([]string(nil), v...)
			}
			samla[n] = &kopi
			orden = append(orden, n)
			continue
		}
		for s, v := range u.Former {
			for _, x := range v {
				f.legg(s, x)
			}
		}
		if len(f.Tables) == 0 {
			f.Tables = u.Tables
		}
		for _, t := range u.Tydingar {
			// Heile tydingi, ikkje berre teksti. Fyrr gjekk ho gjenom
			// leggTydingMed, og der fekk ho kjelda til *kolonna* — so
			// snart tvo ordbøker var fletta, visste ingi tyding kven
			// som hadde sagt henne, og merket vart ei røys som «ISLEX ·
			// Norsk ordbank ← ISLEX skrift · Nynorskordboka ← …».
			// Nummeret og sitati fylgja med av same grunnen.
			f.leggHeilTyding(t)
		}
		for _, d := range u.Doeme {
			f.leggDoeme(d)
		}
		for _, e := range u.Upphav {
			f.leggUpphav(e.Tekst)
			// Merkinga skal fylgja den kjelda lekken kom frå.
			f.Upphav[len(f.Upphav)-1].Homograf = e.Homograf
		}
		for _, s := range u.Sitat {
			f.leggSitat(s)
		}
		if f.Kjoen == "" {
			f.Kjoen = u.Kjoen
		} else if u.Kjoen != "" && !sameKjoen(f.Kjoen, u.Kjoen) {
			f.Kjoen += " · " + u.Kjoen
		}
		if f.Lenkja == "" {
			f.Lenkja = u.Lenkja
		}
		if !strings.Contains(f.Kjelde, u.Kjelde) {
			f.Kjelde += ", " + u.Kjelde
		}
		// Kolonna skal heita det ordet ein slo upp, ikkje kva som helst
		// lemma som kom fyrst: «dansk hus», ikkje «dansk hu» av di «hus»
		// tilfeldigvis ogso er eigeform av «hu».
		if !jamnt(f.Lemma, ord) && jamnt(u.Lemma, ord) {
			f.Lemma = u.Lemma
		}
	}

	// Steg 2: ei matrise per knippe og bolk.
	//
	// Rekkjefylgdi er knippi fyrst, i den rekkja ISLEX gav deim, og dei
	// uankra uppslagi sist. Det brukaren skreiv er det fyrste knippet,
	// so det han leita etter stend øvst.
	type bolknykel struct {
		knippe int
		bolk   string
	}
	etterBolk := map[bolknykel][]*Uppslag{}
	var bolkar []bolknykel
	for _, n := range orden {
		b := bolknykel{n.knippe, n.bolk}
		if _, sedd := etterBolk[b]; !sedd {
			bolkar = append(bolkar, b)
		}
		etterBolk[b] = append(etterBolk[b], samla[n])
	}
	rang := knippeRang(knippen)
	sort.SliceStable(bolkar, func(i, j int) bool {
		return rang(bolkar[i].knippe) < rang(bolkar[j].knippe)
	})

	var ut []Matrise
	for _, b := range bolkar {
		rader := etterBolk[b]
		m, ok := éiMatrise(rader[0].Klassa, rader)
		if !ok {
			continue
		}
		m.Klasse = b.bolk
		m.Knippe = finnKnippeMed(knippen, b.knippe)
		// Siktingi tek burt spaltor med eit anna lemma enn fleirtalet.
		// Inne i eit knippe er det gale: ulike lemma er *poenget* der —
		// det danske «bog» og det nynorske «bok» er same ordet, og
		// ISLEX hev alt sagt det. Berre der ingen hev sagt noko.
		if m.Knippe == nil || m.Knippe.Uankra {
			m.Utelatne = siktSpaltor(&m, ord)
		}
		m.Jamfor = jamfor
		merkFramande(&m, rader, ord, jamfor)
		ut = append(ut, m)
	}
	return ut
}

// knippeRang gjev sorteringsverdet til eit knippe: den rekkja ISLEX gav
// deim, og dei uankra uppslagi sist.
func knippeRang(knippen []Knippe) func(int) int {
	rang := map[int]int{}
	for i, k := range knippen {
		if k.Flid != 0 {
			rang[k.Flid] = i
		}
	}
	return func(flid int) int {
		if r, ja := rang[flid]; ja {
			return r
		}
		return len(knippen) + 1
	}
}

// finnKnippeMed hentar knippet med dette nummeret. Nil naar uppslagi ikkje
// er ankra i noko knippe.
func finnKnippeMed(knippen []Knippe, flid int) *Knippe {
	for i := range knippen {
		if knippen[i].Flid == flid {
			return &knippen[i]
		}
	}
	return nil
}

// siktSpaltor tek ut dei spaltone som handlar um eit anna uppslagsord.
//
// Slær ein upp «hug», svarar den danske fullformlista med lemmaet
// «hugge» — «hug» er imperativ av det. Men «hugge» er aa hogga, og
// «huga» er aa hava hug til; det er tvo ord, og dei skal ikkje standa i
// same tabellen berre av di den eine hev ei bøygd form som ser ut som den
// hine.
//
// Prøven er lemmaet, ikkje upphavet: eit upphav kann vanta, men eit lemma
// stend der alltid. Ei spalta lyt anten bera det ordet ein slo upp, eller
// det lemmaet dei fleste spaltone er samde um. Ho som gjer korkje, handlar
// um noko anna.
func siktSpaltor(m *Matrise, ord string) []string {
	if len(m.Kolonnor) < 3 {
		return nil // for faa til aa vita kva som er fleirtalet
	}
	tal := map[string]int{}
	for _, k := range m.Kolonnor {
		tal[lemmanykel(k.Lemma)]++
	}
	fleirtal, mest := "", 0
	for l, t := range tal {
		if t > mest {
			fleirtal, mest = l, t
		}
	}
	if mest < 2 {
		return nil
	}

	var utelatne []string
	haldne := m.Kolonnor[:0:0]
	behald := make([]bool, len(m.Kolonnor))
	for i, k := range m.Kolonnor {
		l := lemmanykel(k.Lemma)
		behald[i] = l == fleirtal || l == lemmanykel(ord) || l == ""
		if behald[i] {
			haldne = append(haldne, k)
			continue
		}
		utelatne = append(utelatne, k.Maal+" "+k.Lemma)
	}
	if len(utelatne) == 0 {
		return nil
	}
	m.Kolonnor = haldne
	for i := range m.Radar {
		nye := m.Radar[i].Ruter[:0:0]
		for j, r := range m.Radar[i].Ruter {
			if j < len(behald) && behald[j] {
				nye = append(nye, r)
			}
		}
		m.Radar[i].Ruter = nye
	}
	return utelatne
}

// merkFramande merkjer dei spaltone som kjem av ei anna rot enn
// jamføringsmaalet.
//
// Prøven er upphavet, ikkje skrivemaaten. Tvo ord som er skrivne likt kann
// vera tvo ord — «kar» er eit kjerald hjaa oss og ein bil paa islandsk —
// og skrivemaaten aaleine kann ikkje skilja deim. Upphavet kann: peikar dei
// tvo paa kvar si rot, er dei kvart sitt ord.
//
// Veit me ikkje upphavet paa ei av sidorne, segjer me ingen ting. Eit
// ope spursmaal er ikkje eit svar.
func merkFramande(m *Matrise, rader []*Uppslag, ord, jamfor string) {
	// Heile kjeda, ikkje berre fyrste steget. Nynorsk stoggar ved lågtysk
	// «glas», medan Wiktionary fører svensk gjenom gamalsvensk fyrst — dei
	// tvo møtast eit steg lenger inne, og daa er det same ordet. Berre
	// naar kjedone ikkje møtast nokon stad, er det tvo ord.
	kjeda := func(u *Uppslag) map[string]bool {
		ut := map[string]bool{}
		for _, st := range finnRotsteg(u.upphavTekst()) {
			if st.sidestykke {
				continue
			}
			o := st.ord
			if o == "" {
				o = ord // «fra lavtysk» utan ord etter: det er dette ordet
			}
			ut[st.wiki+"\x00"+rotnykel(st.wiki, o)] = true
		}
		return ut
	}

	var anker map[string]bool
	for _, u := range rader {
		if u.Maal == jamfor {
			anker = kjeda(u)
			break
		}
	}
	if len(anker) == 0 {
		return
	}

	for i := range m.Kolonnor {
		if m.Kolonnor[i].Maal == jamfor {
			continue
		}
		for _, u := range rader {
			if u.Maal != m.Kolonnor[i].Maal {
				continue
			}
			hi := kjeda(u)
			if len(hi) == 0 {
				break // veit me ikkje, segjer me ingen ting
			}
			møtast := false
			for n := range hi {
				if anker[n] {
					møtast = true
					break
				}
			}
			_, w, o := finnRotord(u.upphavTekst())
			if o == "" && w != "" {
				o = ord
			}
			m.Kolonnor[i].Rot, m.Kolonnor[i].Framand = o, !møtast
			break
		}
	}
}

func éiMatrise(k ordklassa, rader []*Uppslag) (Matrise, bool) {
	// Maali stend i fast rekkjefylgd: Aasen fyrst, so nynorsk, bokmaal,
	// svensk, dansk, og dei gamle maali sist.
	sort.SliceStable(rader, func(i, j int) bool { return rader[i].rang < rader[j].rang })

	m := Matrise{Klasse: k.namn()}
	for _, u := range rader {
		m.Kolonnor = append(m.Kolonnor, Kolonne{
			Maal: u.Maal, Vis: maalNamn(u.Maal), Kjelda: u.Kjelde,
			Lenkja: kjeldeLenkje(u.Kjelde, u.Lemma), Lemma: u.Lemma,
			Tydingar: u.Tydingar, Tables: severalTables(u.Tables),
		})
	}

	legg := func(bolk, namn string, hent func(*Uppslag) (string, bool)) {
		rad := MRad{Namn: namn, Bolk: bolk}
		noko := false
		for _, u := range rader {
			t, lang := hent(u)
			if t != "" {
				noko = true
			}
			rad.Ruter = append(rad.Ruter, Rute{Tekst: t, Kjelde: u.Kjelde, Lang: lang})
		}
		if noko {
			m.Radar = append(m.Radar, rad)
		}
	}

	legg("um ordet", "kjøn", func(u *Uppslag) (string, bool) { return u.Kjoen, false })
	// Upphavet stend i sin eigen bolk yverst paa sida; ei rad til her
	// ville berre segja det same ein gong til og eta høgd.

	for _, s := range slotRekkja[k] {
		s := s
		legg("bøygning", slotNamn[s], func(u *Uppslag) (string, bool) {
			f := u.Former[s]
			if s == infinitiv {
				f = medInfinitivsmerke(u.Maal, f)
			}
			return strings.Join(f, " · "), false
		})
	}

	// Tydingar og døme fær kvar sine radar, so nummer 1 hjaa svenskarne
	// stend attmed nummer 1 hjaa danskarne.
	for i := 0; i < flestAv(rader, func(u *Uppslag) int { return len(u.Tydingar) }) && i < 3; i++ {
		i := i
		namn := "tyding"
		if i > 0 {
			namn = "tyding " + homografMerke(i+1)
		}
		legg("tyding", namn, func(u *Uppslag) (string, bool) {
			if i < len(u.Tydingar) {
				return u.Tydingar[i].full(), true
			}
			return "", false
		})
	}
	for i := 0; i < flestAv(rader, func(u *Uppslag) int { return len(u.Doeme) }) && i < 2; i++ {
		i := i
		namn := "døme"
		if i > 0 {
			namn = "døme " + homografMerke(i+1)
		}
		legg("døme", namn, func(u *Uppslag) (string, bool) {
			if i < len(u.Doeme) {
				return u.Doeme[i], true
			}
			return "", false
		})
	}
	legg("um ordet", "artikkel", func(u *Uppslag) (string, bool) { return u.Lenkja, false })

	// Ei kolonna er ikkje ei samanlikning, men det er ikkje det same som
	// inkje. Norsk Ordbok er den einaste som kjenner namnordet «ake»
	// («lort, skit») — kastar me bolken av di ingen annan hev han, kastar
	// me nett det ordboki visste og dei hine ikkje. Verktøyet er ein
	// lesar fyrst og ei samanlikning etterpaa: bolken stend, merkt med
	// at han berre hev éi kjelda.
	m.Aaleine = len(m.Kolonnor) < 2
	return m, len(m.Kolonnor) > 0 && len(m.Radar) > 0
}

// Boygningsradar er berre dei radene som segja noko um formi.
//
// Tyding og døme er bruk, ikkje bøygning, og dei stend i brukspalta. Skal
// ein sjaa kva formerne gjera paa tvers av maali, skal ein sjaa det utan
// aa lesa seg gjenom tri tydingsrader fyrst.
func (m Matrise) Boygningsradar() []MRad {
	var ut []MRad
	for _, r := range m.Radar {
		if r.Bolk == "bøygning" || r.Namn == "kjøn" {
			ut = append(ut, r)
		}
	}
	return ut
}

// Brukspalte er alt eitt maal hev aa segja um kva ordet tyder og korleis
// det vert nytta.
type Brukspalte struct {
	Maal     string
	Lemma    string
	Tydingar []Tyding
	// Doeme er dei dømi som ikkje høyra til nokor einskild tyding.
	Doeme  []string
	Lenkja string
}

// Brukstyding er ei tyding delt i dei tri delarne ho er sett saman av.
//
// Ordbøkerne skriva alt i ei einaste setning: fyrst bruksmerki
// («overført, nedsettende»), so sjølve tydingi, so tilvisingarne («som
// etterledd i ord som badekar, kokekar, saltkar»). Tilvisingarne er ofte
// lengre enn tydingi og stend att og att under kvar tyding.
//
// Skilde frå kvarandre kann merki verta smaa lappar, tydingi standa aaleine
// i full skrift, og tilvisingarne dempast — same innhaldet paa mindre plass.
type Brukstyding struct {
	Merke        []string `json:"merke,omitempty"`
	Kvalifikator []string `json:"kvalifikator,omitempty"`
	Tekst        string   `json:"tekst"`
	Jamfor       string   `json:"jamfor,omitempty"`
}

// bruksmerke er dei innleiande merkelappane ordbøkerne set framfyre ei
// tyding. Lista er stengd med vilje: eit ord som ikkje stend her, er ein
// del av tydingi og skal ikkje rivast ut.
// bruksmerke er lappar som segja *korleis* ordet vert nytta: kva
// register det høyrer til, eller kva fag det er heime i. Dei stend
// aaleine og tyda noko aaleine — «botanikk», «overført», «nedsetjande».
var bruksmerke = map[string]bool{
	"overført": true, "overf.": true, "overf": true, "billedlig": true,
	"nedsettende": true, "nedsetjande": true, "spøkefullt": true, "spøkjande": true,
	"dialekt": true, "dialektalt": true, "målførd": true, "i målføre": true,
	"gammeldags": true, "gamaldags": true, "foreldet": true, "forelda": true,
	"sjelden": true, "sjeldan": true, "lite brukt": true, "lidet brugl.": true,
	"høgtidleg": true, "høytidelig": true, "poetisk": true, "bibelsk": true,
	"refl": true, "refl.": true, "refleksivt": true, "upersonleg": true,
	"psykologi": true, "medisin": true, "jus": true, "juridisk": true,
	"sjøfart": true, "militært": true, "teknikk": true, "skogbruk": true,
	"botanikk": true, "zoologi": true, "kjemi": true, "fysikk": true,
	"matematikk": true, "musikk": true, "religion": true, "sport": true,
	"anatomi": true, "typografi": true, "biologi": true, "teologi": true,
	"filosofi": true, "grammatikk": true, "språkvitenskap": true,
}

// innskrenkingsord er noko heilt anna, og laag fyrr i same lista.
//
// «særleg» er ikkje ein merkelapp paa lina med «botanikk». Han segjer
// ingen ting aaleine: han innskrenkar det som kjem etter honom —
// «særleg om eldre skrifter», «serl i sms». Stod han som eigen lapp,
// las han seg som eit fagfelt, og innskrenkingi hans hamna ein annan
// stad. Difor vert han lagd framfyre kvalifikatoren der han høyrer
// heime, og aldri sett som lapp.
var innskrenkingsord = map[string]bool{
	"særlig": true, "særleg": true, "især": true, "serleg": true,
	"serl": true, "serl.": true, "oftast": true, "ofte": true,
	"mest": true, "helst": true, "vanleg": true, "vanl": true,
	"stundom": true, "gjerne": true, "iblant": true,
}

// tilvisingsord opnar den delen av ei tyding som peikar burt paa andre ord.
// «som etterledd i ord som balltre, hespetre» stod her fyrr. Det er
// ikkje ei tilvising: ordboki peikar ikkje burt paa eit anna ord, ho
// segjer kva ordet tyder naar det stend sist i ei samansetjing. Det er
// ei tyding, med sitt eige nummer og sine eigne døme, og skal lesast
// som ei.
var tilvisingsord = []string{
	"jamfør", "jamfor", "jfr", "jf.", "sjå", "sjaa", "see ", "smh med",
	"samanheng med", "sammenheng med", "motsett", "motsatt", "mots.",
}

// reinsTyding deler ei tyding i merke, tekst og tilvising.
func reinsTyding(raa string) Brukstyding {
	t := Brukstyding{Tekst: strings.TrimSpace(raa)}

	// Merki fyrst: ein komma-runde av kjende lappar heilt i byrjingi.
	var innskrenking []string
	for {
		hovud, rest, funne := strings.Cut(t.Tekst, ",")
		if !funne {
			break
		}
		laag := strings.ToLower(strings.TrimSpace(hovud))
		switch {
		case bruksmerke[laag]:
			t.Merke = append(t.Merke, strings.TrimSpace(hovud))
		case innskrenkingsord[laag]:
			innskrenking = append(innskrenking, strings.TrimSpace(hovud))
		default:
			goto ferdig
		}
		t.Tekst = strings.TrimSpace(rest)
	}
ferdig:
	// Eit einsleg ord utan komma etter seg tel ogso, men berre naar det
	// stend meir etter honom.
	for {
		hovud, rest, funne := strings.Cut(t.Tekst, " ")
		if !funne || strings.TrimSpace(rest) == "" {
			break
		}
		laag := strings.ToLower(hovud)
		switch {
		case bruksmerke[laag]:
			t.Merke = append(t.Merke, hovud)
		case innskrenkingsord[laag]:
			innskrenking = append(innskrenking, hovud)
		default:
			goto vidare
		}
		t.Tekst = strings.TrimSpace(rest)
	}
vidare:

	// So innskrenkingi, um ho stend fyrst og endar paa kolon.
	//
	// «brukt som adverb: … », «i bunden form eintal: …», «om eldre
	// skrifter: …» er ikkje tydingar; dei segja naar tydingi gjeld.
	// Kolonet er ordboki si eigi grensa, og me fylgjer henne.
	//
	// Men berre naar innskrenkingi byrjar med eit av dei ordi ei
	// innskrenking byrjar med. «finnes, eksistere om person:» byrjar
	// med tydingi, og daa skal ho ikkje rivast i tvo. Og «som etterledd
	// i ord som lommebok» hev ikkje kolon i det heile — det *er* tydingi,
	// og skal standa som ho.
	if k, rest, ja := skiljKvalifikator(t.Tekst); ja {
		if len(innskrenking) > 0 {
			k = strings.Join(innskrenking, " ") + " " + k
			innskrenking = nil
		}
		t.Kvalifikator = append(t.Kvalifikator, k)
		t.Tekst = rest
	}
	// Er det ingi innskrenking aa henga honom paa, høyrer ordet til
	// teksti. «særleg» aaleine i eit band segjer ikkje noko; framfyre
	// tydingi gjer han det.
	if len(innskrenking) > 0 {
		t.Tekst = strings.TrimSpace(strings.Join(innskrenking, " ") + " " + t.Tekst)
	}

	// Tilvisingarne sist.
	laag := strings.ToLower(t.Tekst)
	kutt := -1
	for _, m := range tilvisingsord {
		if i := strings.Index(laag, m); i > 0 && (kutt < 0 || i < kutt) {
			kutt = i
		}
	}
	if kutt > 0 {
		t.Jamfor = strings.TrimSpace(t.Tekst[kutt:])
		t.Tekst = strings.TrimRight(strings.TrimSpace(t.Tekst[:kutt]), ",;.")
	}
	if t.Tekst == "" {
		t.Tekst, t.Jamfor = t.Jamfor, ""
	}
	return t
}

// kvalifikatorbyrjing er dei ordi ei innskrenking byrjar med. Lista er
// stengd med vilje: eit kolon midt i ei tyding skal ikkje riva henne.
var kvalifikatorbyrjing = []string{
	"brukt ", "i ", "om ", "med ", "mest ", "ofte ", "oftast ", "helst ",
	"særlig ", "serleg ", "serl ", "især ", "bare ", "berre ", "etter ",
	"berre i ", "vanl ", "vanleg ", "gjerne ", "stundom ",
}

// kvalifikatormaks er kor lang ei innskrenking fær vera. Er ho lengre,
// er det truleg tydingi sjølv med eit kolon i.
const kvalifikatormaks = 60

// skiljKvalifikator tek innskrenkingi av framfyre tydingi.
func skiljKvalifikator(tekst string) (string, string, bool) {
	i := strings.Index(tekst, ":")
	if i <= 0 || i > kvalifikatormaks {
		return "", tekst, false
	}
	fyre := strings.TrimSpace(tekst[:i])
	etter := strings.TrimSpace(tekst[i+1:])
	if etter == "" || strings.ContainsAny(fyre, ".;") {
		return "", tekst, false
	}
	laag := strings.ToLower(fyre) + " "
	for _, b := range kvalifikatorbyrjing {
		if strings.HasPrefix(laag, b) {
			return fyre, etter, true
		}
	}
	return "", tekst, false
}

// formkjeldor er dei kjeldorne som berre gjeva bøygning, ikkje tyding.
// Dei høyra ikkje heime i yverskrifti yver ei tydingsliste.
var formkjeldor = map[string]bool{
	"Norsk ordbank":       true,
	"Nasjonalbiblioteket": true,
}

func utanFormkjeldor(kjelda string) string {
	var ut []string
	for _, k := range strings.Split(kjelda, ",") {
		k = strings.TrimSpace(k)
		if k != "" && !formkjeldor[k] {
			ut = append(ut, k)
		}
	}
	return strings.Join(ut, " · ")
}

// Bruk snur matrisa: i staden for ei rad per tyding med eit maal i kvar
// rute, ein bolk per maal.
//
// Formerne er jamførlege rute for rute — det er heile grunnen til at dei
// stend i eit rutenett. Tydingarne er det ikkje: dei er setningar av ulik
// lengd, og ei tydingsrad tvers yver ti kolonnor er ikkje lesande. I ei
// smal spalta les dei seg derimot greidt, eitt maal um gongen.
func (m Matrise) Bruk() []Brukspalte {
	spaltor := make([]Brukspalte, len(m.Kolonnor))
	for i, k := range m.Kolonnor {
		// Her deler kjelda resultati, ikkje maalet. «Bokmålsordboka» og
		// «NAOB» segja ulike ting um same ordet i same maalet, og det er
		// nettupp den skilnaden ein vil sjaa.
		namn := utanFormkjeldor(k.Kjelda)
		if namn == "" {
			namn = k.Maal
		}
		spaltor[i].Maal, spaltor[i].Lemma = namn, k.Lemma+k.Merke
		if spaltor[i].Lenkja == "" {
			spaltor[i].Lenkja = k.Lenkja
		}
		spaltor[i].Tydingar = k.Tydingar
	}
	for _, r := range m.Radar {
		for i, c := range r.Ruter {
			if i >= len(spaltor) || c.Tekst == "" {
				continue
			}
			switch {
			case r.Bolk == "tyding":
				// Tydingarne kom med spalta; radi her er den same
				// teksti flat, og skal ikkje leggjast attaat.
			case r.Bolk == "døme":
				spaltor[i].Doeme = append(spaltor[i].Doeme, c.Tekst)
			case r.Namn == "artikkel":
				spaltor[i].Lenkja = c.Tekst
			}
		}
	}
	var ut []Brukspalte
	for _, b := range spaltor {
		if len(b.Tydingar) > 0 || len(b.Doeme) > 0 {
			ut = append(ut, b)
		}
	}
	return ut
}

// infinitivsmerke er det ordet kvart maal set framfyre infinitiven.
//
// Ein infinitiv utan merket sitt er ikkje slik ein skriv han. Det er
// «å booke» og «at booke» ein slær upp for aa sjaa, ikkje «booke» — og
// merket skil maali frå kvarandre der formi elles er den same.
//
// Aasen skriv «at», ikkje «å»: «at ganga», «at vera». Det er den gamle
// forma, og landsmaalet held paa henne.
var infinitivsmerke = map[string]string{
	"Aasen":    "at",
	"nynorsk":  "å",
	"bokmål":   "å",
	"NAOB":     "å",
	"svensk":   "att",
	"dansk":    "at",
	"islandsk": "að",
	"norrønt":  "at",
	"føroysk":  "at",
}

func medInfinitivsmerke(maal string, former []string) []string {
	merke := infinitivsmerke[maal]
	if merke == "" || len(former) == 0 {
		return former
	}
	ut := make([]string, len(former))
	for i, f := range former {
		if f == "" || strings.HasPrefix(f, merke+" ") {
			ut[i] = f
			continue
		}
		ut[i] = merke + " " + f
	}
	return ut
}

// ---- bolkinndelingi ----
//
// Ordklassa aaleine held ikkje. «Kar» er eit namnord tvo gonger: ein kar
// er ein mann, eit kar er eit kjerald. Det er kjønet som skil deim, og
// tydingarne hev ingen ting med einannan aa gjera — heller ikkje upphavet.
// Set ein deim i same tabellen, ser det ut som eitt ord med mange
// tydingar, og det er galet.
//
// Difor: klassa aaleine naar kjønet ikkje skil noko, klassa og kjønet naar
// det gjer det.

// normkjoen samlar dei mange skrivemaatarne. Ordbøkerne skriva
// «hankjønn», «hankjøn», «maskulinum», «m» og «utrum (en)» um kvarandre.
//
// Bokmaal, riksmaal og dansk hava tvo kjøn, ikkje tri: samkjøn og
// inkjekjøn. Det er ikkje eit manglande kjøn — det er eit anna system, og
// samkjønet dekkjer baade hankjøn og hokjøn. Svensk gjer det same.
//
// Eit dubbelt kjøn — «hankjøn/hokjøn» — er ikkje eit tridje kjøn, men tvo
// normer som er usamde um det same ordet, og daa skil det ingen ting.
func normkjoen(s string) string {
	l := strings.ToLower(strings.TrimSpace(s))
	switch {
	case l == "":
		return ""
	case strings.Contains(l, "hankj") && strings.Contains(l, "hokj"):
		return "samkjøn"
	case strings.Contains(l, "hankj"), strings.Contains(l, "maskulin"), l == "m":
		return "hankjøn"
	case strings.Contains(l, "hokj"), strings.Contains(l, "feminin"), l == "f":
		return "hokjøn"
	case strings.Contains(l, "inkjekj"), strings.Contains(l, "intetkj"),
		strings.Contains(l, "nøytrum"), strings.Contains(l, "neutrum"), l == "n":
		return "inkjekjøn"
	case strings.Contains(l, "utrum"), strings.Contains(l, "felleskj"),
		strings.Contains(l, "samkj"):
		return "samkjøn"
	}
	return ""
}

// Kjøn og upphavsmaal er smaa, stengde mengder — fire kjøn, ei handfull
// maalætter. Slikt skal ein sjaa, ikkje lesa. Men farge aaleine er ikkje
// eit teikn: ein av tjuge menn skil ikkje raudt frå grønt. Difor tri
// kanalar paa kvart merke — form, bokstav og farge — so kvar av dei kann
// falla burt utan at merket vert stumt.

// Kjoensmerke er teiknet for eitt kjøn.
//
// Formi er ikkje ei valfri fasong lenger, men det innarbeidde teiknet:
// ♂ Mars, ♀ Venus, ⚲ nøytrum, ⚥ han og ho. Sjaa merke.go.
type Kjoensmerke struct {
	Kjoen   string `json:"kjoen"`   // «hokjøn»
	Form    string `json:"form"`    // ♀
	Bokstav string `json:"bokstav"` // f
	// Ljodpar er sjølvljodarne i endingarne, lesne ut or bøygningi.
	Ljodpar Sjolvljodpar `json:"ljodpar,omitempty"`
	// Tone stend berre der tonelaget er det einaste som skil sterk fraa
	// linn — i han- og inkjekjøn. Sjaa merke.go.
	Tone *Tonemerke `json:"tone,omitempty"`
}

var kjoensmerke = map[string]Kjoensmerke{
	"hankjøn":   {Kjoen: "hankjøn", Form: kjoensteikn["hankjøn"], Bokstav: "m"},
	"hokjøn":    {Kjoen: "hokjøn", Form: kjoensteikn["hokjøn"], Bokstav: "f"},
	"inkjekjøn": {Kjoen: "inkjekjøn", Form: kjoensteikn["inkjekjøn"], Bokstav: "n"},
	"samkjøn":   {Kjoen: "samkjøn", Form: kjoensteikn["samkjøn"], Bokstav: "c"},
}

// Linn segjer um ordet fylgjer den linne bøygningi.
//
// Det er ikkje eit val: det stend i formerne. Hokjønet er linnt naar
// endingi er a·o og sterkt naar ho er i·e — Aasen §169, der endingi
// sjølv skil dei tvo. I han- og inkjekjøn skil endingi deim ikkje, og
// daa er tonelaget det einaste haldepunktet: lett tonelag er linnt.
// Veit me ingen ting, svarar me ingen ting.
func (k Kjoensmerke) Linn() bool {
	if !k.Ljodpar.Tom() {
		switch k.Kjoen {
		case "hokjøn":
			return k.Ljodpar.Eintal == "a"
		}
	}
	if k.Tone != nil && (k.Kjoen == "hankjøn" || k.Kjoen == "inkjekjøn") {
		return k.Tone.Lag == 2
	}
	return false
}

// Boygning er «linn» eller «sterk», eller tomt naar formerne ikkje
// segja det.
func (k Kjoensmerke) Boygning() string {
	if k.Ljodpar.Tom() && k.Tone == nil {
		return ""
	}
	if k.Linn() {
		return "linn"
	}
	return "sterk"
}

// merkeFor gjev teiknet for eit kjøn, skrive slik ei ordbok skriv det.
func merkeFor(kjoen string) (Kjoensmerke, bool) {
	m, ja := kjoensmerke[normkjoen(kjoen)]
	return m, ja
}

// kjoenAvForm les kjønet or den bundne eintalsformi.
//
// Ei ordbok som ikkje skriv kjønet med reine ord, skriv det likevel i
// bøygningi: «karet» er inkjekjøn, «karen» er han- eller samkjøn, «gåsi»
// og «gåsa» er hokjøn. Endingi er ikkje eit gjett — ho *er* kjønet.
func kjoenAvForm(u *Uppslag) string {
	for _, f := range u.Former[eintBu] {
		l := strings.ToLower(f)
		switch {
		case strings.HasSuffix(l, "et"), strings.HasSuffix(l, "et_"):
			return "inkjekjøn"
		case strings.HasSuffix(l, "a"), strings.HasSuffix(l, "i"):
			return "hokjøn"
		case strings.HasSuffix(l, "en"), strings.HasSuffix(l, "n"):
			return "samkjøn"
		case strings.HasSuffix(l, "t"):
			return "inkjekjøn"
		}
	}
	return ""
}

// kjoenPassar segjer um eit uppslag kann høyra til ein bolk.
//
// Samkjønet er ikkje eit eige kjøn i norsk, men samlingi av han- og
// hokjøn. Eit dansk «kar» merkt samkjøn høyrer difor heime i hankjøns-
// bolken naar det er den som finst — ikkje i ein eigen bolk.
func kjoenPassar(uppslag, bolk string) bool {
	if uppslag == bolk {
		return true
	}
	if uppslag == "samkjøn" {
		return bolk == "hankjøn" || bolk == "hokjøn"
	}
	if bolk == "samkjøn" {
		return uppslag == "hankjøn" || uppslag == "hokjøn"
	}
	return false
}

// bolkinndeling gjev ein funksjon som segjer kva bolk eit uppslag høyrer
// til: fyrst ordklassa, so kjønet naar kjønet skil tvo ord frå kvarandre.
//
// Ho lyt sjaa alle uppslagi fyrst, av di spursmaalet um ei ordklassa er
// kjønsdelt ikkje kann svarast paa frå eitt uppslag aaleine.
func bolkinndeling(alle []Uppslag) func(Uppslag) string {
	kjoen := func(u Uppslag) string {
		if k := normkjoen(u.Kjoen); k != "" {
			return k
		}
		return kjoenAvForm(&u)
	}

	// Steg 1: kva kjøn finst i kvar ordklassa? Samkjønet tel ikkje for
	// seg — det deler ikkje noko, av di det femner baade han og ho.
	kjoni := map[ordklassa]map[string]bool{}
	for _, u := range alle {
		k := kjoen(u)
		if k == "" || k == "samkjøn" {
			continue
		}
		if kjoni[u.Klassa] == nil {
			kjoni[u.Klassa] = map[string]bool{}
		}
		kjoni[u.Klassa][k] = true
	}

	// Rekkjefylgdi paa bolkane er fast, so sida ikkje skifter utsjaanad
	// frå uppslag til uppslag.
	rekkja := []string{"hankjøn", "hokjøn", "inkjekjøn"}
	bolkar := map[ordklassa][]string{}
	for kl, sett := range kjoni {
		if len(sett) < 2 {
			continue
		}
		for _, k := range rekkja {
			if sett[k] {
				bolkar[kl] = append(bolkar[kl], k)
			}
		}
	}

	// Steg 2: eit uppslag utan kjøn kann laana det frå eit anna uppslag i
	// same maalet med same homografnummeret.
	type homo struct {
		maal   string
		klassa ordklassa
		nr     int
	}
	laan := map[homo]string{}
	for _, u := range alle {
		if k := kjoen(u); k != "" {
			laan[homo{u.Maal, u.Klassa, u.Homograf}] = k
		}
	}

	del := func(u Uppslag) string {
		namn := u.Klassa.namn()
		valde := bolkar[u.Klassa]
		if len(valde) == 0 {
			return namn
		}
		k := kjoen(u)
		if k == "" {
			k = laan[homo{u.Maal, u.Klassa, u.Homograf}]
		}
		for _, b := range valde {
			if kjoenPassar(k, b) {
				return namn + " · " + b
			}
		}
		// Veit me framleis ikkje, høyrer uppslaget til den fyrste
		// bolken. Det er betre enn ein bolk til: alt stend uavkorta
		// under «alt frå kvar kjelda» uansett.
		return namn + " · " + valde[0]
	}

	// Steg 3: ein bolk som ikkje held minst tvo maal er ikkje ei
	// samanlikning, og daa er han ingen bolk. Endar ei ordklassa med
	// berre ein bolk att, heiter han berre ordklassa — «namnord», ikkje
	// «namnord · hokjøn». Kjønet stend i tabellen uansett; i tittelen
	// segjer det berre noko naar det verkeleg skil tvo ord.
	maalIBolk := map[ordklassa]map[string]map[string]bool{}
	// bolkIMaal tel kor mange kjønsbolkar *eitt* maal hev i ordklassa.
	// Hev nynorsk baade eit hankjøns- og eit hokjøns-«ake», er det tvo
	// ord, og dei skal ikkje smelta saman til éi kolonna berre av di
	// ingi onnor ordbok kjenner deim.
	bolkIMaal := map[ordklassa]map[string]map[string]bool{}
	for _, u := range alle {
		if u.Klassa == klasseUkjend || u.tomt() || u.Maal == "norrønt" {
			continue
		}
		b := del(u)
		if maalIBolk[u.Klassa] == nil {
			maalIBolk[u.Klassa] = map[string]map[string]bool{}
			bolkIMaal[u.Klassa] = map[string]map[string]bool{}
		}
		if maalIBolk[u.Klassa][b] == nil {
			maalIBolk[u.Klassa][b] = map[string]bool{}
		}
		maalIBolk[u.Klassa][b][u.Maal] = true
		if bolkIMaal[u.Klassa][u.Maal] == nil {
			bolkIMaal[u.Klassa][u.Maal] = map[string]bool{}
		}
		bolkIMaal[u.Klassa][u.Maal][b] = true
	}

	// Ein bolk vert halden naar han jamfører (minst tvo maal) *eller*
	// naar han skil tvo homografar innan eitt maal.
	skilHomografar := map[ordklassa]bool{}
	for kl, perMaal := range bolkIMaal {
		for _, bolkar := range perMaal {
			if len(bolkar) >= 2 {
				skilHomografar[kl] = true
			}
		}
	}

	haldne := map[ordklassa][]string{}
	for kl, sett := range maalIBolk {
		for _, k := range rekkja {
			b := kl.namn() + " · " + k
			if len(sett[b]) >= 2 || (skilHomografar[kl] && len(sett[b]) > 0) {
				haldne[kl] = append(haldne[kl], b)
			}
		}
	}

	return func(u Uppslag) string {
		v := haldne[u.Klassa]
		if len(v) < 2 {
			return u.Klassa.namn()
		}
		b := del(u)
		for _, h := range v {
			if h == b {
				return b
			}
		}
		return v[0]
	}
}

func flestAv(v []*Uppslag, tel func(*Uppslag) int) int {
	mest := 0
	for _, u := range v {
		if n := tel(u); n > mest {
			mest = n
		}
	}
	return mest
}

// sameKjoen segjer um tvo kjønsnemningar tyder det same. Aasen skriv
// «inkjekjønn», ordbokapi «inkjekjøn», NAOB «nøytrum» — same kjønnet, og
// cella skal ikkje segja det tri gonger.
func sameKjoen(a, b string) bool {
	jamn := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		s = strings.ReplaceAll(s, "kjønn", "kjøn")
		switch s {
		case "nøytrum":
			return "inkjekjøn"
		case "utrum":
			return "hankjøn/hokjøn"
		}
		return s
	}
	return strings.Contains(jamn(a), jamn(b)) || strings.Contains(jamn(b), jamn(a))
}

// ---- sitatvisingi ----

// sankaSitat samlar alle sitati or alle kjeldorne og ordnar deim etter
// maal og so etter aarstal. Ein ser daa korleis ordet er nytta gjenom
// tidi, og kva grannemaali gjorde med det same ordet.
func sankaSitat(svar []Svar) []Sitat {
	iBolk := bolkinndeling(sankaUppslag(svar))
	var ut []Sitat
	sedd := map[string]bool{}
	for i := range svar {
		for _, u := range svar[i].Uppslag {
			for _, s := range u.Sitat {
				n := strings.ToLower(s.Maal + "\x00" + s.Tekst)
				if sedd[n] {
					continue
				}
				sedd[n] = true
				s.Klassa = iBolk(u)
				ut = append(ut, s)
			}
		}
	}
	sort.SliceStable(ut, func(i, j int) bool {
		if ut[i].Maal != ut[j].Maal {
			return maalRang(ut[i].Maal) < maalRang(ut[j].Maal)
		}
		// Sitat utan aarstal sist; elles eldst fyrst.
		ai, aj := ut[i].Aar, ut[j].Aar
		if (ai == "") != (aj == "") {
			return aj == ""
		}
		return ai < aj
	})
	return ut
}

// maalRang gjev same rekkjefylgdi som kolonnorne i matrisa.
// maalNamn gjev det maalet ei kjelda fører, til bruk i tabellhovud.
func maalNamn(maal string) string {
	if maal == "NAOB" {
		return "riksmål"
	}
	if maal == "Aasen" {
		return "landsmål"
	}
	return maal
}

func maalRang(maal string) int {
	switch maal {
	case "Aasen":
		return rangAasen
	case "nynorsk":
		return rangNynorsk
	case "bokmål":
		return rangBokmaal
	case "NAOB":
		return rangNaob
	case "svensk":
		return rangSvensk
	case "dansk":
		return rangDansk
	case "norrønt":
		return rangNorroent
	case "islandsk":
		return rangIslandsk
	case "føroysk":
		return rangFoeroysk
	case "finsk":
		return rangFinsk
	}
	return 99
}

// sameinJamningar legg dei nordiske jamningarne inn som radar i same
// tabellen som bøygningi.
//
// Maali skal stande loddrett yver kvarandre. Held ein synonymi i sin eigen
// tabell, fær dei sitt eige hovud med sine eigne spaltor, og daa stend
// «svensk» tvo ulike stader paa sida — auga lyt leita paa nytt for kvar
// tabell, og eit tabellhovud til et fire liner. Eitt hovud, tvo bolkar av
// radar: same kunnskapen, mindre høgd, og spaltone svarar til kvarandre.
func sameinJamningar(m *Matrise, js []Jamning) {
	if m == nil || len(js) == 0 {
		return
	}

	// Steg 1: kva maal manglar? Dei kjem inn paa rett plass i rekkja,
	// ikkje bakarst — føroysk og finsk høyra sist, islandsk fyre deim.
	har := map[string]bool{}
	for _, k := range m.Kolonnor {
		har[k.Maal] = true
	}
	nye := map[string]bool{}
	for _, j := range js {
		for _, r := range j.Maal {
			if len(r.Ord) > 0 && !har[r.Namn] {
				nye[r.Namn] = true
			}
		}
	}
	for namn := range nye {
		inn := len(m.Kolonnor)
		for i, k := range m.Kolonnor {
			if maalRang(namn) < maalRang(k.Maal) {
				inn = i
				break
			}
		}
		m.Kolonnor = append(m.Kolonnor, Kolonne{})
		copy(m.Kolonnor[inn+1:], m.Kolonnor[inn:])
		m.Kolonnor[inn] = Kolonne{Maal: namn, Vis: maalNamn(namn)}
		for i := range m.Radar {
			r := &m.Radar[i]
			r.Ruter = append(r.Ruter, Rute{})
			copy(r.Ruter[inn+1:], r.Ruter[inn:])
			r.Ruter[inn] = Rute{}
		}
	}

	// Steg 2: ei rad per islenskt uppslag.
	tal := 0
	for _, j := range js {
		namn := "jamning"
		if j.Merke == "i samansetning" {
			namn = "samansetning"
		} else {
			tal++
			if tal > 1 {
				namn += " " + homografMerke(tal)
			}
		}
		rad := MRad{Namn: namn, Bolk: "synonym"}
		for ki := 0; ki < len(m.Kolonnor); ki++ {
			k := m.Kolonnor[ki]
			rute := Rute{Kjelde: "ISLEX"}
			for _, r := range j.Maal {
				if r.Namn == k.Maal {
					rute.Tekst = strings.Join(r.Ord, " · ")
					break
				}
			}
			// Bokmaal og NAOB er tvo ordbøker, men eitt maal. Bøygningi
			// deira kann skilja seg, og daa treng dei kvar si spalta;
			// ei jamning gjer det ikkje. Her dekkjer ei rute baae, og
			// ho heiter det NAOB kallar maalet: riksmaal.
			if k.Maal == "bokmål" && ki+1 < len(m.Kolonnor) && m.Kolonnor[ki+1].Maal == "NAOB" {
				rute.Kolspenn = 2
				rute.Kjelde = "bokmål og riksmål (NAOB) er eitt maal her"
				rad.Ruter = append(rad.Ruter, rute)
				ki++
				continue
			}
			rad.Ruter = append(rad.Ruter, rute)
		}
		m.Radar = append(m.Radar, rad)
	}
}

// Synonymradar er dei radene som kom frå ISLEX.
func (m Matrise) Synonymradar() []MRad {
	var ut []MRad
	for _, r := range m.Radar {
		if r.Bolk == "synonym" {
			ut = append(ut, r)
		}
	}
	return ut
}

// ---- det framheva sitatet ----

// veljSitat plukkar ut eitt sitat til aa setja stort yver uppslaget.
//
// Kva som er eit *fint* sitat lèt seg ikkje avgjera med visse, men noko
// kann seiast: det skal vera ei heil setning og ikkje ei yverskrift, det
// skal hava ei kjelda med aarstal, og det skal vera langt nok til aa segja
// noko og stutt nok til aa lesast i eitt andedrag. Nynorske sitat gjeng
// fyre — det er det maalet lesaren skriv.
func veljSitat(alle []Sitat) (Sitat, bool) {
	beste, bestePoeng := Sitat{}, -1
	for _, s := range alle {
		p := sitatPoeng(s)
		if p > bestePoeng {
			beste, bestePoeng = s, p
		}
	}
	return beste, bestePoeng >= sitatTerskel
}

// sitatTerskel er kor godt eit sitat lyt vera for aa faa staa stort.
const sitatTerskel = 80

func sitatPoeng(s Sitat) int {
	r := []rune(s.Tekst)
	n := len(r)
	if n < 24 || n > 150 {
		return -1
	}
	// Store bokstavar heile vegen er ei yverskrift or OCR-en, ikkje ei
	// setning nokon hev skrive.
	if strings.ToUpper(s.Tekst) == s.Tekst {
		return -1
	}
	// Tal og teiknsuppe tyder som oftast ei innhaldsliste.
	siffer := 0
	for _, c := range r {
		if c >= '0' && c <= '9' {
			siffer++
		}
	}
	if siffer*6 > n {
		return -1
	}

	// Berre ei verselinja eller ein sentens fær standa stort. Eit
	// bruksdøme or ei ordbok er sett dit for aa syna korleis ordet vert
	// bøygt, ikkje for aa lesast — og eit politikarutsegn frå i fjor er
	// ikkje verdt tjuge punkt skrift. Finst det inkje betre, stend det
	// tomt, og sitati stend framleis i lista under.
	if s.Slag != "dikt" && s.Slag != "sentens" {
		return -1
	}

	p := 10
	// Sjangeren veg tyngst. Ei verselinja og ein sentens er skrivne for
	// aa standa aaleine; eit bruksdøme er berre fyrste setningi der ordet
	// stod; og eit avisutsegn er dagsnytt som var gløymt vika etter.
	switch s.Slag {
	case "dikt":
		p += 110
	case "sentens":
		p += 100
	case "avis":
		return -1 // aldri framheva
	}
	switch s.Maal {
	case "nynorsk":
		p += 40 // lesaren sitt eige maal
	case "Aasen", "NAOB":
		p += 20
	}
	if s.Aar != "" {
		p += 15
	}
	if s.Forfattar != "" {
		p += 15
	}
	if s.Verk != "" {
		p += 5
	}
	if erMedia(s.Verk + " " + s.Forfattar) {
		return -1
	}
	// Ei setning som byrjar med stor bokstav og endar paa punktum er
	// heil; ein bit midt or ei linja er det ikkje.
	if n > 0 && strings.ToUpper(string(r[0])) == string(r[0]) {
		p += 10
	}
	if strings.ContainsAny(string(r[n-1]), ".!?") {
		p += 10
	}
	// Kring femti til nitti teikn les seg best.
	if n >= 40 && n <= 110 {
		p += 15
	}
	return p
}

// mediekjeldor er dei verki som gjer eit sitat til dagsnytt i staden for
// litteratur. Lista er stutt med vilje: ho skal taka avisone og
// kringkastingi, ikkje alt som er skrive i prosa.
var mediekjeldor = []string{
	"nrk", "vg", "dagbladet", "aftenposten", "bergens tidende", "klassekampen",
	"dagsavisen", "nationen", "adresseavisen", "dagens næringsliv",
	"dagens nyheter", "svenska dagbladet", "aftonbladet", "expressen",
	"politiken", "berlingske", "jyllands-posten", "information",
	"tv 2", "tv2", "svt", "dr ", "reuters", "ntb", "wikinytt",
	"pressekonferanse", "partileiardebatt", "valkamp",
}

func erMedia(kjelda string) bool {
	laag := " " + strings.ToLower(kjelda) + " "
	for _, m := range mediekjeldor {
		if strings.Contains(laag, m) {
			return true
		}
	}
	return false
}

// ---- tydingsnettet ----

// Tydingsnett er tydingarne stilte upp vassrett: ei spalta per ordbok,
// og ei rad per tyding redaksjonen hev sagt at høyrer i hop.
//
// Fyrre freistnaden stabla tydingarne loddrett og ordna deim etter
// nummeret ordboki gav. Det var ei lygn. NAOB si fjorde tyding ligg
// nære Norsk Ordbok si andre og Nynorskordboka si fyrste; talet «4»
// hev ingen ting med talet «2» aa gjera. Ordbøkerne nummererer kvar
// for seg, og ingen av deim veit um dei hine.
//
// Kven som er samd med kven er difor ikkje noko denne koden kann rekna
// ut. Det er ei *avgjerd*, og ho lyt takast av eit menneskje og lagrast.
// Til det er gjort, ligg alle tydingarne i den usamstilte radi — kvar
// ordbok i si spalta, jamsides, utan at nokon paastend noko um kva som
// svarar til kva. Tomrommet er ærlegt, og det er arbeidsplanen med:
// samstillingi er det redaksjonen skal gjera, ikkje det maskini gjeng
// og gjetar seg til.
type Tydingsnett struct {
	Spaltor []Nettspalte `json:"spaltor"`
	Rader   []Nettrad    `json:"rader"`
}

// Nettspalte er ei ordbok — ikkje eit maal. Bokmålsordboka og NAOB
// segja ulike ting um same ordet i same maalet, og det er nettupp den
// skilnaden ein vil sjaa.
type Nettspalte struct {
	Merke  string `json:"merke"` // «NAOB», «DDO»
	Kjelda string `json:"kjelda"`
	Maal   string `json:"maal"`
	Lemma  string `json:"lemma,omitempty"`
	Lenkja string `json:"lenkja,omitempty"`
}

// Nettrad er ei tyding i den nye ordboki, med dei gamle tydingarne som
// redaksjonen hev lagt under henne. Ruter[i] høyrer til Spaltor[i].
type Nettrad struct {
	Lapp string `json:"lapp,omitempty"`
	// Usamstilt segjer at ingen hev sagt kva desse tydingarne svarar
	// til. Daa stend dei berre side um side, og radi lyg ikkje.
	Usamstilt bool             `json:"usamstilt,omitempty"`
	Ruter     [][]Nettartikkel `json:"ruter"`
}

// Nettartikkel er éin artikkel i éi ordbok — det ordboki sjølv reknar
// som eitt ord.
//
// Han lyt vera synleg, av di det er han som gjer at nummeri byrjar um
// att. Norsk Ordbok hev tvo «bok»-ord, og daa gjeng rekkja 1…9 og so 1
// att. Utan artikkelen ser det ut som ein feil; med honom ser ein at
// det er tvo ord, og at tydingane hans ikkje kann jamførast med
// tydingane i det hine.
type Nettartikkel struct {
	// Merke er «I», «II» … Han er tom naar ordboki berre hev éin
	// artikkel: daa byrjar ingen ting um att, og eit tal aa telja med
	// er berre stoy.
	Merke string     `json:"merke,omitempty"`
	Kort  []Nettkort `json:"kort"`

	// kjelde er homografnummeret artikkelen hev i ordboki si.
	kjelde int
}

// Nettkort er ei einskild tyding slik ho stend i ruta: fyrst berre
// lappen, og heile teksti naar ein klikkar.
type Nettkort struct {
	Nr string `json:"nr,omitempty"`
	// Lapp er det ordboki set fyrst: sjølve tydingi. Han er ikkje
	// klipt her — flata klypper honom, og daa ser ein at det er klipt.
	Lapp string `json:"lapp"`
	// Kropp er resten av det ordboki skreiv: korleis ordet vert nytta.
	// Han stend under lappen, ikkje inni honom.
	Kropp string `json:"kropp,omitempty"`

	Merke []string `json:"merke,omitempty"`
	// Kvalifikator er innskrenkingi i full setning. Ho stend som eit
	// band yver kortet, ikkje inni tydingi.
	Kvalifikator []string `json:"kvalifikator,omitempty"`
	Tekst        string   `json:"tekst"`
	Jamfor       string   `json:"jamfor,omitempty"`
	Doeme        []string `json:"doeme,omitempty"`
	Sitat        []Sitat  `json:"sitat,omitempty"`
	Uankra       bool     `json:"uankra,omitempty"`

	// homograf er artikkelnummeret. Han er berre til aa finna skili
	// med, og skal ikkje ut i visingi.
	homograf int
}

// Tydingsnett byggjer nettet or spaltone i matrisa.
func (m Matrise) Tydingsnett() *Tydingsnett {
	type kjeldespalte struct {
		sp Nettspalte
		// rang er kva plass spalta hev. Han er *kolonneplassen i
		// matrisa*, ikkje maalrangen: bøygningstabellen under fylgjer
		// kolonnorne slik dei stend, og dei tvo tabellane skal ha same
		// rekkja. Sorterte me etter maalet, fekk tvo bøker paa same
		// maalet same rangen, og daa avgjorde tilfellet.
		rang int
		kort []Nettkort
	}
	var orden []string
	sett := map[string]*kjeldespalte{}
	// ISLEX gjev eitt uppslag per artikkel *og maal* — seks maal gjev
	// same islandske tydingslista seks gonger. I spalta, som er ordna
	// etter kjelda og ikkje etter maal, vart dei liggjande etter
	// kvarandre: ker, bíll, ílát, flík, ker, bíll, ílát, flík …
	// Same tyding i same artikkel i same boki er same tydingi.
	sedd := map[[3]string]bool{}

	for ki, k := range m.Kolonnor {
		for _, t := range k.Tydingar {
			if strings.TrimSpace(t.Tekst) == "" && len(t.Doeme) == 0 {
				continue
			}
			kjelda := t.Kjelde
			if kjelda == "" {
				kjelda = utanFormkjeldor(k.Kjelda)
			}
			if kjelda == "" {
				kjelda = k.Maal
			}
			if utanTydingsspalte(kjelda) {
				continue
			}
			s, finst := sett[kjelda]
			if !finst {
				s = &kjeldespalte{
					sp: Nettspalte{
						Merke: kjeldelapp(kjelda), Kjelda: kjelda,
						Maal: k.Maal, Lemma: k.Lemma,
						// Lenkja lyt reknast or *spalta si eigi* kjelda.
						// Kolonne.Lenkja peikar paa den fyrste boki som
						// fylte kolonna, og naar tvo bøker deler kolonna
						// — Bokmålsordboka og NAOB — fører ho til feil
						// bok eller ingen stad. Ein lesar som klikkar
						// «NAOB» skal hamna i NAOB.
						Lenkja: nettlenkje(kjelda, k.Maal, k.Lemma),
					},
					rang: ki*1000 + len(orden),
				}
				sett[kjelda] = s
				orden = append(orden, kjelda)
			}
			nykel := [3]string{kjelda, fmt.Sprint(t.Homograf), strings.ToLower(strings.TrimSpace(t.Tekst))}
			if sedd[nykel] {
				continue
			}
			sedd[nykel] = true
			lapp, kropp := tydingsdelar(t)
			s.kort = append(s.kort, Nettkort{
				Nr: t.Nr, Lapp: lapp, Kropp: kropp,
				homograf:     t.Homograf,
				Merke:        t.Merke,
				Kvalifikator: t.Kvalifikator,
				Tekst:        t.Tekst, Jamfor: t.Jamfor,
				Doeme: t.Doeme, Sitat: t.Sitat, Uankra: t.Uankra,
			})
		}
	}
	if len(orden) == 0 {
		return nil
	}
	sort.SliceStable(orden, func(i, j int) bool {
		return sett[orden[i]].rang < sett[orden[j]].rang
	})

	n := &Tydingsnett{}
	rad := Nettrad{Usamstilt: true}
	for _, namn := range orden {
		s := sett[namn]
		n.Spaltor = append(n.Spaltor, s.sp)
		rad.Ruter = append(rad.Ruter, deilArtiklar(s.kort))
	}
	// Her kjem samstillingi inn naar redaksjonen hev gjort henne: dei
	// plasserte radene fyrst, og so denne med det som stend att.
	n.Rader = append(n.Rader, rad)
	return n
}

// islexvevmaal er kva undersida paa islex.is som fører kvart maal.
// ISLEX er ikkje éi ordbok men sju, ei for kvart motmaal, og lenkja lyt
// treffa den rette.
var islexvevmaal = map[string]string{
	"nynorsk": "nn", "Aasen": "nn", "bokmål": "no", "NAOB": "no",
	"svensk": "se", "dansk": "dk", "føroysk": "fo", "finsk": "fi",
	"islandsk": "islex",
}

// nettlenkje finn adressa til spalta si eigi kjelda.
func nettlenkje(kjelda, maal, lemma string) string {
	if lemma == "" {
		return ""
	}
	if kjeldelapp(kjelda) == "IS" {
		undersida, ja := islexvevmaal[maal]
		if !ja {
			return ""
		}
		return "https://islex.is/" + undersida + "?ord=" + url.QueryEscape(lemma)
	}
	return kjeldeLenkje(kjelda, lemma)
}

// deilArtiklar deler korti i ruta etter kva artikkel dei kom or.
func deilArtiklar(kort []Nettkort) []Nettartikkel {
	var ut []Nettartikkel
	for _, k := range kort {
		if n := len(ut); n > 0 && ut[n-1].kjelde == k.homograf {
			ut[n-1].Kort = append(ut[n-1].Kort, k)
			continue
		}
		ut = append(ut, Nettartikkel{kjelde: k.homograf, Kort: []Nettkort{k}})
	}
	// Éin artikkel treng ikkje eit tal: ingen ting byrjar um att.
	if len(ut) < 2 {
		return ut
	}
	for i := range ut {
		ut[i].Merke = romartal(i + 1)
	}
	return ut
}

// romartal skriv 1…12 som I…XII. Ei ordbok med fleire enn tolv artiklar
// paa same ordet finst ikkje.
func romartal(n int) string {
	tal := []struct {
		v int
		t string
	}{{10, "X"}, {9, "IX"}, {5, "V"}, {4, "IV"}, {1, "I"}}
	ut := ""
	for _, p := range tal {
		for n >= p.v {
			ut, n = ut+p.t, n-p.v
		}
	}
	return ut
}

// erBrukslina segjer um ein bit er ei bruksupplysning og ikkje meir
// tyding.
//
// Bitarne er det ordboki skilde med semikolon, og eg trudde fyrr at
// fyrste biten var tydingi og resten bruken. Det er ikkje sant. Talt
// upp yver ti ord i Nynorsk- og Bokmaalsordboka stod det 42 bitar som
// byrja paa «som etterledd i ord» — dei er bruk — mot ei lang rekkja
// som «bøye», «hjørne», «stett, sokkel», «berg, fjell»: reine
// tydingsbitar, synonym eller ei tyding til.
//
// «krok» er dømet: «noko som er krøkt … eller liknande» og «stong med
// bøyg i enden» er tvo delar av same tydingi, skilde med semikolon slik
// ordbøkerne alltid hev gjort. Sette me den andre i brukslina, sa me at
// ordboki hadde skrivi noko ho ikkje hadde skrivi.
//
// Difor ser me paa biten sjølv i staden for paa plassen hans.
func erBrukslina(b string) bool {
	l := strings.ToLower(strings.TrimSpace(b))
	for _, p := range []string{
		"som etterledd", "som fyrsteledd", "som førsteledd", "som forledd",
		"i sms", "òg i sms", "og i sms", "i uttrykk som",
	} {
		if strings.HasPrefix(l, p) {
			return true
		}
	}
	return false
}

// tydingsdelar deler tydingi i det ho tyder og korleis ho vert nytta.
//
// Lappen er det ein les naar ein leitar, kroppen det ein les naar ein
// hev funne. Kjem tydingi utan bitar, er heile teksti lappen; daa hev
// ordboki ikkje sagt at det er tvo ting.
func tydingsdelar(t Tyding) (string, string) {
	if len(t.Bitar) < 2 {
		tekst := strings.TrimSpace(t.Tekst)
		if tekst == "" && len(t.Doeme) > 0 {
			tekst = strings.TrimSpace(t.Doeme[0])
		}
		return tekst, ""
	}
	// Ein bit som alt er teken inn i tilvisingi skal ikkje standa i
	// kroppen med. «jamfør slektstre, stamtre» er ein bit *og* ei
	// tilvising, og stod difor tvo gonger paa kortet.
	var lapp, kropp []string
	jamfor := strings.TrimSpace(t.Jamfor)
	for i, b := range t.Bitar {
		b = strings.TrimSpace(b)
		if b == "" || (jamfor != "" && strings.Contains(jamfor, b)) {
			continue
		}
		// Fyrste biten er alltid tydingi, kva han so byrjar paa.
		if i > 0 && erBrukslina(b) {
			kropp = append(kropp, b)
			continue
		}
		lapp = append(lapp, b)
	}
	// Semikolonet millom tydingsbitarne er ordboki sitt eige teikn.
	return strings.Join(lapp, "; "), strings.Join(kropp, " · ")
}

// utanTydingsspalte segjer kva kjeldor som ikkje skal ha ei eigi spalta
// i tydingsnettet.
//
// ISLEX gjev ikkje tydingar men jamgode ord: spalta hans vart ei lista
// med islandske lemma — «ker, bíll, ílát» — som ser ut som tydingar og
// ikkje er det. Han er ankeret, og stend som «ISLEX → bók» i uppslaget,
// der han høyrer heime.
//
// Wiktionary gjev tydingar paa engelsk, or ei kjelda ingen redaktør
// stend inne for. Ei spalta med «lawbook, code of law» millom
// Nynorskordboka og NAOB gjev seg ut for aa vera jamgod med deim.
// Etymologien hans stend framleis i upphavet, merkt som hans.
var utanspalte = map[string]bool{"ISLEX": true, "Wiktionary": true}

func utanTydingsspalte(kjelda string) bool {
	for _, k := range strings.Split(kjelda, ",") {
		if utanspalte[strings.TrimSpace(k)] {
			return true
		}
	}
	return false
}

// kjeldelapp gjev den stutte lappen for ei ordbok.
//
// Namnet paa boki skal standa ein stad, men ikkje ved kvar einaste
// tyding. Ei lista der «Den Danske Ordbog» stend fem gonger etter
// kvarandre er fem gonger same upplysningi og ein gong tydingi. Lappen
// er kort nok til aa lesast som eit merke og ikkje som ord.
func kjeldelapp(kjelda string) string {
	k := strings.ToLower(kjelda)
	switch {
	case strings.Contains(k, "ordbog 1873"), strings.Contains(k, "aasen"):
		return "AA"
	case strings.Contains(k, "nynorskordboka"):
		return "NN"
	case strings.Contains(k, "norsk ordbok"):
		return "NO"
	case strings.Contains(k, "ordbank"):
		return "OB"
	case strings.Contains(k, "bokmålsordboka"):
		return "BM"
	case strings.Contains(k, "naob"):
		return "NAOB"
	case strings.Contains(k, "dannet"), strings.Contains(k, "danske ordbog"), strings.Contains(k, "ods"):
		return "DDO"
	case strings.Contains(k, "saol"):
		return "SAOL"
	case strings.Contains(k, "svensk"):
		return "SO"
	case strings.Contains(k, "føroysk"), strings.Contains(k, "sprotin"):
		return "FØ"
	case strings.Contains(k, "islex"):
		return "IS"
	case strings.Contains(k, "wiktionary"):
		return "WK"
	case strings.Contains(k, "nasjonalbibliotek"):
		return "NB"
	case strings.Contains(k, "mållekken"), strings.Contains(k, "ordlist"):
		return "ML"
	}
	if f := strings.Fields(kjelda); len(f) > 0 && len(f[0]) > 0 {
		return strings.ToUpper(f[0][:1])
	}
	return "?"
}
