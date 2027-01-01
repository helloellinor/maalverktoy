package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"golang.org/x/text/unicode/norm"
)

var ordbokapiKlient = nettklient()

// ordbokapiEndepunkt er det opne, nykellause GraphQL-APIet paa
// ordbokapi.org — ei uoffisiell, samfunnsdrivi teneste yver dataene frå
// ordbokene.no. Ho er ikkje frå Spraakraadet eller UiB, og kann brøyta seg
// eller kverva utan varsel.
//
// Ein variabel, so prøvone kann setja ein eigen tenar i staden.
var ordbokapiEndepunkt = "https://api.ordbokapi.org/graphql"

// ordbokapiOrdbøker er alle tri ordbøkerne APIet kjenner. Bokmaalsordboka
// er med av di ho ofte er den einaste som hev eit nytt ord i det heile —
// daa veit ein iallfall at ordet finst, og at det maa umskrivast.
var ordbokapiOrdbøker = []string{"Nynorskordboka", "NorskOrdbok", "Bokmaalsordboka"}

// ordbokapiMaksTydingar avgrensar kor mange tydingar me visa per artikkel.
const ordbokapiMaksTydingar = 5

const ordbokapiSpurning = `
query Uppslag($ord: String!, $utan: String!, $aksent: Boolean!,
	$ordboker: [Dictionary!]!) {
	word(word: $ord, dictionaries: $ordboker) { ...ordet }
	utan: word(word: $utan, dictionaries: $ordboker)
		@include(if: $aksent) { ...ordet }
}
fragment ordet on Word {
	word
	articles {
		id
		dictionary
		wordClass
		gender
		etymology { textContent }
		flatDefinitions {
			content { textContent }
			examples { textContent }
		}
		lemmas {
			lemma
			homographNumber
			paradigms { inflections { tags wordForm } }
		}
	}
}`

type ordbokapiSvar struct {
	Data struct {
		Word *ordbokapiOrd `json:"word"`
		Utan *ordbokapiOrd `json:"utan"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

type ordbokapiOrd struct {
	Word     string             `json:"word"`
	Articles []ordbokapiArtikel `json:"articles"`
}

type ordbokapiArtikel struct {
	Id         int     `json:"id"`
	Dictionary string  `json:"dictionary"`
	WordClass  string  `json:"wordClass"`
	Gender     *string `json:"gender"`
	Etymology  []struct {
		TextContent string `json:"textContent"`
	} `json:"etymology"`
	FlatDefinitions []struct {
		Content []struct {
			TextContent string `json:"textContent"`
		} `json:"content"`
		Examples []struct {
			TextContent string `json:"textContent"`
		} `json:"examples"`
	} `json:"flatDefinitions"`
	Lemmas []struct {
		Lemma           string `json:"lemma"`
		HomographNumber int    `json:"homographNumber"`
		Paradigms       []struct {
			Inflections []struct {
				Tags     []string `json:"tags"`
				WordForm string   `json:"wordForm"`
			} `json:"inflections"`
		} `json:"paradigms"`
	} `json:"lemmas"`
}

// hev segjer um ordet stend i artikkelen, som grunnform eller bøygt.
func (a *ordbokapiArtikel) hev(lik func(form string) bool) bool {
	for _, l := range a.Lemmas {
		if lik(l.Lemma) {
			return true
		}
		for _, p := range l.Paradigms {
			for _, i := range p.Inflections {
				if lik(i.WordForm) {
					return true
				}
			}
		}
	}
	return false
}

// medAksent gjev artiklane som svarar paa eit ord med aksent. APIet kastar
// bokstavane ò, ó og ô, so «òg» gjev artikkelen um G. Difor er ordet spurt
// um utan aksent òg, og berre artiklar som sjølve hev ordet, gjeld. Hev
// ingen det, er aksenten sett for trykket («dét»), og daa gjeld ordet utan.
func medAksent(ord string, svar ...*ordbokapiOrd) (ut []ordbokapiArtikel) {
	sett := map[string]bool{}
	var alle []ordbokapiArtikel
	for _, s := range svar {
		if s == nil {
			continue
		}
		for _, a := range s.Articles {
			n := fmt.Sprint(a.Dictionary, a.Id)
			if !sett[n] {
				sett[n] = true
				alle = append(alle, a)
			}
		}
	}
	for _, o := range []string{ord, utanAksent(ord)} {
		for _, a := range alle {
			if a.hev(func(f string) bool { return likeOrd(f, o) }) {
				ut = append(ut, a)
			}
		}
		if len(ut) > 0 {
			break
		}
	}
	return ut
}

// sokOrdbokapi slær ordet upp i Nynorskordboka, Norsk Ordbok og
// Bokmaalsordboka paa ein gong.
func sokOrdbokapi(ctx context.Context, ord string) (Svar, error) {
	// Eit uttrykk som er merkt i ei bok, kann vera brote yver tvo liner.
	ord = strings.Join(strings.Fields(ord), " ")
	utan := utanAksent(ord)
	aksent := utan != norm.NFC.String(ord)
	erOrdet := func(form string) bool { return likeOrd(form, ord) }
	// Skifter spurningi, lyt bolken faa nytt namn.
	stig := vaneFil("ordbokapi-1", ord)
	raatt, err := osLes(stig)
	hev := err == nil && len(raatt) > 0
	status, stoda := http.StatusOK, ""
	kropp, err := json.Marshal(map[string]any{
		"query": ordbokapiSpurning,
		"variables": map[string]any{
			"ord":      ord,
			"utan":     utan,
			"aksent":   aksent,
			"ordboker": ordbokapiOrdbøker,
		},
	})
	if err != nil {
		return Svar{}, err
	}

	if !hev {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost,
			ordbokapiEndepunkt, bytes.NewReader(kropp))
		if err != nil {
			return Svar{}, err
		}
		req.Header.Set("Content-Type", "application/json")

		resp, err := ordbokapiKlient.Do(req)
		if err != nil {
			return Svar{}, fmt.Errorf("nettfeil: %w", err)
		}
		defer resp.Body.Close()
		status, stoda = resp.StatusCode, resp.Status
		if raatt, err = io.ReadAll(resp.Body); err != nil {
			return Svar{}, err
		}
	}
	// GraphQL legg gjerne den ekte grunnen i kroppen jamvel naar statusen
	// er 400, so me tolka fyrst og klaga yver statusen etterpaa.
	var tolka ordbokapiSvar
	tolkefeil := json.Unmarshal(raatt, &tolka)
	if len(tolka.Errors) > 0 {
		return Svar{}, fmt.Errorf("ordbokapi.org: %s", tolka.Errors[0].Message)
	}
	if status != http.StatusOK {
		return Svar{}, fmt.Errorf("ordbokapi.org svara %s: %s",
			stoda, avkort(string(raatt), 200))
	}
	if tolkefeil != nil {
		return Svar{}, fmt.Errorf("tolka svaret: %w", tolkefeil)
	}
	if !hev && stig != "" {
		osSkriv(stig, raatt)
	}
	var artiklar []ordbokapiArtikel
	if tolka.Data.Word != nil {
		artiklar = tolka.Data.Word.Articles
	}
	if aksent {
		artiklar = medAksent(ord, tolka.Data.Word, tolka.Data.Utan)
	}
	if len(artiklar) == 0 {
		return Svar{Merknad: "ikkje funne"}, nil
	}

	var svar Svar
	for _, a := range artiklar {
		yver := ordbokNamn(a.Dictionary)
		var merke []string
		if a.WordClass != "" {
			merke = append(merke, strings.ToLower(a.WordClass))
		}
		if a.Gender != nil && *a.Gender != "" {
			merke = append(merke, kjonnNamn(*a.Gender))
		}
		for _, l := range a.Lemmas {
			if l.Lemma == "" || jamnt(l.Lemma, ord) {
				continue
			}
			// «og» er eit anna ord enn «òg», um det so er ein
			// skrivemaate av det.
			if aksent && jamnt(l.Lemma, utan) && a.hev(erOrdet) {
				continue
			}
			merke = append(merke, "av "+l.Lemma)
			svar.Grunnformer = append(svar.Grunnformer, l.Lemma)
			break
		}
		if len(merke) > 0 {
			yver += "  " + dim(strings.Join(merke, ", "))
		}

		b := Bolk{Yverskrift: yver}
		var etym []string
		for _, e := range a.Etymology {
			if t := strings.TrimSpace(e.TextContent); t != "" {
				etym = append(etym, t)
			}
		}
		if len(etym) > 0 {
			b.Linor = append(b.Linor, dim("opphav: ")+strings.Join(etym, "; "))
		}
		// Tome tydingar (dei finst) skal korkje telja med i nummereringi
		// eller eta upp plassen til dei som hava innhald.
		//
		// FlatDefinitions held Content og Examples i *same* eska. Det
		// bandet er svaret paa kva døme som høyrer til kva tyding, og
		// det skal ikkje klippast: kvar tyding tek dømi sine med seg.
		var tydingar []Tyding
		for _, d := range a.FlatDefinitions {
			var bitar []string
			for _, c := range d.Content {
				if t := strings.TrimSpace(c.TextContent); t != "" {
					bitar = append(bitar, t)
				}
			}
			var doeme []string
			for _, e := range d.Examples {
				if t := strings.TrimSpace(e.TextContent); t != "" {
					doeme = append(doeme, t)
				}
			}
			if len(bitar) == 0 && len(doeme) == 0 {
				continue
			}
			// Bitarne er det ordboki skilde med semikolon. Limde ein
			// deim med berre eit mellomrom, rann setningarne i hop:
			// «… eller liknande stong med bøyg i enden» er tvo tydingar
			// utan skiljet, og ingen av dei stend att som det ordboki
			// skreiv. Semikolonet er teiknet ordboki brukte; det skal
			// standa der att.
			ny := nyTyding(strings.Join(bitar, "; "), doeme...)
			if len(bitar) > 1 {
				ny.Bitar = bitar
			}
			ny.Nr = fmt.Sprint(len(tydingar) + 1)
			tydingar = append(tydingar, ny)
		}
		for i, t := range tydingar {
			if i >= ordbokapiMaksTydingar {
				b.Linor = append(b.Linor, dim("… og "+talPaa(len(tydingar)-i, "tyding", "tydingar")+" til"))
				break
			}
			b.Linor = append(b.Linor, fmt.Sprintf("%s. %s", t.Nr, avkort(t.full(), 300)))
			for j, d := range t.Doeme {
				if j >= 2 {
					break
				}
				b.Linor = append(b.Linor, "   "+dim("· ")+avkort(d, 200))
			}
		}
		// Norsk Ordbok hev uttrykk utan eit ord i artikkelen, t.d. «i det
		// heile». Det er ikkje eit svar.
		if len(b.Linor) == 0 && lesKlassa(a.WordClass) == klasseUttrykk {
			continue
		}
		svar.Bolkar = append(svar.Bolkar, b)
		homograf := 0
		for _, l := range a.Lemmas {
			if l.HomographNumber > 0 {
				homograf = l.HomographNumber
				break
			}
		}
		if u := ordbokapiUppslag(a.Dictionary,
			ordbokNamn(a.Dictionary), ord, a.WordClass,
			a.Gender, homograf, etym, tydingar); u != nil {
			for _, l := range a.Lemmas {
				for _, pa := range l.Paradigms {
					t := Table{Lemma: l.Lemma, Forms: map[string][]string{}}
					for _, inf := range pa.Inflections {
						s := ordbokapiSlot(u.Klassa, inf.Tags)
						u.legg(s, inf.WordForm)
						t.add(s, inf.WordForm)
					}
					u.Tables = append(u.Tables, t)
				}
			}
			svar.Uppslag = append(svar.Uppslag, *u)
		}
	}
	if len(svar.Bolkar) == 0 {
		svar.Merknad = "ikkje funne"
	}
	return svar, nil
}

// ordbokapiMaal segjer kva kolonna kvar ordbok høyrer til. Nynorskordboka
// og Norsk Ordbok fylla den norske kolonna saman med ordbanken; bokmaalet
// fær si eigi, so ein ser skilnaden.
var ordbokapiMaal = map[string]struct {
	maal string
	rang int
}{
	"Nynorskordboka":  {"nynorsk", rangNynorsk},
	"NorskOrdbok":     {"nynorsk", rangNynorsk},
	"Bokmaalsordboka": {"bokmål", rangBokmaal},
}

func ordbokapiUppslag(ordbok, bok, ord, klasse string, kjoen *string, homograf int, etym []string, tydingar []Tyding) *Uppslag {
	m, kjend := ordbokapiMaal[ordbok]
	if !kjend {
		return nil
	}
	klassa := lesKlassa(klasse)
	if klassa == klasseUkjend {
		return nil
	}

	u := nyttUppslag(m.maal, bok, ord, klassa, m.rang)
	u.Homograf = homograf
	if kjoen != nil && *kjoen != "" {
		u.Kjoen = kjonnNamn(*kjoen)
	}
	// Bitarne i etymology er delar av *eitt* utsegn — «norrøn(t)»,
	// «bók», «pl bœkr» — ikkje kvar sin etymologi. Slaa deim saman fyrst,
	// elles fyller ein upphavscella med lause ordbrot.
	if len(etym) > 0 {
		u.leggUpphav(strings.Join(etym, " "))
	}
	for _, t := range tydingar {
		t.Homograf, t.Kjelde = homograf, bok
		u.Tydingar = append(u.Tydingar, t)
	}
	if u.tomt() {
		return nil
	}
	return u
}

// ordbokapiSlot omset APIet sine bøygningsmerke til ein slot. Merki er
// skrivne med stor fyrstebokstav og utan æøå: «PerfektPartisipp»,
// «Inkjekjoenn». Passiv og partisipp-adjektiv høyra ikkje heime i
// grunntabellen — dei ville berre fylla henne med former som ikkje kann
// jamførast med dei danske og svenske.
func ordbokapiSlot(klassa ordklassa, merke []string) slot {
	har := map[string]bool{}
	for _, m := range merke {
		har[m] = true
	}
	if har["Passiv"] || har["Adjektiv"] {
		return slotUkjend
	}
	switch klassa {
	case klasseNamnord:
		switch {
		case har["Eintal"] && har["Ubestemt"]:
			return eintUb
		case har["Eintal"] && har["Bestemt"]:
			return eintBu
		case har["Fleirtal"] && har["Ubestemt"]:
			return fleirUb
		case har["Fleirtal"] && har["Bestemt"]:
			return fleirBu
		}
	case klasseGjerningord:
		switch {
		case har["Infinitiv"]:
			return infinitiv
		case har["Presens"]:
			return presens
		case har["Preteritum"]:
			return preteritum
		case har["PerfektPartisipp"]:
			return perfPart
		case har["Imperativ"]:
			return imperativ
		}
	case klasseKjenneord:
		switch {
		case har["Komparativ"]:
			return komparativ
		case har["Superlativ"]:
			return superlativ
		case har["Positiv"]:
			return samsvar(klassa, har["Hokjoenn"],
				har["Inkjekjoenn"], har["Bestemt"], har["Fleirtal"])
		}
	case klasseDeterminativ:
		switch {
		case har["Komparativ"]:
			return komparativ
		case har["Superlativ"]:
			return superlativ
		case har["Hankjoenn"], har["HankjoennHokjoenn"],
			har["Hokjoenn"], har["Inkjekjoenn"], har["Bestemt"],
			har["Fleirtal"]:
			return samsvar(klassa, har["Hokjoenn"],
				har["Inkjekjoenn"], har["Bestemt"], har["Fleirtal"])
		}
	case klassePronomen:
		switch {
		case har["Nominativ"]:
			return nominativ
		case har["Akkusativ"]:
			return akkusativ
		}
	}
	return slotUkjend
}

// ordbokNamn skriv APIet sine ASCII-namn med dei bokstavarne dei skal hava.
func ordbokNamn(s string) string {
	switch s {
	case "Bokmaalsordboka":
		return "Bokmålsordboka"
	case "NorskOrdbok":
		return "Norsk Ordbok"
	default:
		return s
	}
}

// kjonnNamn gjer APIet sine kodenamn for kjøn um til vanleg skriveform.
func kjonnNamn(s string) string {
	switch s {
	case "Hankjoenn":
		return "hankjøn"
	case "Hokjoenn":
		return "hokjøn"
	case "Inkjekjoenn":
		return "inkjekjøn"
	case "HankjoennHokjoenn":
		return "hankjøn/hokjøn"
	case "HankjoennInkjekjoenn":
		return "hankjøn/inkjekjøn"
	default:
		return strings.ToLower(s)
	}
}
