package kaikki

import (
	"io"
	"reflect"
	"strings"
	"testing"
)

// Invented words, in the shape of the download.
const sample = `{"word":"gvelfr","lang":"Old Norse","lang_code":"non","pos":"noun","etymology_number":"2","etymology_templates":[{"name":"inh","args":{"1":"non","2":"gem-pro","3":"*gvelfaz","id":"x"}}],"forms":[{"form":"gvelfs","tags":["genitive"]},{"form":"strong","source":"declension","tags":["table-tags"]},{"form":"a-stem","source":"declension","tags":["class"]},{"form":"gvelf","source":"declension","tags":["accusative","indefinite","singular"]},{"form":"-","source":"declension","tags":["dative"]}],"senses":[{"glosses":["vault"],"raw_glosses":["(rare) vault"],"tags":["masculine"],"examples":[{"text":"gvelfr er"}]},{"tags":["no-gloss"]}]}

{"word":"snurpr","lang":"Old Norse","lang_code":"non","pos":"adj","etymology_number":1,"inflection_templates":[{"name":"non-decl-cell","args":{"1":"snurpr","2":"nsm","3":"str"}},{"name":"non-decl-cell","args":{"1":"snurpum, snyrpum","2":"dp","3":"str"}},{"name":"non-decl-cell","args":{"1":"snurpi","2":"nsm","3":"wk"}}],"senses":[{"glosses":["wry"]}]}
{"word":"Gvelv","lang":"Norwegian Nynorsk","lang_code":"nn","pos":"name","senses":[{"glosses":["a place"]}]}`

func TestRead(t *testing.T) {
	var got []Article
	err := Read(strings.NewReader(sample), func(a Article) error {
		got = append(got, a)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []Article{
		{Word: "gvelfr", Code: "non", Lang: "Old Norse", Pos: "Noun",
			Gender: "masculine", EtymologyNr: 2,
			Etymology: []string{"{{inh|non|gem-pro|*gvelfaz}}"},
			Senses: []Sense{{Gloss: "vault",
				Examples: []string{"gvelfr er"}}},
			Tables: [][]Form{{{"gvelf",
				[]string{"accusative", "indefinite", "singular"}}}}},
		{Word: "snurpr", Code: "non", Lang: "Old Norse",
			Pos: "Adjective", EtymologyNr: 1,
			Senses: []Sense{{Gloss: "wry"}},
			Tables: [][]Form{{
				{"snurpr", []string{"nominative", "singular",
					"masculine"}},
				{"snurpum", []string{"dative", "plural"}},
				{"snyrpum", []string{"dative", "plural"}}}}},
		{Word: "Gvelv", Code: "nn", Lang: "Norwegian Nynorsk",
			Pos: "Proper noun", Senses: []Sense{{Gloss: "a place"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got\n%+v\nwant\n%+v", got, want)
	}
}

// Danish tables are not used. An Icelandic verb has its principal parts
// from the heading, as the extract has lost what the cells mean. A participle's
// table is no help.
func TestReadNeighbours(t *testing.T) {
	const in = `{"word":"gvelve","lang":"Danish","lang_code":"da","pos":"noun","forms":[{"form":"","source":"declension","tags":["table-tags"]},{"form":"gvelves","source":"declension","tags":["genitive"]}],"senses":[{"glosses":["plural of gvelv"],"form_of":[{"word":"gvelv"}]}]}
{"word":"gvelva","lang":"Icelandic","lang_code":"is","pos":"verb","forms":[{"form":"gvelvdi","tags":["indicative","past","singular","third-person"]},{"form":"gvolf","tags":["alternative","past"]},{"form":"gvelft","tags":["supine"]},{"form":"","source":"conjugation","tags":["table-tags"]},{"form":"gvelvi","source":"conjugation","tags":["error-unrecognized-form","singular"]},{"form":"gvelfdur","source":"conjugation","tags":["masculine","nominative","singular"]}]}
{"word":"gvulva","lang":"Icelandic","lang_code":"is","pos":"verb","forms":[{"form":"gvulvdi","tags":["past"]},{"form":"","source":"conjugation","tags":["table-tags"]},{"form":"gvulvar","source":"conjugation","tags":["indicative","present"]}]}`
	var got []Article
	if err := Read(strings.NewReader(in), func(a Article) error {
		got = append(got, a)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if a := got[0]; a.Tables != nil || a.Senses[0].FormOf != "gvelv" {
		t.Errorf("gvelve: %+v", a)
	}
	want := [][]Form{{{"gvelva", []string{"infinitive"}},
		{"gvelvdi", []string{"indicative", "past", "singular",
			"third-person"}}, {"gvelft", []string{"supine"}}}}
	if !reflect.DeepEqual(got[1].Tables, want) {
		t.Errorf("gvelva: %+v", got[1].Tables)
	}
	want = [][]Form{{{"gvulvar", []string{"indicative", "present"}}}}
	if !reflect.DeepEqual(got[2].Tables, want) {
		t.Errorf("gvulva: %+v", got[2].Tables)
	}
}

func TestWrite(t *testing.T) {
	var articles, index strings.Builder
	count, err := Write([]io.Reader{strings.NewReader(sample)},
		&articles, &index)
	if err != nil {
		t.Fatal(err)
	}
	if count["Old Norse"] != 2 || count["Norwegian Nynorsk"] != 1 {
		t.Errorf("count: %v", count)
	}
	if !strings.HasPrefix(index.String(), "nn\tgvelv\t") ||
		!strings.Contains(index.String(), "\nnon\tgvelfr\t0\n") {
		t.Errorf("index:\n%s", index.String())
	}
}

func TestReadBadLine(t *testing.T) {
	err := Read(strings.NewReader(sample+"\n{half"),
		func(Article) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "line 5") {
		t.Errorf("got %v", err)
	}
}

// A Dutch noun has its plural and diminutive from the heading, and every
// gender: they give the article.
func TestReadDutch(t *testing.T) {
	const in = `{"word":"gvuis","lang":"Dutch","lang_code":"nl","pos":"noun","forms":[{"form":"gvuizen","tags":["plural"]},{"form":"gvuisje","tags":["diminutive","neuter"]},{"form":"gvuys","tags":["alternative","plural"]},{"form":"-","tags":["plural"]}],"senses":[{"glosses":["a"],"tags":["masculine"]},{"glosses":["b"],"tags":["neuter","masculine"]},{"glosses":["alt"],"tags":["feminine"],"alt_of":[{"word":"x"}]}]}
{"word":"gvuisje","lang":"Dutch","lang_code":"nl","pos":"noun","senses":[{"glosses":["diminutive of gvuis"],"tags":["neuter"],"form_of":[{"word":"gvuis"}]}]}
{"word":"gversenen","lang":"Dutch","lang_code":"nl","pos":"noun","senses":[{"glosses":["brain"],"tags":["plural","plural-only"]}]}`
	var got []Article
	if err := Read(strings.NewReader(in), func(a Article) error {
		got = append(got, a)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	want := [][]Form{{{"gvuizen", []string{"plural"}},
		{"gvuisje", []string{"diminutive", "neuter"}}}}
	if !reflect.DeepEqual(got[0].Tables, want) {
		t.Errorf("tables: %+v", got[0].Tables)
	}
	for i, g := range []string{"masculine/neuter", "neuter",
		"plural-only"} {
		if got[i].Gender != g {
			t.Errorf("%s: %q, want %q", got[i].Word, got[i].Gender, g)
		}
	}
}
