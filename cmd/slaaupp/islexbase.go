package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"

	"aasen/internal/islex"
)

// ---- ISLEX-basen paa disk ----
//
// Fyrr las me ISLEX yver nettet, eitt uppslag um gongen. Fulltekstsøket
// der leitar gjenom 54 000 artiklar paa tenaren, og kostar fire til sju
// sekund for eit vanlegt ord. Heile basen ligg fritt nedlastbar under
// CC BY-SA, so det var ingi grunn til aa plaga tenaren med det.
//
// Men snøggleiken er ikkje hovudgrunnen. Den store er denne:
//
// API-svaret er flatt. Alt innhaldet ligg i ei einaste liste av «items»
// med ein «teg»-kode paa kvar, og skal ein finna ut kva som høyrer i hop,
// lyt ein gjeta. Difor gjorde islexJamningar det einaste han kunde: slo
// alle jamningarne i hop til ei lista per maal. Daa vert «hús» til
//
//	hus, hylster, hölje, kapsel
//
// i ei røys, og me hava mist at det er *tvo* ord.
//
// Nedlastingi er LMF-XML, og der heng jamningarne inni kvar tyding:
//
//	hús
//	  ├─ «mannvirki»   nno hus      swe hus     fao hús   fin talo
//	  └─ «hylki»       nno hylster  swe hölje
//	       └─ «fræhús: frökapsel»   swe kapsel
//
// Det er den einaste staden i heile verktøyet der me *veit* kva som er
// det same ordet paa tvers av maali i staden for aa gjeta det. Difor er
// basen ikkje ei snøggleiksbot — han er grunnlaget.
//
// Bygg honom med:
//
//	go run ./cmd/tolkislex

// islexNedlastingStig er der cmd/tolkislex legg den tolka basen.
const islexNedlastingStig = "bøker/nedlasta/islex/islex-tolka.ndjson"

// Formi paa artiklarne stend i internal/islex, som skriv fila.
type (
	islexArtikkel = islex.Article
	islexTyding   = islex.Sense
	islexDoeme    = islex.Example
)

// islexbase held stigane. Han lastar ingen ting fyre nokon spyrr.
type islexbase struct {
	ndjson string
	idx    string
}

// finnIslexBase leitar upp basen. Andre verdien er falsk naar han ikkje
// er bygd — daa fell sokIslex attende paa API-en.
func finnIslexBase() (islexbase, bool) {
	if s := os.Getenv("SLAAUPP_ISLEX"); s != "" {
		return islexBaseVed(heimStig(s))
	}
	s, ok := finnOppover(islexNedlastingStig)
	if !ok {
		return islexbase{}, false
	}
	return islexBaseVed(s)
}

// islexBaseVed krev baade fila og indeksen.
func islexBaseVed(s string) (islexbase, bool) {
	for _, f := range []string{s, s + ".idx"} {
		if _, err := os.Stat(f); err != nil {
			return islexbase{}, false
		}
	}
	return islexbase{ndjson: s, idx: s + ".idx"}, true
}

func harIslexBase() bool {
	_, ja := finnIslexBase()
	return ja
}

func islexMelding() string {
	if b, ja := finnIslexBase(); ja {
		return b.ndjson
	}
	return "vantar, spyr nettet; køyr cmd/tolkislex, eller set SLAAUPP_ISLEX"
}

// slaaUpp finn artiklarne der forma stend som jamning i det maalet.
// Maalet er ein ISLEX-kode: «isl», «nno», «nob», «swe», «dan», «fao»,
// «fin».
func (b islexbase) slaaUpp(maal, form string) ([]islexArtikkel, error) {
	stader, err := b.finnStader(maal, strings.ToLower(strings.TrimSpace(form)))
	if err != nil || len(stader) == 0 {
		return nil, err
	}
	alle, err := b.lesAlle(stader)
	sortIslex(alle, maal, form)
	return alle, err
}

// sortIslex set kvardagsordet fyrst. Nynorsk «hest» stend i elleve
// artiklar, og i stavrekkja kjem «drösull» og «eykur» fyre «hestur».
// Fyrst dei artiklarne der formi er den fyrste jamningi, helst i den
// fyrste tydingi; so dei med flest døme og faste samband.
func sortIslex(alle []islexArtikkel, maal, form string) {
	steg := func(a islexArtikkel) int {
		if maal == "isl" {
			return 0
		}
		for i, t := range a.Tydingar {
			f := islexFormerFor(t, maal)
			if len(f) > 0 && jamnt(f[0], strings.TrimSpace(form)) {
				return min(i, 1)
			}
		}
		return 2
	}
	slices.SortStableFunc(alle, func(a, b islexArtikkel) int {
		return cmp.Or(cmp.Compare(steg(a), steg(b)),
			cmp.Compare(b.Bruk, a.Bruk))
	})
}

// iSamansetning finn artiklar der forma er eit *lekk* i ei jamning:
// «tilfang» i «ordtilfang». Det er det same full-tekstsøket hjaa API-en
// gjorde, og det er dette som kostar der. Her er det ei linjevis lesing
// av ei sortera indeksfil paa ti megabyte — under hundre millisekund.
//
// Ordet lyt vera minst fire teikn. Elles svarar «a» paa mest kvar einaste
// nykel i basen, og me opna fem tusund artiklar til ingen nytte.
func (b islexbase) iSamansetning(maal, form string) ([]islexArtikkel, error) {
	laag := strings.ToLower(strings.TrimSpace(form))
	if len([]rune(laag)) < 4 {
		return nil, nil
	}
	f, err := os.Open(b.idx)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	fyre := maal + "\t"
	sedd := map[int64]bool{}
	var stader []int64
	les := bufio.NewScanner(f)
	les.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for les.Scan() {
		lina := les.Text()
		if !strings.HasPrefix(lina, fyre) {
			continue
		}
		nykel, hale, ja := strings.Cut(lina[len(fyre):], "\t")
		if !ja || !erSamansetning(nykel, laag) {
			continue
		}
		for _, s := range tolkStader(hale) {
			if !sedd[s] {
				sedd[s] = true
				stader = append(stader, s)
			}
		}
		if len(stader) >= islexMaksTreff*4 {
			break
		}
	}
	if err := les.Err(); err != nil {
		return nil, err
	}
	return b.lesAlle(stader)
}

// finnStader halverer seg fram til nykelen i den sortera indeksen. Fila
// vert aldri lasta — me hoppa og lesa nokre faa linor.
//
// Halveringi leitar etter den *fyrste* linja med ein nykel som ikkje er
// mindre enn vaar. Ho svarar ikkje midt i lykkja, og det er med vilje:
// linaVed ryggjar aldri, so hoppar me midt inni den linja me leita
// etter, kasta me henne og les den neste — som er for stor. Fyrr svara
// me daa «ikkje funne», og det var ikkje sant. «dan bog» og «nno bok»
// stod baae i indeksen og vart aldri funne; «swe bok» slapp gjenom av di
// staden tilfeldigvis fall rett.
//
// Difor: lykkja flytter berre grensone, og svaret vert lese etterpaa,
// paa den eine staden det kann liggja. Laag er alltid ein linjestart —
// anten null, eller nett etter ei linja me hev set er for lita — og alle
// linor fyre laag er mindre enn nykelen. Er nykelen der i det heile, tek
// linja hans til nett der.
func (b islexbase) finnStader(maal, form string) ([]int64, error) {
	if maal == "" || form == "" {
		return nil, nil
	}
	f, err := os.Open(b.idx)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}

	nykel := maal + "\t" + form
	laag, hog := int64(0), fi.Size()
	for laag < hog {
		midt := (laag + hog) / 2
		start, lina, err := linaVed(f, midt)
		if err != nil {
			return nil, err
		}
		if lina == "" {
			hog = midt
			continue
		}
		if idxNykel(lina) < nykel {
			laag = start + int64(len(lina)) + 1
			continue
		}
		hog = midt
	}

	return finnFraa(f, laag, nykel)
}

// finnFraa les framyver fraa ein linjestart og finn nykelen um han er der.
//
// Halveringi kjem so nær ho kann, men ho kjem ikkje heilt fram. Linja som
// tek til nett paa laag vert aldri prøvd: kvar einaste stad lykkja hoppar
// til inne i henne, kastar linaVed henne og les den neste. Difor stoggar
// lykkja med laag standande paa ei linja ho ikkje veit noko um.
//
// Her er det raad aa lesa beint. Alle linor fyre laag er mindre enn
// nykelen, so den fyrste linja her som ikkje er mindre, er den einaste
// som kann vera han. Taket er rundeleg: den uprøvde bolken er kortare enn
// ei linja, so det er sjeldan meir enn ei eller tvo aa lesa.
func finnFraa(f *os.File, laag int64, nykel string) ([]int64, error) {
	const tak = 8
	if _, err := f.Seek(laag, io.SeekStart); err != nil {
		return nil, err
	}
	les := bufio.NewReader(f)
	for i := 0; i < tak; i++ {
		lina, err := les.ReadString('\n')
		if lina == "" {
			return nil, nil
		}
		lina = strings.TrimSuffix(lina, "\n")
		n, hale, _ := strings.Cut(lina, "\t")
		m, stader, ja := strings.Cut(hale, "\t")
		switch heile := n + "\t" + m; {
		case heile == nykel && ja:
			return tolkStader(stader), nil
		case heile > nykel:
			return nil, nil
		}
		if err != nil {
			return nil, nil
		}
	}
	return nil, nil
}

// idxNykel gjev «maal\tform»-delen av ei indekslina, utan stadene.
func idxNykel(lina string) string {
	n, hale, _ := strings.Cut(lina, "\t")
	m, _, _ := strings.Cut(hale, "\t")
	return n + "\t" + m
}

// linaVed gjev den fyrste *heile* linja som tek til paa eller etter
// byte-staden, og kvar ho tek til.
//
// Me rygga aldri. Hoppar me midt i ei linja, kasta me resten av henne og
// tek den neste — elles ville me lesa ein hale som ikkje er ei linja, og
// samanlikna nykelen mot noko som ikkje finst. Tom streng tyder at det
// ikkje er fleire heile linor etter staden.
func linaVed(f *os.File, kvar int64) (int64, string, error) {
	if _, err := f.Seek(kvar, io.SeekStart); err != nil {
		return 0, "", err
	}
	bufr := bufio.NewReader(f)
	stad := kvar
	if kvar > 0 {
		kasta, err := bufr.ReadString('\n')
		if err != nil {
			return stad, "", nil
		}
		stad += int64(len(kasta))
	}
	lina, err := bufr.ReadString('\n')
	if err != nil && lina == "" {
		return stad, "", nil
	}
	return stad, strings.TrimSuffix(lina, "\n"), nil
}

// erSamansetning segjer um ordet er eit lekk i forma.
//
// Ei samansetning skøyter ord i hop i endarne: «ord» + «tilfang» vert
// «ordtilfang», og «tilfang» stend difor sist. Han stend ikkje midt inni.
// Leita ein etter kva som helst innimillom, finn ein «ake» inne i
// «bakende» og «aake» inne i det finske «saakelinmoinen», og legg fram
// artiklar um noko heilt anna.
//
// Difor: berre framme eller bak. Fugebokstaven tek me med — «barne-hage»
// og «ordo-tilfang» — men berre éin, so det ikkje vert eit fritt søk att.
func erSamansetning(form, lekk string) bool {
	if form == lekk {
		return true
	}
	if len(lekk) >= len(form) {
		return false
	}
	if strings.HasPrefix(form, lekk) || strings.HasSuffix(form, lekk) {
		return true
	}
	// Ein fugebokstav framfyre lekken: «ordstilfang».
	for _, fuge := range []string{"s", "e", "a", "o", "u"} {
		if strings.HasSuffix(form, fuge+lekk) {
			return true
		}
	}
	return false
}

func tolkStader(s string) []int64 {
	var ut []int64
	for _, d := range strings.Split(s, ",") {
		if n, err := strconv.ParseInt(strings.TrimSpace(d), 10, 64); err == nil {
			ut = append(ut, n)
		}
	}
	return ut
}

// lesAlle hentar artiklarne ved dei byte-stadene. Stadene vert sortera
// fyrst, so lesingi gjeng framyver gjenom fila og ikkje att og fram.
func (b islexbase) lesAlle(stader []int64) ([]islexArtikkel, error) {
	return lesLinor[islexArtikkel](b.ndjson, stader)
}

func lesLinor[T any](fil string, stader []int64) ([]T, error) {
	if len(stader) == 0 {
		return nil, nil
	}
	sort.Slice(stader, func(i, j int) bool { return stader[i] < stader[j] })
	f, err := os.Open(fil)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var ut []T
	for _, s := range stader {
		if _, err := f.Seek(s, io.SeekStart); err != nil {
			return nil, err
		}
		les := bufio.NewReaderSize(f, 64*1024)
		lina, err := les.ReadString('\n')
		if err != nil && lina == "" {
			continue
		}
		var a T
		if err := json.Unmarshal([]byte(strings.TrimSuffix(lina, "\n")), &a); err != nil {
			continue
		}
		ut = append(ut, a)
	}
	return ut, nil
}

// ---- fraa basen til det me visa ----

// islexFraaNedlastingi svarar paa eit uppslag heilt fraa disken.
//
// Me leita i tri steg, og stogga so snart eit steg gjev noko:
//
//  1. er ordet sjølv eit islenskt uppslag?  («hús»)
//  2. stend det som jamning i eit av maali? («hus» → hús)
//  3. stend det inni ei jamning?            («tilfang» → «ordtilfang»)
//
// Steg 3 er det same fulltekstsøket API-en brukte fire til sju sekund
// paa. Her er det ei lesing av ei sortera indeksfil, og kostar under
// hundre millisekund.
func islexFraaNedlastingi(b islexbase, ord string) (Svar, error) {
	sedd := map[int]bool{}
	var alle []islexArtikkel
	leggTil := func(as []islexArtikkel) {
		for _, a := range as {
			if !sedd[a.Flid] {
				sedd[a.Flid] = true
				alle = append(alle, a)
			}
		}
	}

	// Steg 1 og 2 kosta ein handfull diskkall kvar, so me gjera deim
	// baae fyrr me avgjera noko. Me spyrja paa alle skrivemaatarne:
	// «aake» skal finna «åke», av di me skriva aa og ordboki skriv å.
	former := skrivemaatar(ord)
	for _, maal := range islexSoekjemaal() {
		for _, f := range former {
			as, err := b.slaaUpp(maal, f)
			if err != nil {
				return Svar{}, err
			}
			leggTil(as)
		}
	}

	// Steg 3 berre naar dei tvo fyrste ikkje gav eit ekte treff.
	beste := 0
	for _, a := range alle {
		if s := islexTreffslagAv(a, ord); s > beste {
			beste = s
		}
	}
	if beste < 2 {
		for _, maal := range islexHeimemaal() {
			for _, f := range former {
				as, err := b.iSamansetning(maal, f)
				if err != nil {
					return Svar{}, err
				}
				leggTil(as)
			}
		}
	}

	return islexSvarAvBasen(alle, ord), nil
}

// islexSoekjemaal er dei maali me leita i naar me spyrja etter ei *heil*
// form, i den rekkjefylgdi dei tyda for oss. Islandsk fyrst — stend
// ordet der, er det uppslaget sjølv.
//
// Her tek me alle maali. Eit heilt treff er sikkert same kva maalet er:
// stend «hus» som nynorsk jamning, er det ordet vaart.
func islexSoekjemaal() []string {
	ut := []string{"isl"}
	for _, m := range islexMaal {
		ut = append(ut, m.kode)
	}
	return ut
}

// islexHeimemaal er dei maali samansetningssøket fær leita i.
//
// Dette er ei snevrare lista med vilje. Samansetningssøket spyrr um forma
// stend *inni* ei onnor form, og gjeng det yver alle seks maali, finn me
// «aake» inne i det finske «saakelinmoinen» og leggja fram ein artikkel
// um noko heilt anna. Ordi me slaa upp er norske, so det er i dei norske
// — og i det islenske — det gjev meining aa leita.
func islexHeimemaal() []string {
	return []string{"nno", "nob", "isl"}
}

// islexSvarAvBasen rangerer artiklarne og set upp svaret. Same
// rangeringi som fyrr: uppslagsordet fyrst, so jamningarne, so
// samansetningarne.
func islexSvarAvBasen(alle []islexArtikkel, ord string) Svar {
	var svar Svar
	merke := map[int]string{3: "islenskt uppslag", 2: "", 1: "i samansetning"}
	sedd := map[int]bool{}
	for _, vil := range []int{3, 2, 1} {
		for _, a := range alle {
			if sedd[a.Flid] || len(svar.Bolkar) >= islexMaksTreff {
				continue
			}
			if islexTreffslagAv(a, ord) != vil {
				continue
			}
			sedd[a.Flid] = true
			svar.Bolkar = append(svar.Bolkar, islexBolkAv(a, ord, merke[vil]))
			svar.Jamningar = append(svar.Jamningar, islexJamningAv(a, ord, merke[vil]))
			// Berre ekte treff fylla kolonnorne. Ei samansetning
			// («tilfang» i «ordtilfang») segjer noko um eit anna ord,
			// og skal ikkje setja lemmaet i den svenske spalta.
			if vil >= 2 {
				svar.Uppslag = append(svar.Uppslag, islexUppslag(a, ord)...)
			}
			if svar.Lenkja == "" {
				svar.Lenkja = fmt.Sprintf("https://islex.arnastofnun.is/is/ord/%d", a.Flid)
			}
		}
	}
	if len(svar.Bolkar) == 0 {
		svar.Merknad = "ikkje funne, korkje som islenskt uppslag eller som jamning"
	}
	return svar
}

// islexTreffslagAv segjer kor godt ordet svarar til artikkelen: 3 er det
// islenske uppslagsordet sjølv, 2 er ei jamning, 1 er ei samansetning
// («tilfang» i «ordtilfang»), 0 er ikkje i det heile.
// Skrivemaatarne tel med her ogso: skriv ein «aake», er «åke» det same
// ordet og skal rangera som eit heilt treff, ikkje som ei samansetning.
func islexTreffslagAv(a islexArtikkel, ord string) int {
	var laage []string
	for _, s := range skrivemaatar(ord) {
		laage = append(laage, strings.ToLower(s))
	}
	for _, l := range laage {
		if strings.EqualFold(a.Ord, l) {
			return 3
		}
	}
	beste := 0
	var gaa func(t islexTyding)
	gaa = func(t islexTyding) {
		for _, former := range t.Jamningar {
			for _, f := range former {
				l := strings.ToLower(f)
				for _, v := range laage {
					switch {
					case l == v:
						beste = 2
					case beste < 1 && erSamansetning(l, v):
						beste = 1
					}
				}
			}
		}
		for _, u := range t.Under {
			gaa(u)
		}
	}
	for _, t := range a.Tydingar {
		gaa(t)
	}
	return beste
}

// islexJamningAv byggjer jamningstabellen. Skilnaden fraa den gamle er
// heile poenget: ei blokk per tyding, ikkje ei røys per maal.
func islexJamningAv(a islexArtikkel, ord, merke string) Jamning {
	j := Jamning{
		Fletta: a.Ord,
		Ofl:    a.Ordklasse,
		Klassa: islexKlassaAv(a.Ordklasse),
		Merke:  merke,
		Flid:   a.Flid,
	}
	for _, t := range a.Tydingar {
		if b := islexTydingsblokk(a, t, ord); len(b.Maal) > 0 {
			j.Tydingar = append(j.Tydingar, b)
		}
	}
	// Samleradene held den gamle, flate visingi i live — matrisa og
	// nettsida lena seg paa henne. Ho er no ei *avleiding* av tydingarne
	// og ikkje kjelda, so dei tvo kunna ikkje koma i utakt.
	j.Maal = islexSamlerader(j.Tydingar, a, ord)
	return j
}

// islexUppslag gjev eitt uppslag per maal, so jamningarne fylla
// kolonnorne i matrisa.
//
// Fyrr gjorde ISLEX berre tvo ting: ein tekstbolk og ei jamningstavla ved
// sida av. Han la aldri eit einaste uppslag i matrisa. Difor stod det
// aldri eit svensk «åka» i den svenske spalta naar ein slo upp eit ord
// ISLEX kjende, og føroysk og finsk — dei tvo maali ingi onnor kjelda
// vaar hev — kom ikkje fram nokon stad i tabellen.
//
// Det er ogso dette som gjorde lemmaet under maalnamnet i kolonnehovudet
// meiningslaust: stod det ikkje noko anna der enn ordet ein skreiv, hadde
// det ingen ting aa fortelja.
func islexUppslag(a islexArtikkel, ord string) []Uppslag {
	klassa := islexOrdklassa(a.Ordklasse)
	if klassa == klasseUkjend {
		return nil
	}

	// Tydingi som ber ordet vaart er den som skal setja lemmaet. Finn me
	// henne ikkje, tek me den fyrste.
	beste := islexBesteTyding(a, ord)
	if beste == nil {
		return nil
	}

	var ut []Uppslag
	legg := func(maal, lemma string) {
		if lemma == "" {
			return
		}
		u := nyttUppslag(maal, "ISLEX", lemma, klassa, maalRang(maal))
		// Dømi er den same setningi i alle maali — det einaste
		// parallellkorpuset me hava — og dei høyra til den tydingi
		// dei stod under, ikkje til ordet i det heile.
		for i, t := range a.Tydingar {
			if t.Tekst == "" {
				continue
			}
			var doeme []string
			if &a.Tydingar[i] == beste {
				for _, d := range beste.Doeme {
					if maal == "islandsk" {
						doeme = append(doeme, d.Isl)
					} else if s := d.Jamningar[islexKodeFor(maal)]; s != "" {
						doeme = append(doeme, s)
					}
				}
			}
			if ny := u.leggTydingMed(t.Tekst, doeme...); ny != nil {
				ny.Kjelde = "ISLEX"
			}
		}
		ut = append(ut, *u)
	}

	legg("islandsk", a.Ord)
	for _, m := range islexMaal {
		former := islexFormerFor(*beste, m.kode)
		if len(former) > 0 {
			legg(m.namn, former[0])
		}
	}
	return ut
}

// islexBesteTyding finn den tydingi som ber ordet me slo upp.
func islexBesteTyding(a islexArtikkel, ord string) *islexTyding {
	var laage []string
	for _, s := range skrivemaatar(ord) {
		laage = append(laage, strings.ToLower(s))
	}
	for i := range a.Tydingar {
		for _, m := range islexMaal {
			for _, f := range islexFormerFor(a.Tydingar[i], m.kode) {
				l := strings.ToLower(f)
				for _, v := range laage {
					if l == v {
						return &a.Tydingar[i]
					}
				}
			}
		}
	}
	if len(a.Tydingar) > 0 {
		return &a.Tydingar[0]
	}
	return nil
}

// islexKodeFor gjev ISO-koden til eit maalnamn.
func islexKodeFor(namn string) string {
	for _, m := range islexMaal {
		if m.namn == namn {
			return m.kode
		}
	}
	return ""
}

// islexOrdklassa tyder ordklassa nedlastingi skriv.
func islexOrdklassa(o string) ordklassa {
	switch strings.ToLower(strings.TrimSpace(o)) {
	case "noun":
		return klasseNamnord
	case "verb":
		return klasseGjerningord
	case "adjective", "adj":
		return klasseKjenneord
	case "adverb", "adv":
		return klasseBiord
	}
	return klasseUkjend
}

// islexFormerFor gjev alle formene ei tyding hev i eit maal —
// undertydingarne medrekna.
//
// Undertydingarne ber smalare jamningar bundne til eit fast samband:
// «fræhús: frökapsel» under «hylki», og det svenske «åka» under «aka
// bíl». Dei høyra til same tydingi og skal standa i same radi. Baade
// tabellen og terminalvisingi spyrja her, so dei tvo kunna ikkje visa
// kvar sitt.
func islexFormerFor(t islexTyding, kode string) []string {
	var ut []string
	leggTil := func(former []string) {
		for _, f := range former {
			if !finst(ut, f) {
				ut = append(ut, f)
			}
		}
	}
	leggTil(t.Jamningar[kode])
	var gaa func(u islexTyding)
	gaa = func(u islexTyding) {
		leggTil(u.Jamningar[kode])
		for _, d := range u.Under {
			gaa(d)
		}
	}
	for _, u := range t.Under {
		gaa(u)
	}
	return ut
}

// islexTydingsblokk set upp ei einskild tyding med alle maali.
func islexTydingsblokk(a islexArtikkel, t islexTyding, ord string) Jamningstyding {
	b := Jamningstyding{Tekst: t.Tekst, Merke: t.Merke}
	b.Maal = append(b.Maal, Jamningsrad{
		Namn:  "islandsk",
		Ord:   []string{a.Ord},
		Treff: jamnt(a.Ord, ord),
	})
	for _, m := range islexMaal {
		v := islexFormerFor(t, m.kode)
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
		b.Maal = append(b.Maal, rad)
	}
	for _, d := range t.Doeme {
		if d.Isl == "" && len(d.Jamningar) == 0 {
			continue
		}
		b.Doeme = append(b.Doeme, islexDoemeAv(d))
	}
	return b
}

func islexDoemeAv(d islexDoeme) Jamningsdoeme {
	ut := Jamningsdoeme{Isl: d.Isl}
	for _, m := range islexMaal {
		if s := d.Jamningar[m.kode]; s != "" {
			ut.Maal = append(ut.Maal, Jamningsrad{Namn: m.namn, Ord: []string{s}})
		}
	}
	return ut
}

// islexSamlerader slær tydingarne i hop til den flate visingi. Dette er
// det gamle svaret, men no som ei avleiding og ikkje som kjelda.
func islexSamlerader(bolkar []Jamningstyding, a islexArtikkel, ord string) []Jamningsrad {
	rader := []Jamningsrad{{
		Namn: "islandsk", Ord: []string{a.Ord}, Treff: jamnt(a.Ord, ord),
	}}
	for _, m := range islexMaal {
		var ord2 []string
		treff := false
		for _, b := range bolkar {
			for _, r := range b.Maal {
				if r.Namn != m.namn {
					continue
				}
				for _, o := range r.Ord {
					if o != "…" && !finst(ord2, o) {
						ord2 = append(ord2, o)
					}
				}
				treff = treff || r.Treff
			}
		}
		if len(ord2) == 0 {
			continue
		}
		if len(ord2) > 8 {
			ord2 = append(ord2[:8:8], "…")
		}
		rader = append(rader, Jamningsrad{Namn: m.namn, Ord: ord2, Treff: treff})
	}
	return rader
}

// islexKlassaAv tyder ordklassa slik nedlastingi skriv henne. Ho er meir
// lesbar enn API-koden: «noun», «verb», «adjective».
func islexKlassaAv(o string) string {
	switch strings.ToLower(strings.TrimSpace(o)) {
	case "noun":
		return klasseNamnord.namn()
	case "verb":
		return klasseGjerningord.namn()
	case "adjective", "adj":
		return klasseKjenneord.namn()
	}
	return ""
}

// islexBolkAv set artikkelen upp som ein bolk, ei linja per tyding med
// jamningarne under.
func islexBolkAv(a islexArtikkel, ord, merke string) Bolk {
	b := Bolk{Yverskrift: a.Ord}
	if k := islexKlassaAv(a.Ordklasse); k != "" {
		b.Yverskrift += "  " + dim(k)
	}
	if merke != "" {
		b.Yverskrift += "  " + dim(merke)
	}
	for i, t := range a.Tydingar {
		if i >= islexMaksTydingar {
			b.Linor = append(b.Linor, dim("… og "+
				talPaa(len(a.Tydingar)-i, "tyding", "tydingar")+" til"))
			break
		}
		// Ikkje kvar tyding ber ei islensk forklaring. Ei nummerlinja
		// med «tyding 1» og ingen ting meir er berre støy — daa stend
		// jamningarne for seg sjølve.
		if t.Tekst != "" {
			b.Linor = append(b.Linor, fmt.Sprintf("%d. %s", i+1, avkort(t.Tekst, 200)))
		} else if len(a.Tydingar) > 1 {
			b.Linor = append(b.Linor, fmt.Sprintf("%d.", i+1))
		}
		for _, m := range islexMaal {
			v := islexFormerFor(t, m.kode)
			if len(v) == 0 {
				continue
			}
			if len(v) > 6 {
				v = append(v[:6:6], "…")
			}
			b.Linor = append(b.Linor, "   "+dim(fmt.Sprintf("%-9s ", m.namn))+
				merkTreff(v, ord))
		}
	}
	return b
}

// merkTreff feitar det ordet me slo upp, so ein ser kvar i radi han stend.
func merkTreff(v []string, ord string) string {
	ut := make([]string, len(v))
	for i, o := range v {
		if jamnt(o, ord) {
			ut[i] = feit(o)
		} else {
			ut[i] = o
		}
	}
	return strings.Join(ut, " · ")
}

// islexMaksTydingar avgrensar kor mange tydingar me leggja fram i
// terminalen. Nettsida viser alle.
const islexMaksTydingar = 8
