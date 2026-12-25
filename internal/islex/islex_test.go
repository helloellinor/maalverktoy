package islex

import (
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// Invented words, in the shape of the download.
const sample = `<?xml version="1.0" encoding="UTF-8"?>
<LexicalResource><Lexicon><feat att="language" val="isl"/>
<LexicalEntry id="islex_1">
 <feat att="partOfSpeech" val="noun"/>
 <Lemma><feat att="writtenForm" val="Gvelfur"/></Lemma>
 <WordForm><feat att="writtenForm" val="Gvelfur"/>
  <feat att="grammaticalGender" val="m"/></WordForm>
 <Sense>
  <Sense><feat att="writtenForm" val="Gvelfur"/>
   <text language="isl">stórt</text>
   <Equivalent language="nno" writtenForm="gvelv"/>
   <Equivalent language="nno" writtenForm=" gvelv
     "/>
   <Equivalent language="swe" writtenForm="gvälv"/>
   <Sense><text language="swe">ålderdomligt</text>
    <Equivalent language="swe" writtenForm="gvalv"/></Sense>
   <SenseExample><text language="isl">gvelfur er hér</text>
    <Equivalent language="nno" writtenForm="gvelven er her"/>
   </SenseExample>
  </Sense>
  <Sense><feature att="subjectField"><text language="isl">plupp</text>
   </feature><Equivalent language="nno" writtenForm="plupp"/></Sense>
  <SemanticIdiomaticity><text language="isl">í gvelf</text>
   <Equivalent language="nno" writtenForm="på snei"/>
  </SemanticIdiomaticity>
 </Sense>
</LexicalEntry>
<LexicalEntry id="islex_2">
 <feat att="partOfSpeech" val="verb"/>
 <Lemma><feat att="writtenForm" val="snurpa"/></Lemma>
 <Sense><Equivalent language="nno" writtenForm="snurpa"/>
  <Sense><Equivalent language="swe" writtenForm="snörpa"/></Sense>
  <Equivalent language="nno" writtenForm="gvelv"/></Sense>
</LexicalEntry>
<LexicalEntry id="islex_3">
 <feat att="partOfSpeech" val="noun"/>
 <Lemma><feat att="writtenForm" val="snei"/></Lemma>
 <Sense><VerbPhrase><text language="isl">á snei</text>
  <Equivalent language="nno" writtenForm="på snei"/></VerbPhrase></Sense>
</LexicalEntry>
</Lexicon></LexicalResource>`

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
		{Flid: 1, Ord: "Gvelfur", Ordklasse: "noun", Kjoen: "m", Bruk: 2,
			Tydingar: []Sense{
				{Tekst: "stórt",
					Jamningar: map[string][]string{
						"nno": {"gvelv"}, "swe": {"gvälv"}},
					Doeme: []Example{{Isl: "gvelfur er hér",
						Jamningar: map[string]string{
							"nno": "gvelven er her"}}},
					Under: []Sense{{Tekst: "ålderdomligt",
						Jamningar: map[string][]string{
							"swe": {"gvalv"}}}}},
				{Merke: "plupp", Jamningar: map[string][]string{
					"nno": {"plupp"}}},
			}},
		// Equivalents of its own: one meaning, with a narrower use.
		{Flid: 2, Ord: "snurpa", Ordklasse: "verb", Tydingar: []Sense{
			{Jamningar: map[string][]string{"nno": {"snurpa", "gvelv"}},
				Under: []Sense{{Jamningar: map[string][]string{
					"swe": {"snörpa"}}}}}}},
		// Nothing but a phrase: no meaning.
		{Flid: 3, Ord: "snei", Ordklasse: "noun", Bruk: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got\n%+v\nwant\n%+v", got, want)
	}
}

func TestWrite(t *testing.T) {
	var articles, index strings.Builder
	n, err := Write(strings.NewReader(sample), &articles, &index)
	if err != nil || n != 3 {
		t.Fatal(n, err)
	}
	var keys []string
	for _, line := range strings.Split(
		strings.TrimSpace(index.String()), "\n") {
		f := strings.Split(line, "\t")
		keys = append(keys, f[0]+" "+f[1])
		for _, at := range strings.Split(f[2], ",") {
			i, err := strconv.Atoi(at)
			if err != nil || !strings.HasPrefix(
				articles.String()[i:], `{"flid":`) {
				t.Errorf("%s: %s is not where an article starts",
					line, at)
			}
		}
	}
	want := "isl gvelfur,isl snei,isl snurpa,nno gvelv,nno plupp," +
		"nno snurpa,swe gvalv,swe gvälv,swe snörpa"
	if got := strings.Join(keys, ","); got != want {
		t.Errorf("index\n%s\nwant\n%s", got, want)
	}
}

func TestReadBadEntry(t *testing.T) {
	bad := strings.Replace(sample, "islex_2", "x", 1)
	err := Read(strings.NewReader(bad), func(Article) error { return nil })
	if err == nil {
		t.Error("an entry without a number was let through")
	}
}
