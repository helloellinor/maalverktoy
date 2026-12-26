package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
)

var naobKlient = nettklient()

// NAOB — Det Norske Akademis ordbok — er det store historiske verket for
// bokmaal og riksmaal, motstykket til SAOB og ODS. Han gjev tydingar med
// litterære sitat, aarstal og verk, og ei etymologi som Bokmaalsordboka
// ikkje hev rom til.
//
// Sida er server-teikna HTML utan botsperra, og robots.txt segjer
// «Allow: /» med berre /nulltreff/ stengt. Difor hentar me henne beint,
// eitt uppslag um gongen, og legg svaret i buffermappa so det same ordet
// aldri vert henta tvo gonger.
const naobURL = "https://naob.no/ordbok/"

// naobMaks* held utskrifti i taum. Artikkelen um «hus» hev 27 tydingar og
// 105 sitat; det er meir enn nokon vil lesa i ein tabell.
const (
	naobMaksTydingar = 8
	naobMaksSitat    = 4
)

type naobArtikkel struct {
	Ord       string
	Ordklasse string
	Klassor   []ordklassa // alle artikkelen fører, den fyrste er Ordklasse
	Norm      string      // «MODERAT BOKMÅL» og liknande
	Kjoen     string
	Uttale    string
	Etymologi string
	Boying    string
	Homograf  int
	Boyingar  map[string]string // merkelapp -> form, frå bøygningsskjemaet
	Tydingar  []Tyding
	// Sitat er dei sitati me ikkje kunde festa til nokor tyding.
	Sitat   []Sitat
	Uttrykk []string
}

// sokNaob hentar og tolkar NAOB-artikkelen.
func sokNaob(ctx context.Context, ord string) (Svar, error) {
	raatt, funne, err := naobHent(ctx, ord)
	if err != nil {
		return Svar{}, err
	}
	if !funne {
		return Svar{Merknad: "ikkje funne"}, nil
	}

	var artiklar []naobArtikkel
	// Ei trefflista hev inkje uppslagsord; henne tek me nedanfor.
	if lemma, _ := naobNamn(raatt); lemma != "" {
		if !naobSvarar(raatt, ord) {
			return Svar{Merknad: "ikkje funne"}, nil
		}
		artiklar = append(artiklar, naobTolk(raatt, lemma))
	}

	// Hev ordet fleire homografar, gjev naob.no ei trefflista i staden
	// for ein artikkel, og dei ekte artiklarne ligg under «dag_1»,
	// «dag_2». Daa lyt me fylgja lenkjone.
	if len(artiklar) == 0 || (len(artiklar[0].Tydingar) == 0 &&
		artiklar[0].Etymologi == "") {
		artiklar = naobHentAlle(ctx, naobHomografar(raatt, ord), ord)
	}
	if len(artiklar) == 0 {
		return Svar{Merknad: "ikkje funne"}, nil
	}

	var svar Svar
	for _, a := range artiklar {
		svar.Bolkar = append(svar.Bolkar, naobBolk(a))
		for _, del := range naobKlassedelar(a) {
			if u := naobUppslag(del); u != nil {
				u.Homograf = a.Homograf
				svar.Uppslag = append(svar.Uppslag, *u)
			}
		}
	}
	return svar, nil
}

// naobMaksHomografar er eit tak mot ei sida som er tolka gale. «bakke» hev
// flest av dei me veit um, og han hev ti.
const naobMaksHomografar = 16

// naobHentAlle hentar kvar homograf, fire um gongen. Alle lyt vera med:
// ordklassa lesaren er ute etter, kann vera den siste.
func naobHentAlle(ctx context.Context, stigar []string,
	ord string) (ut []naobArtikkel) {
	stigar = stigar[:min(len(stigar), naobMaksHomografar)]
	alle := make([]naobArtikkel, len(stigar))
	plass := make(chan struct{}, 4)
	var vent sync.WaitGroup
	for i, sti := range stigar {
		vent.Add(1)
		go func() {
			defer vent.Done()
			plass <- struct{}{}
			defer func() { <-plass }()
			h, funne, err := naobHent(ctx, sti)
			if err != nil || !funne {
				return
			}
			alle[i] = naobTolk(h, ord)
			alle[i].Homograf = i + 1
		}()
	}
	vent.Wait()
	for _, a := range alle {
		if len(a.Tydingar) > 0 || a.Etymologi != "" {
			ut = append(ut, a)
		}
	}
	return ut
}

// naobHomografar finn lenkjone til dei nummererte artiklarne paa ei
// trefflista: «dag_1», «dag_2».
func naobHomografar(h, ord string) []string {
	mynster := regexp.MustCompile(`/ordbok/(` + regexp.QuoteMeta(ord) + `_\d+)`)
	sedd := map[string]bool{}
	var ut []string
	for _, m := range mynster.FindAllStringSubmatch(h, -1) {
		if !sedd[m[1]] {
			sedd[m[1]] = true
			ut = append(ut, m[1])
		}
	}
	// «bakke_10» kjem etter «bakke_9».
	sort.Slice(ut, func(i, j int) bool {
		if len(ut[i]) != len(ut[j]) {
			return len(ut[i]) < len(ut[j])
		}
		return ut[i] < ut[j]
	})
	return ut
}

func naobBolk(a naobArtikkel) Bolk {
	b := Bolk{Yverskrift: a.Ord}
	if a.Homograf > 0 {
		b.Yverskrift += homografMerke(a.Homograf)
	}
	var merke []string
	if a.Ordklasse != "" {
		merke = append(merke, a.Ordklasse)
	}
	if a.Kjoen != "" {
		merke = append(merke, a.Kjoen)
	}
	if a.Boying != "" {
		merke = append(merke, a.Boying)
	}
	if len(merke) > 0 {
		b.Yverskrift += "  " + dim(strings.Join(merke, ", "))
	}
	if a.Uttale != "" {
		b.Linor = append(b.Linor, dim("uttala:  ")+a.Uttale)
	}
	if a.Etymologi != "" {
		b.Linor = append(b.Linor, dim("upphav:  ")+a.Etymologi)
	}
	for i, t := range a.Tydingar {
		if i >= naobMaksTydingar {
			b.Linor = append(b.Linor, dim("… og "+talPaa(len(a.Tydingar)-i, "tyding", "tydingar")+" til"))
			break
		}
		b.Linor = append(b.Linor, fmt.Sprintf("%s. %s", t.Nr, avkort(t.full(), 260)))
		for j, d := range t.Doeme {
			if j >= 2 {
				break
			}
			b.Linor = append(b.Linor, "   "+dim("› ")+avkort(d, 150))
		}
		// Sitati stend under si eigi tyding, ikkje i ein sekk til slutt.
		for j, c := range t.Sitat {
			if j >= 2 {
				break
			}
			b.Linor = append(b.Linor, "   "+dim("· ")+avkort(c.Tekst, 170)+dim(sitatKjelda(c)))
		}
	}
	for i, s := range a.Sitat {
		if i >= naobMaksSitat {
			b.Linor = append(b.Linor, "   "+dim("… og "+talPaa(len(a.Sitat)-i, "sitat", "sitat")+" til"))
			break
		}
		b.Linor = append(b.Linor, "   "+dim("· ")+avkort(s.Tekst, 190)+dim(sitatKjelda(s)))
	}
	for i, u := range a.Uttrykk {
		if i >= 6 {
			break
		}
		b.Linor = append(b.Linor, "   "+dim("uttrykk: ")+avkort(u, 160))
	}

	return b
}

// naobKlassorAv les klassone i eska «preposisjon, adverb». Det som stend
// etter «tradisjonelt:», er eit eldre namn paa same klassa.
func naobKlassorAv(ledd string) (ut []ordklassa) {
	ledd = naobTradisjon.ReplaceAllString(ledd, "")
	for _, namn := range naobOrdklasse.FindAllString(ledd, -1) {
		if k := lesKlassa(namn); !slices.Contains(ut, k) {
			ut = append(ut, k)
		}
	}
	return ut
}

// naobKlassedelar deler ein artikkel um fleire ordklassor, so kvar klassa
// fær tydingane sine. NAOB merkjer tydingi med klassa, og ei undertyding
// («2.1») høyrer til same klassa som «2». Ei klassa ingi tyding er merkt
// med, fær dei umerkte.
func naobKlassedelar(a naobArtikkel) []naobArtikkel {
	if len(a.Klassor) < 2 {
		return []naobArtikkel{a}
	}
	merkt := map[string][]ordklassa{} // nummeret -> klassone
	av := make([][]ordklassa, len(a.Tydingar))
	for i, t := range a.Tydingar {
		for _, k := range naobKlassorAv(
			strings.Join(t.Kvalifikator, ", ")) {
			if slices.Contains(a.Klassor, k) {
				av[i] = append(av[i], k)
			}
		}
		for nr := t.Nr; len(av[i]) == 0 && nr != ""; {
			nr = nr[:max(0, strings.LastIndex(nr, "."))]
			av[i] = merkt[nr]
		}
		merkt[t.Nr] = av[i]
	}
	var ut []naobArtikkel
	for i, k := range a.Klassor {
		del := a
		del.Ordklasse, del.Tydingar = k.namn(), nil
		if i > 0 {
			// Formene og dei lause sitati høyrer til den fyrste.
			del.Boyingar, del.Sitat = nil, nil
		}
		for _, umerkte := range []bool{false, true} {
			for j, t := range a.Tydingar {
				if slices.Contains(av[j], k) ||
					umerkte && len(av[j]) == 0 {
					del.Tydingar = append(del.Tydingar, t)
				}
			}
			if len(del.Tydingar) > 0 {
				break
			}
		}
		ut = append(ut, del)
	}
	return ut
}

// naobUppslag legg NAOB inn i bokmaalskolonna. Han deler kolonna med
// Bokmaalsordboka: ho gjev formerne, han gjev tydingsdjupna og sitati.
func naobUppslag(a naobArtikkel) *Uppslag {
	klassa := lesKlassa(a.Ordklasse)
	if klassa == klasseUkjend {
		return nil
	}

	u := nyttUppslag("NAOB", "NAOB", a.Ord, klassa, rangNaob)
	u.Kjoen = a.Kjoen
	u.Uttale = a.Uttale
	// Grunnformi stend ikkje i skjemaet — ho er sjølve uppslagsordet.
	switch klassa {
	case klasseNamnord:
		u.legg(eintUb, a.Ord)
	case klasseGjerningord:
		u.legg(infinitiv, a.Ord)
	case klasseKjenneord, klasseBiord:
		u.legg(positiv, a.Ord)
	}
	for merkelapp, form := range a.Boyingar {
		for _, f := range strings.Split(form, ",") {
			u.legg(naobSlot(merkelapp), strings.TrimSpace(f))
		}
	}
	u.leggUpphav(a.Etymologi)
	for _, t := range a.Tydingar {
		t.Homograf, t.Kjelde = a.Homograf, "NAOB"
		u.Tydingar = append(u.Tydingar, t)
	}
	// Sitati som er ankra i ei tyding fylgja henne alt. Desse er dei
	// uankra, og dei skal ikkje verta til «døme» paa noko serskilt.
	for _, s := range a.Sitat {
		u.leggSitat(s)
	}
	for _, t := range u.Tydingar {
		for _, c := range t.Sitat {
			u.leggSitat(c)
		}
	}
	if u.tomt() {
		return nil
	}
	return u
}

// naobFeilLista segjer um sida er ei trefflista endaa ordet hev sin eigen
// artikkel. Buffermappa skil ikkje «For» fraa «for», og naob.no svarar med
// lista paa det fyrste.
func naobFeilLista(h, ord string) bool {
	lemma, _ := naobNamn(h)
	return lemma == "" && strings.Contains(h, `href="/ordbok/`+ord+`"`)
}

// naobHent hentar sida, or buffermappa naar ho ligg der.
func naobHent(ctx context.Context, ord string) (string, bool, error) {
	stig, err := bufferFil("naob", ord)
	if err == nil {
		b, lesFeil := osLes(stig)
		if lesFeil == nil && !naobFeilLista(string(b), ord) {
			return string(b), len(b) > 0, nil
		}
	}

	req, byggFeil := http.NewRequestWithContext(ctx, http.MethodGet, naobURL+url.PathEscape(ord), nil)
	if byggFeil != nil {
		return "", false, byggFeil
	}
	req.Header.Set("User-Agent", nettNamn)
	req.Header.Set("Accept", "text/html")

	resp, nettFeil := naobKlient.Do(req)
	if nettFeil != nil {
		return "", false, fmt.Errorf("nettfeil: %w", nettFeil)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		if stig != "" {
			osSkriv(stig, nil) // hugs at ordet ikkje finst
		}
		return "", false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return "", false, fmt.Errorf("naob.no svara %s", resp.Status)
	}

	raatt, lesFeil := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if lesFeil != nil {
		return "", false, lesFeil
	}
	if stig != "" {
		osSkriv(stig, raatt)
	}
	return string(raatt), true, nil
}

// ---- tolkingi ----

var (
	naobBetydningNr = regexp.MustCompile(`(?is)class="betydningnr"[^>]*>(.*?)</`)
	naobOverskrift  = regexp.MustCompile(`(?is)<[a-z0-9]+[^>]*class="[^"]*\boverskrift\b[^"]*"[^>]*>(.*?)</[a-z0-9]+>`)
	// Ordklassa som heilt ord. Utan ordgrensone slær «substantiv» til
	// inne i «verbalsubstantiv». Fyrste treffet i teksti vinn, so
	// rekkjefylgdi her er likegyld.
	naobOrdklasse = regexp.MustCompile(`\b(substantiv|verb|adjektiv|` +
		`adverb|pronomen|preposisjon|determinativ|konjunksjon|` +
		`subjunksjon|interjeksjon)\b`)
	// Ordklassa stend i si eigi eska. Artiklane um «pronomen» og
	// «verb» hev klassenamnet i uppslagsordet òg.
	naobKlasseledd = regexp.MustCompile(
		`(?is)class="ordklasseledd[^"]*"[^>]*>(.*?)</div>`)
	naobTradisjon = regexp.MustCompile(`tradisjonelt:[^)]*`)
	naobKlasseRe  = func(k string) *regexp.Regexp {
		return regexp.MustCompile(`(?is)<(div|span|p)[^>]*class="[^"]*\b` + k + `\b[^"]*"[^>]*>`)
	}
)

// naobTolk plukkar artikkelen frå sida.
func naobTolk(h, ord string) naobArtikkel {
	a := naobArtikkel{Ord: ord}

	// Ordklassa og normnivået stend i hovudet, fyre fyrste yverskrifti.
	hovud := h
	if i := strings.Index(h, "UTTALE"); i > 0 {
		hovud = h[:i]
	} else if i := strings.Index(h, "ETYMOLOGI"); i > 0 {
		hovud = h[:i]
	}
	flat := reinsHTML(hovud)
	// Ordklassa lyt lesast som eit heilt ord.
	//
	// Fyrr stod det strings.Contains her, og «substantiv» stod fyrst i
	// lista. NAOB skriv bøygningi til «gange²» soleis:
	//
	//	gange verb MODERAT BOKMÅL ganget, ganget, ganging …
	//	  preteritum ganget … verbalsubstantiv ganging
	//
	// «verbalsubstantiv» inneheld «substantiv», so verbet «gange» — det
	// ein gjer naar ein gongar tvo tal — vart lagt inn som eit namnord,
	// og NAOB sine tvo verb vart til eitt.
	ledd := flat
	if m := naobKlasseledd.FindStringSubmatch(hovud); m != nil {
		ledd = reinsHTML(m[1])
		a.Klassor = naobKlassorAv(ledd)
	}
	a.Ordklasse = naobOrdklasse.FindString(ledd)
	// Kjønnet lyt heita det same som hjaa dei hine kjeldorne, elles stend
	// «inkjekjøn · nøytrum» i cella og segjer det same tvo gonger.
	for raatt, vaart := range map[string]string{
		"nøytrum":     "inkjekjøn",
		"hankjønn":    "hankjøn",
		"hunkjønn":    "hokjøn",
		"felleskjønn": "hankjøn/hokjøn",
	} {
		if strings.Contains(flat, raatt) {
			a.Kjoen = vaart
			break
		}
	}

	// Seksjonane er merkte med yverskrifter i store bokstavar.
	a.Boyingar = naobBoyingar(h)
	a.Uttale = naobSeksjon(h, "UTTALE")
	a.Etymologi = naobSeksjon(h, "ETYMOLOGI")

	for _, t := range naobBetydningar(h) {
		// Ei tyding hjaa NAOB er sett saman av fleire esker etter kvarandre,
		// ikkje av ei:
		//
		//	<div class="betydningsskiller inline-eske">mest i forbindelse med nektelse</div>
		//	<div class="inline-eske">ha bruk for</div>
		//	<div class="inline-eske">; <a>trenge</a></div>
		//
		// Den fyrste er bruksmerket, dei hine er sjølve forklaringi. Tek
		// ein berre den fyrste, sit ein att med merkelappen og misser
		// tydingi — som er det ein slo upp for.
		//
		// Sitati ligg i same eska, i ein sitatseksjon. Dei skal ikkje med
		// her; dei er bruk, ikkje tyding.
		hovud := t
		for _, etter := range []string{"sitatseksjon", "redeksseksjon", "eksempel", "uttrykk"} {
			if i := strings.Index(hovud, etter); i > 0 {
				hovud = hovud[:i]
			}
		}
		// Fagmerket stend i si eigi eska og er ikkje ein del av tydingi.
		// «anatomi, zoologi» framfyre «rør, åre som blod sirklar gjenom»
		// er ikkje noko ordet tyder — det er kvar ordet vert nytta. Fyrr
		// rann dei tvo i hop, og lappen i nettet vart faget i staden for
		// tydingi.
		var merke, kvalar, skilarar []string
		for _, b := range naobInnhald(hovud, "betydningsskiller") {
			heile := reinsHTML(b)
			if heile == "" {
				continue
			}
			skilarar = append(skilarar, heile)
			rest := heile
			for _, f := range naobInnhald(b, "fag") {
				m := reinsHTML(f)
				if m == "" {
					continue
				}
				if !finst(merke, m) {
					merke = append(merke, m)
				}
				rest = strings.Replace(rest, m, "", 1)
			}
			// Det som stend att naar fagmerki er tekne ut, er
			// innskrenkingi: «mest um eldre tilhøve».
			if k := strings.Trim(rest, " ,;·|"); k != "" {
				kvalar = append(kvalar, k)
			}
		}
		var delar []string
		for _, b := range naobInnhald(hovud, "inline-eske") {
			d := reinsHTML(b)
			// Fyrste eska er skiljaren, som me alt hev teki ut.
			if finst(skilarar, d) || finst(merke, d) || finst(kvalar, d) {
				continue
			}
			// NAOB set ein loddrett strek framfyre tilvisingi. Naar
			// tilvisingi vert skild ut, vart streken staaande att aaleine
			// sist i teksti — «… egenskaper felles |».
			d = strings.TrimSpace(strings.TrimPrefix(d, "|"))
			// Ei eska inni ei anna gjev same teksti tvo gonger.
			if d == "" || (len(delar) > 0 && strings.Contains(delar[len(delar)-1], d)) {
				continue
			}
			delar = append(delar, d)
		}
		if len(delar) == 0 {
			continue
		}
		tyding := strings.Join(delar, " ")
		for _, teikn := range []string{";", ",", ":"} {
			tyding = strings.ReplaceAll(tyding, " "+teikn, teikn)
		}
		tyding = strings.TrimSpace(strings.Trim(tyding, "|"))
		if tyding == "" {
			continue
		}
		// Sitati til denne tydingi ligg i same eska, i sitatseksjonen me
		// nett klipte av. Dei er *anka* i tydingi — det er den sikraste
		// provenansen nokor kjelda gjev oss — og skal fylgja henne.
		ny := nyTyding(strings.TrimSpace(tyding))
		ny.Merke = append(merke, ny.Merke...)
		ny.Kvalifikator = kvalar
		ny.Nr = fmt.Sprint(len(a.Tydingar) + 1)
		if m := naobBetydningNr.FindStringSubmatch(t); m != nil {
			if n := strings.TrimSpace(reinsHTML(m[1])); n != "" {
				ny.Nr = strings.TrimSuffix(n, ".")
			}
		}
		ny.Kjelde = "NAOB"
		// Redaksjonsdømi («redeks») er NAOBs eigne bruksdøme til nett
		// denne tydingi. Dei laag fyrr klistra inn i sjølve tydingsteksti.
		if i := strings.Index(t, "redeksseksjon"); i >= 0 {
			for _, e := range naobInnhald(t[i:], "redeks inline-eske") {
				ny.leggDoeme(reinsHTML(e))
			}
		}
		ny.Sitat = naobSitat(t)
		for i := range ny.Sitat {
			ny.Sitat[i].Maal = "riksmål"
		}
		a.Tydingar = append(a.Tydingar, ny)
	}
	// Sitat som ligg utanum alle tydingsboksarne er uankra. Dei skal med,
	// men skal ikkje gjeva seg ut for aa høyra til den fyrste tydingi.
	a.Sitat = naobSitatUtanum(h, a.Tydingar)
	for _, s := range naobInnhald(h, "uttrykk") {
		if t := reinsHTML(s); t != "" && len([]rune(t)) < 120 {
			a.Uttrykk = append(a.Uttrykk, t)
		}
	}
	return a
}

// naobSeksjon gjev teksti millom ei yverskrift og den neste.
func naobSeksjon(h, namn string) string {
	plassar := naobOverskrift.FindAllStringSubmatchIndex(h, -1)
	for i, p := range plassar {
		if !strings.EqualFold(strings.TrimSpace(reinsHTML(h[p[2]:p[3]])), namn) {
			continue
		}
		slutt := len(h)
		if i+1 < len(plassar) {
			slutt = plassar[i+1][0]
		}
		return avkort(reinsHTML(h[p[1]:slutt]), 260)
	}
	return ""
}

// naobInnhald gjev innhaldet i kvart element med den gjevne klassa.
// Han fylgjer nøstingi, so ei betydning med inline-esker inni seg kjem
// heil ut.
func naobInnhald(h, klasse string) []string {
	re := naobKlasseRe(klasse)
	var ut []string
	frå := 0
	for {
		m := re.FindStringIndex(h[frå:])
		if m == nil {
			return ut
		}
		start := frå + m[0]
		innStart := frå + m[1]
		tag := strings.ToLower(regexp.MustCompile(`(?i)^<([a-z0-9]+)`).FindStringSubmatch(h[start:])[1])
		if slutt, ok := naobLukk(h, innStart, tag); ok {
			ut = append(ut, h[innStart:slutt])
			frå = slutt
			continue
		}
		frå = innStart
	}
}

// naobLukk finn den avsluttande merkelappen som høyrer til, med nøsting.
func naobLukk(h string, frå int, tag string) (int, bool) {
	opna := regexp.MustCompile(`(?i)<` + tag + `[\s>]`)
	stengd := regexp.MustCompile(`(?i)</` + tag + `\s*>`)
	djupn := 1
	i := frå
	for i < len(h) {
		o := opna.FindStringIndex(h[i:])
		s := stengd.FindStringIndex(h[i:])
		if s == nil {
			return 0, false
		}
		if o != nil && o[0] < s[0] {
			djupn++
			i += o[1]
			continue
		}
		djupn--
		if djupn == 0 {
			return i + s[0], true
		}
		i += s[1]
	}
	return 0, false
}

// naobBoyingSkjema plukkar par av merkelapp og form or bøygningsskjemaet.
var naobBoyingSkjema = regexp.MustCompile(
	`(?is)boeyningsform-ledetekst[^"]*"[^>]*>(.*?)</div>\s*<div class="table-body-cell[^"]*"[^>]*>(.*?)</div>`)

// naobBoyingar les skjemaet. NAOB fører berre dei formerne som ikkje kann
// reknast ut — hovudformer, som hjaa Aasen — so eit namnord gjev bunden
// eintal og ubunden fleirtal, og eit verb preteritum og partisipp.
func naobBoyingar(h string) map[string]string {
	ut := map[string]string{}
	for _, m := range naobBoyingSkjema.FindAllStringSubmatch(h, -1) {
		merkelapp := strings.ToLower(reinsHTML(m[1]))
		form := reinsHTML(m[2])
		if merkelapp == "" || form == "" || merkelapp == "genus" {
			continue
		}
		ut[merkelapp] = form
	}
	return ut
}

// naobSlot omset merkelappane i skjemaet til slottane i matrisa.
func naobSlot(merkelapp string) slot {
	switch merkelapp {
	case "ubestemt form entall":
		return eintUb
	case "bestemt form entall":
		return eintBu
	case "ubestemt form flertall":
		return fleirUb
	case "bestemt form flertall":
		return fleirBu
	case "presens":
		return presens
	case "preteritum":
		return preteritum
	case "perfektum partisipp":
		return perfPart
	case "imperativ":
		return imperativ
	case "komparativ":
		return komparativ
	case "superlativ":
		return superlativ
	}
	// «ubestemt artikkel», «verbalsubstantiv», «nøytrum», «flertall» hjaa
	// kjenneordi — dei hava ingi rad i matrisa, og skal ikkje tvingast inn.
	return slotUkjend
}

// naobSitatLi finn kvart <li> i sitatseksjonen.
var (
	naobSitatLi    = regexp.MustCompile(`(?is)<li[^>]*>(.*?)</li>`)
	naobSitatTekst = regexp.MustCompile(`(?is)<div[^>]*class="[^"]*\bsitat\b[^"]*"[^>]*>(.*?)</div>`)
	naobVerk       = regexp.MustCompile(`(?is)<a[^>]*class="[^"]*\bverk\b[^"]*"[^>]*>(.*?)</a>`)
	naobAar        = regexp.MustCompile(`(?is)<span[^>]*class="[^"]*\baar\b[^"]*"[^>]*>(.*?)</span>`)
	naobFyrsteSpan = regexp.MustCompile(`(?is)<span[^>]*>(.*?)</span>`)
)

// naobSitat plukkar sitati med forfattar, verk og aarstal.
//
// Kvart sitat stend i eit <li> med teksti fyrst og kjelda etter, i ei
// parentes: forfattaren i eit namnlaust span, verket i ein <a class="verk">
// og aarstalet i <span class="aar">.
func naobSitat(h string) []Sitat {
	i := strings.Index(h, "sitatseksjon")
	if i < 0 {
		return nil
	}
	var ut []Sitat
	for _, m := range naobSitatLi.FindAllStringSubmatch(h[i:], -1) {
		li := m[1]
		tm := naobSitatTekst.FindStringSubmatch(li)
		if tm == nil {
			continue
		}
		s := Sitat{Tekst: reinsHTML(tm[1]), Slag: "sitat"}
		if s.Tekst == "" {
			continue
		}
		if v := naobVerk.FindStringSubmatch(li); v != nil {
			s.Verk = reinsHTML(v[1])
		}
		if aa := naobAar.FindStringSubmatch(li); aa != nil {
			s.Aar = reinsHTML(aa[1])
		}
		// Forfattaren er det fyrste spanet etter sjølve sitatet.
		if etter := li[len(tm[0])+strings.Index(li, tm[0]):]; etter != "" {
			if f := naobFyrsteSpan.FindStringSubmatch(etter); f != nil {
				if n := reinsHTML(f[1]); n != "" && n != s.Aar {
					s.Forfattar = n
				}
			}
		}
		ut = append(ut, s)
	}
	return ut
}

// sitatKjelda skriv kjelda etter eit sitat: « — Ibsen, Kongs-Emnerne 1863».
func sitatKjelda(s Sitat) string {
	var b []string
	if s.Forfattar != "" {
		b = append(b, s.Forfattar)
	}
	if s.Verk != "" {
		b = append(b, s.Verk)
	}
	if s.Aar != "" {
		b = append(b, s.Aar)
	}
	if len(b) == 0 {
		return ""
	}
	return "  — " + strings.Join(b, ", ")
}

// naobSitatUtanum gjev dei sitati som ikkje alt er festa til ei tyding.
//
// Eit sitat som stend i tydingseska hev ein provenans ingi anna kjelda
// gjev oss: redaktøren sjølv sette det der. Dei sitati skal fylgja tydingi
// si. Dei som ligg utanum er uankra, og skal segja frå um det ved aa
// standa for seg.
func naobSitatUtanum(h string, tydingar []Tyding) []Sitat {
	festa := map[string]bool{}
	for _, t := range tydingar {
		for _, s := range t.Sitat {
			festa[s.Tekst] = true
		}
	}
	var ut []Sitat
	for _, s := range naobSitat(h) {
		if !festa[s.Tekst] {
			ut = append(ut, s)
		}
	}
	return ut
}

// naobBetydningar samlar tydingsboksarne i den rekkja dei stend, ogso dei
// som ligg inni ein annan.
//
// NAOB skriv undertydingar som ein boks inni ein boks: «4» held «4.1»
// inni seg. Fyrr rann dei tvo i hop — heile 4.1 hamna inni tilvisingi
// til 4, so «botanikk rør som leder vann og næringsstoffer i planter»
// stod som um det var eit ord ein kunde slaa upp. Kvar boks er si eigi
// tyding, og den ytre skal slutta der den indre byrjar.
func naobBetydningar(h string) []string {
	var ut []string
	for _, b := range naobInnhald(h, "betydning") {
		inni := naobInnhald(b, "betydning")
		eige := b
		if len(inni) > 0 {
			// Klipp den ytre der den fyrste indre byrjar.
			if i := naobKlasseRe("betydning").FindStringIndex(b); i != nil {
				eige = b[:i[0]]
			}
		}
		ut = append(ut, eige)
		ut = append(ut, naobBetydningar(b)...)
	}
	return ut
}
