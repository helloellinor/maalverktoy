package main

// Norrønt, nynorsk, dansk, svensk og islandsk fraa den engelske Wiktionary,
// paa disken. Fila er laga av cmd/tolkwiktionary.
//
// Wiktionary paa nettet svarar 429 etter eit titals ord, og eit uppslag
// spurde han fleire gonger um dei norrøne ordi: ein gong for spalta og
// tvo for roti. Hev fila ordet i eitt av dei fem maali, vert ikkje nettet
// spurt. Dei hine maali (bokmål, føroysk, gamalsvensk …) kjem daa berre med
// naar sida alt er gøymd.
//
// Ei fil fraa fyrr hev berre norrønt og nynorsk. Med henne spyrr
// sokWiktionary nettet um resten, og naar det ikkje svarar, fær lesaren det
// som ligg her.

import (
	"cmp"
	"context"
	"encoding/json"
	"html"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"

	"aasen/internal/kaikki"
)

const wiktionaryNedlastingStig = "bøker/nedlasta/wiktionary/" +
	"wiktionary-tolka.ndjson"

// wiktionaryKodar er dei maali fila hev, med koden i indeksen.
var wiktionaryKodar = map[string]string{
	"Old Norse": "non", "Norwegian Nynorsk": "nn",
	"Danish": "da", "Swedish": "sv", "Icelandic": "is",
	"Dutch": dutchCode, // hev si eigi fil (dutch.go)
}

func finnWiktionaryBase() (islexbase, bool) {
	if s := os.Getenv("SLAAUPP_WIKTIONARY"); s != "" {
		return islexBaseVed(heimStig(s))
	}
	s, ok := finnOppover(wiktionaryNedlastingStig)
	if !ok {
		return islexbase{}, false
	}
	return islexBaseVed(s)
}

func harWiktionaryBase() bool {
	_, ja := finnWiktionaryBase()
	return ja
}

func wiktionaryMelding() string {
	if b, ja := finnWiktionaryBase(); ja {
		if !b.hevGrannar() {
			return b.ndjson + " (gamal: berre norrønt og nynorsk; " +
				"køyr cmd/tolkwiktionary att)"
		}
		return b.ndjson
	}
	return "vantar, spyr nettet; køyr cmd/tolkwiktionary, " +
		"eller set SLAAUPP_WIKTIONARY"
}

// hevGrannar segjer um fila hev dansk, svensk og islandsk òg. Indeksen er
// sortera, so daa byrjar han med dansk.
func (b islexbase) hevGrannar() bool {
	f, err := os.Open(b.idx)
	if err != nil {
		return false
	}
	defer f.Close()
	fyrst := make([]byte, 3)
	_, err = io.ReadFull(f, fyrst)
	return err == nil && string(fyrst) == "da\t"
}

// wiktionaryHeil segjer um disken aaleine kann svara for ordet. Berre maali i
// wiktionaryMaal tel: finst eit norskt ord paa nederlandsk òg («van»,
// «land»), lyt nettet spyrjast um det norske likevel.
func wiktionaryHeil(ord string) bool {
	if b, ja := finnWiktionaryBase(); !ja || !b.hevGrannar() {
		return false
	}
	for maal := range wiktionaryKodar {
		if !finst(wiktionaryMaal, maal) {
			continue
		}
		alle, _ := wiktionaryPaaDisk(maal, ord)
		if slices.ContainsFunc(alle, func(a kaikki.Article) bool {
			return a.Word == ord || a.Word == strings.ToLower(ord)
		}) {
			return true
		}
	}
	return false
}

// sokWiktionaryHeil svarar for eit ord wiktionaryHeil godtek. Er sida gøymd
// fraa fyrr, er dei hine maali med.
func sokWiktionaryHeil(ctx context.Context, ord string) (Svar, error) {
	if wiktionaryGøymt(ord) {
		if svar, err := sokWiktionary(ctx, ord); err == nil {
			return svar, nil
		}
	}
	return sokWiktionaryPaaDisk(ctx, ord)
}

// wiktionaryRaatt er svaret paa /wiktionary for eitt maal, so som nettet
// skriv det. ja er falsk naar nettet lyt svara. Tomt svar tyder at ordet
// berre finst med andre store bokstavar.
func wiktionaryRaatt(kode, ord string) (raatt []byte, ja bool) {
	for maal, k := range wiktionaryKodar {
		if k != kode {
			continue
		}
		alle, _ := wiktionaryPaaDisk(maal, ord)
		if len(alle) == 0 {
			return nil, false
		}
		var ut []wiktionaryArtikkel
		for _, a := range alle {
			if a.Word == ord {
				ut = append(ut, restArtikkel(a))
			}
		}
		if len(ut) == 0 {
			return nil, true
		}
		raatt, err := json.Marshal(map[string]any{kode: ut})
		return raatt, err == nil
	}
	return nil, false
}

// wiktionaryPaaDisk gjev artiklane i eitt maal. Andre verdien er falsk naar
// disken ikkje kann svara for maalet; daa lyt ein spyrja nettet. Ei tom
// lista tyder at ordet ikkje finst.
func wiktionaryPaaDisk(maal, ord string) ([]kaikki.Article, bool) {
	kode := wiktionaryKodar[maal]
	finn := finnWiktionaryBase
	if kode == dutchCode {
		finn = findDutchBase
	}
	b, ja := finn()
	if kode == "" || !ja || kode != "non" && kode != "nn" &&
		kode != dutchCode && !b.hevGrannar() {
		return nil, false
	}
	stader, err := b.finnStader(kode, strings.ToLower(ord))
	if err != nil {
		return nil, false
	}
	alle, err := lesLinor[kaikki.Article](b.ndjson, stader)
	if err != nil {
		return nil, false
	}
	// Wiktionary skil «Per» fraa «per». Finst berre den eine, er det han.
	beint := slices.DeleteFunc(slices.Clone(alle),
		func(a kaikki.Article) bool { return a.Word != ord })
	if len(beint) > 0 {
		return beint, true
	}
	// Men «i» er ikkje «I». Den danske fila hev berre bokstaven, og daa
	// lyt nettet svara for ordet.
	if kode != "non" && kode != "nn" {
		alle = slices.DeleteFunc(alle, func(a kaikki.Article) bool {
			return a.Word != strings.ToLower(ord)
		})
	}
	return alle, true
}

// sokWiktionaryPaaDisk er sokWiktionary utan nett.
func sokWiktionaryPaaDisk(_ context.Context, ord string) (Svar, error) {
	return wiktionaryFunnPaaDisk(ord).svar(), nil
}

// legg set norrønt og nynorsk fraa disken i staden for det nettet sa.
func (f *wiktionaryFunn) legg(disk wiktionaryFunn) {
	if f.upphav == nil {
		f.upphav, f.fleire = map[string]string{}, map[string]bool{}
	}
	if f.former == nil {
		f.former = map[string]map[ordklassa]map[slot][]string{}
		f.kjoen = map[string]string{}
	}
	f.originClass = disk.originClass
	for maal, a := range disk.artiklar {
		f.artiklar[maal] = a
		f.upphav[maal], f.fleire[maal] = disk.upphav[maal], disk.fleire[maal]
		if m, ja := wiktionaryFormmaal[maal]; ja {
			f.former[m.maal] = disk.former[m.maal]
			f.kjoen[m.maal] = disk.kjoen[m.maal]
		}
	}
}

func wiktionaryFunnPaaDisk(ord string) wiktionaryFunn {
	sida := wiktionaryFunn{ord: ord,
		artiklar: map[string][]wiktionaryArtikkel{},
		upphav:   map[string]string{}, fleire: map[string]bool{},
		originClass: map[string]ordklassa{},
		former:      map[string]map[ordklassa]map[slot][]string{},
		kjoen:       map[string]string{}}
	for _, maal := range wiktionaryMaal {
		alle, _ := wiktionaryPaaDisk(maal, ord)
		for _, a := range alle {
			sida.artiklar[maal] = append(sida.artiklar[maal],
				restArtikkel(a))
			if a.EtymologyNr > 1 {
				sida.fleire[maal] = true
			}
			if sida.upphav[maal] == "" {
				if u := diskUpphav(a); u != "" {
					sida.upphav[maal] = u
					sida.originClass[maal] = lesKlassa(a.Pos)
				}
			}
			m, vil := wiktionaryFormmaal[maal]
			if !vil {
				continue
			}
			if sida.kjoen[m.maal] == "" {
				sida.kjoen[m.maal] = norroentKjoen(a.Gender)
			}
			if sida.former[m.maal] == nil {
				sida.former[m.maal] = map[ordklassa]map[slot][]string{}
			}
			k := lesKlassa(a.Pos)
			if sida.former[m.maal][k] == nil {
				sida.former[m.maal][k] = map[slot][]string{}
			}
			for s, v := range diskFormer(a) {
				sida.former[m.maal][k][s] = append(
					sida.former[m.maal][k][s], v...)
			}
		}
	}
	return sida
}

// restArtikkel set artikkelen upp som Wiktionary svarar yver nettet, der
// teksti er HTML.
func restArtikkel(a kaikki.Article) wiktionaryArtikkel {
	ut := wiktionaryArtikkel{PartOfSpeech: a.Pos, Language: a.Lang}
	for _, s := range a.Senses {
		t := wiktionaryTyding{Definition: restTyding(s)}
		for _, d := range s.Examples {
			t.ParsedExamples = append(t.ParsedExamples,
				wiktionaryDøme{Example: html.EscapeString(d)})
		}
		ut.Definitions = append(ut.Definitions, t)
	}
	if a.Code == dutchCode {
		ut.addDutch(a)
	}
	return ut
}

// restTyding merkjer grunnordet i «plural of hest», so lesaren finn det.
func restTyding(s kaikki.Sense) string {
	i := strings.LastIndex(s.Gloss, s.FormOf)
	if s.FormOf == "" || i < 0 {
		return html.EscapeString(s.Gloss)
	}
	return html.EscapeString(s.Gloss[:i]) +
		`<span class="form-of-definition-link">` +
		html.EscapeString(s.FormOf) + "</span>" +
		html.EscapeString(s.Gloss[i+len(s.FormOf):])
}

func diskUpphav(a kaikki.Article) string {
	return tydWikiMal(strings.Join(diskMalar(a), " "))
}

// diskMalar er malane i upphavet. Wiktionary skriv sume med ein mal inni
// ein annan, og daa stend det same steget tvo gonger i fila.
func diskMalar(a kaikki.Article) []string {
	steg := func(m string) string {
		namn, pos, _ := malFelt(strings.Trim(m, "{}"))
		if kjedeSlag[namn] == "" {
			return m
		}
		return strings.Join(pos[min(1, len(pos)):min(3, len(pos))], "|")
	}
	return slices.CompactFunc(slices.Clone(a.Etymology),
		func(a, b string) bool { return steg(a) == steg(b) })
}

// kjederPaaDisk gjev kjedone i dei av maali som ligg paa disken. finst er
// sann naar disken hev ordet paa eit av deim, og nok naar det beste maalet
// med ei kjeda er eit av deim, so ingen treng spyrja nettet. maal er namni
// fraa /kjede, skilde med komma; tomt gjev ingen ting.
func kjederPaaDisk(ord, maal string) (ut []Kjede, finst, nok bool) {
	paa := true // alle maali so langt ligg paa disken
	sedd := map[string]bool{}
	for _, m := range strings.Split(maal, ",") {
		m = cmp.Or(sidemaal[m], m)
		if sedd[m] {
			continue
		}
		sedd[m] = true
		wiki := ""
		for w := range wiktionaryKodar {
			if sidemaal[w] == m {
				wiki = w
			}
		}
		alle, ja := wiktionaryPaaDisk(wiki, ord)
		if !ja {
			paa = false
			continue
		}
		finst = finst || len(alle) > 0
		// Fila hev alle malane i upphavet. Den nederlandske er rekna for
		// heil: «huisdeur» er berre delane sine der òg, og nettet kann
		// ikkje segja meir.
		nok = nok || paa && len(alle) > 0 && wiki == "Dutch"
		for _, a := range alle {
			k := lesKjede(strings.Join(diskMalar(a), " "))
			if len(k.Steg)+len(k.Ledd) == 0 {
				continue
			}
			k.Maal, k.Nr = m, a.EtymologyNr
			// Namnordet og verbet kann ha same upphavet.
			if !slices.ContainsFunc(ut, func(x Kjede) bool {
				return reflect.DeepEqual(x, k)
			}) {
				ut = append(ut, k)
				nok = nok || paa && len(k.Steg) > 0
			}
		}
	}
	return ut, finst, nok
}

// diskFormer les bøygningstabellane. Ein tabell til eit anna ord, som
// «gangask» under «ganga», er ikkje med; sjaa verbtabellenHoeyrerTil.
func diskFormer(a kaikki.Article) map[slot][]string {
	klassa := lesKlassa(a.Pos)
	if klassa != klasseNamnord && klassa != klasseGjerningord {
		return nil
	}
	ut := map[slot][]string{}
	for _, tabell := range a.Tables {
		former := map[slot][]string{}
		for _, f := range tabell {
			for _, s := range diskSlottar(klassa, f.Tags) {
				if !finst(former[s], f.Form) {
					former[s] = append(former[s], f.Form)
				}
			}
		}
		if klassa == klasseGjerningord &&
			!verbtabellenHoeyrerTil(former, a.Word) {
			continue
		}
		for s, v := range former {
			for _, f := range v {
				if !finst(ut[s], f) {
					ut[s] = append(ut[s], f)
				}
			}
		}
	}
	return ut
}

// diskKasus er kasusformene til eit fornamn, talord eller kjenneord: den
// fyrste tabellen, i hankjøn naar han skil kjøni.
func diskKasus(a kaikki.Article) map[slot][]string {
	ut := map[slot][]string{}
	if len(a.Tables) == 0 {
		return ut
	}
	// Tabellen til «ek» hev alle personane; ordet sjølv segjer kven av
	// deim det er.
	personar := []string{"first-person", "second-person",
		"third-person", "reflexive"}
	person, kjoen := "", "masculine"
	for _, f := range a.Tables[0] {
		if i := slices.IndexFunc(personar, func(p string) bool {
			return slices.Contains(f.Tags, p)
		}); i >= 0 && person == "" && f.Form == a.Word {
			person = personar[i]
			for _, k := range []string{"feminine", "neuter"} {
				if slices.Contains(f.Tags, k) {
					kjoen = k
				}
			}
		}
	}
	for _, f := range a.Tables[0] {
		er := func(t string) bool { return slices.Contains(f.Tags, t) }
		kjoenna := er("masculine") || er("feminine") || er("neuter")
		if er("dual") || kjoenna && !er(kjoen) ||
			slices.ContainsFunc(personar, er) && !er(person) {
			continue
		}
		for _, s := range diskSlottar(klasseNamnord, f.Tags) {
			if !finst(ut[s], f.Form) {
				ut[s] = append(ut[s], f.Form)
			}
		}
	}
	return ut
}

// diskSlottar segjer kvar i tabellen ei form høyrer heime. 3. person
// eintal stend òg i samanlikningsradi, som i wiktionaryVerbtabell.
func diskSlottar(klassa ordklassa, tags []string) []slot {
	er := func(t string) bool { return slices.Contains(tags, t) }
	fyrste := func(av ...string) string {
		for _, t := range av {
			if er(t) {
				return t
			}
		}
		return ""
	}
	tal := fyrste("singular", "plural")
	kasus := fyrste("nominative", "accusative", "dative", "genitive")
	if klassa == klasseNamnord {
		if kasus == "" || tal == "" {
			return nil
		}
		return []slot{wiktionarySlot(kasus, tal,
			fyrste("indefinite", "definite"))}
	}
	if kasus != "" { // tabellen til partisippet
		return nil
	}
	tid := fyrste("present", "past")
	switch {
	case er("infinitive") && tid == "":
		return []slot{infinitiv}
	case er("supine"):
		return []slot{supinum}
	case er("participle") && tid == "present":
		return []slot{presPart}
	case er("participle") && tid == "past":
		return []slot{perfPart}
	}
	person := 1 + slices.Index([]string{"first-person", "second-person",
		"third-person"}, fyrste("first-person", "second-person",
		"third-person"))
	maate := fyrste("indicative", "subjunctive")
	if person == 0 || tal == "" || tid == "" {
		return nil
	}
	if maate == "" {
		return []slot{imperativ}
	}
	ut := []slot{verbslot(maate, tid, person, tal == "plural")}
	if person == 3 && tal == "singular" && maate == "indicative" {
		if tid == "present" {
			return append(ut, presens)
		}
		return append(ut, preteritum)
	}
	return ut
}

// rotPaaDisk er hentRot fraa disken. Falsk: spyr nettet.
func rotPaaDisk(wiki, ord string) (Rot, bool) {
	alle, ja := wiktionaryPaaDisk(wiki, ord)
	if !ja {
		return Rot{}, false
	}
	var r Rot
	for _, a := range alle {
		if r.Vidare == "" {
			r.Vidare = diskUpphav(a)
		}
		if len(r.Former) == 0 {
			former := diskFormer(a)
			if k := lesKlassa(a.Pos); k != klasseNamnord &&
				k != klasseGjerningord {
				former = diskKasus(a)
			}
			r.Former = norroentFormer(Uppslag{Former: former})
		}
		if r.Kjoen == "" {
			r.Kjoen = norroentKjoen(a.Gender)
		}
		if r.Tyding == "" && len(a.Senses) > 0 {
			r.Tyding = avkort(a.Senses[0].Gloss, 140)
		}
	}
	return r, true
}

// norroentPaaDisk legg norrønt-kolonna til fraa disken. Falsk naar disken
// ikkje hev nokor av formene.
func norroentPaaDisk(ctx context.Context, svar *Svar,
	former []string) bool {
	funne := false
	for _, f := range former[:min(len(former), 2)] {
		alle, _ := wiktionaryPaaDisk("Old Norse", f)
		if len(alle) == 0 {
			continue
		}
		nytt, err := sokWiktionaryPaaDisk(ctx, alle[0].Word)
		if err != nil {
			continue
		}
		for _, u := range nytt.Uppslag {
			if u.Maal == "norrønt" {
				svar.Uppslag = append(svar.Uppslag, u)
				funne = true
			}
		}
	}
	return funne
}
