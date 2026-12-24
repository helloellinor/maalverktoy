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
	"sync"
)

var svenskaKlient = nettklient()

// svenskaEndepunkt er søkje-APIet bak svenska.se — Svenska Akademien sine
// ordbøker. Det er ope og nykellaust, og gjev JSON beint frå OpenSearch.
const svenskaEndepunkt = "https://svenska.se/api/search/"

// svenskaBøker er dei tvo bøkerne me spyrja. SAOL er sjølve ordlista —
// stavemåte, ordklasse og bøygning. SO er Svensk ordbok, og det er der
// definisjonarne og bruksdømi bu. SAOB, det store historiske verket, er
// med vilje utanfor: artiklarne der er boklange.
var svenskaBøker = []struct{ kode, namn string }{
	{"saol", "SAOL"},
	{"so", "Svensk ordbok"},
}

// svenskaMaksTydingar avgrensar kor mange tydingar kvar artikkel visar.
const svenskaMaksTydingar = 4

// svenskaMaksDøme er kor mange bruksdøme kvar tyding fær leggja fram.
const svenskaMaksDøme = 3

type svenskaTreff struct {
	Hits struct {
		Hits []struct {
			Source svenskaArtikkel `json:"_source"`
		} `json:"hits"`
	} `json:"hits"`
}

// svenskaArtikkel dekkjer baade SAOL og SO — felti dei ikkje deler stend
// berre tome hjaa den eine.
type svenskaArtikkel struct {
	Ortografi  string `json:"ortografi"`
	Ordklass   string `json:"ordklass"`
	Boejning   string `json:"böjning"`
	Ordled     string `json:"ordled"`
	HomografNr int    `json:"homografNr"`
	Sentens    *struct {
		Text     string `json:"text"`
		Referens string `json:"referens"`
	} `json:"sentens"`
	Huvudbetydelser []svenskaTyding `json:"huvudbetydelser"`
	Boejningstabell []struct {
		Rubrik string `json:"rubrik"`
		Rader  []struct {
			Varianter []struct {
				Ledtext      string `json:"ledtext"`
				Boejningform string `json:"böjningsform"`
			} `json:"böjningsvarianter"`
			Postskript string `json:"postskript"`
		} `json:"rader"`
	} `json:"böjningstabell"`
}

type svenskaTyding struct {
	Definition     string          `json:"definition"`
	DefinitionFull string          `json:"definition_full"`
	Syntex         []string        `json:"syntex"`
	Idiom          []svenskaIdiom  `json:"idiom"`
	Underbetydelse []svenskaTyding `json:"underbetydelser"`
}

type svenskaIdiom struct {
	Idiom           string `json:"idiom"`
	Idiombetydelser []struct {
		Definition string `json:"definition"`
		Exempel    string `json:"exempel"`
	} `json:"idiombetydelser"`
}

// sokSvenska slær ordet upp i SAOL og Svensk ordbok. Svenskt er den næraste
// grannen til landsmaalet, og Aasen sjølv jamfører stødt: «Sv. bok».
func sokSvenska(ctx context.Context, ord string) (Svar, error) {
	type utfall struct {
		bolkar []Bolk
		grunn  []string
		para   []Uppslag
		feil   error
	}
	ut := make([]utfall, len(svenskaBøker))

	var vent sync.WaitGroup
	for i, b := range svenskaBøker {
		vent.Add(1)
		go func(i int, kode, namn string) {
			defer vent.Done()
			artiklar, err := svenskaHent(ctx, kode, ord)
			if err != nil {
				ut[i].feil = fmt.Errorf("%s: %w", namn, err)
				return
			}
			for _, a := range artiklar {
				ut[i].bolkar = append(ut[i].bolkar, svenskaBolk(namn, a))
				if a.Ortografi != "" && !jamnt(a.Ortografi, ord) {
					ut[i].grunn = append(ut[i].grunn, a.Ortografi)
				}
				if p := svenskaUppslag(a, namn); p != nil {
					ut[i].para = append(ut[i].para, *p)
				}
			}
		}(i, b.kode, b.namn)
	}
	vent.Wait()

	var svar Svar
	var feil []string
	for _, u := range ut {
		if u.feil != nil {
			feil = append(feil, u.feil.Error())
			continue
		}
		svar.Bolkar = append(svar.Bolkar, u.bolkar...)
		svar.Grunnformer = append(svar.Grunnformer, u.grunn...)
		svar.Uppslag = append(svar.Uppslag, u.para...)
	}
	if len(feil) > 0 && len(svar.Bolkar) == 0 {
		return Svar{}, fmt.Errorf("%s", strings.Join(feil, "; "))
	}
	if len(svar.Bolkar) == 0 {
		svar.Merknad = "ikkje funne"
	}
	return svar, nil
}

func svenskaHent(ctx context.Context, kode, ord string) ([]svenskaArtikkel,
	error) {
	stig := vaneFil("svenska-"+kode, ord)
	raatt, err := osLes(stig)
	if err != nil || len(raatt) == 0 {
		raatt, err = svenskaNett(ctx, kode, ord)
		if err != nil {
			return nil, err
		}
	} else {
		stig = "" // alt gøymt
	}
	var treff svenskaTreff
	if err := json.Unmarshal(raatt, &treff); err != nil {
		return nil, fmt.Errorf("tolka svaret: %w", err)
	}
	if stig != "" {
		osSkriv(stig, raatt)
	}

	var ut []svenskaArtikkel
	for _, h := range treff.Hits.Hits {
		// APIet gjev ogso nære treff jamvel med exact_match; me vil berre
		// hava artiklar som verkeleg stend under dette uppslagsordet.
		if !jamnt(h.Source.Ortografi, ord) {
			continue
		}
		ut = append(ut, h.Source)
	}
	return ut, nil
}

func svenskaNett(ctx context.Context, kode, ord string) ([]byte, error) {
	adresse := svenskaEndepunkt + kode + "?" + url.Values{
		"q":           {ord},
		"exact_match": {"true"},
		"size":        {"6"},
	}.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, adresse, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", nettNamn)
	req.Header.Set("Accept", "application/json")

	resp, err := svenskaKlient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("nettfeil: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("svenska.se svara %s", resp.Status)
	}

	return io.ReadAll(io.LimitReader(resp.Body, 8<<20))
}

func svenskaBolk(bok string, a svenskaArtikkel) Bolk {
	yver := bok + "  " + a.Ortografi
	if a.HomografNr > 0 {
		yver += homografMerke(a.HomografNr)
	}
	var merke []string
	if a.Ordklass != "" {
		merke = append(merke, a.Ordklass)
	}
	if b := reinsHTML(a.Boejning); b != "" {
		merke = append(merke, b)
	}
	if len(merke) > 0 {
		yver += "  " + dim(strings.Join(merke, ", "))
	}

	b := Bolk{Yverskrift: yver}
	for i, t := range a.Huvudbetydelser {
		if i >= svenskaMaksTydingar {
			b.Linor = append(b.Linor, dim("… og "+talPaa(len(a.Huvudbetydelser)-i, "tyding", "tydingar")+" til"))
			break
		}
		b.Linor = append(b.Linor, svenskaTydingLinor(i+1, t, "")...)
	}
	if a.Sentens != nil && strings.TrimSpace(a.Sentens.Text) != "" {
		sitat := avkort(reinsHTML(a.Sentens.Text), 160)
		if a.Sentens.Referens != "" {
			sitat += dim("  — " + reinsHTML(a.Sentens.Referens))
		}
		b.Linor = append(b.Linor, dim("sitat: ")+sitat)
	}
	return b
}

// svenskaTydingLinor skriv ei tyding med dømi og fraserne sine, og gjeng
// so eit steg ned i undertydingarne.
func svenskaTydingLinor(nr int, t svenskaTyding, innrykk string) []string {
	def := reinsHTML(t.DefinitionFull)
	if def == "" {
		def = reinsHTML(t.Definition)
	}
	if def == "" && len(t.Syntex) == 0 && len(t.Idiom) == 0 {
		return nil
	}

	// Undertydingar hjaa SO hava ofte ingi eigi forklaring, berre døme.
	// Daa skal dei ikkje faa ei tom nummerlina yver seg — dømi fell inn
	// under tydingi dei høyra til.
	var linor []string
	if def != "" {
		linor = append(linor, innrykk+fmt.Sprintf("%d. %s", nr, avkort(def, 300)))
	}

	for i, d := range t.Syntex {
		if i >= svenskaMaksDøme {
			break
		}
		linor = append(linor, innrykk+"     "+dim("· ")+avkort(reinsHTML(d), 160))
	}
	for _, id := range t.Idiom {
		frasa := reinsHTML(id.Idiom)
		if frasa == "" {
			continue
		}
		lina := innrykk + "     " + dim("frase: ") + frasa
		if len(id.Idiombetydelser) > 0 {
			if f := reinsHTML(id.Idiombetydelser[0].Definition); f != "" {
				lina += dim(" — ") + avkort(f, 120)
			}
		}
		linor = append(linor, lina)
	}
	for i, u := range t.Underbetydelse {
		linor = append(linor, svenskaTydingLinor(i+1, u, innrykk+"   ")...)
	}
	return linor
}

// ---- samanlikningsformer ----

// svenskaParadigme les böjningstabellen. Svenskarne setja tal og art i
// kvar sin bolk: rubrikken segjer «Singular» eller «Plural», og
// postskriptet «obestämd form» eller «bestämd form». Genitiven lata me
// liggja — han er reglerett og ville berre gjera tabellen dubbelt so høg.
func svenskaUppslag(a svenskaArtikkel, bok string) *Uppslag {
	klassa := lesKlassa(a.Ordklass)
	if klassa == klasseUkjend {
		return nil
	}
	// SAOL og SO fylla den same svenske kolonna: SAOL hev bøygningstabellen,
	// SO hev definisjonarne og bruksdømi.
	p := nyttUppslag("svensk", bok, a.Ortografi, klassa, rangSvensk)
	p.Homograf = a.HomografNr
	p.Kjoen = svenskaKjoen(a)
	if a.Sentens != nil {
		if tekst := reinsHTML(a.Sentens.Text); tekst != "" {
			s := Sitat{Tekst: tekst, Slag: "sentens"}
			// Tilvisingi er «Forfattar, Verk (aartal), …» i eitt stykke.
			r := reinsHTML(a.Sentens.Referens)
			if i := strings.Index(r, ","); i > 0 {
				s.Forfattar, s.Verk = strings.TrimSpace(r[:i]), strings.TrimSpace(r[i+1:])
			} else {
				s.Verk = r
			}
			if m := aarstal.FindString(r); m != "" {
				s.Aar = m
			}
			p.leggSitat(s)
		}
	}
	for _, t := range a.Huvudbetydelser {
		def := reinsHTML(t.DefinitionFull)
		if def == "" {
			def = reinsHTML(t.Definition)
		}
		var doeme []string
		for _, d := range t.Syntex {
			doeme = append(doeme, reinsHTML(d))
		}
		if ny := p.leggTydingMed(def, doeme...); ny != nil {
			ny.Nr = fmt.Sprint(len(p.Tydingar))
			ny.Kjelde = "Svensk ordbok"
		}
	}

	for _, bolk := range a.Boejningstabell {
		rubrik := strings.ToLower(bolk.Rubrik)
		for _, r := range bolk.Rader {
			post := strings.ToLower(r.Postskript)
			if strings.Contains(post, "genitiv") {
				continue
			}
			s := svenskaSlot(klassa, rubrik, post)
			for _, v := range r.Varianter {
				form := reinsHTML(v.Boejningform)
				if s == positiv {
					for _, s := range svenskSamsvar(v.Ledtext) {
						p.legg(s, form)
					}
					continue
				}
				p.legg(s, form)
			}
		}
	}
	if p.tomt() {
		return nil
	}
	return p
}

// svenskSamsvar les kva ruter ei positivform fyller av ordi framfor henne:
// «ett stort», «den/det/de stora».
func svenskSamsvar(ledtext string) []slot {
	var ut []slot
	for _, l := range strings.Split(strings.ToLower(ledtext), "/") {
		switch strings.TrimSpace(l) {
		case "ett":
			ut = append(ut, samInkjekjoen)
		case "den", "det":
			ut = append(ut, samBunde)
		case "de":
			ut = append(ut, samFleirtal)
		default:
			ut = append(ut, positiv)
		}
	}
	return ut
}

func svenskaSlot(klassa ordklassa, rubrik, post string) slot {
	har := func(s, n string) bool { return strings.Contains(s, n) }
	switch klassa {
	case klasseNamnord:
		eint := har(rubrik, "singular")
		bunde := har(post, "bestämd") && !har(post, "obestämd")
		switch {
		case eint && !bunde:
			return eintUb
		case eint && bunde:
			return eintBu
		case !eint && !bunde:
			return fleirUb
		default:
			return fleirBu
		}
	case klasseGjerningord:
		// Passiven hev me ikkje rad til, og partisippi stend i eigne
		// bolkar med tom postskript — «Presens particip» maa ikkje
		// forvekslast med presens.
		if har(post, "passiv") || har(post, "s-form") || har(rubrik, "particip") {
			return slotUkjend
		}
		samla := rubrik + " " + post
		switch {
		case har(samla, "infinitiv"):
			return infinitiv
		case har(samla, "presens"):
			return presens
		case har(samla, "preteritum"):
			return preteritum
		// Supinum er den svenske forma i «har skrivit», og svarar difor
		// til norskt «har skrive» og dansk «har skrevet».
		case har(samla, "supinum"):
			return perfPart
		case har(samla, "imperativ"):
			return imperativ
		}
	case klasseKjenneord:
		samla := rubrik + " " + post
		switch {
		case har(samla, "komparativ"):
			return komparativ
		case har(samla, "superlativ"):
			return superlativ
		case har(samla, "positiv"), har(samla, "grundform"):
			return positiv
		}
	}
	return slotUkjend
}

// svenskaKjoen les kjønnet or bøygningstabellen. Svenskarne skriva det
// ikkje som eit eige felt, men kjenneordet stend som «ledtext» framfor
// ubunden eintal: «ett glas», «en bok». Svensk hev slege hankjøn og
// hokjøn saman til utrum, so det er tvo kjøn der norskt hev tri — og
// difor skal ein ikkje lesa «utrum» som «hankjøn».
func svenskaKjoen(a svenskaArtikkel) string {
	for _, bolk := range a.Boejningstabell {
		if !strings.Contains(strings.ToLower(bolk.Rubrik), "singular") {
			continue
		}
		for _, r := range bolk.Rader {
			post := strings.ToLower(r.Postskript)
			if !strings.Contains(post, "obestämd") || strings.Contains(post, "genitiv") {
				continue
			}
			for _, v := range r.Varianter {
				switch strings.TrimSpace(strings.ToLower(v.Ledtext)) {
				case "ett":
					return "nøytrum (ett)"
				case "en":
					return "utrum (en)"
				}
			}
		}
	}
	// SAOL skriv det ogso i bøygningsstrengen: «~et» mot «~en».
	switch b := reinsHTML(a.Boejning); {
	case strings.HasPrefix(b, "~et"):
		return "nøytrum (ett)"
	case strings.HasPrefix(b, "~en"):
		return "utrum (en)"
	}
	return ""
}

// aarstal finn eit fireslags aarstal i ei kjeldetilvising.
var aarstal = regexp.MustCompile(`\b(1[0-9]{3}|20[0-9]{2})\b`)
