package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// wiktionaryEndepunkt er REST-endepunktet som gjev ferdig utgreidde
// tydingar for eit uppslagsord — mykje reinare enn å tolka wikitekst.
const wiktionaryEndepunkt = "https://en.wiktionary.org/api/rest_v1/page/definition/"

// wiktionaryMaal er dei maali me bry oss um. Wiktionary hev tri dusin
// sprak paa eit ord som «bok», og alt frå tyrkisk til marshallesisk er
// berre støy her. Desse er dei som segja noko um eit norskt ord:
// grannemaali, dei gamle stigi, og laangjevarane Aasen sjølv jamfører med.
var wiktionaryMaal = []string{
	"Norwegian Nynorsk",
	"Norwegian Bokmål",
	"Norwegian",
	"Old Norse",
	"Icelandic",
	"Faroese",
	"Swedish",
	"Old Swedish",
	"Danish",
	"Old Danish",
	"Middle Low German",
	"Proto-Germanic",
}

// wiktionaryMaksTydingar er kor mange tydingar kvart maal fær visa.
const wiktionaryMaksTydingar = 4

// wiktionaryMaksDøme er kor mange bruksdøme kvar tyding fær visa.
const wiktionaryMaksDøme = 2

type wiktionaryArtikkel struct {
	PartOfSpeech string `json:"partOfSpeech"`
	Language     string `json:"language"`
	Definitions  []struct {
		Definition     string `json:"definition"`
		ParsedExamples []struct {
			Example     string `json:"example"`
			Translation string `json:"translation"`
		} `json:"parsedExamples"`
	} `json:"definitions"`
}

// sokWiktionary hentar tydingarne for ordet og siktar deim ned til dei
// maali som er verde noko for landsmaalet.
func sokWiktionary(ctx context.Context, ord string) (Svar, error) {
	raatt, err := wiktionaryTydingar(ctx, ord)
	if err != nil {
		return Svar{}, err
	}
	if len(raatt) == 0 {
		return Svar{Merknad: "ikkje funne"}, nil
	}
	// Svaret er ein tabell nykla paa wiki-koden; alle artiklarne ligg samla
	// under «en», men me bry oss ikkje um nykelen, berre um innhaldet.
	var etter map[string][]wiktionaryArtikkel
	if err := json.Unmarshal(raatt, &etter); err != nil {
		return Svar{}, fmt.Errorf("tolka svaret: %w", err)
	}

	vil := map[string]int{}
	for i, m := range wiktionaryMaal {
		vil[m] = i
	}

	// Samla artiklarne per maal, og hald maali i den rekkjefylgdi me sette
	// deim upp i — nynorsk fyrst, so dei gamle stigi, so grannarne.
	type gruppa struct {
		rang     int
		artiklar []wiktionaryArtikkel
	}
	grupper := map[string]*gruppa{}
	for _, artiklar := range etter {
		for _, a := range artiklar {
			rang, ok := vil[a.Language]
			if !ok {
				continue
			}
			g := grupper[a.Language]
			if g == nil {
				g = &gruppa{rang: rang}
				grupper[a.Language] = g
			}
			g.artiklar = append(g.artiklar, a)
		}
	}
	if len(grupper) == 0 {
		return Svar{Merknad: "inkje paa noko nordisk eller germansk maal"}, nil
	}

	// Etymologien ligg i wikiteksti, ikkje i REST-svaret, so han lyt
	// hentast for seg. Feilar det, gjeng resten sin gang.
	// Eitt kall gjev baade wikiteksti (etymologien) og den teikna sida
	// (bøygningstabellane), og svaret vert lagt i buffermappa.
	var upphav map[string]string
	var fleireUpphav map[string]bool
	var former map[string]map[ordklassa]map[slot][]string
	var formkjoen map[string]string
	sida, sidaFeil := wiktionaryParse(ctx, ord)
	if sidaFeil == nil {
		upphav, fleireUpphav = wiktionaryEtymologi(sida)
		former, formkjoen = wiktionaryFormer(sida, ord)
	}
	// Etymologien gjeld eitt ord, ikkje ei sida. «Gås» er ein fugl paa
	// svensk og dansk, men ogso presens passiv av «gå» — og upphavet til
	// fuglen hev ingen ting med verbet aa gjera. Difor berre ein gong per
	// maal, paa den fyrste ordklassa etymologibolken stend yver.
	upphavLagt := map[string]bool{}

	var svar Svar
	for _, maal := range wiktionaryMaal {
		g := grupper[maal]
		if g == nil {
			continue
		}
		for _, a := range g.artiklar {
			if b, ok := wiktionaryBolk(maal, a); ok {
				svar.Bolkar = append(svar.Bolkar, b)
			}
			if u := wiktionaryUppslag(maal, ord, a); u != nil {
				// Formerne fylgja ordklassa. Fyrr fekk berre namnordi
				// deim, og daa fekk verbet ingen ting medan namnordet
				// fekk alt — partisippbøygningi med.
				if fm, ja := wiktionaryFormmaal[maal]; ja {
					for s, v := range former[fm.maal][u.Klassa] {
						for _, f := range v {
							u.legg(s, f)
						}
					}
					if u.Kjoen == "" && u.Klassa == klasseNamnord {
						u.Kjoen = formkjoen[fm.maal]
					}
				}
				svar.Uppslag = append(svar.Uppslag, *u)
			}
			// Upphavet gjeng i kolonna til maalet sjølv — svensk etymologi
			// i den svenske kolonna, ikkje i ei eigi Wiktionary-kolonna.
			if m, vil := wiktionaryUpphavsmaal[maal]; vil && upphav[maal] != "" &&
				!upphavLagt[maal] && !fleireUpphav[maal] {
				if klassa := wiktionaryKlassa(a.PartOfSpeech); klassa != klasseUkjend {
					u := nyttUppslag(m.maal, "Wiktionary", ord, klassa, m.rang)
					u.leggUpphav(upphav[maal])
					svar.Uppslag = append(svar.Uppslag, *u)
					upphavLagt[maal] = true
				}
			}
		}
	}
	if len(upphav) > 0 {
		b := Bolk{Yverskrift: "upphav"}
		for _, maal := range wiktionaryMaal {
			if u := upphav[maal]; u != "" {
				b.Linor = append(b.Linor, dim(maal+": ")+u)
			}
		}
		if len(b.Linor) > 0 {
			svar.Bolkar = append(svar.Bolkar, b)
		}
	}
	if sidaFeil != nil {
		svar.Bolkar = append(svar.Bolkar, Bolk{
			Yverskrift: dim("etymologi og bøygning svara ikkje"),
			Linor:      []string{sidaFeil.Error()},
		})
	}
	if len(svar.Bolkar) == 0 {
		svar.Merknad = "inkje paa noko nordisk eller germansk maal"
	}
	return svar, nil
}

func wiktionaryKlassa(s string) ordklassa {
	switch strings.ToLower(s) {
	case "noun":
		return klasseNamnord
	case "verb":
		return klasseGjerningord
	case "adjective":
		return klasseKjenneord
	case "adverb":
		return klasseBiord
	default:
		return klasseUkjend
	}
}

// wiktionaryTydingar hentar tydingane frå REST-endepunktet, or
// buffermappa naar dei ligg der. Tom bolk tyder «ordet finst ikkje».
func wiktionaryTydingar(ctx context.Context, ord string) ([]byte, error) {
	stig, _ := bufferFil("wiktionary-tyding", ord)
	if stig != "" {
		if b, err := osLes(stig); err == nil {
			return b, nil
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		wiktionaryEndepunkt+url.PathEscape(ord), nil)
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

	if resp.StatusCode == http.StatusNotFound {
		if stig != "" {
			osSkriv(stig, nil)
		}
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("wiktionary svara %s", resp.Status)
	}

	raatt, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if stig != "" {
		osSkriv(stig, raatt)
	}
	return raatt, nil
}

func wiktionaryBolk(maal string, a wiktionaryArtikkel) (Bolk, bool) {
	yver := maal
	if a.PartOfSpeech != "" {
		yver += "  " + dim(strings.ToLower(a.PartOfSpeech))
	}
	b := Bolk{Yverskrift: yver}

	vist := 0
	for _, d := range a.Definitions {
		tekst := reinsHTML(d.Definition)
		if tekst == "" {
			continue
		}
		if vist >= wiktionaryMaksTydingar {
			b.Linor = append(b.Linor, dim("…"))
			break
		}
		vist++
		b.Linor = append(b.Linor, fmt.Sprintf("%d. %s", vist, avkort(tekst, 260)))

		for i, d2 := range d.ParsedExamples {
			if i >= wiktionaryMaksDøme {
				break
			}
			døme := reinsHTML(d2.Example)
			if døme == "" {
				continue
			}
			lina := "     " + dim("· ") + døme
			if t := reinsHTML(d2.Translation); t != "" {
				lina += dim("  — " + avkort(t, 100))
			}
			b.Linor = append(b.Linor, lina)
		}
	}
	return b, vist > 0
}

// wiktionaryMatrisemaal er dei maali som fortena ei eigi kolonna i
// matrisa. Norrønt er det viktigaste: det er rotmaalet, og Aasen bygde
// heile norma si paa det. Islandsk stend attmed av di det er det einaste
// nordiske maalet som hev halde bøygningi.
var wiktionaryMatrisemaal = map[string]struct {
	namn string
	rang int
}{
	"Old Norse": {"norrønt", rangNorroent},
	"Icelandic": {"islandsk", rangIslandsk},
}

func wiktionaryUppslag(maal, ord string, a wiktionaryArtikkel) *Uppslag {
	m, vil := wiktionaryMatrisemaal[maal]
	if !vil {
		return nil
	}
	klassa := wiktionaryKlassa(a.PartOfSpeech)
	if klassa == klasseUkjend {
		return nil
	}

	u := nyttUppslag(m.namn, "Wiktionary", ord, klassa, m.rang)
	for _, d := range a.Definitions {
		var doeme []string
		for _, e := range d.ParsedExamples {
			doeme = append(doeme, reinsHTML(e.Example))
		}
		if ny := u.leggTydingMed(avkort(reinsHTML(d.Definition), 200), doeme...); ny != nil {
			ny.Kjelde = "Wiktionary"
		}
	}
	if u.tomt() {
		return nil
	}
	return u
}

// ---- etymologi ----

// Etymologien ligg ikkje i REST-endepunktet, berre i sjølve wikiteksti.
// Difor eit kall til, mot det gamle MediaWiki-APIet.
const wiktionaryTekstAPI = "https://en.wiktionary.org/w/api.php"

// wiktionaryUpphavsmaal segjer kva kolonna etymologien til kvart maal skal
// leggjast i. Svensk og dansk stend her av di korkje Svenska Akademien
// eller DSL gjeva oss upphav i det heile — Wiktionary er den einaste frie
// kjelda som gjer det for dei tvo.
var wiktionaryUpphavsmaal = map[string]struct {
	maal string
	rang int
}{
	"Swedish":           {"svensk", rangSvensk},
	"Danish":            {"dansk", rangDansk},
	"Norwegian Nynorsk": {"nynorsk", rangNynorsk},
	"Norwegian Bokmål":  {"bokmål", rangBokmaal},
	"Old Norse":         {"norrønt", rangNorroent},
	"Icelandic":         {"islandsk", rangIslandsk},
}

// Go-regexp hev ikkje lookahead, so bolkarne vert delte for hand: ei
// linja som byrjar og endar paa likskapsteikn er ei yverskrift, og talet
// paa teikn segjer kor djupt ho ligg.
var malRe2 = regexp.MustCompile(`\{\{([^{}]*)\}\}`)

// yverskrift gjev namnet og djupna til ei wiki-yverskrift, eller djupn 0
// um linja ikkje er ei yverskrift.
func yverskrift(lina string) (string, int) {
	s := strings.TrimSpace(lina)
	n := 0
	for n < len(s)/2 && s[n] == '=' && s[len(s)-1-n] == '=' {
		n++
	}
	if n < 2 {
		return "", 0
	}
	return strings.TrimSpace(s[n : len(s)-n]), n
}

// etymologiBolk finn Etymology-bolken inne i eit maalbolk. Linorne vert
// haldne skilde med linebrot og ikkje mellomrom: avsnittsskilet er det
// einaste haldepunktet me hev til aa skilja sjølve upphavskjeda fraa det
// som kjem etter henne. Sjaa tydEtymologi.
func etymologiBolk(linor []string) string {
	var ut []string
	inni := false
	for _, l := range linor {
		namn, djupn := yverskrift(l)
		if djupn > 0 {
			if inni {
				break // neste yverskrift, uansett djupn — bolken er slutt
			}
			inni = djupn > 2 && strings.HasPrefix(namn, "Etymology")
			continue
		}
		if inni {
			ut = append(ut, l)
		}
	}
	return strings.Join(ut, "\n")
}

// blankLina skil avsnitti i ein etymologibolk.
var blankLina = regexp.MustCompile(`\n[ \t]*\n`)

// tydEtymologi les etymologibolken avsnitt for avsnitt.
//
// Wiktionary skriv sjølve upphavskjeda i det fyrste avsnittet. Kjem det
// fleire, er dei anten *andre* framlegg — «A less likely proposal derives
// the word from …» — eller ei «Compare»-lina med skyldord. Korkje det
// eine eller det andre er lekk i kjeda, og berre skyldordi skal fylgja
// med ut.
//
// «fitte» er prøvesteinen. Der stend norrønt «fuð» i fyrste avsnittet og
// norrønt «fit» i det andre — det siste uttrykkjeleg ført upp som det
// mindre truverdige. Las me heile bolken under eitt, hekta «fit» seg paa
// enden av kjeda, etter urindoeuropeisk: tvo norrøne upphav i same
// kjeda, og det ytste av deim eit ord ordet ikkje kjem av.
func tydEtymologi(bolk string) string {
	var bitar []string
	for i, avsnitt := range blankLina.Split(strings.TrimSpace(bolk), -1) {
		if s := tydWikiMal(avsnitt, i == 0); s != "" {
			bitar = append(bitar, s)
		}
	}
	return strings.Join(bitar, ", ")
}

// wiktionarySida er svaret frå parse-APIet: baade wikiteksti (til
// etymologien) og den teikna sida (til bøygningstabellane). Me spyr um
// baae i eitt kall — Wiktionary svarar 429 um ein hamrar laus, og
// uppslaget vaart rører sida tri gonger elles.
type wiktionarySida struct {
	Parse struct {
		Wikitext string `json:"wikitext"`
		Text     string `json:"text"`
	} `json:"parse"`
}

// wiktionaryParse hentar sida, or buffermappa naar ho ligg der.
func wiktionaryParse(ctx context.Context, ord string) (*wiktionarySida, error) {
	stig, _ := bufferFil("wiktionary", ord)
	if stig != "" {
		if b, err := osLes(stig); err == nil {
			var s wiktionarySida
			if len(b) == 0 {
				return &s, nil // hugsa: sida finst ikkje
			}
			if json.Unmarshal(b, &s) == nil {
				return &s, nil
			}
		}
	}

	adresse := wiktionaryTekstAPI + "?" + url.Values{
		"action":        {"parse"},
		"page":          {ord},
		"prop":          {"wikitext|text"},
		"format":        {"json"},
		"formatversion": {"2"},
	}.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, adresse, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", nettNamn)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		if stig != "" {
			osSkriv(stig, nil)
		}
		return &wiktionarySida{}, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("wiktionary svara %s", resp.Status)
	}

	raatt, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	var s wiktionarySida
	if err := json.Unmarshal(raatt, &s); err != nil {
		return nil, err
	}
	if stig != "" {
		osSkriv(stig, raatt)
	}
	return &s, nil
}

// wiktionaryEtymologi plukkar ut etymologi-bolken for kvart maal me bry
// oss um.
func wiktionaryEtymologi(sida *wiktionarySida) (map[string]string, map[string]bool) {
	kropp := sida

	// Del teksti i maalbolkar paa yverskrifterne med tvo likskapsteikn.
	ut := map[string]string{}
	// fleire segjer at maalet hev meir enn ein etymologibolk. Daa er
	// ordet tvo ord paa den sida, og me kann ikkje vita kva bolk som
	// høyrer til kva ordklassa utan aa lesa heile avsnittstreet. Betre aa
	// segja ingen ting enn aa gjeva verbet upphavet til substantivet.
	fleire := map[string]bool{}
	var maal string
	var samla []string
	lukk := func() {
		if maal == "" {
			return
		}
		if _, vil := wiktionaryUpphavsmaal[maal]; vil {
			tal := 0
			for _, l := range samla {
				if namn, djupn := yverskrift(l); djupn >= 3 &&
					strings.HasPrefix(strings.ToLower(namn), "etymology") {
					tal++
				}
			}
			if tal > 1 {
				fleire[maal] = true
			}
			if s := tydEtymologi(etymologiBolk(samla)); s != "" {
				ut[maal] = s
			}
		}
		samla = nil
	}
	for _, lina := range strings.Split(kropp.Parse.Wikitext, "\n") {
		if namn, djupn := yverskrift(lina); djupn == 2 {
			lukk()
			maal = namn
			continue
		}
		if maal != "" {
			samla = append(samla, lina)
		}
	}
	lukk()
	return ut, fleire
}

// wikiMaalnamn er dei sprakkodane som dukka upp i nordisk etymologi.
var wikiMaalnamn = map[string]string{
	"non": "norrønt", "gmq-osw": "gamalsvensk", "gmq-oda": "gamaldansk",
	"gml": "lågtysk", "goh": "gamalhøgtysk", "osx": "gamalsaksisk",
	"ang": "gamalengelsk", "gem-pro": "urgermansk", "gmw-pro": "urvestgermansk",
	"ine-pro": "urindoeuropeisk", "la": "latin", "grc": "gresk", "fr": "fransk",
	"de": "tysk", "nl": "nederlandsk", "en": "engelsk", "is": "islandsk",
	"da": "dansk", "sv": "svensk", "no": "norskt", "nn": "nynorsk", "nb": "bokmål",
}

// malVerb segjer korleis kvar malen skal lesast.
var malVerb = map[string]string{
	"bor": "lånt frå", "inh": "arva frå", "der": "frå",
	"cog": "jamfør", "uder": "frå",
}

// tydWikiMal gjer wikimalar um til lesande tekst:
//
//	{{inh+|sv|gmq-osw|glas}}  ->  arva frå gamalsvensk «glas»
//
// Malar me ikkje kjenner, og reine kategorimalar som `dercat`, vert kasta.
// Er det inkje att, gjev funksjonen tom streng — betre inkje enn ei
// halvtolka malrest.
//
// `kjeda` segjer um dette avsnittet er sjølve upphavskjeda. Er det ikkje
// det, tek me berre skyldordi («jamfør»): eit «frå»-lekk utanfor kjeda
// høyrer eit anna framlegg til, og skal ikkje hektast paa enden av henne.
func tydWikiMal(s string, kjeda bool) string {
	// Wikilenkjor kann standa inne i malfelti; hakeparentesane skal ikkje
	// fylgja med ut i teksti.
	s = strings.NewReplacer("[[", "", "]]", "").Replace(s)
	var bitar []string
	for _, m := range malRe2.FindAllStringSubmatch(s, -1) {
		felt := strings.Split(m[1], "|")
		namn := strings.TrimSuffix(strings.TrimSpace(felt[0]), "+")
		switch namn {
		case "m", "l", "mention":
			if kjeda && len(felt) >= 3 {
				bitar = append(bitar, "«"+felt[2]+"»")
			}
			continue
		case "dercat", "root", "etydate", "senseid":
			continue
		}
		verb, kjend := malVerb[namn]
		if !kjend || len(felt) < 3 {
			continue
		}
		if !kjeda && namn != "cog" {
			continue
		}
		// felt: [mal, maalet sjølv, kjeldemaalet, ordet]
		kjelde := strings.TrimSpace(felt[2])
		if n, ja := wikiMaalnamn[kjelde]; ja {
			kjelde = n
		}
		if kjelde == "" {
			continue
		}
		lekk := verb + " " + kjelde
		if len(felt) >= 4 {
			if o := strings.TrimSpace(felt[3]); o != "" && !strings.Contains(o, "=") {
				lekk += " «" + o + "»"
			}
		}
		bitar = append(bitar, lekk)
	}
	return strings.Join(bitar, ", ")
}

// ---- bøygningstabellar ----

// Norrønt hev fire kasus, og det er nett dei ein vil sjaa naar ein lærer
// nordisk formlære. Wiktionary teiknar deim i ein tabell med klassa
// «inflection-table», og den tabellen fær me berre or den ferdig teikna
// sida — malen i wikiteksti er `{{non-decl-n-a|hús|…}}`, og aa rekna
// honom ut sjølv ville vera aa skriva Wiktionary sitt malverk paa nytt.
//
// Same tabellforma vert nytta for islandsk og færøysk, so den eine
// tolkaren tener alle tri.
var wiktionaryFormmaal = map[string]struct {
	maal string
	rang int
}{
	"Old Norse": {"norrønt", rangNorroent},
	"Icelandic": {"islandsk", rangIslandsk},
}

var (
	wikTabell = regexp.MustCompile(`(?is)<table[^>]*class="[^"]*\binflection-table\b[^"]*"[^>]*>(.*?)</table>`)
	wikRad    = regexp.MustCompile(`(?is)<tr[^>]*>(.*)?</tr>`)
	wikRadar  = regexp.MustCompile(`(?is)<tr[^>]*>(.*?)</tr>`)
	// Merkelappen fyrst, so alle eigenskapane i eitt, so innhaldet.
	// Ein lat prefiks fyre colspan ville sluka honom, og daa vart tvo
	// kolonnor til éi og heile tabellen skeiv.
	wikCeller  = regexp.MustCompile(`(?is)<t([hd])([^>]*)>(.*?)</t[hd]>`)
	wikColspan = regexp.MustCompile(`(?i)colspan\s*=\s*"?(\d+)`)
	wikSeksjon = regexp.MustCompile(`(?is)<h2[^>]*\bid="([^"]+)"`)

	// Yverskrift *eller* tabell, i den rekkjefylgdi dei stend paa sida.
	// Eitt uttrykk for baae, so me sjaa kva tabell som kjem etter kva
	// yverskrift utan aa slaa upp stader mot kvarandre.
	wikYverOgTabell = regexp.MustCompile(`(?is)<h[34][^>]*\bid="([^"]+)"` +
		`|<table[^>]*class="[^"]*\binflection-table\b[^"]*"[^>]*>(.*?)</table>`)
	// «Verb_2» -> «Verb». Lauparnummeret skil fleire bolkar med same
	// ordklassa paa same sida.
	wikNummerhale = regexp.MustCompile(`_\d+$`)
)

// wiktionaryFormer hentar den teikna sida og les bøygningstabellane for
// dei maali me visa i matrisa.
// Formerne vert lagde etter ordklassa, ikkje berre etter maal.
//
// Fyrr slo me alle tabellarne i ein maalbolk i hop til éi lista. Det
// gjekk godt so lenge sida hadde ein tabell, og gale so snart ho hadde
// fleire. Sida for «ganga» hev tri under den islenske verb-yverskrifti:
// sjølve bøygningi, midmyndi, og — dette er den vonde — kjenneordsbøygningi
// av perfektum partisippen. Den siste er kasus × tal, akkurat som eit
// namnord, so ho tolkast som eit namnordsparadigme og «genginn · gengin ·
// gengið» hamna under «eintal ubunde» i namnordstabellen.
//
// Wiktionary segjer sjølv kva kvar tabell høyrer til: yverskrifti fyre
// honom er «Verb_2», «Noun_7», «Adjective_3». Me lesa henne og leggja
// formerne der dei høyra heime.
func wiktionaryFormer(kropp *wiktionarySida, ord string) (map[string]map[ordklassa]map[slot][]string, map[string]string) {
	ut := map[string]map[ordklassa]map[slot][]string{}
	kjoen := map[string]string{}
	for maal, bolk := range wiktionarySeksjonar(kropp.Parse.Text) {
		m, vil := wiktionaryFormmaal[maal]
		if !vil {
			continue
		}
		for _, t := range wiktionaryTabellar(bolk) {
			var former map[slot][]string
			var k string
			if t.klassa == klasseGjerningord {
				former = wiktionaryVerbtabell(t.kropp)
				// Midmyndi (miðmynd) stend som ein eigen tabell under
				// same yverskrifti, og er eit anna ord: «gangast», ikkje
				// «ganga». Slær me deim i hop, fær me «geng · gengst» i
				// kvar rad og tvo paradigme lagde uppaa einannan.
				//
				// Infinitiven i tabellen segjer kva ord han bøygjer.
				if !verbtabellenHoeyrerTil(former, ord) {
					continue
				}
			} else {
				former, k = wiktionaryTabell(t.kropp)
			}
			if len(former) == 0 {
				continue
			}
			// Kjønnet skal berre koma frå ein namnordstabell. Ein
			// partisipptabell ber «masculine, feminine, neuter» i
			// kolonnorne og segjer ingen ting um kjønnet til ordet.
			if k != "" && t.klassa == klasseNamnord && kjoen[m.maal] == "" {
				kjoen[m.maal] = k
			}
			if ut[m.maal] == nil {
				ut[m.maal] = map[ordklassa]map[slot][]string{}
			}
			if ut[m.maal][t.klassa] == nil {
				ut[m.maal][t.klassa] = map[slot][]string{}
			}
			for s, v := range former {
				ut[m.maal][t.klassa][s] = append(ut[m.maal][t.klassa][s], v...)
			}
		}
	}
	return ut, kjoen
}

// wiktionaryTabellar finn bøygningstabellane i ein maalbolk, kvar med
// ordklassa han stend under.
//
// Yverskriftene er «<h3 id="Verb_2">» og «<h4 id="Noun_7">» — namnet med
// eit lauparnummer bak. Me ganga gjenom bolken i rekkjefylgd og halda
// styr paa kva yverskrift me sist gjekk forbi.
func wiktionaryTabellar(bolk string) []wikTabellbit {
	var ut []wikTabellbit
	no := klasseUkjend
	for _, p := range wikYverOgTabell.FindAllStringSubmatchIndex(bolk, -1) {
		// Undergruppe 1 er yverskrifts-id-en, 2 er tabellkroppen.
		if p[2] >= 0 {
			// Berre ordklasse-yverskrifter skifta kva me stend i.
			//
			// Tabellen stend ikkje alltid beint under «Noun» — han
			// stend gjerne under ei eigi «Declension»- eller
			// «Conjugation»-yverskrift eit steg ned. Nullstilte me paa
			// kvar yverskrift, ville me kasta nettopp dei tabellarne me
			// er ute etter: paa «hús» stend paradigmet under
			// «Declension_3», og bøygningi vart burte.
			if k := wiktionaryKlassa(wikNummerhale.ReplaceAllString(bolk[p[2]:p[3]], "")); k != klasseUkjend {
				no = k
			}
			continue
		}
		if p[4] >= 0 && no != klasseUkjend {
			ut = append(ut, wikTabellbit{klassa: no, kropp: bolk[p[4]:p[5]]})
		}
	}
	return ut
}

type wikTabellbit struct {
	klassa ordklassa
	kropp  string
}

// verbtabellenHoeyrerTil segjer um tabellen bøygjer det ordet me slo upp.
//
// Infinitiven stend fyrst i tabellen, med infinitivsmerket framfyre: «að
// ganga», «at ganga», «å gange». Tek me merket burt og det som stend att
// ikkje er ordet vaart, bøygjer tabellen eit anna ord — midmyndi
// «gangast», eller eit avleidt verb — og skal ikkje leggjast i radene
// til dette ordet.
//
// Finn me ingen infinitiv, lata me tabellen sleppa gjenom. Det er betre
// aa visa ei form for mykje enn aa missa heile paradigmet av di
// Wiktionary skreiv tabellen annleis enn me venta.
func verbtabellenHoeyrerTil(former map[slot][]string, ord string) bool {
	inf := former[infinitiv]
	if len(inf) == 0 {
		return true
	}
	for _, i := range inf {
		reint := i
		for _, merke := range []string{"að ", "at ", "å ", "aa "} {
			reint = strings.TrimPrefix(reint, merke)
		}
		if jamnt(strings.TrimSpace(reint), ord) {
			return true
		}
	}
	return false
}

// wiktionarySeksjonar deler den teikna sida paa maal-yverskrifterne.
// Id-en er maalnamnet med understrek: «Old_Norse».
func wiktionarySeksjonar(h string) map[string]string {
	plassar := wikSeksjon.FindAllStringSubmatchIndex(h, -1)
	ut := map[string]string{}
	for i, p := range plassar {
		namn := strings.ReplaceAll(h[p[2]:p[3]], "_", " ")
		slutt := len(h)
		if i+1 < len(plassar) {
			slutt = plassar[i+1][0]
		}
		ut[namn] = h[p[1]:slutt]
	}
	return ut
}

// wiktionaryTabell les ein bøygningstabell. Dei tvo fyrste radene segjer
// kva kolonnorne tyder — «singular/plural» yver «indefinite/definite» —
// og kvar rad under byrjar med kasusnamnet.
func wiktionaryTabell(tab string) (map[slot][]string, string) {
	type kol struct{ tal, art string }
	var kolonnor []kol
	ut := map[slot][]string{}
	kjoen := ""

	for _, r := range wikRadar.FindAllStringSubmatch(tab, -1) {
		var celler []string
		var spenn []int
		for _, c := range wikCeller.FindAllStringSubmatch(r[1], -1) {
			n := 1
			if m := wikColspan.FindStringSubmatch(c[2]); m != nil {
				fmt.Sscanf(m[1], "%d", &n)
			}
			celler = append(celler, strings.ToLower(reinsHTML(c[3])))
			spenn = append(spenn, n)
		}
		if len(celler) == 0 {
			continue
		}

		// Fyrste hovudradi: talet, med colspan yver artiklane. Fyrst i
		// radi stend gjerne kjønnet med rowspan — «neuter» — og den cella
		// er inga kolonna. Difor tek me berre med dei cellone som
		// verkeleg segjer eintal eller fleirtal.
		if kolonnor == nil && inneheld(celler, "singular") {
			// Fyrst i radi stend kjønnet med rowspan.
			for _, c := range celler {
				if k := norroentKjoen(c); k != "" {
					kjoen = k
				}
			}
			for i, c := range celler {
				if !strings.Contains(c, "singular") && !strings.Contains(c, "plural") &&
					!strings.Contains(c, "dual") {
					continue
				}
				for j := 0; j < spenn[i]; j++ {
					kolonnor = append(kolonnor, kol{tal: c})
				}
			}
			continue
		}
		// Andre hovudradi: bunden eller ubunden form.
		if kolonnor != nil && inneheld(celler, "indefinite") {
			j := 0
			for _, c := range celler {
				if !strings.Contains(c, "definite") || j >= len(kolonnor) {
					continue
				}
				kolonnor[j].art = c
				j++
			}
			continue
		}
		// Kropsrad: kasus fyrst, so formerne.
		if kolonnor == nil || len(celler) < 2 {
			continue
		}
		kasus := celler[0]
		for i, f := range celler[1:] {
			if i >= len(kolonnor) || f == "" || f == "—" || f == "-" {
				continue
			}
			s := wiktionarySlot(kasus, kolonnor[i].tal, kolonnor[i].art)
			if s == slotUkjend {
				continue
			}
			for _, del := range strings.Split(f, ",") {
				if d := strings.TrimSpace(del); d != "" {
					ut[s] = append(ut[s], d)
				}
			}
		}
	}
	return ut, kjoen
}

// norroentKjoen omset Wiktionary sitt kjønsnamn til vaart.
func norroentKjoen(s string) string {
	switch strings.TrimSpace(s) {
	case "neuter":
		return "inkjekjøn"
	case "masculine":
		return "hankjøn"
	case "feminine":
		return "hokjøn"
	}
	return ""
}

func inneheld(v []string, s string) bool {
	for _, x := range v {
		if strings.Contains(x, s) {
			return true
		}
	}
	return false
}

// wiktionaryVerbtabell les ein islensk eller norrøn bøygningstabell.
//
// Tabellen er bygd annleis enn namnordstabellen. Fyrst stend dei formerne
// som ikkje bøygjast i person:
//
//	infinitive nafnháttur | að ganga
//	supine sagnbót        | gengið
//	present participle    | gangandi
//
// So kjem sjølve paradigmet, med tvo yverskriftsrader: fyrst maaten
// (indicative | subjunctive), so tidi under kvar (present | past). Under
// der stend ei rad per person, med pronomenet i fyrste eller andre cella:
//
//	singular | ég              | geng   | gekk   | gangi  | gengi
//	         | þú              | gengur | gekkst | gangir | gengir
//	         | hann, hún, það  | gengur | gekk   | gangi  | gengi
//
// «singular»-cella stend berre paa den fyrste radi i kvar bolk, so talet
// lyt hugsast fraa rad til rad.
func wiktionaryVerbtabell(tab string) map[slot][]string {
	ut := map[slot][]string{}
	legg := func(s slot, f string) {
		for _, del := range strings.Split(f, ",") {
			d := strings.TrimSpace(reinsHTML(del))
			// Wiktionary skriv merknader i parentes attaat formerne.
			if i := strings.Index(d, "("); i > 0 {
				d = strings.TrimSpace(d[:i])
			}
			// Fotnotemerket er eit tal limt til formi: «gangiði1».
			// Ingi norrøn eller islensk form endar paa siffer.
			d = strings.TrimRight(d, "0123456789")
			if d != "" && d != "—" && d != "-" && !finst(ut[s], d) {
				ut[s] = append(ut[s], d)
			}
		}
	}

	// spaltor er kva slot-rekkja kvar talkolonna svarar til, sett fraa
	// dei tvo yverskriftsradene.
	var maatar []string
	var spaltor []struct{ maate, tid string }
	bydande := false
	fleir := false

	for _, r := range wikRadar.FindAllStringSubmatch(tab, -1) {
		var celler []string
		var spenn []int
		for _, c := range wikCeller.FindAllStringSubmatch(r[1], -1) {
			n := 1
			if m := wikColspan.FindStringSubmatch(c[2]); m != nil {
				if v, err := strconv.Atoi(m[1]); err == nil && v >= 1 && v <= 16 {
					n = v
				}
			}
			celler = append(celler, strings.ToLower(strings.TrimSpace(reinsHTML(c[3]))))
			spenn = append(spenn, n)
		}
		if len(celler) == 0 {
			continue
		}

		// Dei personlause formerne: merkelapp i fyrste cella, form i andre.
		if len(celler) >= 2 {
			ferdig := true
			switch {
			case strings.Contains(celler[0], "infinitive"):
				legg(infinitiv, celler[1])
			case strings.Contains(celler[0], "supine"):
				legg(supinum, celler[1])
			case strings.Contains(celler[0], "present participle"):
				legg(presPart, celler[1])
			case strings.Contains(celler[0], "past participle"):
				legg(perfPart, celler[1])
			case strings.Contains(celler[0], "imperative"):
				legg(imperativ, celler[1])
			default:
				ferdig = false
			}
			if ferdig {
				continue
			}
		}

		// Bydemaaten stend nedst i same tabellen, under ei eigi
		// yverskrift, og brukar same rutenettet. Utan dette hamnar
		// «gakk» i notidsspalta av di spaltone fraa fyrre bolken
		// stend att.
		if inneheld(celler, "imperative") {
			maatar, spaltor, bydande = nil, nil, true
			continue
		}

		// Yverskrift 1: maaten.
		if inneheld(celler, "indicative") {
			maatar, bydande = nil, false
			for i, c := range celler {
				if strings.Contains(c, "indicative") || strings.Contains(c, "subjunctive") {
					for j := 0; j < spenn[i]; j++ {
						maatar = append(maatar, c)
					}
				}
			}
			continue
		}
		if bydande {
			rest := celler
			if strings.Contains(celler[0], "singular") || strings.Contains(celler[0], "plural") {
				rest = celler[1:]
			}
			if len(rest) >= 2 {
				legg(imperativ, rest[1])
			}
			continue
		}
		// Yverskrift 2: tidi under kvar maate.
		if maatar != nil && inneheld(celler, "present") && inneheld(celler, "past") {
			spaltor = nil
			i := 0
			for _, c := range celler {
				if !strings.Contains(c, "present") && !strings.Contains(c, "past") {
					continue
				}
				if i < len(maatar) {
					spaltor = append(spaltor, struct{ maate, tid string }{maatar[i], c})
				}
				i++
			}
			continue
		}
		if spaltor == nil {
			continue
		}

		// Kropsrad. «singular»/«plural» stend berre paa fyrste radi i
		// bolken, so me hugsa talet.
		rest := celler
		if strings.Contains(celler[0], "singular") {
			fleir, rest = false, celler[1:]
		} else if strings.Contains(celler[0], "plural") {
			fleir, rest = true, celler[1:]
		}
		if len(rest) < 2 {
			continue
		}
		person := wiktionaryPerson(rest[0])
		if person == 0 {
			continue
		}
		for i, f := range rest[1:] {
			if i >= len(spaltor) || f == "" {
				continue
			}
			if s := verbslot(spaltor[i].maate, spaltor[i].tid, person, fleir); s != slotUkjend {
				legg(s, f)
				// Samanlikningsradi med: 3. eintal er den formi som
				// svarar til den eine norske notids- eller fortidsformi,
				// so «gjeng» og «gengur» kann lesast vassrett.
				if person == 3 && !fleir && !strings.Contains(spaltor[i].maate, "subjunctive") {
					if strings.Contains(spaltor[i].tid, "present") {
						legg(presens, f)
					} else {
						legg(preteritum, f)
					}
				}
			}
		}
	}
	return ut
}

// wiktionaryPerson les personen or pronomencella: «ég» er fyrste person,
// «þú» andre, «hann, hún, það» tridje. Norrønt skriv «ek», «þú», «hann».
func wiktionaryPerson(c string) int {
	c = strings.TrimSpace(c)
	switch {
	case strings.HasPrefix(c, "ég"), strings.HasPrefix(c, "ek"),
		strings.HasPrefix(c, "við"), strings.HasPrefix(c, "vér"),
		strings.HasPrefix(c, "vit"), strings.Contains(c, "first"):
		return 1
	case strings.HasPrefix(c, "þú"), strings.HasPrefix(c, "þið"),
		strings.HasPrefix(c, "þér"), strings.HasPrefix(c, "þit"),
		strings.Contains(c, "second"):
		return 2
	case strings.HasPrefix(c, "hann"), strings.HasPrefix(c, "þeir"),
		strings.HasPrefix(c, "hún"), strings.HasPrefix(c, "það"),
		strings.Contains(c, "third"):
		return 3
	}
	return 0
}

// verbslot set maate, tid, person og tal saman til ein slot.
func verbslot(maate, tid string, person int, fleir bool) slot {
	konj := strings.Contains(maate, "subjunctive")
	notid := strings.Contains(tid, "present")

	var rekkja [6]slot
	switch {
	case !konj && notid:
		rekkja = [6]slot{pres1Eint, pres2Eint, pres3Eint, pres1Fleir, pres2Fleir, pres3Fleir}
	case !konj && !notid:
		rekkja = [6]slot{pret1Eint, pret2Eint, pret3Eint, pret1Fleir, pret2Fleir, pret3Fleir}
	case konj && notid:
		rekkja = [6]slot{konjPres1Eint, konjPres2Eint, konjPres3Eint,
			konjPres1Fleir, konjPres2Fleir, konjPres3Fleir}
	default:
		rekkja = [6]slot{konjPret1Eint, konjPret2Eint, konjPret3Eint,
			konjPret1Fleir, konjPret2Fleir, konjPret3Fleir}
	}
	if person < 1 || person > 3 {
		return slotUkjend
	}
	i := person - 1
	if fleir {
		i += 3
	}
	return rekkja[i]
}

// wiktionarySlot set kasus, tal og artikkel saman til ein slot.
func wiktionarySlot(kasus, tal, art string) slot {
	fleir := strings.Contains(tal, "plural")
	bunden := strings.Contains(art, "definite") && !strings.Contains(art, "indefinite")

	var rutene [4]slot
	switch {
	case strings.HasPrefix(kasus, "nominative"):
		rutene = [4]slot{eintUb, eintBu, fleirUb, fleirBu}
	case strings.HasPrefix(kasus, "accusative"):
		rutene = [4]slot{akkEintUb, akkEintBu, akkFleirUb, akkFleirBu}
	case strings.HasPrefix(kasus, "dative"):
		rutene = [4]slot{datEintUb, datEintBu, datFleirUb, datFleirBu}
	case strings.HasPrefix(kasus, "genitive"):
		rutene = [4]slot{genEintUb, genEintBu, genFleirUb, genFleirBu}
	default:
		return slotUkjend
	}
	i := 0
	if fleir {
		i += 2
	}
	if bunden {
		i++
	}
	return rutene[i]
}
