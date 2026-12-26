package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// aasenStig is where cmd/tolkaasen writes the parsed dictionary. The file
// is not in git; see cmd/tolkaasen/README.md for how to make it.
const aasenStig = "bøker/ordbok/aasen-tolka.ndjson"

// aasenVald is the path from -aasen; empty when the flag is not set.
var aasenVald string

// aasenEtymon svarar til Etymon i tolkaasen.
type aasenEtymon struct {
	Ord         string   `json:"ord"`
	Hovudformer []string `json:"hovudformer,omitempty"`
}

// aasenOrd er ein artikkel slik tolkaasen skreiv honom. Felti heiter det
// same der, so JSON-merkelappane er dei same.
type aasenOrd struct {
	ID          string       `json:"id"`
	Ord         string       `json:"ord"`
	Variantar   []string     `json:"variantar,omitempty"`
	Homograf    int          `json:"homograf,omitempty"`
	Slag        string       `json:"slag"`
	Kjonn       string       `json:"kjønn,omitempty"`
	Uttale      string       `json:"uttale,omitempty"`
	Hovudformer []string     `json:"hovudformer,omitempty"`
	Boying      string       `json:"bøying,omitempty"`
	Etymon      *aasenEtymon `json:"etymon,omitempty"`
	Maalfore    []string     `json:"målføre,omitempty"`
	VisTil      string       `json:"vis_til,omitempty"`
	Tyding      string       `json:"tyding,omitempty"`
}

// finnAasen gives the path to the parsed dictionary: -aasen, then
// SLAAUPP_AASEN, then the usual place. A path somebody chose must exist;
// it never falls back to another file.
func finnAasen() (string, error) {
	for _, v := range []struct{ namn, stig string }{
		{"-aasen", aasenVald},
		{"SLAAUPP_AASEN", os.Getenv("SLAAUPP_AASEN")},
	} {
		if v.stig == "" {
			continue
		}
		s := heimStig(v.stig)
		if !finstFil(s) {
			return "", fmt.Errorf(
				"%s peikar paa %s, som ikkje finst", v.namn, s)
		}
		return s, nil
	}
	if s, ok := finnOppover(aasenStig); ok {
		return s, nil
	}
	return "", feilVantar("den tolka ordboki", aasenStig,
		"bygg henne med cmd/tolkaasen, eller peik paa henne med -aasen")
}

// aasenMelding tells the log which file the source reads, or why none.
func aasenMelding() string {
	stig, err := finnAasen()
	if err != nil {
		return err.Error()
	}
	return stig
}

// sokAasen leitar upp ordet i Norsk Ordbog 1873. Han tek baade uppslagsordet
// sjølv og dei jamgode variantformerne, og samlar dessutan ord som byrja
// likt, so brukaren fær noko aa gaa etter naar uppslaget slær feil.
func sokAasen(ctx context.Context, ord string) (Svar, error) {
	stig, err := finnAasen()
	if err != nil {
		return Svar{}, err
	}
	fil, err := os.Open(stig)
	if err != nil {
		return Svar{}, err
	}
	defer fil.Close()

	var traff []aasenOrd
	naerved := map[string]bool{}
	laag := strings.ToLower(ord)

	les := bufio.NewScanner(fil)
	les.Buffer(make([]byte, 0, 64*1024), 4*1024*1024) // sume tydingar er lange
	for les.Scan() {
		if ctx.Err() != nil {
			return Svar{}, ctx.Err()
		}
		lina := les.Bytes()
		// Rask sikting fyrst: rør berre JSON-tolkaren for linor som i det
		// heile teke nemna ordet. 43 000 artiklar gjeng daa unna paa ein blunk.
		if !inneheldJamnt(lina, laag) {
			continue
		}
		var a aasenOrd
		if err := json.Unmarshal(lina, &a); err != nil {
			continue
		}
		if jamnt(a.Ord, ord) {
			traff = append(traff, a)
			continue
		}
		for _, v := range a.Variantar {
			if jamnt(v, ord) {
				traff = append(traff, a)
				break
			}
		}
		if strings.HasPrefix(strings.ToLower(a.Ord), laag) {
			naerved[a.Ord] = true
		}
	}
	if err := les.Err(); err != nil {
		return Svar{}, err
	}

	if len(traff) == 0 {
		return Svar{Merknad: aasenFramlegg(naerved)}, nil
	}

	sort.SliceStable(traff, func(i, j int) bool { return traff[i].Homograf < traff[j].Homograf })

	var svar Svar
	for _, a := range traff {
		svar.Bolkar = append(svar.Bolkar, aasenBolk(a))
		if a.Etymon != nil && a.Etymon.Ord != "" {
			svar.Norroentformer = append(svar.Norroentformer, a.Etymon.Ord)
		}
		if p := aasenUppslag(a); p != nil {
			svar.Uppslag = append(svar.Uppslag, *p)
		}
	}
	return svar, nil
}

// inneheldJamnt er ei billeg, sikta samanlikning som ikkje bryr seg um
// bokstavstorleik for reine ASCII-teikn. Ho er berre eit filter — det ekte
// uppslaget skjer paa dei tolka felti etterpaa.
func inneheldJamnt(lina []byte, laag string) bool {
	if laag == "" {
		return false
	}
	n, m := len(lina), len(laag)
	if m > n {
		return false
	}
	fyrste := laag[0]
	stor := fyrste
	if fyrste >= 'a' && fyrste <= 'z' {
		stor = fyrste - 32
	}
	for i := 0; i+m <= n; i++ {
		c := lina[i]
		if c != fyrste && c != stor {
			continue
		}
		lik := true
		for j := 1; j < m; j++ {
			b := lina[i+j]
			if b >= 'A' && b <= 'Z' {
				b += 32
			}
			if b != laag[j] {
				lik = false
				break
			}
		}
		if lik {
			return true
		}
	}
	return false
}

func aasenBolk(a aasenOrd) Bolk {
	yver := a.Ord
	if a.Homograf > 0 {
		yver = fmt.Sprintf("%s (%d)", yver, a.Homograf)
	}
	var merke []string
	if a.Slag != "" && a.Slag != "ukjend" {
		merke = append(merke, a.Slag)
	}
	if a.Kjonn != "" {
		merke = append(merke, a.Kjonn)
	}
	if a.Boying != "" {
		merke = append(merke, a.Boying)
	}
	if len(merke) > 0 {
		yver += "  " + dim(strings.Join(merke, ", "))
	}

	b := Bolk{Yverskrift: yver}
	if len(a.Variantar) > 0 {
		b.Linor = append(b.Linor, dim("ogso:        ")+listaAv(a.Variantar))
	}
	if len(a.Hovudformer) > 0 {
		b.Linor = append(b.Linor, dim("hovudformer: ")+listaAv(a.Hovudformer))
	}
	if a.Uttale != "" {
		b.Linor = append(b.Linor, dim("uttala:      ")+a.Uttale)
	}
	if a.Etymon != nil && a.Etymon.Ord != "" {
		e := a.Etymon.Ord
		if len(a.Etymon.Hovudformer) > 0 {
			e += " (" + listaAv(a.Etymon.Hovudformer) + ")"
		}
		b.Linor = append(b.Linor, dim("norrønt:     ")+e)
	}
	if len(a.Maalfore) > 0 {
		b.Linor = append(b.Linor, dim("maalføre:    ")+listaAv(a.Maalfore))
	}
	if a.VisTil != "" {
		b.Linor = append(b.Linor, dim("sjaa:        ")+a.VisTil)
	}
	tydingar := aasenTydingar(a.Tyding)
	if len(tydingar) == 1 {
		b.Linor = append(b.Linor, avkort(tydingar[0], 400))
	}
	for i, ty := range tydingar {
		if len(tydingar) < 2 {
			break
		}
		b.Linor = append(b.Linor, fmt.Sprintf("%d. %s", i+1, avkort(ty, 300)))
	}
	return b
}

// aasenFramlegg byggjer ei hjelpelina med ord som byrja likt, naar sjølve
// uppslaget kom tomt att.
func aasenFramlegg(naerved map[string]bool) string {
	if len(naerved) == 0 {
		return "ikkje funne"
	}
	var v []string
	for o := range naerved {
		v = append(v, o)
	}
	sort.Strings(v)
	if len(v) > 12 {
		v = v[:12]
	}
	return "ikkje funne — byrja likt: " + listaAv(v)
}

// ---- samanlikningsformer ----

// aasenUppslag byggjer Aasen si kolonne i matrisa: kjøn, upphav og tyding
// for kvart ord, og bøygningsformer der han gjev deim.
//
// Formerne kunna berre takast frå dei sterke verbi. 212 av deim hava
// alle nett tri hovudformer, og alle tri er heile ord: «aka -> ek, ok,
// eket», altso presens, preteritum og supinum, som i Norsk Grammatik § 207.
// Dei veike verbi hava endingar i staden — «aabryda -> er, de» — og ei
// ending i ei formkolonne er ei lygn. Namnord gjev han ingi bøygning for
// i det heile; kjønnet stend i staden.
func aasenUppslag(a aasenOrd) *Uppslag {
	klassa := lesKlassa(a.Slag)
	if klassa == klasseUkjend {
		return nil
	}

	u := nyttUppslag("Aasen", "Norsk Ordbog 1873", strings.ToLower(a.Ord), klassa, rangAasen)
	u.Homograf = a.Homograf
	u.Kjoen = a.Kjonn
	u.Uttale = a.Uttale
	if a.Etymon != nil && a.Etymon.Ord != "" {
		u.leggUpphav("norrønt " + a.Etymon.Ord)
	}
	for _, ty := range aasenTydingar(a.Tyding) {
		u.leggTyding(ty)
	}

	if klassa == klasseGjerningord && a.Boying == "sterkt" && len(a.Hovudformer) == 3 {
		heile := true
		for _, f := range a.Hovudformer {
			if strings.ContainsAny(f, " :,") || len([]rune(f)) < 2 {
				heile = false
			}
		}
		if heile {
			u.legg(infinitiv, strings.ToLower(a.Ord))
			u.legg(presens, a.Hovudformer[0])
			u.legg(preteritum, a.Hovudformer[1])
			u.legg(perfPart, a.Hovudformer[2])
		}
	}
	if u.tomt() {
		return nil
	}
	return u
}

// ---- tydingarne ----

// tydingsnummer finn kandidatane til eit tydingsnummer: eitt eller tvo
// siffer fylgde av ei sluttparentes. Regelen um at det ikkje kann standa
// eit siffer eller ein bokstav rett fyre er naudsynt — utan honom vert
// «(Rietz 216)» lesen som tyding 6.
var tydingsnummer = regexp.MustCompile(`(^|[^\p{L}\p{N}])(\d{1,2})\)\s`)

// homografMerkeFyre er merket Aasen set fyrst i artikkelen naar ordet hev
// fleire uppslag: «1, nedbøiet …». Nummeret stend alt i homograf-feltet.
var homografMerkeFyre = regexp.MustCompile(`^\d{1,2},\s+`)

// aasenTydingar deler tydingsfeltet i dei einskilde tydingarne.
//
// Aasen skriv deim i eitt: «1) Huus, Bygning til Opholdssted … 2) Værelse
// … 3) Huusholdning». Skal dei stillast attmed dei svenske og danske
// tydingarne i matrisa, lyt dei skiljast fyrst — elles fyller heile
// artikkelen den fyrste rada og dei hine stend tome.
//
// Berre ei rekkja som byrjar paa 1 og aukar med eitt vert godteki. Finst
// det ikkje ei slik rekkja, er heile teksti éi tyding.
func aasenTydingar(tyding string) []string {
	t := strings.TrimSpace(homografMerkeFyre.ReplaceAllString(strings.TrimSpace(tyding), ""))
	if t == "" {
		return nil
	}

	// Plukk ut dei kandidatane som verkeleg dannar 1, 2, 3 …
	// Me lyt hava tvo grenser for kvart nummer: der merket byrjar (der den
	// fyrre tydingi sluttar) og der det sluttar (der teksti byrjar).
	// Blandar ein deim, fær fyrste tydingi «1)» fremst og «2)» bakerst.
	var merke, tekst []int
	venta := 1
	for _, m := range tydingsnummer.FindAllStringSubmatchIndex(t, -1) {
		n, err := strconv.Atoi(t[m[4]:m[5]])
		if err != nil || n != venta {
			continue
		}
		merke = append(merke, m[0]) // fyrste teiknet i merket
		tekst = append(tekst, m[1]) // fyrste teiknet etter merket
		venta++
	}
	if len(merke) < 2 {
		return []string{t}
	}

	// Teksti fyre fyrste nummeret er ei innleiding som høyrer til alle;
	// ho vert hengd paa den fyrste tydingi.
	innleiing := strings.TrimSpace(t[:merke[0]])

	var ut []string
	for i := range tekst {
		slutt := len(t)
		if i+1 < len(merke) {
			slutt = merke[i+1]
		}
		// «1) … – 2) …»: the dash belongs to neither.
		bit := strings.TrimRight(strings.TrimSpace(t[tekst[i]:slutt]), " –")
		if i == 0 && innleiing != "" {
			bit = innleiing + " " + bit
		}
		if bit != "" {
			ut = append(ut, bit)
		}
	}
	return ut
}
