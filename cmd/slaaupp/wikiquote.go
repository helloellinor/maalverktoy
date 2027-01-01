package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
)

var wikiquoteKlient = nettklient()

// Wikiquote er den næraste me kjem ein sentens for norskt.
//
// Svensk ordbok hev ein sentens yver kvart uppslagsord — ei linja ein
// redaktør hev valt ut. Ingi norsk eller dansk ordbok gjer det same. Men
// Wikiquote *er* ei samling av nett slike linjor, og — dette er nykelen —
// paa dei nordiske utgaavone er sjølve sitatteksti sidetittelen. Difor
// kann me spyrja `intitle:<ord>` og faa sitat med ordet i, beinveges.
//
// Sida sjølv hev ein mal med opphav og kjelda:
//
//	{{sitat|tekst=Velsigna du dag over fjordan.|opphav=Trygve Hoff
//	 |kjelde=Nordnorsk julesalme|kjeldetype=song}}
const wikiquoteAPI = "https://%s.wikiquote.org/w/api.php"

// wikiquoteMaal er utgaavone me spyrja, med namnet me nyttar i matrisa.
var wikiquoteMaal = []struct{ kode, maal string }{
	{"nn", "nynorsk"},
	{"no", "bokmål"},
	{"da", "dansk"},
	{"sv", "svensk"},
	{"is", "islandsk"},
}

// wikiquoteMaksPerMaal er kor mange sitat me hentar per utgaava.
const wikiquoteMaksPerMaal = 4

// wikiquotePause er kviledi millom utgaavone.
const wikiquotePause = 220 * time.Millisecond

// sokWikiquote hentar sitat med ordet i frå alle utgaavone samstundes.
func sokWikiquote(ctx context.Context, ord string) (Svar, error) {
	// Utgaavone vert spurde etter kvarandre, ikkje samstundes. Wikimedia
	// deler ei kvota paa alle wikiane, og fem samstundes kall gjev 429 —
	// daa fær ein inkje att i det heile. Sekvensielt kostar kring eit
	// sekund fyrste gongen; sidan ligg svaret i buffermappa.
	type utfall struct {
		sitat []Sitat
		feil  error
	}
	ut := make([]utfall, len(wikiquoteMaal))
	for i, m := range wikiquoteMaal {
		if ctx.Err() != nil {
			break
		}
		if i > 0 {
			select {
			case <-time.After(wikiquotePause):
			case <-ctx.Done():
				return Svar{}, ctx.Err()
			}
		}
		ut[i].sitat, ut[i].feil = wikiquoteHent(ctx, m.kode, m.maal, ord)
	}

	var svar Svar
	var feil []string
	etterMaal := map[string][]Sitat{}
	var orden []string
	for i, u := range ut {
		if u.feil != nil {
			feil = append(feil, wikiquoteMaal[i].maal+": "+u.feil.Error())
			continue
		}
		for _, s := range u.sitat {
			if !hevUttrykket(s.Tekst, ord) {
				continue
			}
			if _, sedd := etterMaal[s.Maal]; !sedd {
				orden = append(orden, s.Maal)
			}
			etterMaal[s.Maal] = append(etterMaal[s.Maal], s)
		}
	}

	for _, maal := range orden {
		b := Bolk{Yverskrift: maal}
		u := nyttUppslag(maal, "Wikiquote", ord, klasseUkjend, maalRang(maal))
		for _, s := range etterMaal[maal] {
			s.Samling = "Wikiquote"
			u.leggSitat(s)
			b.Linor = append(b.Linor, dim("· ")+avkort(s.Tekst, 190)+dim(sitatKjelda(s)))
		}
		svar.Bolkar = append(svar.Bolkar, b)
		svar.Uppslag = append(svar.Uppslag, *u)
	}
	if len(svar.Bolkar) == 0 {
		svar.Merknad = "ingi sitat med dette ordet"
		if len(feil) > 0 {
			return Svar{}, fmt.Errorf("%s", strings.Join(feil, "; "))
		}
	}
	return svar, nil
}

// hevUttrykket segjer um sitatet hev heile uttrykket, ord for ord. Eit
// einskilt ord hev søket alt funne, bøygt eller ikkje.
func hevUttrykket(tekst, ord string) bool {
	delar := func(s string) []string {
		return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
			return !unicode.IsLetter(r) && !unicode.IsNumber(r)
		})
	}
	if len(strings.Fields(ord)) < 2 {
		return true
	}
	return strings.Contains(" "+strings.Join(delar(tekst), " ")+" ",
		" "+strings.Join(delar(ord), " ")+" ")
}

// wikiquoteSpurning er søket. Utan gaasaugo gjeld «intitle:» berre det
// fyrste ordet i eit uttrykk.
func wikiquoteSpurning(ord string) string {
	delar := strings.Fields(strings.ReplaceAll(ord, `"`, " "))
	if len(delar) < 2 {
		return "intitle:" + ord
	}
	return `intitle:"` + strings.Join(delar, " ") + `"`
}

// wikiquoteHent gjer eitt kall per utgaava: søket og sideinnhaldet i same
// førespurnaden, gjenom `generator=search`. Wikimedia set 429 om ein
// hamrar laus, so eitt kall er ikkje berre pent, det er naudsynt.
func wikiquoteHent(ctx context.Context, kode, maal, ord string) ([]Sitat, error) {
	if stig, _ := bufferFil("wikiquote-"+kode, ord); stig != "" {
		if b, err := osLes(stig); err == nil {
			var s []Sitat
			if len(b) == 0 {
				return nil, nil
			}
			if json.Unmarshal(b, &s) == nil {
				return s, nil
			}
		}
	}

	adresse := fmt.Sprintf(wikiquoteAPI, kode) + "?" + url.Values{
		"action":        {"query"},
		"generator":     {"search"},
		"gsrsearch":     {wikiquoteSpurning(ord)},
		"gsrlimit":      {fmt.Sprint(wikiquoteMaksPerMaal)},
		"gsrnamespace":  {"0"},
		"prop":          {"revisions"},
		"rvprop":        {"content"},
		"rvslots":       {"main"},
		"format":        {"json"},
		"formatversion": {"2"},
	}.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, adresse, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", nettNamn)

	resp, err := wikiquoteKlient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("nettfeil: %w", err)
	}
	defer resp.Body.Close()
	// Vert me avviste, er det inkje aa gjera med det no; me bufra ikkje
	// eit tomt svar, so neste uppslaget prøver paa nytt.
	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s.wikiquote svara %s", kode, resp.Status)
	}

	var kropp struct {
		Query struct {
			Pages []struct {
				Title     string `json:"title"`
				Revisions []struct {
					Slots struct {
						Main struct {
							Content string `json:"content"`
						} `json:"main"`
					} `json:"slots"`
				} `json:"revisions"`
			} `json:"pages"`
		} `json:"query"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&kropp); err != nil {
		return nil, err
	}

	var ut []Sitat
	for _, s := range kropp.Query.Pages {
		if len(s.Revisions) == 0 {
			continue
		}
		if c := wikiquoteTolk(s.Revisions[0].Slots.Main.Content, s.Title, maal); c != nil {
			ut = append(ut, *c)
		}
	}
	if stig, _ := bufferFil("wikiquote-"+kode, ord); stig != "" {
		if b, err := json.Marshal(ut); err == nil {
			osSkriv(stig, b)
		}
	}
	return ut, nil
}

// wikiquoteMal finn ein sitat- eller ordtaksmal og felti hans.
var (
	wikiquoteMal  = regexp.MustCompile(`(?is)\{\{\s*(sitat|ordtak|citat|quote)\s*\|(.*)`)
	wikiquoteAar  = regexp.MustCompile(`\b(1[0-9]{3}|20[0-9]{2})\b`)
	wikiquoteFelt = regexp.MustCompile(`(?is)^\s*([a-zæøåA-ZÆØÅ ]+?)\s*=\s*(.*)$`)
)

// wikiquoteTolk les malen paa ei sitatsida.
//
// Sidor som ikkje hev ein slik mal er personsidor og temasidor — «Dag
// Solstad», «Dagar» — og dei skal ikkje verta til sitat.
func wikiquoteTolk(wikitekst, tittel, maal string) *Sitat {
	m := wikiquoteMal.FindStringSubmatch(wikitekst)
	if m == nil {
		return nil
	}
	felt := map[string]string{}
	for _, del := range strings.Split(malKropp(m[2]), "|") {
		if f := wikiquoteFelt.FindStringSubmatch(del); f != nil {
			felt[strings.ToLower(strings.TrimSpace(f[1]))] = reinsWiki(strings.TrimSpace(f[2]))
		}
	}

	tekst := felt["tekst"]
	if tekst == "" {
		tekst = reinsWiki(tittel)
	}
	tekst = strings.Join(strings.Fields(tekst), " ")
	// Ein tittel som «Dagens Nyheter» er ei avis, ikkje eit sitat. Ei
	// setning hev fleire ord og minst eitt av deim med liten bokstav.
	if len([]rune(tekst)) < 16 || len(strings.Fields(tekst)) < 4 {
		return nil
	}

	s := &Sitat{
		Maal:      maal,
		Tekst:     tekst,
		Forfattar: felt["opphav"],
		Verk:      felt["kjelde"],
		Slag:      wikiquoteSlag(felt["kjeldetype"], felt["sitattype"], felt["kjelde"]+felt["verk"]),
	}
	if s.Verk == "" {
		s.Verk = felt["verk"]
	}
	for _, n := range []string{"år", "aar", "årstal", "utgjeve"} {
		if v := felt[n]; v != "" {
			if a := wikiquoteAar.FindString(v); a != "" {
				s.Aar = a
			}
		}
	}
	if s.Aar == "" {
		s.Aar = wikiquoteAar.FindString(felt["kjelde"] + " " + felt["kontekst"])
	}
	// Eit ordtak hev ingen forfattar; det skal segjast, ikkje gøymast.
	if s.Forfattar == "" && s.Verk == "" && felt["ordtak"] != "" {
		s.Verk = felt["ordtak"] + " ordtak"
	}
	return s
}

// malKropp klipper malen av ved den avsluttande krøllparentesen, so me
// ikkje tek med det som stend etter henne paa sida.
func malKropp(s string) string {
	djupn := 1
	for i := 0; i+1 < len(s); i++ {
		switch {
		case s[i] == '{' && s[i+1] == '{':
			djupn++
			i++
		case s[i] == '}' && s[i+1] == '}':
			djupn--
			if djupn == 0 {
				return s[:i]
			}
			i++
		}
	}
	return s
}

// wikiquoteSlag les kjeldetypen. Ei diktlinja og ein replikk i eit
// nyhendeinnslag er ikkje same slag sitat, og skal ikkje veljast likt.
func wikiquoteSlag(kjeldetype, sitattype, kjelda string) string {
	samla := strings.ToLower(kjeldetype + " " + sitattype)
	for _, litterært := range []string{"song", "dikt", "bok", "roman", "skodespel",
		"skuespill", "novelle", "salme", "vise", "førstelinje", "ordtak"} {
		if strings.Contains(samla, litterært) {
			return "sentens"
		}
	}
	for _, dagsnytt := range []string{"avis", "nyhende", "nyhet", "intervju",
		"tv", "radio", "blogg", "twitter", "pressemelding", "debatt"} {
		if strings.Contains(samla, dagsnytt) {
			return "avis"
		}
	}
	for _, daglegt := range []string{"tale", "tidsskrift", "brev", "sakprosa"} {
		if strings.Contains(samla, daglegt) {
			return "sitat"
		}
	}
	// Utan kjeldetype lyt me gissa. Eit litterært sitat nemner verket det
	// stend i; eit munnlegt utsegn hev berre ein som sa det. Difor: ingi
	// kjelda, ingen sentens.
	if strings.TrimSpace(kjelda) == "" {
		return "sitat"
	}
	return "sentens"
}
