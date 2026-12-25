package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var danskKlient = nettklient()

// Dei danske listorne kjem frå Det Danske Sprog- og Litteraturselskab, som
// gjev deim ut under «DSL Åben Licens». Dei hev uppslagsordi, alle
// bøygde former, ordklassa og artikkel-nummeret. Med det siste hentar me
// sjølve artikkelen (ordnet.go).
const (
	ddoURL = "https://korpus.dsl.dk/download/ddo-fullform.zip"
	odsURL = "https://korpus.dsl.dk/download/ods-lemma.zip"

	ddoBuffer = "ddo-fullform.csv"
	odsBuffer = "ods-lemma.csv"

	// Lenkjor til artiklarne, til å klikka på.
	ddoLenkje = "https://ordnet.dk/ddo/ordbog?entry_id="
	odsLenkje = "https://ordnet.dk/ods/opslag?id="
)

// tellHomografar segjer kor mange artiklar DDO hev for eit lemma. Er det
// meir enn ein, kann ei tyding utan homografnummer ikkje festast.
func tellHomografar(ddo []danskArtikkel, lemma string) int {
	n := 0
	for _, a := range ddo {
		if jamnt(a.lemma, lemma) {
			n++
		}
	}
	return n
}

// danskMaksBolkar avgrensar kor mange artiklar me visa. Sume former høyra
// til mange lemma paa ein gong.
const danskMaksBolkar = 6

// danskArtikkel er ei rad or ei av dei tvo listorne.
type danskArtikkel struct {
	lemma     string
	homograf  string
	ordklasse string
	id        string
	former    []string // berre DDO; ODS-lista hev inkje bøygningi
}

// sokDansk slær ordet upp i Den Danske Ordbog og i Ordbog over det danske
// Sprog. ODS er den historiske — det er det maalet Aasen sjølv skreiv
// tydingarne sine paa, so han er ofte den beste jamføringi.
// ---- DDO-sidor lagra frå ein ekte lesar ----
//
// Etymologien hjaa Den Danske Ordbog stend berre paa ordnet.dk, og
// ordnet.dk ligg attum ei bot-sperra som svarar 202 med ei
// JS-utfordring til alt som ikkje er ein nettlesar. Dei opne datasetti
// frå DSL hev han ikkje: der er det fullformer, lemma og synonym, og
// ingen ting um upphavet.
//
// Men dette verktøyet er ein lesar. Sida kann lastast i den nettlesaren
// som alt er logga inn og alt hev løyst utfordringi, og lagrast her. Ligg
// ho i mappa, les me henne; ligg ho ikkje der, gjeng resten sin gang.
//
//	~/.cache/slaaupp/ddo/<ord>.html
const ddoSidemappe = "ddo"

var (
	ddoOpprinn = regexp.MustCompile(`(?is)Oprindelse(.{0,1000})`)
	ddoStopp   = []string{"Betydninger", "Betydning og brug", "Faste udtryk",
		"Ordforbindelser", "Se også", "Synonymer", "Bøjning", "Udtale"}
)

// ddoUpphav les «Oprindelse» or ei lagra ordnet.dk-sida.
func ddoUpphav(ord string) string {
	stig, err := bufferFil(ddoSidemappe, ord)
	if err != nil {
		return ""
	}
	raatt, err := osLes(stig)
	if err != nil || len(raatt) == 0 {
		return ""
	}
	m := ddoOpprinn.FindStringSubmatch(string(raatt))
	if m == nil {
		return ""
	}
	tekst := reinsHTML(m[1])
	for _, stopp := range ddoStopp {
		if i := strings.Index(tekst, stopp); i > 0 {
			tekst = tekst[:i]
		}
	}
	tekst = strings.TrimSpace(strings.Trim(strings.TrimSpace(tekst), "·|—–-"))
	if len([]rune(tekst)) < 4 {
		return ""
	}
	return avkort(tekst, 240)
}

// ddoLenkje2 er adressa til søket, til aa opna i lesaren.
func ddoLenkje2(ord string) string {
	return "https://ordnet.dk/ddo/ordbog?query=" + url.QueryEscape(ord)
}

func sokDansk(ctx context.Context, ord string) (Svar, error) {
	ddoStig, err := danskKlar(ctx, ddoURL, ddoBuffer)
	if err != nil {
		return Svar{}, err
	}
	odsStig, err := danskKlar(ctx, odsURL, odsBuffer)
	if err != nil {
		return Svar{}, err
	}

	ddo, err := ddoSok(ddoStig, ord)
	if err != nil {
		return Svar{}, err
	}
	ods, err := odsArticles(odsStig, ord, ddo)
	if err != nil {
		return Svar{}, err
	}

	var svar Svar
	var refs []article
	for _, a := range ddo[:min(len(ddo), danskMaksBolkar)] {
		refs = append(refs, article{bookDDO, a.id})
	}
	for _, a := range ods[:min(len(ods), danskMaksBolkar)] {
		refs = append(refs, article{bookODS, a.id})
	}
	senses, late := readArticles(ctx, refs)
	svar.Sein = late

	// DanNet hev tydingar for dei ordi artikkelen ikkje er komen til.
	var tydingar []dannetTyding
	var dannetFeil error
	if !slices.ContainsFunc(ddo, func(a danskArtikkel) bool {
		return len(senses[article{bookDDO, a.id}]) > 0
	}) {
		pending := slices.ContainsFunc(refs, func(a article) bool {
			_, known := senses[a]
			return a.book == bookDDO && !known
		})
		tydingar, dannetFeil = sokDanNet(ctx, ord, pending)
	}

	for i, a := range ddo {
		if i >= danskMaksBolkar {
			svar.Bolkar = append(svar.Bolkar, Bolk{
				Yverskrift: dim("… og " + talPaa(len(ddo)-i, "artikkel", "artiklar") + " til i DDO"),
			})
			break
		}
		svar.Bolkar = append(svar.Bolkar, danskBolk(nameDDO, a,
			ddoLenkje, senses[article{bookDDO, a.id}]))
		svar.Grunnformer = append(svar.Grunnformer, a.lemma)
	}
	for i, t := range tydingar {
		if i >= dannetMaksBolkar {
			svar.Bolkar = append(svar.Bolkar, Bolk{
				Yverskrift: dim("… og " + talPaa(len(tydingar)-i, "tyding", "tydingar") + " til i DanNet"),
			})
			break
		}
		svar.Bolkar = append(svar.Bolkar, dannetBolk(i+1, t))
	}
	if dannetFeil != nil {
		svar.Bolkar = append(svar.Bolkar, Bolk{
			Yverskrift: dim("DanNet svara ikkje"),
			Linor:      []string{dannetFeil.Error()},
		})
	}
	for i, a := range ods {
		if i >= danskMaksBolkar {
			break
		}
		svar.Bolkar = append(svar.Bolkar, danskBolk(nameODS, a,
			odsLenkje, senses[article{bookODS, a.id}]))
		if l := newDanish(a.lemma); !finst(svar.Grunnformer, l) {
			svar.Grunnformer = append(svar.Grunnformer, l)
		}
	}

	// Til tabellen treng me bøygningsmerke, og dei hev DDO-fullformlista
	// ikkje. Flexikon hev deim — me slaa upp der paa dei lemmai DDO alt
	// hev løyst for oss.
	var lemma []string
	for _, a := range ddo {
		lemma = append(lemma, a.lemma)
	}
	if len(lemma) == 0 {
		lemma = append(lemma, ord)
	}
	if para, err := flexikonUppslag(ctx, lemma); err == nil {
		para = slices.DeleteFunc(para, func(u Uppslag) bool {
			return u.Klassa == klasseNamnord && onlyPronoun(ddo, u.Lemma)
		})
		// Legg tydingarne frå DanNet og artikkellenkja frå DDO inn i den
		// same danske kolonna som formerne.
		// DanNet kjenner ingen homograf. Difor kann me ikkje vita um
		// «lille, trekantet frugt» høyrer til bog1 eller bog2, og daa
		// skal me korkje gjeta eller skriva henne under baade. Ho gjeng
		// paa den fyrste artikkelen i ordklassa, merkt uankra, og
		// sida segjer frå.
		brukt := map[ordklassa]bool{}
		for i := range para {
			for _, t := range tydingar {
				// DanNet-tydingi lyt høyra til same ordklassa som formerne.
				// Elles fær verbet «boge» namnordstydingi «del af Bibelen».
				if t.klassa != para[i].Klassa || brukt[t.klassa] {
					continue
				}
				ny := para[i].leggTydingMed(t.gloss, t.døme...)
				if ny != nil {
					ny.Kjelde = "DanNet"
					ny.Uankra = tellHomografar(ddo, para[i].Lemma) > 1
				}
			}
			brukt[para[i].Klassa] = true
			for _, a := range ddo {
				if jamnt(a.lemma, para[i].Lemma) && a.id != "" {
					para[i].Lenkja = ddoLenkje + a.id
					break
				}
			}
		}
		svar.Uppslag = append(svar.Uppslag, para...)
	} else if len(ddo)+len(ods) > 0 {
		svar.Bolkar = append(svar.Bolkar, Bolk{
			Yverskrift: dim("flexikon svara ikkje"),
			Linor:      []string{err.Error()},
		})
	}

	svar.Uppslag = withArticles(svar.Uppslag, nameDDO, bookDDO, ddo, senses)
	svar.Uppslag = withArticles(svar.Uppslag, nameODS, bookODS, ods, senses)

	// Upphavet hjaa DDO stend berre paa ordnet.dk, og ordnet.dk svarar
	// 401 til alt som ikkje er ein nettlesar. Me les difor sidor som er
	// lagra fraa ein ekte lesar — men er mappa tom, tagde verktøyet
	// heilt um det, og daa saag det ut som um dansk ikkje *hadde* noko
	// upphav. Eit tomrom skal segja frå at det er eit tomrom.
	if len(svar.Bolkar) > 0 && ddoUpphav(ord) == "" {
		svar.Bolkar = append(svar.Bolkar, Bolk{
			Yverskrift: dim("upphav: ikkje lagra"),
			Linor: []string{
				"ordnet.dk svarar 401 til alt som ikkje er ein nettlesar, so",
				"«Oprindelse» lyt lagrast fraa lesaren:",
				"  " + ddoLenkje2(ord),
				"  lagra sida som ~/.cache/slaaupp/" + ddoSidemappe + "/" + ord + ".html",
			},
		})
	}

	if len(svar.Bolkar) == 0 {
		svar.Merknad = "ikkje funne"
	}
	return svar, nil
}

// onlyPronoun segjer um alle artiklane DDO fann for lemma er pronomen.
// «min» er ei form av pronomenet «jeg», og ikkje av namnordet «et jeg».
func onlyPronoun(ddo []danskArtikkel, lemma string) bool {
	found := false
	for _, a := range ddo {
		if jamnt(a.lemma, lemma) {
			if danishClass(a.ordklasse) != klassePronomen {
				return false
			}
			found = true
		}
	}
	return found
}

// withArticles legg tydingane i artiklane inn i uppslagi. Tvo homografar i
// same ordklassa er eitt uppslag, og kvar tyding veit kva for ein ho er or.
func withArticles(all []Uppslag, name, book string, list []danskArtikkel,
	senses map[article][]sense) []Uppslag {
	for _, a := range list {
		found := senses[article{book, a.id}]
		if len(found) == 0 {
			continue
		}
		lemma, link := a.lemma, ddoLenkje
		if book == bookODS {
			lemma, link = newDanish(a.lemma), odsLenkje
		}
		class := danishClass(a.ordklasse)
		i := slices.IndexFunc(all, func(u Uppslag) bool {
			return u.Kjelde == name && jamnt(u.Lemma, lemma) &&
				u.Klassa == class
		})
		if i < 0 {
			i = len(all)
			all = append(all, *nyttUppslag("dansk", name, lemma, class,
				rangDansk))
		}
		if all[i].Lenkja == "" {
			all[i].Lenkja = link + a.id
		}
		n, _ := strconv.Atoi(a.homograf)
		for _, s := range found {
			all[i].leggHeilTyding(Tyding{Nr: s.nr, Tekst: s.text,
				Doeme: s.examples, Homograf: n, Kjelde: name})
		}
	}
	return all
}

// newDanish skriv eit uppslagsord fraa ODS som me skriv dansk no: smaa
// bokstavar, og «å» for «aa».
func newDanish(s string) string {
	return strings.ReplaceAll(strings.ToLower(s), "aa", "å")
}

// odsArticles finn ordet i ODS, beint fram eller gjenom grunnordi DDO hev
// for det. ODS skriv «gaa» og «Aar».
func odsArticles(path, word string, ddo []danskArtikkel) (
	ut []danskArtikkel, err error) {
	words := []string{word}
	for _, a := range ddo {
		words = append(words, a.lemma)
	}
	for _, w := range words {
		for _, w := range []string{w, strings.ReplaceAll(
			strings.ToLower(w), "å", "aa")} {
			found, err := odsSok(path, w)
			if err != nil {
				return nil, err
			}
			for _, a := range found {
				if !slices.ContainsFunc(ut, func(b danskArtikkel) bool {
					return a.id == b.id
				}) {
					ut = append(ut, a)
				}
			}
		}
	}
	return ut, nil
}

func danskBolk(bok string, a danskArtikkel, lenkje string,
	senses []sense) Bolk {
	yver := bok + "  " + a.lemma
	if a.homograf != "" {
		yver += homografMerkeStreng(a.homograf)
	}
	if a.ordklasse != "" {
		yver += "  " + dim(a.ordklasse)
	}
	b := Bolk{Yverskrift: yver}
	if len(a.former) > 0 {
		b.Linor = append(b.Linor, dim("former:  ")+listaAv(a.former))
	}
	if a.id != "" {
		b.Linor = append(b.Linor, dim("artikkel: ")+lenkje+a.id)
	}
	for i, s := range senses {
		b.Linor = append(b.Linor, fmt.Sprintf("%d. %s", i+1, s.text))
	}
	return b
}

func homografMerkeStreng(s string) string {
	hev := []rune("⁰¹²³⁴⁵⁶⁷⁸⁹")
	var ut []rune
	for _, r := range s {
		if r < '0' || r > '9' {
			return " (" + s + ")"
		}
		ut = append(ut, hev[r-'0'])
	}
	return string(ut)
}

// ddoTable er fullformlista. Ei rad er
//
//	fullform \t lemma \t homograf \t ordklasse \t artikkel-id
func ddoTable(stig string) (*table, error) {
	return tableOf(stig, tsvRows(5), 0, 1, 4)
}

// odsTable er lemmalista. Ei rad er
//
//	lemma \t homograf \t ordklasse \t id
func odsTable(stig string) (*table, error) {
	return tableOf(stig, tsvRows(4), 0)
}

// ddoSok leitar i fullformlista. Treffer ordet ei bøygd form, samlar me
// heile paradigmet til den artikkelen.
func ddoSok(stig, ord string) ([]danskArtikkel, error) {
	t, err := ddoTable(stig)
	if err != nil {
		return nil, err
	}
	var idar []string
	for _, i := range append(t.find(0, ord), t.find(1, ord)...) {
		idar = append(idar, t.row(i)[4])
	}
	slices.Sort(idar)
	var ut []danskArtikkel
	for _, id := range slices.Compact(idar) {
		var a danskArtikkel
		for _, i := range t.find(4, id) {
			f := t.row(i)
			if a.id == "" {
				a = danskArtikkel{lemma: f[1], homograf: f[2],
					ordklasse: f[3], id: f[4]}
			}
			if !slices.Contains(a.former, f[0]) {
				a.former = append(a.former, f[0])
			}
		}
		ut = append(ut, a)
	}
	return ut, nil
}

func odsSok(stig, ord string) ([]danskArtikkel, error) {
	t, err := odsTable(stig)
	if err != nil {
		return nil, err
	}
	var ut []danskArtikkel
	for _, i := range t.find(0, ord) {
		f := t.row(i)
		ut = append(ut, danskArtikkel{lemma: f[0], homograf: f[1],
			ordklasse: f[2], id: f[3]})
	}
	return ut, nil
}

// lesRadar gjeng gjenom ei tab-skild fil og kallar `paa` for kvar rad som
// hev minst so mange felt som venta.
func lesRadar(stig string, minst int, paa func([]string)) error {
	fil, err := os.Open(stig)
	if err != nil {
		return err
	}
	defer fil.Close()

	les := bufio.NewScanner(bufio.NewReaderSize(fil, 1<<20))
	les.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for les.Scan() {
		f := strings.Split(les.Text(), "\t")
		if len(f) < minst {
			continue
		}
		paa(f)
	}
	return les.Err()
}

// danskKlar hentar og pakkar ut ei av listorne fyrste gongen ho trengst,
// og gjev stigen til henne i buffermappa attende sidan.
func danskKlar(ctx context.Context, adresse, namn string) (string, error) {
	mappa, err := bufferMappa()
	if err != nil {
		return "", err
	}
	stig := filepath.Join(mappa, namn)
	if fi, err := os.Stat(stig); err == nil && fi.Size() > 0 {
		return stig, nil
	}

	// Listorne er lokale so snart dei ein gong er henta — som ordbanken.
	// Men fyrste gongen lyt me ut paa nettet, og daa skal brukaren faa vita
	// kvifor um han hev bede um -utan-nett.

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, adresse, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", nettNamn)

	resp, err := danskKlient.Do(req)
	if err != nil {
		return "", fmt.Errorf("henta %s: %w", namn, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("korpus.dsl.dk svara %s paa %s", resp.Status, namn)
	}

	raatt, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return "", err
	}
	pakke, err := zip.NewReader(bytes.NewReader(raatt), int64(len(raatt)))
	if err != nil {
		return "", fmt.Errorf("opna %s: %w", namn, err)
	}

	// Pakkorne hava éi csv-fil kvar.
	var inni *zip.File
	for _, f := range pakke.File {
		if strings.HasSuffix(strings.ToLower(f.Name), ".csv") {
			inni = f
			break
		}
	}
	if inni == nil {
		return "", fmt.Errorf("fann ingi csv-fil i %s", namn)
	}

	kjelde, err := inni.Open()
	if err != nil {
		return "", err
	}
	defer kjelde.Close()

	mellombels := stig + ".nybygd"
	ut, err := os.Create(mellombels)
	if err != nil {
		return "", err
	}
	_, kopiFeil := io.Copy(ut, kjelde)
	lukk := ut.Close()
	if kopiFeil == nil {
		kopiFeil = lukk
	}
	if kopiFeil != nil {
		os.Remove(mellombels)
		return "", kopiFeil
	}
	return stig, os.Rename(mellombels, stig)
}

// dannetBolk skriv ei DanNet-tyding: forklaringi, dei jamgode ordi og
// bruksdømi.
func dannetBolk(nr int, t dannetTyding) Bolk {
	yver := fmt.Sprintf("DanNet  tyding %d", nr)
	if t.ordklasse != "" {
		yver += "  " + dim(t.ordklasse)
	}
	b := Bolk{Yverskrift: yver}
	if t.gloss != "" {
		b.Linor = append(b.Linor, t.gloss)
	}
	if len(t.synonym) > 0 {
		b.Linor = append(b.Linor, dim("jamgodt: ")+listaAv(t.synonym))
	}
	for i, d := range t.døme {
		if i >= dannetMaksDøme {
			break
		}
		b.Linor = append(b.Linor, "  "+dim("· ")+avkort(d, 180))
	}
	return b
}
