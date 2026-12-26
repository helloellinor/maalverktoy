package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// ISLEX er den islensk-nordiske ordboki aat Árni Magnússon-instituttet.
//
// Ho er den einaste kjelda me hava som segjer kva *same ordet* heiter i alle
// dei nordiske maali paa ein gong: kvart islenskt uppslag ber jamningarne
// sine paa nynorsk, bokmaal, dansk, svensk og føroysk, lagde inn av
// leksikografar og ikkje maskinumsette.
//
// Det gjev tvo søk, og me gjera baae:
//
//  1. beint paa skrivemaaten — er ordet sjølv eit islenskt uppslag?
//  2. tvers gjenom maali — kva islenske uppslag hev ordet vaart som
//     jamning? Derifraa kann me lesa av kva dei hine maali segja.
//
// Det andre er det interessante for landsmaal: skriv du «tilfang», fær du
// vita at islendingen segjer «orðaforði» og færøyingen «orðafeingi».
const islexAPI = "https://islex.arnastofnun.is/django/api/flettur_v4/"

// islexMaksTreff avgrensar kor mange islenske uppslag me leggja fram. Eit
// vanlegt ord som «hand» stend i hundradvis av dei.
const islexMaksTreff = 6

// islexMaal er dei maali ISLEX set upp mot islensk, i den rekkjefylgdi dei
// tyda for oss: nynorsk fyrst, so grannemaali.
// Rekkjefylgdi er den same som i bøygningstabellen — nynorsk, bokmaal,
// svensk, dansk — so dei tvo tabellarne kann lesast loddrett mot einannan.
// Føroysk kjem sist; honom hev me ikkje elles.
//
// teg er koden API-en brukar, kode er den ISO-koden nedlastingi brukar.
// Dei tvo er ikkje dei same, og det er verdt aa hava baae her heller enn
// eit umsetjingskart ein stad til: «NO-N» og «nno» er same maalet.
var islexMaal = []struct{ teg, kode, namn string }{
	{"NO-N", "nno", "nynorsk"},
	{"NO-B", "nob", "bokmål"},
	{"SE", "swe", "svensk"},
	{"DA", "dan", "dansk"},
	{"FO", "fao", "føroysk"},
}

// Finsk er med i ISLEX, men ikkje her. Det er ikkje eit nordisk maal —
// det er finsk-ugrisk, og hev korkje same ordtilfanget, same bøygningi
// eller same røterne. Ei finsk jamning kann segja kva ordet *tyder*, men
// aldri noko um kvar det kjem fraa eller korleis det bøygjer seg, og det
// er det me spyrja um. Ho tok berre plass i tabellen.

type islexTreff struct {
	Count   int           `json:"count"`
	Results []islexFletta `json:"results"`
}

// islexFletta er eitt islenskt uppslag. Alt innhaldet ligg flatt i items,
// og teg-feltet segjer kva kvar bit er: «NO-N-jafn» er ei nynorsk jamning,
// «NO-N-þýð» ei nynorsk umsetjing av ei einskild tyding, «OSAMB» eit
// fast uttrykk, «DÆMI» eit døme.
type islexFletta struct {
	Flid   int         `json:"flid"`
	Fletta string      `json:"fletta"`
	Ofl    string      `json:"ofl"`
	Items  []islexItem `json:"items"`
}

type islexItem struct {
	Teg   string `json:"teg"`
	Texti string `json:"texti"`
}

// Jamning er eitt islenskt uppslag med jamningarne sine, strukturert so
// sida kann setja det inn i den ordklassa det høyrer til i staden for aa
// leggja det nedst som endaa ei kjelda.
//
// Dette er den einaste kjelda me hava som er ordna etter *ordet* og ikkje
// etter maalet. Difor kann ho binda spaltorne i hop: ei rad per maal, med
// same tydingi tvers yver.
type Jamning struct {
	Fletta string `json:"fletta"`
	Ofl    string `json:"ofl,omitempty"`
	Klassa string `json:"klassa,omitempty"`
	Merke  string `json:"merke,omitempty"`
	Flid   int    `json:"flid,omitempty"`

	// Tydingar er ei blokk per tyding. Dette er den einaste staden i
	// verktøyet der me *veit* kva som er det same ordet paa tvers av
	// maali: ISLEX heng jamningarne inni kvar tyding, so «hús» vert
	// «mannvirki: hus» og «hylki: hylster» og ikkje ei røys.
	//
	// Ho er tom naar svaret kom fraa API-en, som er flat. Sjaa
	// islexbase.go.
	Tydingar []Jamningstyding `json:"tydingar,omitempty"`

	// Maal er den flate visingi: eitt maal, alle ordi. Naar Tydingar er
	// fyllt, er ho ei *avleiding* av deim og ikkje ei sjølvstendig
	// kjelda, so dei tvo kunna ikkje koma i utakt.
	Maal []Jamningsrad `json:"maal"`
}

// Jamningstyding er ei einskild tyding med alle maali sine.
type Jamningstyding struct {
	Tekst string          `json:"tekst,omitempty"`
	Merke string          `json:"merke,omitempty"`
	Maal  []Jamningsrad   `json:"maal"`
	Doeme []Jamningsdoeme `json:"doeme,omitempty"`
}

// Jamningsdoeme er same setningi i alle maali. ISLEX er det einaste
// parallellkorpuset me hava paa seks nordiske maal.
type Jamningsdoeme struct {
	Isl  string        `json:"isl,omitempty"`
	Maal []Jamningsrad `json:"maal,omitempty"`
}

type Jamningsrad struct {
	Namn string   `json:"namn"`
	Ord  []string `json:"ord"`
	// Treff segjer at ordet me slo upp stend i denne radi.
	Treff bool `json:"treff,omitempty"`
}

// islexKlassa tyder ordklassekoden hjaa ISLEX: «n f», «n npl», «v», «adj».
func islexKlassa(ofl string) string {
	switch f := strings.Fields(ofl); {
	case len(f) == 0:
		return ""
	case f[0] == "n":
		return klasseNamnord.namn()
	case f[0] == "v":
		return klasseGjerningord.namn()
	case f[0] == "adj" || f[0] == "lo":
		return klasseKjenneord.namn()
	}
	return ""
}

func islexJamning(f islexFletta, ord, merke string) Jamning {
	// Flid er artikkelnummeret, og det er *nykelen*: han er det som
	// segjer at dansk «bog» og nynorsk «bok» er same ordet. Feltet stod
	// her og vart aldri fyllt, so kvar jamning bar nummeret 0 — og daa
	// kunde ingen knyta eit uppslag til henne.
	j := Jamning{Flid: f.Flid, Fletta: f.Fletta, Ofl: f.Ofl, Klassa: islexKlassa(f.Ofl), Merke: merke}

	// Det islenske uppslagsordet er ikkje ei radyverskrift — det er den
	// islenske jamningi, og skal standa i ei spalta som dei hine maali.
	// Stend det berre i kanten, ser tabellen ut som ei lista yver
	// islenske ord, og ikkje som det han er: same ordet i sju maal.
	j.Maal = append(j.Maal, Jamningsrad{
		Namn:  "islandsk",
		Ord:   []string{f.Fletta},
		Treff: jamnt(f.Fletta, ord),
	})

	jamn := islexJamningar(f)
	for _, m := range islexMaal {
		v := jamn[m.teg]
		if len(v) == 0 {
			continue
		}
		if len(v) > 8 {
			v = append(v[:8:8], "…")
		}
		rad := Jamningsrad{Namn: m.namn, Ord: v}
		for _, o := range v {
			if jamnt(o, ord) {
				rad.Treff = true
			}
		}
		j.Maal = append(j.Maal, rad)
	}
	return j
}

func sokIslex(ctx context.Context, ord string) (Svar, error) {
	// Den nedlasta basen fyrst. Han hev heile ISLEX paa disk, med
	// tydingsnøstingi i behald, og svarar paa under hundre millisekund.
	// API-en er berre eit fall-attende for den som ikkje hev bygt honom.
	if b, ja := finnIslexBase(); ja {
		svar, err := islexFraaNedlastingi(b, ord)
		if err == nil {
			return svar, nil
		}
		// Ein øydelagd base skal ikkje gjera uppslaget stumt — me segja
		// fraa og gaa yver til nettet.
		fmt.Fprintln(os.Stderr, dim("islex: basen svara ikkje ("+err.Error()+"), spyr tenaren"))
	}

	// Buffra API-svar fyrst. Hev me alt ein artikkel der ordet stend som
	// islenskt uppslagsord eller som ei jamning, er spursmaalet svara.
	//
	// Ein artikkel som berre inneheld ordet i ei samansetning held ikkje
	// — det kann finnast eit betre treff me ikkje hev sét endaa.
	if frå := islexFraaBasen(ord); len(frå) > 0 {
		for _, f := range frå {
			if islexTreffslag(f, ord) >= 2 {
				return islexSvarAv(frå, ord), nil
			}
		}
	}

	// Tvo søk: beint paa skrivemaaten, og tvers gjenom maali. Baae gjeva
	// same slags svar attende, so me slaa listorne i hop og lata kvart
	// uppslag verta sortera etter kor godt det svarar til ordet vaart.
	// Dei tvo søki er uavhengige, og full-tekstsøket er det trege — det
	// leitar gjenom 54 000 artiklar. Køyrer me deim etter kvarandre,
	// legg tidene seg i hop; køyrer me deim samstundes, kostar dei berre
	// det den tregaste kostar.
	utfall := make([][]islexFletta, 2)
	feil := make([]error, 2)
	var vent sync.WaitGroup
	for i, tvers := range []bool{false, true} {
		vent.Add(1)
		go func(i int, tvers bool) {
			defer vent.Done()
			utfall[i], feil[i] = islexHent(ctx, ord, tvers)
		}(i, tvers)
	}
	vent.Wait()

	var alle []islexFletta
	for i := range utfall {
		if feil[i] != nil {
			return Svar{}, feil[i]
		}
		alle = append(alle, utfall[i]...)
	}
	// Basen kann kjenna artiklar dette søket ikkje fann — dei kom inn
	// gjenom eit anna uppslag.
	sedd := map[int]bool{}
	for _, f := range alle {
		sedd[f.Flid] = true
	}
	for _, f := range islexFraaBasen(ord) {
		if !sedd[f.Flid] {
			sedd[f.Flid] = true
			alle = append(alle, f)
		}
	}

	return islexSvarAv(alle, ord), nil
}

// islexSvarAv rangerer artiklarne og set upp svaret.
func islexSvarAv(alle []islexFletta, ord string) Svar {
	var svar Svar
	merke := map[int]string{
		3: "islenskt uppslag",
		2: "",
		1: "i samansetning",
	}
	sedd := map[int]bool{}
	for _, vil := range []int{3, 2, 1} {
		for _, f := range alle {
			if sedd[f.Flid] || len(svar.Bolkar) >= islexMaksTreff {
				continue
			}
			if islexTreffslag(f, ord) != vil {
				continue
			}
			sedd[f.Flid] = true
			svar.Bolkar = append(svar.Bolkar, islexBolk(f, ord, merke[vil]))
			svar.Jamningar = append(svar.Jamningar, islexJamning(f, ord, merke[vil]))
			// ISLEX hev artikkel-nummeret sitt, so her kann me peika beint
			// paa artikkelen og ikkje berre paa eit søk.
			if svar.Lenkja == "" {
				svar.Lenkja = fmt.Sprintf("https://islex.arnastofnun.is/is/ord/%d", f.Flid)
			}
		}
	}
	if len(svar.Bolkar) == 0 {
		svar.Merknad = "ikkje funne, korkje som islenskt uppslag eller som jamning"
	}
	return svar
}

// islexJamningar samlar jamningarne per maal, i den rekkjefylgdi ISLEX
// skriv deim, utan tvifelde.
//
// «-jafn» er dei reine jamningarne — ei kort lista med ord. «-þýð» er
// umsetjingar av kvar einskild tyding, og der stend heile setningar
// («<det er best å undersøka> kor landet ligg»). Hev maalet jafn-liner,
// nyttar me berre deim; elles tek me dei þýð-linorne som ser ut som ord.
func islexJamningar(f islexFletta) map[string][]string {
	jafn, tyd := map[string][]string{}, map[string][]string{}
	sedd := map[string]bool{}
	for _, it := range f.Items {
		for _, m := range islexMaal {
			var kurv map[string][]string
			switch it.Teg {
			case m.teg + "-jafn":
				kurv = jafn
			case m.teg + "-þýð":
				if !islexOrdlikt(it.Texti) {
					continue
				}
				kurv = tyd
			default:
				continue
			}
			t := strings.TrimSpace(it.Texti)
			n := it.Teg + "\x00" + strings.ToLower(t)
			if t == "" || sedd[n] {
				continue
			}
			sedd[n] = true
			kurv[m.teg] = append(kurv[m.teg], t)
		}
	}
	for _, m := range islexMaal {
		if len(jafn[m.teg]) == 0 {
			jafn[m.teg] = tyd[m.teg]
		}
	}
	return jafn
}

// islexOrdlikt skil eit oppslagsord frå ei setning. Setningarne hjaa ISLEX
// ber vinkelhakar kring det som kann bytast ut, og er lange.
func islexOrdlikt(t string) bool {
	if strings.ContainsAny(t, "<>,;?!") {
		return false
	}
	return len(strings.Fields(t)) <= 3
}

// islexTreffslag segjer kor godt ordet vaart svarar til uppslaget: 3 er
// det islenske uppslagsordet sjølv, 2 er ei jamning, 1 er ei samansetning
// med ordet («tilfang» i «ordtilfang»), 0 er ikkje i det heile.
//
// Baae søki hjaa ISLEX finna ordet kvar som helst i artikkelen, ogso midt
// i eit døme, og det held ikkje — difor sikta me sjølve.
func islexTreffslag(f islexFletta, ord string) int {
	laagt := strings.ToLower(ord)
	if strings.EqualFold(f.Fletta, ord) {
		return 3
	}
	beste := 0
	for _, v := range islexJamningar(f) {
		for _, j := range v {
			switch l := strings.ToLower(j); {
			case l == laagt:
				return 2
			case strings.Contains(l, laagt):
				beste = 1
			}
		}
	}
	return beste
}

func islexBolk(f islexFletta, ord, merke string) Bolk {
	y := f.Fletta
	if f.Ofl != "" {
		y += " " + dim("("+f.Ofl+")")
	}
	if merke != "" {
		y += "  " + dim("← "+merke)
	}
	b := Bolk{Yverskrift: y}

	jamn := islexJamningar(f)
	for _, m := range islexMaal {
		v := jamn[m.teg]
		if len(v) == 0 {
			continue
		}
		if len(v) > 8 {
			v = append(v[:8:8], "…")
		}
		// Det ordet me slo upp skal vera lett aa sjaa att i rekkja.
		merkte := make([]string, len(v))
		for i, j := range v {
			if jamnt(j, ord) {
				j = feit(j)
			}
			merkte[i] = j
		}
		b.Linor = append(b.Linor, fmt.Sprintf("%-9s %s", m.namn, strings.Join(merkte, " · ")))
	}
	if len(b.Linor) == 0 {
		b.Linor = append(b.Linor, dim("ingi jamning i dei nordiske maali"))
	}
	return b
}

// ---- den lokale ISLEX-basen ----
//
// ISLEX brukar tvo sekund paa eit uppslag. Det er ikkje nettet — svaret er
// 16 kB — men tenaren, som byggjer heile artikkelen med alle tydingar og
// døme for kvart treff.
//
// Men kvart svar lærer oss meir enn det me spurde um. Slær ein upp «gås»,
// fær ein attende heile den islenske artikkelen «gás» med jamningarne
// paa sju maal. Neste gong nokon slær upp «hanhi» eller «gæsa», ligg
// svaret alt her. Difor tvo lag: artiklarne for seg, lagra paa flid, og
// eit register frå kvart ord i kvart maal til dei artiklarne det stend i.
//
// Basen veks med bruken og gjeng aldri ut paa dato — ei ordbok skifter
// ikkje frå dag til dag.
const islexBasemappe = "islex-base"

// islexRegister er ordregisteret: ord i smaa bokstavar → flid-nummer.
type islexRegister map[string][]int

func islexBaseStig(namn string) (string, error) {
	rot, err := bufferMappa()
	if err != nil {
		return "", err
	}
	mappa := filepath.Join(rot, islexBasemappe)
	if err := os.MkdirAll(mappa, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(mappa, namn), nil
}

func islexLesRegister() islexRegister {
	stig, err := islexBaseStig("register.json")
	if err != nil {
		return islexRegister{}
	}
	b, err := osLes(stig)
	if err != nil {
		return islexRegister{}
	}
	var r islexRegister
	if json.Unmarshal(b, &r) != nil {
		return islexRegister{}
	}
	return r
}

// islexLagra legg artiklarne i basen og fører kvart ord i dei inn i
// registeret.
func islexLagra(flettur []islexFletta) {
	if len(flettur) == 0 {
		return
	}
	reg := islexLesRegister()
	endra := false
	for _, f := range flettur {
		if stig, err := islexBaseStig(fmt.Sprint(f.Flid) + ".json"); err == nil {
			if raatt, feil := json.Marshal(f); feil == nil {
				osSkriv(stig, raatt)
			}
		}
		for _, ord := range islexOrdI(f) {
			n := strings.ToLower(ord)
			funne := false
			for _, id := range reg[n] {
				if id == f.Flid {
					funne = true
					break
				}
			}
			if !funne {
				reg[n], endra = append(reg[n], f.Flid), true
			}
		}
	}
	if !endra {
		return
	}
	if stig, err := islexBaseStig("register.json"); err == nil {
		if raatt, feil := json.Marshal(reg); feil == nil {
			osSkriv(stig, raatt)
		}
	}
}

// islexOrdI gjev alle ordi ein artikkel kann slaast upp paa: det islenske
// uppslagsordet og kvar einskild jamning i kvart maal.
func islexOrdI(f islexFletta) []string {
	ut := []string{f.Fletta}
	for _, v := range islexJamningar(f) {
		ut = append(ut, v...)
	}
	return ut
}

// islexFraaBasen slær ordet upp i den lokale basen.
func islexFraaBasen(ord string) []islexFletta {
	reg := islexLesRegister()
	ider := reg[strings.ToLower(ord)]
	// Ogso samansetningar: «tilfang» skal finna «ordtilfang».
	if len(ider) == 0 {
		laag := strings.ToLower(ord)
		for n, v := range reg {
			if strings.Contains(n, laag) {
				ider = append(ider, v...)
			}
		}
	}
	var ut []islexFletta
	sedd := map[int]bool{}
	for _, id := range ider {
		if sedd[id] {
			continue
		}
		sedd[id] = true
		stig, err := islexBaseStig(fmt.Sprint(id) + ".json")
		if err != nil {
			continue
		}
		b, err := osLes(stig)
		if err != nil {
			continue
		}
		var f islexFletta
		if json.Unmarshal(b, &f) == nil {
			ut = append(ut, f)
		}
	}
	return ut
}

// islexHent spør ISLEX, or buffermappa naar svaret ligg der.
func islexHent(ctx context.Context, ord string, tvers bool) ([]islexFletta, error) {
	bolk := "islex"
	if tvers {
		bolk = "islex-tvers"
	}
	stig, bufferFeil := bufferFil(bolk, ord)
	if bufferFeil == nil {
		if b, err := osLes(stig); err == nil {
			var treff islexTreff
			if json.Unmarshal(b, &treff) == nil {
				return treff.Results, nil
			}
		}
	}

	sporsmaal := url.Values{
		"search": {ord},
		"limit":  {fmt.Sprint(islexMaksTreff * 4)},
	}
	if tvers {
		sporsmaal.Set("search_text", "true")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, islexAPI+"?"+sporsmaal.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", nettNamn)
	req.Header.Set("Accept", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("nettfeil: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ISLEX svara %s", resp.Status)
	}

	raatt, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	var treff islexTreff
	if err := json.Unmarshal(raatt, &treff); err != nil {
		return nil, fmt.Errorf("uleseleg svar frå ISLEX: %w", err)
	}
	if stig != "" {
		osSkriv(stig, raatt)
	}
	islexLagra(treff.Results)
	return treff.Results, nil
}
