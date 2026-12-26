package main

import (
	"encoding/json"
	"math/rand"
	"os"
	"strings"
	"testing"

	"aasen/internal/bok"
	"aasen/internal/tagger"
)

// Writes word-class.json for the Kotlin reader. Made-up text only.
func TestWriteKotlinVectors(t *testing.T) {
	type plate struct {
		Class  string `json:"class"`
		Gender string `json:"gender"`
		Lemma  string `json:"lemma"`
		Sense  string `json:"sense"`
		Source string `json:"source"`
	}
	type word struct {
		Block string   `json:"block"`
		Start int      `json:"start"`
		Words []string `json:"words"`
		Index int      `json:"index"`
		Offer []string `json:"offer"`
		Order []string `json:"order"`
	}
	type text struct {
		Dict  string  `json:"dict"`
		Lang  string  `json:"lang"`
		Part  bok.Del `json:"part"`
		Words []word  `json:"words"`
	}
	type look struct {
		Line   uppslagsline `json:"line"`
		Order  []string     `json:"order"`
		Plates []plate      `json:"plates"`
	}
	var ut struct {
		About   string `json:"about"`
		Texts   []text `json:"texts"`
		Lookups []look `json:"lookups"`
	}
	ut.About = "Made by tenar (Go): what the Kotlin reader must also say. " +
		"Made-up text only."
	bl := func(id, kind, lang, pair, s string, start bool) *bok.Blokk {
		return &bok.Blokk{Id: id, Slag: kind, Maal: lang, Par: pair,
			Fyrst: start, Bitar: []bok.Bit{{T: s}}}
	}
	mk := func(maal string, bb ...*bok.Blokk) *bok.Bok {
		return &bok.Bok{Id: "x", Maal: maal, Slag: "book",
			Delar: []bok.Del{{Id: "a1", Blokker: bb}}}
	}
	books := map[string]*bok.Bok{
		"nn": mk("nn",
			bl("b1", "para", "", "", "Katten såg på meg. Ho hadde "+
				"gledd seg til å fara; no regna det, og ho vart våt!", false),
			bl("b2", "verse", "", "", "Eg gjekk meg ut i ro", true),
			bl("b3", "verse", "", "", "og Anna song um hesten", false),
			bl("b4", "verse", "", "", "Kven kviler der?", true),
			bl("b5", "verse", "non", "1", "ek svaf ok vakti", true),
			bl("b6", "verse", "", "1", "eg svav og vakte lenge", true),
			bl("b7", "para", "", "", "Gvelmund-guten åt 3 eple – og "+
				"«gvelva» dei, sa han.", false)),
		"nb": mk("nb", bl("b1", "para", "", "", "Hun liker å bake "+
			"kaker til ham. Etter en stund vil de gå hjem, sier hun.",
			false)),
		"da": mk("da", bl("b1", "speech", "", "", "Han gik ud paa Isen i "+
			"iaftes.\nHvad siger De? Aldrig har jeg ſeet Magen til "+
			"Hund!", false)),
	}
	dict := map[string]string{"nn": "nn", "nb": "nb", "da": "ibsen"}
	klassor := []string{"namnord", "gjerningord", "kjenneord", "biord",
		"pronomen", "preposisjon", "bindeord", "determinativ",
		"eigennamn"}
	r := rand.New(rand.NewSource(4))
	for _, l := range []string{"nn", "nb", "da"} {
		m := books[l]
		b := &Bibliotek{modell: modellar{"x": m}}
		x := text{Dict: dict[l], Lang: l, Part: m.Delar[0]}
		for _, blk := range m.Delar[0].Blokker {
			if blk.Maal == "non" {
				continue
			}
			s := blk.Tekst()
			seen := map[string]int{}
			for _, p := range reOrd.FindAllStringIndex(s, -1) {
				o := s[p[0]:p[1]]
				maal := ""
				if blk.Par != "" {
					maal = l
				}
				set, i := b.setning(o, ordstad{"x", maal, blk.Id, seen[o]})
				seen[o]++
				r.Shuffle(len(klassor), func(i, j int) {
					klassor[i], klassor[j] = klassor[j], klassor[i]
				})
				offer := append([]string{}, klassor[:r.Intn(4)]...)
				x.Words = append(x.Words, word{blk.Id,
					bok.Lengd(s[:p[0]]), set, i, offer,
					tagger.For(l).Les(set, i, offer)})
			}
		}
		ut.Texts = append(ut.Texts, x)
	}
	for _, c := range []struct{ form, hit, src, chain string; order []string }{
		{"meg", "", `[{"kjelde":"ordbokapi","uppslag":[
			{"lemma":"gvek","klassa":"namnord","kjoen":"hankjøn","tydingar":["ein gvek"]},
			{"lemma":"mige","klassa":"gjerningord","tydingar":["gvo"]},
			{"lemma":"eg","klassa":"pronomen","tydingar":["talaren","den som skriv"]}]}]`,
			`[["norrønt","mik","meg"],["urgermansk","*mek",""]]`,
			[]string{"pronomen", "bindeord", "gjerningord"}},
		{"husa", "hus", `[{"kjelde":"naob","uppslag":[
			{"lemma":"hu","klassa":"namnord","tydingar":["ei gvolva"]}]},
			{"kjelde":"dansk","uppslag":[
			{"lemma":"hus","klassa":"namnord","kjoen":"inkjekjøn"},
			{"lemma":"huse","klassa":"gjerningord"}]},
			{"kjelde":"aasen","uppslag":[
			{"lemma":"hus","klassa":"namnord","tydingar":["bygning til aa bu i; heim; ` +
			`ei lang tyding som ikkje fær plass paa den same lina som dei andre; meir"]},
			{"lemma":"","klassa":"biord","tydingar":["gvelvt"]},
			{"lemma":"laus","klassa":"","tydingar":["utan klassa"]}]}]`, `[]`,
			[]string{"gjerningord", "namnord"}},
		{"han", "", `[{"kjelde":"wiktionary","linor":["berre ei lina"]},
			{"kjelde":"ordbokapi","linor":["Nynorskordboka  pronomen, hankjøn","1. den mannen:","2. anna"]}]`,
			`[]`, nil},
		{"gvelv", "", `[]`, `[["norrønt","hvelf","gvelv"]]`, nil},
	} {
		s := Ordside{Ord: c.form, Form: c.hit, Rekkja: c.order}
		if err := json.Unmarshal([]byte(c.src), &s.Kjelder); err != nil {
			t.Fatal(err)
		}
		var ch [][3]string
		json.Unmarshal([]byte(c.chain), &ch)
		for _, k := range ch {
			s.Kjede = append(s.Kjede, Kjedeledd{k[0], k[1], k[2]})
		}
		x := look{Line: ordform{"nn", c.form}.line(s), Order: c.order}
		if x.Order == nil {
			x.Order = []string{}
		}
		for _, p := range s.Plator() {
			x.Plates = append(x.Plates, plate{p.Klassa, p.Kjoen, p.Lemma,
				p.Tyding, p.Kjelda})
		}
		ut.Lookups = append(ut.Lookups, x)
	}
	var sb strings.Builder
	e := json.NewEncoder(&sb)
	e.SetEscapeHTML(false)
	e.SetIndent("", " ")
	if err := e.Encode(ut); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv("KOTLIN_VECTORS"), []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}
