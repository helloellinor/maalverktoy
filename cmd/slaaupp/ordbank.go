package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// ordbankStader er der fullformlista plar liggja, den fyrste som finst,
// vinn: vakt si mappa, og der oslo-bergen-tagger legg henne.
var ordbankStader = []string{
	"~/vakt/data/fullform_nn.txt.xz",
	"~/.local/share/oslo-bergen-tagger/mtag/data/fullform_nn.txt.xz",
}

// ordbankVald er stigen fraa -ordbank; tom naar flagget ikkje er sett.
var ordbankVald string

// ordbankStig gjev stigen til fullformlista: -ordbank, so
// SLAAUPP_ORDBANK, so dei vanlege stadene. Hev brukaren peikt ut ei fil
// sjølv, skal han faa vita at ho ikkje finst, og ikkje faa eit svar or
// ei onnor fil; daa er vald sann.
func ordbankStig() (stig string, vald bool, err error) {
	for _, v := range []struct{ namn, stig string }{
		{"-ordbank", ordbankVald},
		{"SLAAUPP_ORDBANK", os.Getenv("SLAAUPP_ORDBANK")},
	} {
		if v.stig == "" {
			continue
		}
		s := heimStig(v.stig)
		if _, err := os.Stat(s); err != nil {
			return "", true, fmt.Errorf(
				"%s peikar paa %s, som ikkje finst", v.namn, s)
		}
		return s, true, nil
	}
	for _, s := range ordbankStader {
		if s = heimStig(s); finstFil(s) {
			return s, false, nil
		}
	}
	return "", false, feilVantar("fullformlista", ordbankStader[0],
		"legg henne der, eller peik paa henne med -ordbank")
}

// ordbankMelding segjer kva fil ordbanken les, til loggen naar tenaren
// startar: ei kjelda som tegjer, er elles vond aa leggja merke til.
func ordbankMelding() string {
	stig, vald, err := ordbankStig()
	if err == nil {
		return stig
	}
	if mappa, feil := bufferMappa(); feil == nil && !vald {
		if ut := filepath.Join(mappa, ordbankBuffer); finstFil(ut) {
			return err.Error() + "; les den upppakka " + ut
		}
	}
	return err.Error()
}

func finstFil(stig string) bool {
	_, err := os.Stat(stig)
	return err == nil
}

// ordbankBuffer er namnet paa den upppakka, UTF-8-umsette utgaava me
// leggja i buffermappa. Fila er kring 73 MB; ho vert skrivi ein gong og
// lesi rett fram sidan.
const ordbankBuffer = "fullform_nn.txt"

// ordbankMaksLinor set eit tak paa kor mange bøygningslinor eitt uppslag
// skal skriva ut. Sume paradigme er store, og skjermen er liten.
const ordbankMaksLinor = 48

// rad er ei lina or fullformlista.
type rad struct {
	lemmaID string
	lemma   string
	form    string
	tagg    string
	formNr  int
}

// sokOrdbank slær ordet upp i Norsk ordbank og skriv ut heile paradigmet
// til dei lemmai som anten heita som ordet eller hava det som ei form.
//
// Merk: ordbanken kodar statsnynorsk. Han er formsamling og kandidatrom —
// Aasen er domar. Difor stend han under Aasen i utskrifti.
func sokOrdbank(ctx context.Context, ord string) (Svar, error) {
	stig, err := ordbankKlar(ctx)
	if err != nil {
		return Svar{}, err
	}

	// Med indeks er uppslaget tvo binærsøk; utan er det tvo gjenomgangar
	// gjenom 74 MB. Vegen utan indeks stend att av di han alltid virkar:
	// er indeksen ikkje bygd endaa, eller kunde han ikkje skrivast, skal
	// verktøyet svara like fullt — berre seinare.
	samla := map[string][]rad{}
	brukt := false
	if former, lemma, ja := ordbankIndeksKlar(ctx, stig); ja {
		if rader, ok := ordbankViaIndeks(ctx, stig, former, lemma, ord); ok {
			for _, r := range rader {
				samla[r.lemmaID] = append(samla[r.lemmaID], r)
			}
			brukt = true
		}
	}
	if !brukt {
		// Fyrste gjenomgangen: finn kva lemma-id-ar ordet rører ved.
		idar := map[string]bool{}
		err = ordbankLes(ctx, stig, func(r rad) {
			if jamnt(r.lemma, ord) || jamnt(r.form, ord) {
				idar[r.lemmaID] = true
			}
		})
		if err != nil {
			return Svar{}, err
		}
		// Andre gjenomgangen: hent heile paradigmet til kvar av deim.
		err = ordbankLes(ctx, stig, func(r rad) {
			if idar[r.lemmaID] {
				samla[r.lemmaID] = append(samla[r.lemmaID], r)
			}
		})
		if err != nil {
			return Svar{}, err
		}
	}
	if len(samla) == 0 {
		return Svar{Merknad: "ikkje funne"}, nil
	}

	var idListe []string
	for id := range samla {
		idListe = append(idListe, id)
	}
	sort.Slice(idListe, func(i, j int) bool {
		a, _ := strconv.Atoi(idListe[i])
		b, _ := strconv.Atoi(idListe[j])
		if a != b {
			return a < b
		}
		return idListe[i] < idListe[j]
	})

	var svar Svar
	for nr, id := range idListe {
		svar.Bolkar = append(svar.Bolkar, ordbankBolk(id, samla[id]))
		// Grunnformi er det ordbanken kann laana dei hine kjeldorne: er
		// «boki» slegi upp, er det «bok» Aasen lyt spyrjast um.
		svar.Grunnformer = append(svar.Grunnformer, samla[id][0].lemma)
		for _, p := range ordbankUppslag(samla[id]) {
			if len(idListe) > 1 {
				p.Homograf = nr + 1
			}
			svar.Uppslag = append(svar.Uppslag, *p)
		}
	}
	return svar, nil
}

// ordbankLes gjeng gjenom den upppakka lista og kallar `paa` for kvar rad.
func ordbankLes(ctx context.Context, stig string, paa func(rad)) error {
	fil, err := os.Open(stig)
	if err != nil {
		return err
	}
	defer fil.Close()

	les := bufio.NewScanner(bufio.NewReaderSize(fil, 1<<20))
	les.Buffer(make([]byte, 0, 64*1024), 1<<20)
	teljar := 0
	for les.Scan() {
		// Sjaa etter avbrot no og daa, ikkje for kvar av ein million linor.
		if teljar++; teljar%50000 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		felt := strings.Split(les.Text(), "\t")
		if len(felt) < 6 {
			continue // hovudet i fila, og tome linor
		}
		nr, _ := strconv.Atoi(strings.TrimSpace(felt[5]))
		paa(rad{
			lemmaID: strings.TrimSpace(felt[0]),
			lemma:   felt[1],
			form:    felt[2],
			tagg:    felt[3],
			formNr:  nr,
		})
	}
	return les.Err()
}

// ordbankBolk skriv eitt paradigme ut. Trekk som alle formerne deler
// (t.d. «subst nøyt appell») vert løfta upp i yverskrifti, so linorne under
// berre visa det som skil deim.
func ordbankBolk(id string, radar []rad) Bolk {
	type nykel struct{ form, trekk string }
	normer := map[nykel]map[string]bool{}
	nr := map[nykel]int{}
	var orden []nykel
	var alleTrekk [][]string

	for _, r := range radar {
		bitar := reinsTrekk(strings.Fields(r.tagg))
		norm := ""
		if n := len(bitar); n > 0 && (bitar[n-1] == "normert" || bitar[n-1] == "unormert") {
			norm, bitar = bitar[n-1], bitar[:n-1]
		}
		k := nykel{r.form, strings.Join(bitar, " ")}
		if normer[k] == nil {
			normer[k] = map[string]bool{}
			nr[k] = r.formNr
			orden = append(orden, k)
			alleTrekk = append(alleTrekk, bitar)
		}
		if norm != "" {
			normer[k][norm] = true
		}
	}

	felles := sams(alleTrekk)
	yver := radar[0].lemma
	if len(felles) > 0 {
		yver += "  " + dim(strings.Join(felles, " "))
	}
	yver += "  " + dim("#"+id)

	sort.SliceStable(orden, func(i, j int) bool {
		if nr[orden[i]] != nr[orden[j]] {
			return nr[orden[i]] < nr[orden[j]]
		}
		return orden[i].form < orden[j].form
	})

	b := Bolk{Yverskrift: yver}
	for i, k := range orden {
		if i >= ordbankMaksLinor {
			b.Linor = append(b.Linor, dim("… og "+talPaa(len(orden)-i, "form", "former")+" til"))
			break
		}
		att := strings.Fields(k.trekk)
		if len(att) >= len(felles) {
			att = att[len(felles):]
		}
		lina := fmt.Sprintf("%-22s %s", k.form, dim(strings.Join(att, " ")))
		if normer[k]["unormert"] && !normer[k]["normert"] {
			lina += "  " + dim("‹utanum 2012-normi›")
		}
		b.Linor = append(b.Linor, strings.TrimRight(lina, " "))
	}
	return b
}

// reinsTrekk kastar ut setningsmynstri ordbanken heng paa verbi —
// `<intrans1>`, `<trans11/av>`, `<part1/inn>` og liknande. Dei segja kva
// slags utfylling verbet tek, ikkje kva form ordet stend i, og eit einaste
// verb kann draga med seg tjuge av deim. Trekk som `<perf-part>`, som
// verkeleg segjer noko um formi, vert verande: dei hava korkje tal eller
// skraastrek i seg.
func reinsTrekk(bitar []string) []string {
	ut := bitar[:0:0]
	for _, b := range bitar {
		if strings.HasPrefix(b, "<") && strings.ContainsAny(b, "0123456789/") {
			continue
		}
		ut = append(ut, b)
	}
	return ut
}

// sams gjev det lengste sams byrjingsstykket av alle trekklistorne.
func sams(alle [][]string) []string {
	if len(alle) == 0 {
		return nil
	}
	felles := alle[0]
	for _, v := range alle[1:] {
		i := 0
		for i < len(felles) && i < len(v) && felles[i] == v[i] {
			i++
		}
		felles = felles[:i]
	}
	return felles
}

// ordbankKlar syter for at den upppakka lista finst i buffermappa, og gjev
// stigen til henne attende. Pakkar ho ut fyrste gongen — det tek eit par
// sekund; sidan er uppslagi snøgge.
func ordbankKlar(ctx context.Context) (string, error) {
	mappa, err := bufferMappa()
	if err != nil {
		return "", err
	}
	ut := filepath.Join(mappa, ordbankBuffer)

	kjelde, vald, feil := ordbankStig()
	if vald && feil != nil {
		return "", feil
	}

	// Bruk bufferen um han finst og ikkje er eldre enn kjelda.
	if uInfo, err := os.Stat(ut); err == nil && uInfo.Size() > 0 {
		if feil != nil {
			return ut, nil
		}
		kInfo, err := os.Stat(kjelde)
		if err != nil || !kInfo.ModTime().After(uInfo.ModTime()) {
			return ut, nil
		}
	}
	if feil != nil {
		return "", feil
	}

	if err := pakkUt(ctx, kjelde, ut); err != nil {
		return "", err
	}
	return ut, nil
}

// pakkUt køyrer `xz -dc` yver kjelda og skriv resultatet um frå ISO-8859-1
// til UTF-8. Umsetjingi er beinveges: kvart byte er sitt eige kodepunkt.
func pakkUt(ctx context.Context, kjelde, ut string) error {
	if _, err := exec.LookPath("xz"); err != nil {
		return fmt.Errorf("treng «xz» for aa pakka ut ordbanken: %w", err)
	}
	cmd := exec.CommandContext(ctx, "xz", "-dc", kjelde)
	roer, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return err
	}

	mellombels := ut + ".nybygd"
	fil, err := os.Create(mellombels)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}

	skriv := bufio.NewWriterSize(fil, 1<<20)
	les := bufio.NewReaderSize(roer, 1<<20)
	feil := latin1TilUTF8(les, skriv)
	if feil == nil {
		feil = skriv.Flush()
	}
	lukk := fil.Close()
	vent := cmd.Wait()

	if feil == nil {
		feil = lukk
	}
	if feil == nil {
		feil = vent
	}
	if feil != nil {
		os.Remove(mellombels)
		return fmt.Errorf("pakka ut ordbanken: %w", feil)
	}
	return os.Rename(mellombels, ut)
}

func latin1TilUTF8(inn *bufio.Reader, ut *bufio.Writer) error {
	bunke := make([]byte, 64*1024)
	for {
		n, err := inn.Read(bunke)
		for _, b := range bunke[:n] {
			if b < 0x80 {
				if e := ut.WriteByte(b); e != nil {
					return e
				}
				continue
			}
			if _, e := ut.WriteRune(rune(b)); e != nil {
				return e
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// ---- samanlikningsformer ----

// ordbankKlassa les ordklassa or det fyrste ordmerket.
func ordbankKlassa(tagg string) ordklassa {
	bitar := strings.Fields(tagg)
	if len(bitar) == 0 {
		return klasseUkjend
	}
	return lesKlassa(bitar[0])
}

// ordbankSlot omset ordbanken sine merke til ein slot. Merki er ei mengd,
// ikkje ei rekkja, so me sjaa etter kva som er til stades.
func ordbankSlot(klassa ordklassa, tagg string) slot {
	har := map[string]bool{}
	for _, b := range strings.Fields(tagg) {
		har[b] = true
	}
	switch klassa {
	case klasseNamnord:
		switch {
		case har["eint"] && har["ub"]:
			return eintUb
		case har["eint"] && har["bu"]:
			return eintBu
		case har["fl"] && har["ub"]:
			return fleirUb
		case har["fl"] && har["bu"]:
			return fleirBu
		}
	case klasseGjerningord:
		// Passiv og partisipp-adjektiv høyra ikkje heime i grunntabellen.
		if har["pass"] || har["adj"] {
			return slotUkjend
		}
		switch {
		case har["inf"]:
			return infinitiv
		case har["pres"]:
			return presens
		case har["pret"]:
			return preteritum
		case har["perf-part"]:
			return perfPart
		case har["imp"]:
			return imperativ
		}
	case klasseKjenneord:
		switch {
		case har["komp"]:
			return komparativ
		case har["sup"]:
			return superlativ
		case har["pos"]:
			return samsvar(klassa, har["fem"], har["nøyt"],
				har["bu"], har["fl"])
		}
	}
	return slotUkjend
}

// ordbankParadigme byggjer samanlikningsparadigmet for eitt lemma.
//
// Ordbanken kodar tvo ting i same fila: det som stend i 2012-normi, og
// det som stend utanfyre henne. Dei tvo er ikkje same maalet.
// «boki», «bøkerne», «husi» er ikkje sidebruk av statsnynorsk — dei er
// høgnorske former, og naar dei stod i den nynorske spalta, saag det ut
// som um Nynorskordboka førde deim. Ho gjer ikkje det.
//
// Difor tvo uppslag: dei normerte formerne til nynorsk, og dei som berre
// finst utanfyre normi til landsmaalet, der dei høyra heime. Ei
// sideform i den nynorske spalta skal koma fraa ordbøkene sjølve.
func ordbankUppslag(radar []rad) []*Uppslag {
	if len(radar) == 0 {
		return nil
	}
	klassa := ordbankKlassa(radar[0].tagg)
	if klassa == klasseUkjend {
		return nil
	}
	// Ei form er utanfyre normi berre naar ho er merkt «unormert» *og*
	// ikkje hev ein «normert» tvilling med same trekki. Ei rad aaleine
	// veit ikkje det; det lyt reknast yver heile paradigmet.
	type nykel struct{ form, trekk string }
	normer := map[nykel]map[string]bool{}
	for _, r := range radar {
		bitar := reinsTrekk(strings.Fields(r.tagg))
		norm := ""
		if n := len(bitar); n > 0 && (bitar[n-1] == "normert" || bitar[n-1] == "unormert") {
			norm, bitar = bitar[n-1], bitar[:n-1]
		}
		k := nykel{r.form, strings.Join(bitar, " ")}
		if normer[k] == nil {
			normer[k] = map[string]bool{}
		}
		if norm != "" {
			normer[k][norm] = true
		}
	}
	utanfyre := func(r rad) bool {
		bitar := reinsTrekk(strings.Fields(r.tagg))
		if n := len(bitar); n > 0 && (bitar[n-1] == "normert" || bitar[n-1] == "unormert") {
			bitar = bitar[:n-1]
		}
		m := normer[nykel{r.form, strings.Join(bitar, " ")}]
		return m["unormert"] && !m["normert"]
	}

	inne := nyttUppslag("nynorsk", "Norsk ordbank", radar[0].lemma, klassa, rangNynorsk)
	utanfor := nyttUppslag("Aasen", "Norsk ordbank", radar[0].lemma, klassa, rangAasen)
	for _, r := range radar {
		if utanfyre(r) {
			utanfor.legg(ordbankSlot(klassa, r.tagg), r.form)
			continue
		}
		inne.legg(ordbankSlot(klassa, r.tagg), r.form)
	}
	var ut []*Uppslag
	if len(inne.Former) > 0 {
		ut = append(ut, inne)
	}
	if len(utanfor.Former) > 0 {
		ut = append(ut, utanfor)
	}
	return ut
}

// ---- indeksen ----
//
// Ordbanken vart lesen tvo gonger frå ende til annan for kvart uppslag:
// fyrst for aa finna kva lemma-id-ar ordet rører ved, so for aa henta
// heile paradigmet til kvar av deim. Fila er 74 MB og 1 048 073 rader,
// og dei tvo gjenomgangarne kosta 759 ms — meir enn alle dei ni andre
// kjeldorne til saman. ISLEX slær upp paa 1 ms i ei fil som er tri
// gonger so stor, og skilnaden er ikkje filformatet: han er at ISLEX
// hev ein indeks.
//
// Tvo indeksar, av di raderne til eitt lemma ikkje ligg samla. 28 853 av
// dei 114 063 lemma-id-arne er delte i tvo eller fleire bolkar i fila,
// so ein «id → fraa her og so mange bytes» duger ikkje.
//
//	.former.idx   ord \t id,id,…      kva lemma ordet rører ved
//	.lemma.idx    id  \t off,off,…    kvar raderne til lemmaet stend
//
// Baae er sorterte tekstfilor som vert binærsøkte paa disken, som
// ISLEX-indeksen. Daa slepp me aa lasta noko som helst inn i minnet
// naar verktøyet startar — og det er heile poenget for eit verktøy som
// vert kalla ein gong per ord.
const (
	ordbankFormIdx  = "fullform_nn.txt.former.idx"
	ordbankLemmaIdx = "fullform_nn.txt.lemma.idx"
)

// ordbankIdxNykel gjev nykelen i ei indekslina: alt fyre fyrste tab-en.
func ordbankIdxNykel(lina string) string {
	n, _, _ := strings.Cut(lina, "\t")
	return n
}

// idxSlaaUpp binærsøkjer ei sortert indeksfil og gjev verdet, altso alt
// etter fyrste tab-en. Tomt naar nykelen ikkje stend der.
//
// Binærsøket landar midt i ei lina like ofte som paa ein linestart, so
// kvart steg lyt retta seg fram til næste heile lina fyrst. Naar
// vindauga er stengt, les me framover derifraa: nykelen stend anten paa
// fyrste lina me ser, eller ikkje i det heile.
func idxSlaaUpp(stig, nykel string) (string, error) {
	f, err := os.Open(stig)
	if err != nil {
		return "", err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", err
	}

	laag, hog := int64(0), fi.Size()
	for laag < hog {
		midt := (laag + hog) / 2
		start, lina, err := linaVed(f, midt)
		if err != nil {
			return "", err
		}
		if lina == "" {
			hog = midt
			continue
		}
		if ordbankIdxNykel(lina) < nykel {
			// +1 for linjeskiftet: linaVed strippar det av, so utan
			// honom landar laag *paa* skiftet, og næste probe les same
			// lina um att. Vindauga sluttar aa krympa, og søket stend.
			laag = start + int64(len(lina)) + 1
			continue
		}
		if start <= laag || start >= hog {
			break
		}
		hog = start
	}

	if _, err := f.Seek(laag, io.SeekStart); err != nil {
		return "", err
	}
	les := bufio.NewScanner(bufio.NewReaderSize(f, 1<<16))
	les.Buffer(make([]byte, 0, 64*1024), 1<<22)
	for les.Scan() {
		n, verd, _ := strings.Cut(les.Text(), "\t")
		if n == nykel {
			return verd, nil
		}
		if n > nykel {
			return "", nil
		}
	}
	return "", les.Err()
}

// ordbankIndeksKlar byggjer dei tvo indeksane um dei vantar eller er
// eldre enn fila dei skildra. Han gjev stigane, og ein falsk bool naar
// indeksen ikkje kunde lagast — daa fell uppslaget attende paa aa lesa
// heile fila, som fyrr.
func ordbankIndeksKlar(ctx context.Context, data string) (string, string, bool) {
	mapp := filepath.Dir(data)
	former := filepath.Join(mapp, ordbankFormIdx)
	lemma := filepath.Join(mapp, ordbankLemmaIdx)

	fersk := func(stig string) bool {
		i, err := os.Stat(stig)
		if err != nil {
			return false
		}
		d, err := os.Stat(data)
		return err == nil && i.ModTime().After(d.ModTime())
	}
	if fersk(former) && fersk(lemma) {
		return former, lemma, true
	}
	if err := ordbankByggIndeks(ctx, data, former, lemma); err != nil {
		return "", "", false
	}
	return former, lemma, true
}

// ordbankByggIndeks les fila ein gong og skriv dei tvo indeksane.
//
// Det er den einaste gongen fila vert lesi heilt gjenom. Etterpaa er
// kvart uppslag tvo binærsøk og eit knippe seek.
func ordbankByggIndeks(ctx context.Context, data, former, lemma string) error {
	fil, err := os.Open(data)
	if err != nil {
		return err
	}
	defer fil.Close()

	// Ordet peikar paa lemma-id-ar; lemma-id-en peikar paa raderne sine.
	// Baade lemmaet og forma skal finna fram til lemmaet, av di uppslaget
	// spyr etter baae — «boki» skal gjeva paradigmet til «bok».
	tilID := map[string]map[uint32]bool{}
	tilRad := map[uint32][]int64{}

	les := bufio.NewReader(fil)
	var stad int64
	teljar := 0
	for {
		lina, err := les.ReadString('\n')
		if lina != "" {
			start := stad
			stad += int64(len(lina))
			if teljar++; teljar%50000 == 0 && ctx.Err() != nil {
				return ctx.Err()
			}
			felt := strings.Split(strings.TrimRight(lina, "\r\n"), "\t")
			if len(felt) >= 6 {
				id64, feil := strconv.ParseUint(strings.TrimSpace(felt[0]), 10, 32)
				if feil == nil {
					id := uint32(id64)
					tilRad[id] = append(tilRad[id], start)
					for _, ord := range []string{felt[1], felt[2]} {
						ord = strings.ToLower(strings.TrimSpace(ord))
						if ord == "" {
							continue
						}
						if tilID[ord] == nil {
							tilID[ord] = map[uint32]bool{}
						}
						tilID[ord][id] = true
					}
				}
			}
		}
		if err != nil {
			break
		}
	}

	if err := skrivIndeks(former, len(tilID), func(ut func(string, string)) {
		nyklar := make([]string, 0, len(tilID))
		for k := range tilID {
			nyklar = append(nyklar, k)
		}
		sort.Strings(nyklar)
		for _, k := range nyklar {
			idar := make([]uint32, 0, len(tilID[k]))
			for id := range tilID[k] {
				idar = append(idar, id)
			}
			sort.Slice(idar, func(i, j int) bool { return idar[i] < idar[j] })
			bitar := make([]string, len(idar))
			for i, id := range idar {
				bitar[i] = strconv.FormatUint(uint64(id), 10)
			}
			ut(k, strings.Join(bitar, ","))
		}
	}); err != nil {
		return err
	}

	// Lemma-indeksen vert sortert som *tekst* og ikkje som tal, av di det
	// er tekst binærsøket samanliknar. Uppslaget lyt bruka same nykelen.
	return skrivIndeks(lemma, len(tilRad), func(ut func(string, string)) {
		nyklar := make([]string, 0, len(tilRad))
		for id := range tilRad {
			nyklar = append(nyklar, strconv.FormatUint(uint64(id), 10))
		}
		sort.Strings(nyklar)
		for _, k := range nyklar {
			id64, _ := strconv.ParseUint(k, 10, 32)
			stader := tilRad[uint32(id64)]
			bitar := make([]string, len(stader))
			for i, s := range stader {
				bitar[i] = strconv.FormatInt(s, 10)
			}
			ut(k, strings.Join(bitar, ","))
		}
	})
}

// skrivIndeks skriv til ei sidefil og byter henne inn til slutt, so ein
// avbroten bygg ikkje let att ein halv indeks som ser fersk ut.
func skrivIndeks(stig string, _ int, fyll func(ut func(string, string))) error {
	sido := stig + ".ny"
	f, err := os.Create(sido)
	if err != nil {
		return err
	}
	skriv := bufio.NewWriterSize(f, 1<<20)
	fyll(func(nykel, verd string) {
		skriv.WriteString(nykel)
		skriv.WriteByte('\t')
		skriv.WriteString(verd)
		skriv.WriteByte('\n')
	})
	if err := skriv.Flush(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(sido, stig)
}

// ordbankViaIndeks hentar alle raderne som høyra til dei lemmai ordet
// rører ved. Andre verdien er falsk naar indeksen ikkje kunde nyttast.
func ordbankViaIndeks(ctx context.Context, data, former, lemma, ord string) ([]rad, bool) {
	idar, err := idxSlaaUpp(former, strings.ToLower(strings.TrimSpace(ord)))
	if err != nil {
		return nil, false
	}
	if idar == "" {
		return nil, true // indeksen svara: ordet finst ikkje
	}
	fil, err := os.Open(data)
	if err != nil {
		return nil, false
	}
	defer fil.Close()

	var ut []rad
	for _, id := range strings.Split(idar, ",") {
		if ctx.Err() != nil {
			return nil, false
		}
		stader, err := idxSlaaUpp(lemma, id)
		if err != nil || stader == "" {
			continue
		}
		for _, s := range strings.Split(stader, ",") {
			off, err := strconv.ParseInt(s, 10, 64)
			if err != nil {
				continue
			}
			if _, err := fil.Seek(off, io.SeekStart); err != nil {
				return nil, false
			}
			lina, err := bufio.NewReader(fil).ReadString('\n')
			if lina == "" && err != nil {
				continue
			}
			felt := strings.Split(strings.TrimRight(lina, "\r\n"), "\t")
			if len(felt) < 6 {
				continue
			}
			nr, _ := strconv.Atoi(strings.TrimSpace(felt[5]))
			ut = append(ut, rad{
				lemmaID: strings.TrimSpace(felt[0]),
				lemma:   felt[1],
				form:    felt[2],
				tagg:    felt[3],
				formNr:  nr,
			})
		}
	}
	return ut, true
}
