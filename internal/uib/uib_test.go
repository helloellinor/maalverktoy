package uib

import (
	"io"
	"reflect"
	"strings"
	"testing"
)

const concepts = `{"id":"nn","concepts":{
"norr.":{"class":"language","expansion":"norrønt"},
"t_d":{"class":null,"expansion":"til dømes"},
"d_e":{"class":null,"expansion":"d_e"}}}`

// Invented words, in the shape of the download.
const sample = `{"7": {"lemmas":[
 {"lemma":"skjomre","hgno":2,"paradigm_info":[
  {"tags":["NOUN","Fem"],"to":null,"inflection":[
   {"tags":["Sing","Ind"],"word_form":"skjomre"},
   {"tags":["Sing","Def"],"word_form":"skjomra"},
   {"tags":["Plur","Ind"],"word_form":null}]},
  {"tags":["NOUN","Fem"],"to":null,"inflection":[
   {"tags":["Sing","Ind"],"word_form":"skjomre"},
   {"tags":["Sing","Def"],"word_form":"skjomra"}]},
  {"tags":["NOUN","Masc"],"to":"2012-01-01","inflection":[
   {"tags":["Sing","Def"],"word_form":"skjomren"}]}]},
 {"lemma":"skjumre","hgno":2,"paradigm_info":[]}],
 "body":{
 "pronunciation":[{"type_":"pronunciation","content":"sjåmˊre","items":[]}],
 "etymology":[
  {"type_":"etymology_language","content":"$ $ ‘glo’","items":[
   {"type_":"language","id":"norr."},{"type_":"usage","text":"skjǫmra",
    "content":[]}]},
  {"type_":"etymology_reference","content":"av $","items":[
   {"type_":"article_ref","lemmas":[{"lemma":"skjom"}]}]}],
 "definitions":[{"type_":"definition","id":1,"elements":[
  {"type_":"definition","id":2,"elements":[
   {"type_":"explanation","content":"tynt $ over vatn","items":[
    {"type_":"article_ref","word_form":"glimet",
     "lemmas":[{"lemma":"glim"}]}]},
   {"type_":"explanation","content":"$ $ L $","items":[
    {"type_":"entity","id":"t_d"},{"type_":"entity","id":"d_e"},
    {"type_":"fraction","numerator":1,"denominator":"4"}]},
   {"type_":"example","quote":{"content":"ei $ låg der","items":[
     {"type_":"usage","text":"skjomre"}]},
    "explanation":{"content":"ho låg","items":[]}},
   {"type_":"definition","id":3,"sub_definition":true,"elements":[
    {"type_":"explanation","content":"halvljos, $, 5 $","items":[
     {"type_":"usage","text":"SK$","items":[
      {"type_":"subscript","text":"2"}]}]}]}]},
  {"type_":"definition","id":4,"elements":[
   {"type_":"example","quote":{"content":"skjomra $ glo","items":[
    {"type_":"quote_inset","content":" ($ ","items":[
     {"type_":"entity","id":"t_d"}]}]}}]},
  {"type_":"sub_article","lemmas":["i skjomra"],"article":{
   "lemmas":[{"lemma":"[i|på] skjomra"}],"body":{"definitions":[
    {"type_":"definition","id":2,"elements":[
     {"type_":"explanation","content":"så vidt","items":[]}]}]}}},
  {"type_":"compound_list","elements":[]}]}]}},
"8": {"lemmas":[],"body":{}},
"10": {"lemmas":[{"lemma":"[gå|stå] i skjom","paradigm_info":[
 {"tags":["EXPR"],"to":null,"inflection":[]}]}],"body":{}},
"11": {"lemmas":[{"lemma":"skjommen","paradigm_info":[
 {"tags":[],"inflection_group":"ADJ_regular","inflection":[]}]}],
 "body":{}},
"9": {"lemmas":[{"lemma":"plure","paradigm_info":[
 {"tags":["VERB"],"to":null,"inflection":[
  {"tags":["Inf"],"word_form":"plure"}]}]}],
 "body":{"definitions":[]}}}`

func read(t *testing.T, s string) []Article {
	t.Helper()
	c, err := ReadConcepts(strings.NewReader(concepts))
	if err != nil {
		t.Fatal(err)
	}
	var out []Article
	err = Read(strings.NewReader(s), c, func(a Article) error {
		out = append(out, a)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRead(t *testing.T) {
	want := []Article{{
		ID:        7,
		Lemmas:    []string{"skjomre", "skjumre"},
		Homograph: 2,
		Class:     "namnord",
		Gender:    "hokjøn",
		Say:       "sjåmˊre",
		Origin:    "norrønt skjǫmra ‘glo’; av skjom",
		Senses: []Sense{
			{Text: "tynt glimet over vatn; til dømes d e L 1/4",
				Examples: []string{"ei skjomre låg der (ho låg)"},
				Under:    []Sense{{Text: "halvljos, SK2, 5 $"}}},
			{Examples: []string{"skjomra (til dømes glo"}},
		},
		Phrases: []Phrase{{"i/på skjomra", []Sense{{Text: "så vidt"}}}},
		Tables: []Table{{Lemma: "skjomre", Gender: "hokjøn", Forms: []Form{
			{Form: "skjomre", Tags: "Sing Ind"},
			{Form: "skjomra", Tags: "Sing Def"}}}},
		Old: []string{"skjomren"},
	}, {
		ID: 10, Lemmas: []string{"gå/stå i skjom"}, Class: "uttrykk",
	}, {
		ID: 11, Lemmas: []string{"skjommen"}, Class: "kjenneord",
	}, {
		ID: 9, Lemmas: []string{"plure"}, Class: "gjerningord",
		Tables: []Table{{Lemma: "plure",
			Forms: []Form{{Form: "plure", Tags: "Inf"}}}},
	}}
	got := read(t, sample)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// A download that was cut short is an error, wherever the cut is.
func TestCutShort(t *testing.T) {
	c := Concepts{}
	none := func(Article) error { return nil }
	for _, n := range []int{0, 1, 5, 300, len(sample) - 1} {
		if Read(strings.NewReader(sample[:n]), c, none) == nil {
			t.Errorf("%d bytes were taken for the whole", n)
		}
	}
	if Read(strings.NewReader(`[]`), c, none) == nil {
		t.Error("a list was taken for articles")
	}
}

func TestStops(t *testing.T) {
	n := 0
	err := Read(strings.NewReader(sample), Concepts{},
		func(Article) error { n++; return io.ErrClosedPipe })
	if err != io.ErrClosedPipe || n != 1 {
		t.Errorf("%v after %d", err, n)
	}
}

func TestGenderOf(t *testing.T) {
	for want, all := range map[string][]string{
		"": nil, "hankjøn": {"hankjøn"},
		"samkjøn":           {"hokjøn", "hankjøn"},
		"hankjøn/inkjekjøn": {"inkjekjøn", "hankjøn"},
	} {
		if got := genderOf(all); got != want {
			t.Errorf("%v: %q, want %q", all, got, want)
		}
	}
}
