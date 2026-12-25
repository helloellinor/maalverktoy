package spraakbanken

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Invented words, in the shape of the downloads.
const (
	saldo = `<LexicalResource><Lexicon><feat att="language" val="swe"/>
<LexicalEntry><Lemma><FormRepresentation><feat att="writtenForm" val="gvälva"/><feat att="lemgram" val="gvälva..vb.1"/></FormRepresentation></Lemma>
<WordForm><feat att="writtenForm" val="gvälvat"/><feat att="msd" val="sup aktiv"/></WordForm>
<WordForm><feat att="writtenForm" val="gvälv"/><feat att="msd" val="ci"/></WordForm>
<WordForm><feat att="writtenForm" val="sig"/><feat att="msd" val="inf aktiv 1:2-2"/></WordForm></LexicalEntry>
<LexicalEntry><Lemma><FormRepresentation><feat att="writtenForm" val="gvälva på"/><feat att="lemgram" val="gvälva_på..vbm.1"/></FormRepresentation></Lemma></LexicalEntry>
<LexicalEntry><Lemma><FormRepresentation><feat att="writtenForm" val="snurf"/><feat att="lemgram" val="snurf..nn.1"/></FormRepresentation></Lemma></LexicalEntry>
<LexicalEntry><Lemma><FormRepresentation><feat att="writtenForm" val="snurv"/><feat att="lemgram" val="snurv..nn.1"/></FormRepresentation></Lemma></LexicalEntry>
</Lexicon></LexicalResource>`
	dalin = `<?xml version='1.0' encoding='utf-8'?><LexicalResource><Lexicon>
<LexicalEntry><Lemma><FormRepresentation><feat att="lemgram" val="dalinm--gvelfva_sig..vb.1"/><feat att="writtenForm" val="gvelfva_sig"/><feat att="gram" val="v. r. 1."/></FormRepresentation></Lemma>
<Sense id="d1"><Definition><feat att="text" val="Göra rund."/><feat att="text" val="G. ett tak."/></Definition><SenseExample><feat att="text" val="G. in."/></SenseExample><feat att="lbl" val="syn."/><feat att="syn" val="Runda"/><feat att="syn" val=" "/></Sense>
<Sense id="d2"><feat att="usg" val="(i musik)"/><SenseRelation targets="d1"><feat att="type" val="subSense"/></SenseRelation></Sense></LexicalEntry>
<LexicalEntry><Lemma><FormRepresentation><feat att="lemgram" val="dalinm--gvelfva..vb.1"/><feat att="writtenForm" val="gvelfva"/><feat att="usg" val="(sjöf.) Vända."/></FormRepresentation></Lemma><WordForm><feat att="inflected" val="Gvulfvo ; pl. "/><feat att="inflected" val="har i folkspråket Gvulf"/><feat att="inflected" val="-tiker"/></WordForm></LexicalEntry>
<LexicalEntry><Lemma><FormRepresentation><feat att="lemgram" val="dalinm--snurf..nn.1"/><feat att="writtenForm" val="snurf"/></FormRepresentation></Lemma><RelatedForm><feat att="se" val="Gvelf"/></RelatedForm></LexicalEntry>
</Lexicon></LexicalResource>`
	soederwall = `<LexicalResource><Lexicon>
<LexicalEntry><Lemma><FormRepresentation><feat att="partOfSpeech" val="nn" /><feat att="lemgram" val="fsvm--gvälwer..e.1" /><feat att="writtenForm" val="gvälwer" /></FormRepresentation></Lemma>
<WordForm><feat att="writtenForm" val="gwelffwer RK 1: 151, 512 . " /><feat att="gram" val="pl." /><feat att="writtenForm" val="-ar LB 3: 62 . " /><feat att="V0ISA**" val="gvolfwer . " /><feat att="writtenForm" val="gvälwa gardher , " /></WordForm>
<Sense id="s1"><Definition><feat att="text" val=" L." /></Definition></Sense>
<Sense id="s2"><feat att="text" val="1) " /><Definition><feat att="text" val="valf, båge.  &amp;quot; een . . . gwelffwer af sten &amp;quot; KS 40 (104, 43) . annat ord  Bil 7 .  &amp;quot; j gvälwe &amp;quot; ib 41." /></Definition></Sense></LexicalEntry>
</Lexicon></LexicalResource>`
)

func TestWrite(t *testing.T) {
	var articles, index strings.Builder
	count, err := Write(strings.NewReader(saldo), strings.NewReader(dalin),
		strings.NewReader(soederwall), &articles, &index)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(count,
		map[string]int{Forms: 4, Dalin: 3, Soederwall: 1}) {
		t.Errorf("count: %v", count)
	}

	var got []Article
	for _, line := range strings.Split(
		strings.TrimSpace(articles.String()), "\n") {
		var a Article
		if err := json.Unmarshal([]byte(line), &a); err != nil {
			t.Fatal(err)
		}
		got = append(got, a)
	}
	want := []Article{
		{Word: "gvälva", Pos: "verb"},
		{Word: "snurf", Pos: "substantiv"},
		{Word: "snurv", Pos: "substantiv"},
		{Word: "gvelfva sig", Pos: "verb", Gram: "v. r. 1.",
			Senses: []Sense{{
				Text:     "(i musik) Göra rund. syn. Runda",
				Examples: []string{"G. ett tak.", "G. in."}}}},
		{Word: "gvelfva", Pos: "verb",
			Senses: []Sense{{Text: "(sjöf.) Vända."}}},
		{Word: "gvälva", Pos: "verb"},
		{Word: "snurf", Pos: "substantiv",
			Senses: []Sense{{Text: "se Gvelf"}}},
		{Word: "gvälwer", Pos: "substantiv",
			Senses: []Sense{{Text: "valf, båge.", Examples: []string{
				"een … gwelffwer af sten (KS 40 (104, 43))",
				"j gvälwe (ib 41)"}}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("articles:\n%+v\nwant\n%+v", got, want)
	}

	var keys []string
	for _, line := range strings.Split(
		strings.TrimSpace(index.String()), "\n") {
		keys = append(keys, line[:strings.LastIndex(line, "\t")])
	}
	// «gvelfva» is «gvälva» today. «snurf» is still a word, so it is
	// left alone.
	if want := []string{"dalin\tgvelfva", "dalin\tgvelfva sig",
		"dalin\tgvälva", "dalin\tsnurf",
		"form\tgvelfva", "form\tgvelfvat", "form\tgvulfvo",
		"form\tgvulvo", "form\tgvälva", "form\tgvälvat", "form\tsnurf", "form\tsnurv",
		"soederwall\tgvolfwer", "soederwall\tgvälwer",
		"soederwall\tgwelffwer"}; !slices.Equal(keys, want) {
		t.Errorf("index: %q", keys)
	}
}

func TestSpelling(t *testing.T) {
	w := words{heads: map[string]map[string][]string{},
		verbs: map[string]string{}}
	for _, a := range [][]string{{"avisa", "verb"}, {"avvisa", "verb"},
		{"ge", "verb", "giva"}, {"vilken", "pronomen"},
		{"hel", "adjektiv"}, {"häl", "substantiv"}} {
		w.add(Article{Word: a[0], Pos: a[1]}, append(a[2:], a[0]))
	}
	for _, c := range [][4]string{
		{"afvisa", "verb", "avvisa", "avvisa"},
		{"gifva", "verb", "giva", "ge"},
		{"hvilken", "substantiv", "vilken", "vilken"}, // wrong in the file
		{"hel", "adjektiv", "", ""},
		{"gifva", "substantiv", "", ""},
	} {
		m, h := w.spelling(Article{Word: c[0], Pos: c[1]})
		if m != c[2] || h != c[3] {
			t.Errorf("%s: %s under %s", c[0], m, h)
		}
	}
}

func TestRespell(t *testing.T) {
	for _, c := range [][4]string{
		{"kvinnorna", "kvinna", "qvinna", "qvinnorna"},
		{"vita", "vit", "hvit", "hvita"},
		{"världen", "värld", "verld", "verlden"},
		{"havet", "hav", "haf", "hafvet"},
		{"havs", "hav", "haf", "hafs"},
		{"levde", "leva", "lefva", "lefde"},
		{"skrev", "skriva", "skrifva", "skref"},
		{"övergav", "övergiva", "öfvergifva", "öfvergaf"},
		{"avvisar", "avvisa", "afvisa", "afvisar"},
		{"gick", "gäva", "gefva", "gick"},
	} {
		if got := respell(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("%s: %s, want %s", c[0], got, c[3])
		}
	}
}
