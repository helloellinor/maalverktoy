package main

import (
	"context"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

// Etymologivisingi set kjeldeordet i midten.
//
// Grunnen er at det som oftast er svaret: peikar nynorsk, svensk og dansk
// alle attende paa det same ordet, er *det* ordet dei tri er same ordet
// gjenom. Difor stend det stort, med kjøn, tyding og bøygning, og maali
// under er berre vegane dit.
//
// Rotordet er ikkje alltid norrønt. «Glass» kom med hansaen: bokmaal
// segjer lågtysk, NAOB middelnedertysk, og svensk gjekk um fransk. Daa
// skal panelet visa det lågtyske ordet, ikkje eit norrønt som ikkje er
// der. Difor tel me kva rot flest maal peika paa, og syner den.

// Upphavslina er kva eitt maal segjer um upphavet.
type Upphavslina struct {
	Maal string `json:"maal"`
	// Kjelda er kven som verkeleg sa det. Ho er ikkje alltid det same som
	// maalet: den danske upphavslina kjem ofte frå Wiktionary og ikkje
	// frå DDO, og daa skal det synast.
	Kjelda string `json:"kjelda,omitempty"`
	Tekst  string `json:"tekst"`
	// TilRoti segjer um denne lina peikar paa rotordet me hev sett øvst.
	// Dei som ikkje gjer det, er dei interessante: eit laanord, eller eit
	// ord som kom ein annan veg.
	TilRoti bool `json:"til_roti,omitempty"`

	// Lekk er utsegnet lese som ei rekkje av steg, so linorne kann
	// stillast upp under kvarandre og samanliknast lekk for lekk.
	Lekk []Upphavsrute `json:"lekk,omitempty"`
}

// Upphavsrute er eitt lekk i ei upphavslina, klart til aa setjast i eit
// rutenett.
//
// Prosa let seg ikkje samanlikna. «av norrønt tilfǫng (flertall) …» og
// «norrønt tilfang» segja mesta det same, men auga ser det ikkje fyrr
// orda stend under kvarandre i same spalta. Difor eit rutenett: ei rad
// per ordbok, ei spalta per steg attende.
type Upphavsrute struct {
	Maal string `json:"maal"`
	Ord  string `json:"ord"`
	Aett string `json:"aett,omitempty"`
	Form string `json:"form,omitempty"`

	erRot bool
	// Ulik segjer at denne skrivemaaten skil seg frå den dei fleste
	// ordbøkerne nyttar i dette steget. Det er dei ein vil sjaa.
	Ulik bool `json:"ulik,omitempty"`
}

// Rot er kjeldeordet: det ordet maali kom frå. Oftast norrønt, men for
// eit laanord er det lågtysk, latin eller fransk, og daa skal *det* ordet
// standa fram — ikkje eit norrønt som ikkje finst.
type Rot struct {
	Maal    string    `json:"maal"` // «norrønt», «lågtysk», «latin» …
	Ord     string    `json:"ord"`
	Kjoen   string    `json:"kjoen,omitempty"`
	Tyding  string    `json:"tyding,omitempty"`
	Vidare  string    `json:"vidare,omitempty"` // raateksti um kva roti kjem av
	Former  []Formrad `json:"former,omitempty"`
	Kjeldor []string  `json:"kjeldor,omitempty"`
	Aett    string    `json:"aett,omitempty"`
	Form    string    `json:"form,omitempty"`

	// Eldre er soga vidare attende, eitt lekk um gongen: norrønt gás ligg
	// inni urgermansk *gans, som ligg inni urindoeuropeisk *ǵʰh₂éns.
	// Fyrste lekken er næraste forfaderen, den siste er den eldste.
	Eldre []Rotsteg `json:"eldre,omitempty"`
}

// Rotsteg er eitt lekk lenger attende enn roti.
//
// Lekken ber sine eigne eldre lekk, so soga kann greina seg. Ei rett
// kjeda held ikkje: eit samansett ord hev tvo røter, og tvo ordbøker som
// er samde so langt attende som til norrønt kann skiljast um kva som
// ligg attum. Fyrr tok me den lengste kjeda og kasta dei hine — daa
// kverv det ordbøkerne er usamde um, og usemja er sjølve upplysningi.
type Rotsteg struct {
	Maal    string   `json:"maal"`
	Aett    string   `json:"aett,omitempty"`
	Form    string   `json:"form,omitempty"`
	Ord     string   `json:"ord"`
	Kjeldor []string `json:"kjeldor,omitempty"`
	// BerreWiktionary segjer at ingi ordbok stend attum dette lekket.
	// Wiktionary rekk lengst attende av alle kjeldorne me hava, men er
	// ogso den lausaste, og daa skal lesaren sjaa kva han lit paa.
	BerreWiktionary bool `json:"berre_wiktionary,omitempty"`

	// Eldre er lekki attum dette. Meir enn eitt tyder at kjeldorne
	// skildest her — og daa skal baade greinerne standa.
	Eldre []Rotsteg `json:"eldre,omitempty"`

	wiki string
}

// Greinar segjer um lekken deler seg i meir enn ei soga.
func (s Rotsteg) Greinar() bool { return len(s.Eldre) > 1 }

// Djupn er kor mange lekk den lengste greini under dette lekket hev.
func (s Rotsteg) Djupn() int {
	mest := 0
	for _, e := range s.Eldre {
		if d := e.Djupn(); d > mest {
			mest = d
		}
	}
	return mest + 1
}

func (r Rot) Tom() bool { return r.Ord == "" }

// harWiktionary segjer um noko i kjeda berre kviler paa Wiktionary.
func (r Rot) harWiktionary() bool { return stegHarWiktionary(r.Eldre) }

// stegHarWiktionary gjeng gjenom heile treet, ikkje berre fyrste laget.
func stegHarWiktionary(steg []Rotsteg) bool {
	for _, s := range steg {
		if s.BerreWiktionary || stegHarWiktionary(s.Eldre) {
			return true
		}
	}
	return false
}

// Hovudlina er den greini flest kjeldor stø, flat, eldst sist. Ho er den
// soga ein skriv naar det berre er rom for ei — greinerne stend for seg.
func (r Rot) Hovudlina() []Rotsteg {
	var ut []Rotsteg
	steg := r.Eldre
	for len(steg) > 0 {
		ut = append(ut, steg[0])
		steg = steg[0].Eldre
	}
	return ut
}

// Greiner er dei sidesogone som ikkje kom med i hovudlina, kvar med
// lekket dei greina seg fraa.
func (r Rot) Greiner() []Grein {
	var ut []Grein
	fraa := r.Ord
	steg := r.Eldre
	for len(steg) > 0 {
		for _, s := range steg[1:] {
			ut = append(ut, Grein{Fraa: fraa, Steg: flatSteg(s)})
		}
		fraa = steg[0].Ord
		steg = steg[0].Eldre
	}
	return ut
}

// Grein er ei sidesoga: kvar ho skilde lag, og kva ho segjer.
type Grein struct {
	Fraa string    `json:"fraa"`
	Steg []Rotsteg `json:"steg"`
}

func flatSteg(s Rotsteg) []Rotsteg {
	ut := []Rotsteg{s}
	for len(s.Eldre) > 0 {
		s = s.Eldre[0]
		ut = append(ut, s)
	}
	return ut
}

// BerreWiktionary segjer um heile upphavslista berre kviler paa Wiktionary.
func (e Etymologi) BerreWiktionary() bool {
	for _, l := range e.Linor {
		if l.Kjelda != "" && l.Kjelda != "Wiktionary" {
			return false
		}
	}
	return len(e.Linor) > 0
}

// HevWiktionary segjer um noko av upphavet kjem frå Wiktionary.
func (e Etymologi) HevWiktionary() bool {
	for _, l := range e.Linor {
		if l.Kjelda == "Wiktionary" {
			return true
		}
	}
	return stegHarWiktionary(e.Rot.Eldre)
}

// Etymologi er heile visingi.
type Etymologi struct {
	Ord string `json:"ord"`
	// Klasse er ordklassa denne etymologien gjeld, naar ordet hev meir
	// enn ei. «Gaas» er baade eit namnord og — hjaa bokmaalet — eit
	// gjerningord, og «norrønt ganga» er upphavet til det siste aaleine.
	Klassa string        `json:"klassa,omitempty"`
	Rot    Rot           `json:"rot"`
	Linor  []Upphavslina `json:"linor"`
	// Djupn er kor mange lekk den lengste linja hev — talet paa spaltor
	// i samanlikningi. Rotspalte segjer kva av dei roti stend i.
	Djupn     int `json:"djupn,omitempty"`
	Rotspalte int `json:"rotspalte,omitempty"`
}

// Kjoen er kjønet i bolknykelen: «namnord · inkjekjøn» → «inkjekjøn».
// Fleire etymologiar kunna liggja i same bolken, ein for kvart kjøn, og
// daa lyt visingi vita kva for ei ho skal taka.
func (e Etymologi) Kjoen() string {
	// Skiljeteiknet er fire byte, ikkje tri: prikken er tvo. Med tri
	// hamna ein midt i honom, og kjønet fekk eit mellomrom framfyre seg.
	if i := strings.Index(e.Klassa, " · "); i > 0 {
		return e.Klassa[i+len(" · "):]
	}
	return ""
}

// Spaltor gjev namni paa spaltone, rekna ut frå roti.
func (e Etymologi) Spaltor() []string {
	var ut []string
	for i := 0; i < e.Djupn; i++ {
		switch {
		case i < e.Rotspalte:
			ut = append(ut, "yngre")
		case i == e.Rotspalte:
			ut = append(ut, "rot")
		default:
			ut = append(ut, "eldre"+homografMerke(i-e.Rotspalte))
		}
	}
	return ut
}

func (e Etymologi) Tom() bool { return e.Rot.Tom() && len(e.Linor) == 0 }

// reinsTilvising tek tilvisingi ut or ei upphavslina.
//
// Nynorskordboka skriv «mellomlågtysk sm o s I behov jamfør bo». «sm o
// s» er stuttingi hennar for ei tilvising, ikkje eit ord — men
// rotlesaren tok «sm» som etymonet og laga ein upphavsbolk med roti
// «sm» i. Formelen stend alt i tilvisingRe; her kutta me henne av, so
// det som stend att er sjølve upphavet.
func reinsTilvising(tekst string) string {
	if tekst == "" {
		return ""
	}
	if m := tilvisingRe.FindStringIndex(tekst); m != nil {
		tekst = tekst[:m[0]]
	}
	return strings.TrimSpace(strings.Trim(strings.TrimSpace(tekst), ",;·"))
}

// byggEtymologiar deler upphavet etter ordklassa.
//
// Eit uppslagsord kann vera tvo ord. «Gaas» er namnordet gás, men i
// bokmaalsordboki stend «gås» ogso som skrivemaate av gjerningordet gå, og
// daa fær ein «norrønt ganga» midt inni fuglen. Kvar ordklassa skal difor
// hava sitt eige upphavsfelt, med si eigi rot.
func byggEtymologiar(ctx context.Context, ord string, svar []Svar) []Etymologi {
	// Roti kjem fraa Wiktionary. Er han for sein alt, ventar me ikkje.
	frist := nettfrist
	for i := range svar {
		if svar[i].Kjelde == "wiktionary" && svar[i].Sein {
			frist = 0
		}
	}
	ctx, stogg := context.WithTimeout(ctx, frist)
	defer stogg()

	iBolk := bolkinndeling(sankaUppslag(svar))

	// Nykelen er ordklassa *og* lemmaet, ikkje ordklassa aaleine.
	//
	// Ei spalta treng ikkje bera same ordet som spalta attmed: ISLEX
	// bind «behov» og «trong» i hop av di dei svarar til same islandske
	// ordet. Dei tvo hava kvar si rot — behōf og þröng — og delte dei
	// bolk, vann den fyrste. Daa stod «norrønt þröng» som upphavet til
	// «behov», som er beinveges gale. Same ord, same rot; ulike ord,
	// ulike røter.
	type nykel struct{ bolk, lemma string }
	sedd := map[nykel]bool{}
	var bolkar []nykel
	for i := range svar {
		for _, u := range svar[i].Uppslag {
			n := nykel{iBolk(u), strings.ToLower(u.Lemma)}
			if u.upphavTekst() == "" || sedd[n] {
				continue
			}
			sedd[n] = true
			bolkar = append(bolkar, n)
		}
	}
	if len(bolkar) < 2 {
		e := byggEtymologi(ctx, ord, svar, func(Uppslag) bool { return true })
		if e.Tom() {
			return nil
		}
		return []Etymologi{e}
	}

	var ut []Etymologi
	for _, b := range bolkar {
		nb := b
		e := byggEtymologi(ctx, nb.lemma, svar, func(u Uppslag) bool {
			return iBolk(u) == nb.bolk && strings.EqualFold(u.Lemma, nb.lemma)
		})
		if e.Tom() {
			continue
		}
		// Ei rot som er same ordet som lemmaet segjer ingen ting.
		//
		// Ho kjem av at lina berre gav eit maalnamn og ikkje noko ord:
		// «mellomlågtysk sm o s I behov» er ei tilvising til den andre
		// artikkelen, ikkje ei form. Naar tilvisingi er kutta, stend
		// «mellomlågtysk» att aaleine, og lesaren fyller inn lemmaet.
		// Daa stod det «lågtysk behov», som er gale — formi er behof.
		if strings.EqualFold(e.Rot.Ord, nb.lemma) && len(e.Rot.Eldre) == 0 {
			continue
		}
		e.Klassa, e.Ord = nb.bolk, nb.lemma
		ut = append(ut, e)
	}
	return ut
}

// byggEtymologi samlar upphavet frå dei kjeldorne tak slepp gjenom, og
// finn rotordet.
func byggEtymologi(ctx context.Context, ord string, svar []Svar, tak func(Uppslag) bool) Etymologi {
	e := Etymologi{Ord: ord}

	// Steg 1: éi lina per maal, den fyrste kjelda vinn.
	sedd := map[string]bool{}
	type lina struct {
		rang int
		l    Upphavslina
		steg []rotsteg
	}
	var linor []lina
	for i := range svar {
		for _, u := range svar[i].Uppslag {
			tekst := reinsTilvising(u.upphavTekst())
			if tekst == "" || sedd[u.Maal] || !tak(u) {
				continue
			}
			sedd[u.Maal] = true
			linor = append(linor, lina{
				rang: u.rang,
				l:    Upphavslina{Maal: u.Maal, Kjelda: u.Kjelde, Tekst: tekst},
				steg: finnRotsteg(tekst),
			})
		}
	}
	sort.SliceStable(linor, func(i, j int) bool { return linor[i].rang < linor[j].rang })

	// Steg 2: kva rot peika flest maal paa? Aasen tel dubbelt — etymon-
	// feltet hans og lina hans er tvo røyster — men ikkje meir enn det.
	// Segja tri ordbøker noko anna, skal dei tri vinna. «Glas» er
	// prøvesteinen: Aasen fører det norrøne «gler», medan nynorsk, bokmaal
	// og NAOB alle segja lågtysk, og det er lågtysken ordet vaart kjem av.
	type kandidat struct {
		visesom, wiki string
		poeng         int
		former        []string       // skrivemaatarne, i den rekkjefylgja dei kom
		tal           map[string]int // kor mange ordbøker skreiv kvar av deim
	}
	var rekkja []*kandidat
	vekt := map[string]*kandidat{}
	leggTil := func(visesom, wiki, ord string, poeng int, fraaLina bool) {
		if ord == "" {
			return
		}
		n := wiki + "\x00" + rotnykel(wiki, ord)
		k := vekt[n]
		if k == nil {
			k = &kandidat{visesom: visesom, wiki: wiki, tal: map[string]int{}}
			vekt[n], rekkja = k, append(rekkja, k)
		}
		if _, sedd := k.tal[ord]; !sedd {
			k.former, k.tal[ord] = append(k.former, ord), 0
		}
		if fraaLina {
			k.tal[ord]++
		}
		k.poeng += poeng
	}
	for i := range svar {
		med := false
		for _, u := range svar[i].Uppslag {
			if tak(u) {
				med = true
				break
			}
		}
		if !med {
			continue
		}
		for _, f := range svar[i].Norroentformer {
			leggTil("norrønt", "Old Norse", f, 1, false)
		}
	}
	// Wiktionary er siste prioritering. Han rekk lengst attende, men er
	// ikkje ei ordbok, og skal ikkje kunna vippa roti burt frå det
	// ordbøkerne segja. Segjer ingen annan noko, tel han med som eit
	// haldepunkt so det iallfall stend ei rot der.
	for _, l := range linor {
		v, w, o := finnRotord(l.l.Tekst)
		if w != "" && o == "" {
			// «fra lavtysk» utan ord etter: det er dette ordet, i det
			// maalet. Me set uppslagsordet inn so røysti ikkje gjeng tapt.
			o = ord
		}
		poeng := 1
		if l.l.Kjelda == "Wiktionary" {
			poeng = 0
		}
		leggTil(v, w, o, poeng, true)
	}

	var beste *kandidat
	rotwiki := ""
	for _, k := range rekkja {
		if beste == nil || k.poeng > beste.poeng {
			beste = k
		}
	}
	if beste != nil {
		// Kva rot som vinn, er Aasen tung med i. Kva *skrivemaate* som
		// stend øvst, er derimot det maali flest hev skrive — Aasen tek
		// uppslagsformi der dei hine siterar den formi ordet stod i.
		ord := beste.former[0]
		for _, f := range beste.former {
			if beste.tal[f] > beste.tal[ord] {
				ord = f
			}
		}
		e.Rot, rotwiki = Rot{Maal: beste.visesom, Ord: ord}, beste.wiki
		e.Rot.Aett, e.Rot.Form = aettFor(beste.wiki)
		// Svarar han ikkje, er rot tom, og ordet stend aaleine.
		var err error
		rot, paaDisk := rotPaaDisk(beste.wiki, strings.TrimLeft(ord, "*"))
		if !paaDisk {
			rot, err = spyrNett(ctx, vakt, "wiktionary", nettfrist,
				func(ctx context.Context) (r Rot, _ error) {
					r.Kjoen, r.Tyding, r.Vidare, r.Former =
						hentRot(ctx, beste.wiki,
							strings.TrimLeft(ord, "*"))
					if merketI(ctx).mellombels() {
						return r, seinFeil{"wiktionary"}
					}
					return r, nil
				})
		}
		if erSein(err) {
			merkSein(svar, "wiktionary")
		}
		e.Rot.Kjoen, e.Rot.Tyding = rot.Kjoen, rot.Tyding
		e.Rot.Vidare, e.Rot.Former = rot.Vidare, rot.Former
	}

	// Steg 3: merk kva linor som peika paa den roti me valde, og lat
	// rotmaalet si eigi lina falla burt — ho stend alt i panelet.
	var kjelder []kjeldekjeda
	for _, l := range linor {
		kjelder = append(kjelder, kjeldekjeda{maal: l.l.Maal, kjelda: l.l.Kjelda, steg: l.steg})
		if l.l.Maal == e.Rot.Maal {
			if e.Rot.Vidare == "" {
				e.Rot.Vidare = l.l.Tekst
			}
			continue
		}
		_, w, o := finnRotord(l.l.Tekst)
		if w != "" && o == "" {
			o = ord
		}
		l.l.TilRoti = !e.Rot.Tom() && w != "" && w == rotwiki &&
			rotnykel(w, o) == rotnykel(rotwiki, e.Rot.Ord)
		if l.l.TilRoti {
			e.Rot.Kjeldor = leggInnEin(e.Rot.Kjeldor, l.l.Maal)
		}
		for _, st := range l.steg {
			if st.sidestykke || st.ord == "" {
				continue
			}
			aett, form := aettFor(st.wiki)
			rute := Upphavsrute{Maal: st.visesom, Ord: st.ord, Aett: aett, Form: form}
			rute.erRot = st.wiki == rotwiki &&
				rotnykel(st.wiki, st.ord) == rotnykel(rotwiki, e.Rot.Ord)
			l.l.Lekk = append(l.l.Lekk, rute)
		}
		e.Linor = append(e.Linor, l.l)
	}
	stillUppEtterRoti(&e)
	merkUlike(e.Linor)

	// Vidare-teksti er Wiktionary sin eigen etymologi for rotordet. Ho er
	// den einaste kjelda som rekk attum roti for dei fleste ordi, og lyt
	// difor merkjast som Wiktionary.
	if e.Rot.Vidare != "" {
		kjelder = append(kjelder, kjeldekjeda{
			maal:   "Wiktionary",
			kjelda: "Wiktionary",
			steg: append([]rotsteg{{wiki: rotwiki, ord: e.Rot.Ord}},
				finnRotsteg(e.Rot.Vidare)...),
		})
	}
	if !e.Rot.Tom() {
		e.Rot.Eldre = byggKjeda(rotwiki, e.Rot.Ord, kjelder)
	}

	// Steg 4: hev me alt eit uppslag for rotmaalet i matrisa, er det
	// betre enn det me nett henta — det er same kjelda, men alt tolka.
	for i := range svar {
		for _, u := range svar[i].Uppslag {
			if u.Maal != e.Rot.Maal || !jamnt(u.Lemma, e.Rot.Ord) {
				continue
			}
			if e.Rot.Kjoen == "" {
				e.Rot.Kjoen = u.Kjoen
			}
			if e.Rot.Tyding == "" && len(u.Tydingar) > 0 {
				e.Rot.Tyding = u.Tydingar[0].Tekst
			}
			if len(e.Rot.Former) == 0 {
				e.Rot.Former = norroentFormer(u)
			}
		}
	}
	return e
}

// kjeldekjeda er den rekkja av forfedrar ei einskild kjelda fører upp.
type kjeldekjeda struct {
	maal   string // det me skriv i lekket: «nynorsk», «NAOB»
	kjelda string // kven som verkeleg sa det, so Wiktionary kann merkjast
	steg   []rotsteg
}

// byggKjeda finn soga attum roti: fyrst næraste forfaderen, sidan hans, og
// so vidare so langt nokon kjelda rekk.
//
// Kjeldorne er ikkje like lange. Nynorskordboka stoggar ved norrønt, medan
// Wiktionary held fram til urindoeuropeisk. Me taka den lengste rekkja som
// gjeng gjenom roti, og merkja kvart lekk med kven som stend attum det.
func byggKjeda(rotWiki, rotOrd string, kjelder []kjeldekjeda) []Rotsteg {
	halar := make([][]rotsteg, len(kjelder))
	noko := false
	for i, k := range kjelder {
		halar[i] = rothale(rotWiki, rotOrd, k.steg)
		if len(halar[i]) > 0 {
			noko = true
		}
	}
	if !noko {
		return nil
	}
	return fletTre(halar, kjelder, 0)
}

// fletTre flettar alle kjedone til eitt tre.
//
// Kjedone gjeng attende i tid, og dei fylgjast so lenge dei er samde.
// Der tvo kjedor segja ulike ting um same steget, deler treet seg, og
// baade greinerne stend. Det er den eldste greini som er verdfull:
// Wiktionary rekk lenger enn ordbøkerne, men er ogso lausare, og
// lesaren skal sjaa kven som segjer kva.
func fletTre(halar [][]rotsteg, kjelder []kjeldekjeda, djup int) []Rotsteg {
	// Grupper etter kva lekk kjedone hev paa dette steget.
	type gruppa struct {
		steg   rotsteg
		hovud  []int // kva kjelde-index som er med
		vidare [][]rotsteg
	}
	var grupper []*gruppa
	for i, h := range halar {
		if djup >= len(h) {
			continue
		}
		s := h[djup]
		nykel := rotnykel(s.wiki, s.ord)
		var g *gruppa
		for _, x := range grupper {
			if rotnykel(x.steg.wiki, x.steg.ord) == nykel {
				g = x
				break
			}
		}
		if g == nil {
			g = &gruppa{steg: s}
			grupper = append(grupper, g)
		}
		g.hovud = append(g.hovud, i)
		g.vidare = append(g.vidare, h)
	}
	if len(grupper) == 0 {
		return nil
	}

	var ut []Rotsteg
	for _, g := range grupper {
		lekk := Rotsteg{Maal: g.steg.visesom, Ord: g.steg.ord, wiki: g.steg.wiki}
		lekk.Aett, lekk.Form = aettFor(g.steg.wiki)
		lekk.BerreWiktionary = true
		for _, i := range g.hovud {
			lekk.Kjeldor = leggInnEin(lekk.Kjeldor, kjelder[i].maal)
			if kjelder[i].kjelda != "Wiktionary" {
				lekk.BerreWiktionary = false
			}
		}
		// Berre dei kjeldone som var samde hit fylgja vidare attende.
		undre := make([][]rotsteg, 0, len(g.hovud))
		undreKjelder := make([]kjeldekjeda, 0, len(g.hovud))
		for k, i := range g.hovud {
			undre = append(undre, g.vidare[k])
			undreKjelder = append(undreKjelder, kjelder[i])
		}
		lekk.Eldre = fletTre(undre, undreKjelder, djup+1)
		ut = append(ut, lekk)
	}
	// Den greini flest kjeldor stø fyrst; ved likt den lengste, so den
	// mest utgreidde soga stend øvst.
	sort.SliceStable(ut, func(i, j int) bool {
		if len(ut[i].Kjeldor) != len(ut[j].Kjeldor) {
			return len(ut[i].Kjeldor) > len(ut[j].Kjeldor)
		}
		return ut[i].Djupn() > ut[j].Djupn()
	})
	return ut
}

// rothale gjev dei forfedrane som stend etter roti i ei rekkje.
func rothale(rotWiki, rotOrd string, steg []rotsteg) []rotsteg {
	frå := -1
	for i, s := range steg {
		if s.sidestykke || s.ord == "" {
			continue
		}
		if s.wiki == rotWiki && rotnykel(s.wiki, s.ord) == rotnykel(rotWiki, rotOrd) {
			frå = i
			break
		}
	}
	if frå < 0 {
		return nil
	}
	var ut []rotsteg
	for _, s := range steg[frå+1:] {
		if !s.sidestykke && s.ord != "" {
			ut = append(ut, s)
		}
	}
	return ut
}

// stillUppEtterRoti flyttar rutone so rotordet stend i same spalta paa
// kvar rad.
//
// Utan dette tyder spalta «steget nummer ein», og det er ikkje jamførlegt:
// nynorsk byrjar i norrønt, medan svensk gjeng um gamalsvensk fyrst, so
// «norrønt gás» hamnar i fyrste spalta paa den eine radi og i andre paa
// den hine. Rettar ein spaltone etter roti i staden, stend same ordet
// under same ordet, og det er nettupp det tabellen er til for.
func stillUppEtterRoti(e *Etymologi) {
	rotplass := func(l Upphavslina) int {
		for i, r := range l.Lekk {
			if r.erRot {
				return i
			}
		}
		return 0
	}

	venstre := 0
	for _, l := range e.Linor {
		if n := rotplass(l); n > venstre {
			venstre = n
		}
	}
	e.Rotspalte = venstre

	for i := range e.Linor {
		fyre := venstre - rotplass(e.Linor[i])
		if fyre > 0 {
			e.Linor[i].Lekk = append(make([]Upphavsrute, fyre), e.Linor[i].Lekk...)
		}
		if n := len(e.Linor[i].Lekk); n > e.Djupn {
			e.Djupn = n
		}
	}
	for i := range e.Linor {
		for len(e.Linor[i].Lekk) < e.Djupn {
			e.Linor[i].Lekk = append(e.Linor[i].Lekk, Upphavsrute{})
		}
	}
}

// merkUlike finn kva skrivemaate som er den vanlege i kvart steg, og
// merkjer dei som skil seg frå henne.
//
// Det er semja som er interessant fyrst — segja fire ordbøker «tilfǫng»
// og ei «tilfang», er det den eine ein vil sjaa. Utan merket lyt ein lesa
// heile spalta og samanlikna teikn for teikn.
func merkUlike(linor []Upphavslina) {
	djupn := 0
	for _, l := range linor {
		if len(l.Lekk) > djupn {
			djupn = len(l.Lekk)
		}
	}
	for i := 0; i < djupn; i++ {
		tal := map[string]int{}
		for _, l := range linor {
			if i < len(l.Lekk) && l.Lekk[i].Ord != "" {
				tal[strings.ToLower(l.Lekk[i].Maal+"\x00"+l.Lekk[i].Ord)]++
			}
		}
		vanleg, mest := "", 0
		for n, t := range tal {
			if t > mest {
				vanleg, mest = n, t
			}
		}
		if mest < 2 {
			continue // ingi semja aa skilja seg frå
		}
		for j := range linor {
			if i < len(linor[j].Lekk) && linor[j].Lekk[i].Ord != "" {
				n := strings.ToLower(linor[j].Lekk[i].Maal + "\x00" + linor[j].Lekk[i].Ord)
				linor[j].Lekk[i].Ulik = n != vanleg
			}
		}
	}
}

// leggInnEin legg ein streng til ei liste um han ikkje stend der frå fyrr.
func leggInnEin(v []string, s string) []string {
	if s == "" {
		return v
	}
	for _, f := range v {
		if f == s {
			return v
		}
	}
	return append(v, s)
}

// norroentFormer set kasusbøygningi upp som fire radar med fire ruter:
// eintal ubunde/bunde, fleirtal ubunde/bunde.
// Formrad er ei kasusrad i det norrøne skjemaet: namnet paa kasusen og
// dei fire rutene eintal/fleirtal × ubunde/bunde.
// Kvar rute er ei *liste* av former, ikkje ein streng med « · » imillom.
// Grunnen er breiddi: «bókar · bǿkr» tvingar spalta til aa verta so
// breid som baae formerne til saman, endaa kvar av dei er halvparten.
// Stend dei under kvarandre, er spalta so breid som den lengste — og
// ingi form vert broti yver ei ramma eller skuva ut av skjermen.
type Formrad struct {
	Namn   string     `json:"namn"`
	Celler [][]string `json:"celler"`
}

func norroentFormer(u Uppslag) []Formrad {
	rekkjor := []struct {
		namn  string
		slott [4]slot
	}{
		{"nominativ", [4]slot{eintUb, eintBu, fleirUb, fleirBu}},
		{"akkusativ", [4]slot{akkEintUb, akkEintBu, akkFleirUb, akkFleirBu}},
		{"dativ", [4]slot{datEintUb, datEintBu, datFleirUb, datFleirBu}},
		{"genitiv", [4]slot{genEintUb, genEintBu, genFleirUb, genFleirBu}},
	}
	var ut []Formrad
	for _, r := range rekkjor {
		rad := Formrad{Namn: r.namn}
		noko := false
		for _, s := range r.slott {
			c := u.Former[s]
			if len(c) > 0 {
				noko = true
			}
			rad.Celler = append(rad.Celler, c)
		}
		if noko {
			ut = append(ut, rad)
		}
	}
	return ut
}

// ---- rotordet ----

// upphavsmaal knyter dei namni kjeldorne nyttar paa eit maal til bolken
// det heiter i Wiktionary. Kvar ordbok skriv sitt: Aasen og ordbokapi
// «norrønt», NAOB «norrønt» og «middelnedertysk», Bokmaalsordboka
// «lavtysk», og vaar eigen wikimal-tydar «lågtysk».
var upphavsmaal = []struct {
	mynster string // slik det stend i teksti, med smaa bokstavar
	visesom string // slik me skriva det
	wiki    string // bolknamnet i Wiktionary
}{
	{"norrøn", "norrønt", "Old Norse"},
	{"gammelnorsk", "norrønt", "Old Norse"},
	{"gamalnorsk", "norrønt", "Old Norse"},
	{"middelnedertysk", "lågtysk", "Middle Low German"},
	{"mellomnedertysk", "lågtysk", "Middle Low German"},
	{"lavtysk", "lågtysk", "Middle Low German"},
	{"lågtysk", "lågtysk", "Middle Low German"},
	{"nedertysk", "lågtysk", "Middle Low German"},
	{"gamalhøgtysk", "gamalhøgtysk", "Old High German"},
	{"gamalsaksisk", "gamalsaksisk", "Old Saxon"},
	{"gamalengelsk", "gamalengelsk", "Old English"},
	{"gamalsvensk", "gamalsvensk", "Old Swedish"},
	{"gamaldansk", "gamaldansk", "Old Danish"},
	{"urgermansk", "urgermansk", "Proto-Germanic"},
	{"protogermansk", "urgermansk", "Proto-Germanic"},
	{"urindoeuropeisk", "urindoeuropeisk", "Proto-Indo-European"},
	{"indoeuropeisk", "urindoeuropeisk", "Proto-Indo-European"},
	{"urnordisk", "urnordisk", "Proto-Norse"},
	{"gamalfransk", "gamalfransk", "Old French"},
	{"gammelfransk", "gamalfransk", "Old French"},
	{"norrøn(t)", "norrønt", "Old Norse"},
	{"latin", "latin", "Latin"},
	{"gresk", "gresk", "Ancient Greek"},
	{"græsk", "gresk", "Ancient Greek"},
	{"fransk", "fransk", "French"},
	{"italiensk", "italiensk", "Italian"},
	{"nederlandsk", "nederlandsk", "Dutch"},
	{"engelsk", "engelsk", "English"},
	{"tysk", "tysk", "German"},
	{"islandsk", "islandsk", "Icelandic"},
}

// rotnykel gjer tvo skrivemaatar av same rotordet til ein og same nykelen.
//
// Ordbøkerne normaliserar norrønt ulikt. Sume set aksent (hús), sume ikkje
// (hus). Og sume siterar den formi ordet stod i, der andre tek uppslagsformi:
// «tilfang» og «tilfǫng» er eitt ord — u-umljod gjer a til ǫ i fleirtal, og
// NAOB segjer det beint ut, «norrønt tilfǫng (flertall)». Ingen av delarne er
// usemja um kva roti er, og daa skal røystorne leggjast i hop, ikkje
// kappast.
// lemmanykel jamnar ut skrivemaaten paa eit uppslagsord: smaa bokstavar
// og ingen aksentar. Islandsk «bók» og norsk «bok» er same ordet skrivi
// paa tvo maatar; dansk «hugge» og norsk «hug» er det ikkje.
//
// Til skilnad frå rotnykel rører han ikkje u-umljoden — han er ei norrøn
// bøygning og seier ingen ting um moderne uppslagsord.
func lemmanykel(ord string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(ord) {
		switch r {
		case '\u0301':
			continue
		case 'á':
			r = 'a'
		case 'é':
			r = 'e'
		case 'í':
			r = 'i'
		case 'ó':
			r = 'o'
		case 'ú':
			r = 'u'
		case 'ý':
			r = 'y'
		}
		b.WriteRune(r)
	}
	return b.String()
}

func rotnykel(wiki, ord string) string {
	// Umljoden gjeld berre der han er ein bøygning: i norrønt og
	// islandsk. Svensk «öl» og «al» er tvo ord, og skal so vera.
	umljod := wiki == "Old Norse" || wiki == "Icelandic"
	var b strings.Builder
	for _, r := range strings.ToLower(ord) {
		switch r {
		case '\u0301', '*': // kombinerande akutt (ǫ́) og stjerna paa attskapte former
			continue
		case 'á':
			r = 'a'
		case 'é':
			r = 'e'
		case 'í':
			r = 'i'
		case 'ó':
			r = 'o'
		case 'ú':
			r = 'u'
		case 'ý':
			r = 'y'
		case 'ǫ', 'ö':
			// Aasen skriv ö der den normaliserte norrønen skriv ǫ, og
			// baae er u-umljod av a: fang → fǫng, hand → hǫnd.
			if !umljod {
				break
			}
			r = 'a'
		}
		b.WriteRune(r)
	}
	return b.String()
}

// rotsteg er eitt steg i eit upphavsutsegn: eit maal og ordet der.
type rotsteg struct {
	visesom, wiki, ord string
	// sidestykke segjer at dette ikkje er ein forfader, men ein slektning
	// i eit anna maal: «jamfør tysk Gans».
	sidestykke bool
}

// stegattende er dei ordi som segja at det som kjem er ein forfader.
var stegattende = []string{"frå", "fra", "från", "av", "or", "ur", "lånt", "laant", "arva", "gjenom", "gjennom", "via", "from"}

// stegsidevegs er dei ordi som segja at det som kjem er ein slektning.
var stegsidevegs = []string{"jamfør", "jamfor", "jfr", "sml", "smh", "cf", "jf"}

// Maalaetter for upphavsmerki. Same grunnen som for kjønsmerki: form,
// kortnamn og farge, so ingen av dei tri ber merket aaleine. Formerne er
// opne der kjønsmerki er fylte, so dei tvo systemi ikkje kann blandast.
var maalaett = map[string]struct{ Aett, Form string }{
	"Old Norse":           {"nordisk", "◇"},
	"Proto-Norse":         {"nordisk", "◇"},
	"Old Swedish":         {"nordisk", "◇"},
	"Old Danish":          {"nordisk", "◇"},
	"Icelandic":           {"nordisk", "◇"},
	"Proto-Germanic":      {"germansk", "△"},
	"Middle Low German":   {"germansk", "△"},
	"Old High German":     {"germansk", "△"},
	"Old Saxon":           {"germansk", "△"},
	"Old English":         {"germansk", "△"},
	"German":              {"germansk", "△"},
	"English":             {"germansk", "△"},
	"Dutch":               {"germansk", "△"},
	"Latin":               {"romansk", "○"},
	"French":              {"romansk", "○"},
	"Old French":          {"romansk", "○"},
	"Italian":             {"romansk", "○"},
	"Proto-Indo-European": {"urindoeuropeisk", "✳"},
	"Ancient Greek":       {"gresk", "◌"},
}

func aettFor(wiki string) (aett, form string) {
	if a, ja := maalaett[wiki]; ja {
		return a.Aett, a.Form
	}
	return "anna", "◌"
}

// finnRotsteg les heile upphavsutsegnet, ikkje berre fyrste steget.
//
// «arva frå norrønt «gás», arva frå urgermansk «*gans», frå urindoeuropeisk
// «*ǵʰh₂éns»» er tri lekk i ei kjeda, og det er kjeda me vil hava — ikkje
// berre det fyrste lekket.
//
// Men ikkje alt som stend etter kvarandre er ei kjeda. DDO skriv «norrønt
// gás, tysk Gans, latin anser»: det fyrste er soga, dei tvo hine er
// slektningar. Difor krev me eit ord som «frå» eller «av» framfyre kvart
// steg etter det fyrste, og eit «jamfør» gjer steget til eit sidestykke
// same kvar det stend.
func finnRotsteg(tekst string) []rotsteg {
	laag := strings.ToLower(tekst)

	// Alle stadene eit maalnamn stend, i tekstrekkjefylgd. Eit lengre namn
	// vinn yver eit kortare som byrjar inni det: «gamalsvensk», ikkje
	// «svensk».
	type traff struct{ i, lengd, m int }
	var alle []traff
	for mi, m := range upphavsmaal {
		for frå := 0; ; {
			j := strings.Index(laag[frå:], m.mynster)
			if j < 0 {
				break
			}
			alle = append(alle, traff{frå + j, len(m.mynster), mi})
			frå += j + len(m.mynster)
		}
	}
	sort.Slice(alle, func(a, b int) bool {
		if alle[a].i != alle[b].i {
			return alle[a].i < alle[b].i
		}
		return alle[a].lengd > alle[b].lengd
	})

	var ut []rotsteg
	slutt := 0 // slutten paa det førre steget, so me kann lesa ordi imillom
	for _, t := range alle {
		if t.i < slutt {
			continue // ligg inni eit maalnamn me alt hev teke
		}
		m := upphavsmaal[t.m]
		o, etter := lesRotord(tekst, t.i+t.lengd)
		millom := laag[slutt:t.i]
		steg := rotsteg{visesom: m.visesom, wiki: m.wiki, ord: o}
		switch {
		case inneheldOrd(millom, stegsidevegs):
			steg.sidestykke = true
		case inneheldOrd(millom, stegattende):
			steg.sidestykke = false
		default:
			// Utan noko ord imillom er berre det fyrste steget soga.
			steg.sidestykke = len(ut) > 0
		}
		ut = append(ut, steg)
		slutt = etter
	}
	return ut
}

// lesRotord plukkar ordet som stend rett etter eit maalnamn, og segjer kvar
// det slutta. Hermeteikn, komma og punktum stengja det av. Stjerna paa ei
// attskapt form fær standa — ho segjer at ordet ikkje er skriftfest.
func lesRotord(tekst string, frå int) (ord string, slutt int) {
	rest := tekst[frå:]
	// hopp yver eit vedheng paa maalnamnet: «norrøn(t)», «norrønt»
	if j := strings.IndexAny(rest, " \t"); j >= 0 {
		frå, rest = frå+j, rest[j:]
	}
	kutta := len(rest) - len(strings.TrimLeft(rest, " \t"))
	frå, rest = frå+kutta, rest[kutta:]
	if m := bøygningsmerke.FindString(rest); m != "" {
		o, z := lesRotord(" "+rest[len(m):], 0)
		return o, frå + len(m) + z - 1
	}
	kutta = len(rest) - len(strings.TrimLeft(rest, " \t«\"'"))
	frå, rest = frå+kutta, rest[kutta:]
	if k := strings.IndexAny(rest, " «»,;.:()\t\n"); k >= 0 {
		rest = rest[:k]
	}
	if len([]rune(strings.Trim(rest, "*"))) < 2 || stoppord[strings.ToLower(rest)] {
		return "", frå + len(rest)
	}
	return rest, frå + len(rest)
}

// bøygningsmerke er forkortingane Norsk Ordbok set framfyre formene: i
// «norrøn(t) nom. sg m minn, f mín» er ordet «minn».
var bøygningsmerke = regexp.MustCompile(
	`^(?:(?:(?:nom|akk|dat|gen)\.|(?:nominativ|akkusativ|dativ|genitiv)\s)` +
		`\s*(?:og\s+)?(?:(?:sg|pl|eint|fl|[mfn])\.?\s+)*)+`)

// stoppord er dei ordi som kann standa rett etter eit maalnamn utan aa
// vera ordet der. Bokmaalsordboka skriv «fra lavtysk beslektet med glans»
// og meiner «det norske ordet, i lågtysk drakt» — ho gjentek det ikkje.
var stoppord = map[string]bool{
	"beslektet": true, "beslekta": true, "samanheng": true, "sammenheng": true,
	"jamfør": true, "jamfor": true, "jfr": true, "jf": true, "sml": true,
	"med": true, "og": true, "av": true, "som": true, "til": true, "i": true,
	"eller": true, "på": true, "paa": true, "frå": true, "fra": true,
	"se": true, "sjaa": true, "sjå": true, "same": true, "samme": true,
	"opphavleg": true, "opprinnelig": true, "truleg": true, "trolig": true,
	"ordet": true, "form": true, "formi": true, "etter": true, "der": true,
	"grunnbetydning": true, "betydning": true, "tyding": true, "eit": true,
	"ei": true, "ein": true, "en": true, "et": true, "the": true,
}

// inneheldOrd ser etter eit av ordi som eit heilt ord i tekstbiten.
func inneheldOrd(tekst string, ord []string) bool {
	for _, f := range strings.FieldsFunc(tekst, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r == 'å' || r == 'æ' || r == 'ø')
	}) {
		for _, o := range ord {
			if f == o {
				return true
			}
		}
	}
	return false
}

// finnRotord gjev fyrste forfaderen i utsegnet — det steget som avgjer kva
// rot lina peikar paa. Stend maalnamnet utan ord etter seg, er det
// uppslagsordet sjølv som er meint, og daa lyt kallaren setja det inn.
func finnRotord(tekst string) (visesom, wiki, ord string) {
	for _, s := range finnRotsteg(tekst) {
		if !s.sidestykke {
			return s.visesom, s.wiki, s.ord
		}
	}
	return "", "", ""
}

// hentRot slær rotordet upp i Wiktionary og hentar tyding, kjøn og
// bøygning frå bolken til det maalet.
func hentRot(ctx context.Context, wiki, ord string) (kjoen, tyding, vidare string, former []Formrad) {
	sida, err := wiktionaryParse(ctx, ord)
	if err != nil || sida == nil {
		return
	}

	// Etymologien til rotordet sjølv — kva *det* kjem av.
	etym, _ := wiktionaryEtymologi(sida)
	for maal, u := range etym {
		if maal == wiki {
			vidare = u
		}
	}

	// Bøygningi, um Wiktionary teiknar ein tabell for maalet.
	for _, bolk := range wiktionarySeksjonar(sida.Parse.Text) {
		_ = bolk
	}
	if seksjon, ja := wiktionarySeksjonar(sida.Parse.Text)[wiki]; ja {
		for _, tab := range wikTabell.FindAllStringSubmatch(seksjon, -1) {
			f, k := wiktionaryTabell(tab[1])
			if len(f) == 0 {
				continue
			}
			if kjoen == "" {
				kjoen = k
			}
			u := Uppslag{Former: f}
			if r := norroentFormer(u); len(r) > 0 {
				former = r
			}
			break
		}
	}

	// Tydingi kjem or REST-endepunktet, som er reinare enn wikiteksti.
	raatt, err := wiktionaryTydingar(ctx, ord)
	if err != nil || len(raatt) == 0 {
		return
	}
	var etter map[string][]wiktionaryArtikkel
	if json.Unmarshal(raatt, &etter) != nil {
		return
	}
	for _, artiklar := range etter {
		for _, a := range artiklar {
			if a.Language != wiki || len(a.Definitions) == 0 {
				continue
			}
			if t := reinsHTML(a.Definitions[0].Definition); t != "" && tyding == "" {
				tyding = avkort(t, 140)
			}
		}
	}
	return
}
