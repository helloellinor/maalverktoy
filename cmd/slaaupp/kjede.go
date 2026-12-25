package main

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// blankLina skil avsnitti i ein etymologibolk.
var blankLina = regexp.MustCompile(`\n[ \t]*\n`)

// Rotkjeda som JSON, for Ordsoga (Mac) og seinare Android.
//
//	GET /kjede?ord=diaphanous
//
// Wiktionary skriv upphavet som malar: {{bor|en|la-med|diaphanus}},
// {{der|en|grc|διαφανής}}, {{m|grc|δια-|t=through}}. Malane er alt
// ei kjede; me les deim i rekkjefylgd og gjev kvart Mål på sida si
// eigi kjede. Ingen ting vert umsett eller gissa.

// Steg er eitt Ledd bakover i Kjeda.
type Steg struct {
	Maal   string `json:"maal"`
	Kode   string `json:"kode"`
	Ord    string `json:"ord"`
	Tyding string `json:"tyding,omitempty"`
	Slag   string `json:"slag"` // arva, lånt, frå, kalkert
}

// Kjede er upphavet til ordet i eitt Mål.
type Kjede struct {
	Maal  string `json:"maal"`
	Nr    int    `json:"nr,omitempty"` // Etymology 1, 2 …
	Steg  []Steg `json:"steg"`
	Ledd  []Steg `json:"ledd,omitempty"`  // delane det eldste er laga av
	Skyld []Steg `json:"skyld,omitempty"` // «jamfør»-ord
	Rot   *Steg  `json:"rot,omitempty"`
}

// kjedeSlag: malnamn → kva slag Steg det er.
var kjedeSlag = map[string]string{
	"inh": "arva", "bor": "lånt", "lbor": "lånt", "slbor": "lånt",
	"ubor": "lånt", "der": "frå", "uder": "frå", "clq": "kalkert",
	"cal": "kalkert", "calque": "kalkert", "sl": "kalkert",
	"psm": "lånt",
}

// leddMal: malar som deler eit ord i Ledd.
var leddMal = map[string]bool{
	"af": true, "affix": true, "prefix": true, "pre": true,
	"suffix": true, "suf": true, "compound": true, "com": true,
	"confix": true, "con": true,
}

// kodeNamn gjev Målnamnet for ein Wiktionary-kode.
func kodeNamn(k string) string {
	if n, ja := wikiMaalnamn[k]; ja {
		return n
	}
	if n, ja := fleireMaalnamn[k]; ja {
		return n
	}
	return k
}

var fleireMaalnamn = map[string]string{
	"la-med": "mellomlatin", "la-lat": "seinlatin", "la-new": "nylatin",
	"la-cla": "latin", "enm": "mellomengelsk", "fro": "gamalfransk",
	"frm": "mellomfransk", "xno": "anglonormannisk", "gmh": "mellomhøgtysk",
	"dum": "mellomnederlandsk", "odt": "gamalnederlandsk",
	"itc-pro": "uritalisk", "grk-pro": "urgresk", "grc-koi": "koinégresk",
	"el": "gresk", "it": "italiensk", "es": "spansk", "pt": "portugisisk",
	"ru": "russisk", "pl": "polsk", "zh": "kinesisk", "ltc": "mellomkinesisk",
	"och": "gamalkinesisk", "ja": "japansk", "ko": "koreansk",
	"ar": "arabisk", "fa": "persisk", "he": "hebraisk", "sa": "sanskrit",
	"cel-pro": "urkeltisk", "sla-pro": "urslavisk", "fi": "finsk",
	"gmq-pro": "urnordisk", "frk": "frankisk", "got": "gotisk",
}

// sidemaal: Wiktionary sitt L2-namn → Målnamn.
var sidemaal = map[string]string{
	"English": "engelsk", "German": "tysk", "Latin": "latin",
	"Ancient Greek": "gresk", "Greek": "nygresk", "French": "fransk",
	"Norwegian Nynorsk": "nynorsk", "Norwegian Bokmål": "bokmål",
	"Swedish": "svensk", "Danish": "dansk", "Icelandic": "islandsk",
	"Old Norse": "norrønt", "Dutch": "nederlandsk", "Chinese": "kinesisk",
	"Japanese": "japansk", "Korean": "koreansk", "Italian": "italiensk",
	"Spanish": "spansk", "Faroese": "føroysk",
}

// malFelt deler ein mal i Posisjonsfelt og namngjevne Felt.
func malFelt(innhald string) (string, []string, map[string]string) {
	innhald = strings.NewReplacer("[[", "", "]]", "").Replace(innhald)
	bitar := strings.Split(innhald, "|")
	namn := strings.TrimSuffix(strings.TrimSpace(bitar[0]), "+")
	var pos []string
	nemnde := map[string]string{}
	for _, b := range bitar[1:] {
		if k, v, ja := strings.Cut(b, "="); ja && !strings.ContainsAny(
			k, " <") {
			nemnde[strings.TrimSpace(k)] = strings.TrimSpace(v)
			continue
		}
		pos = append(pos, strings.TrimSpace(b))
	}
	return namn, pos, nemnde
}

// felt gjev pos[i] eller "".
func felt(pos []string, i int) string {
	if i < len(pos) {
		return pos[i]
	}
	return ""
}

// germanicCodes are the written Germanic languages. When one stands after a
// reconstructed one, the text has gone on to another word: «Compare the
// synonym X, … via Old Norse Y». The chain ended before it.
var germanicCodes = map[string]bool{"non": true, "gmq-osw": true,
	"gmq-oda": true, "gmq-osw-lat": true, "ang": true, "enm": true,
	"osx": true, "gml": true, "goh": true, "gmh": true, "odt": true,
	"dum": true, "ofs": true, "got": true, "en": true, "de": true,
	"nl": true, "sv": true, "da": true, "no": true, "nb": true,
	"nn": true, "is": true, "fo": true}

// reconstructed are the languages no one wrote, above the Germanic ones.
var reconstructed = map[string]bool{"gem-pro": true, "gmw-pro": true,
	"gmq-pro": true, "ine-pro": true}

// lesKjede les det fyrste Avsnittet i ein Etymologibolk.
func lesKjede(bolk string) Kjede {
	var k Kjede
	var before string // the code of the last step
	ended := false
	avsnitt := blankLina.Split(strings.TrimSpace(bolk), -1)
	for i, a := range avsnitt {
		for _, ix := range malRe2.FindAllStringSubmatchIndex(a, -1) {
			namn, pos, n := malFelt(a[ix[2]:ix[3]])
			// Eit nemnt Ord er Ledd berre ved eit «+»: δια- + φαίνω.
			vedPluss := strings.HasSuffix(
				strings.TrimSpace(a[:ix[0]]), "+") ||
				strings.HasPrefix(strings.TrimSpace(a[ix[1]:]), "+")
			gloss := cmp.Or(n["t"], n["gloss"])
			switch {
			case i == 0 && kjedeSlag[namn] != "":
				// {{bor|en|la-med|diaphanus|alt|t}}
				kode := felt(pos, 1)
				ended = ended || reconstructed[before] &&
					germanicCodes[kode]
				if ended {
					continue
				}
				before = kode
				o := cmp.Or(felt(pos, 2), felt(pos, 3))
				if o == "" || o == "-" {
					o = ""
				}
				k.Steg = append(k.Steg, Steg{Maal: kodeNamn(kode),
					Kode: kode, Ord: o,
					Tyding: cmp.Or(gloss, felt(pos, 4)),
					Slag:   kjedeSlag[namn]})
			case i == 0 && leddMal[namn]:
				// {{prefix|de|ver|haften|t2=…}}
				kode := felt(pos, 0)
				delar := pos[min(1, len(pos)):] // {{af}} hev ingen
				for j, d := range delar {
					if d == "" {
						continue
					}
					switch {
					case namn == "prefix" && j == 0 &&
						!strings.HasSuffix(d, "-"):
						d += "-"
					case namn == "suffix" && j == len(delar)-1 &&
						!strings.HasPrefix(d, "-"):
						d = "-" + d
					}
					t := n["t"+string(rune('1'+j))]
					k.Ledd = append(k.Ledd, Steg{Maal: kodeNamn(kode),
						Kode: kode, Ord: d, Tyding: t, Slag: "ledd"})
				}
			case i == 0 && vedPluss && (namn == "m" ||
				namn == "l" || namn == "mention"):
				// Etter Kjeda: delane det eldste Ordet er laga av.
				kode := felt(pos, 0)
				k.Ledd = append(k.Ledd, Steg{Maal: kodeNamn(kode),
					Kode: kode, Ord: felt(pos, 1),
					Tyding: cmp.Or(gloss, felt(pos, 3)), Slag: "ledd"})
			case namn == "cog":
				kode := felt(pos, 0)
				k.Skyld = append(k.Skyld, Steg{Maal: kodeNamn(kode),
					Kode: kode, Ord: felt(pos, 1), Tyding: gloss,
					Slag: "skyld"})
			case namn == "root" && k.Rot == nil:
				kode := felt(pos, 1)
				k.Rot = &Steg{Maal: kodeNamn(kode), Kode: kode,
					Ord: felt(pos, 2), Tyding: n["id"], Slag: "rot"}
			}
		}
	}
	return k
}

// wiktionaryKjeder les alle Måla på sida, og alle Etymology-bolkane.
func wiktionaryKjeder(sida *wiktionarySida) []Kjede {
	var ut []Kjede
	var maal string
	var bolk []string
	var nr int
	inni := false
	lukk := func() {
		if inni && len(bolk) > 0 {
			k := lesKjede(strings.Join(bolk, "\n"))
			if len(k.Steg)+len(k.Ledd) > 0 {
				k.Maal = cmp.Or(sidemaal[maal], maal)
				k.Nr = nr
				ut = append(ut, k)
			}
		}
		bolk, inni = nil, false
	}
	for _, l := range strings.Split(sida.Parse.Wikitext, "\n") {
		namn, djupn := yverskrift(l)
		switch {
		case djupn == 2:
			lukk()
			maal, nr = namn, 0
		case djupn > 2:
			lukk()
			if strings.HasPrefix(namn, "Etymology") {
				inni = true
				if _, n, ja := strings.Cut(namn, " "); ja {
					nr = int(n[0] - '0')
				}
			}
		case inni:
			bolk = append(bolk, l)
		}
	}
	lukk()
	return ut
}

// kjedeSida er sida hjaa Wiktionary. Ho vert spurd um éin gong, og ligg paa
// disken sidan. Kviler Wiktionary, eller vil han ikkje svara, stend ordet i
// køen (wiktionary_later.go).
func kjedeSida(ctx context.Context, ord string) (*wiktionarySida, error) {
	const frist = 15 * time.Second
	if wiktionarySidaGøymd(ord) {
		ctx, stogg := context.WithTimeout(ctx, frist)
		defer stogg()
		return wiktionaryParse(ctx, ord)
	}
	sida, err := spyrNett(ctx, vakt, "wiktionary", frist,
		func(ctx context.Context) (*wiktionarySida, error) {
			return wiktionaryParse(ctx, ord)
		})
	if erSein(err) {
		later.add(ctx, laterWord{word: ord, page: true})
	}
	return sida, err
}

// kjedeVeg er GET /kjede?ord=…&maal=nynorsk,norrønt
//
// maal er dei maali den som spyrr vil hava, det beste fyrst. Ligg det
// fyrste av deim som hev ei kjeda paa disken, vert ikkje nettet spurt.
// Hev disken ordet, men ikkje den kjeda, spyr me Wiktionary éin gong, og
// berre naar nokon hev trykt paa ordet. Fyre det, og naar nettet ikkje
// svarar, kjem det disken hev, med «late».
func kjedeVeg(w http.ResponseWriter, r *http.Request) {
	ord := strings.TrimSpace(r.URL.Query().Get("ord"))
	if ord == "" {
		http.Error(w, "inkje ord", http.StatusBadRequest)
		return
	}
	disk, finst, nok := kjederPaaDisk(ord, r.URL.Query().Get("maal"))
	kjeder, late := disk, false
	ahead, _ := r.Context().Value(prefetchKey{}).(bool)
	switch {
	case nok:
	case finst && ahead && !wiktionarySidaGøymd(ord):
		late = true
	default:
		sida, err := kjedeSida(r.Context(), ord)
		switch {
		case err == nil:
			kjeder = wiktionaryKjeder(sida)
		case finst:
			late = true
		default:
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(struct {
		Ord    string  `json:"ord"`
		Kjeder []Kjede `json:"kjeder"`
		Late   bool    `json:"late,omitempty"`
	}{ord, kjeder, late})
}
