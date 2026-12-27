package inflection

import (
	"encoding/json"
	"slices"
	"testing"

	"aasen/vectors"
)

// The words are invented, but for last parts that are in the lists.
func TestChoose(t *testing.T) {
	noun := func(lemma, def, pl, plDef string) Table {
		return Table{Lemma: lemma, Def: def, Plural: pl, PluralDef: plDef}
	}
	masculine := func(w string) []Table {
		return []Table{noun(w, w+"en", w+"ar", w+"ane"),
			noun(w, w+"en", w+"er", w+"ene")}
	}
	verb := func(lemma, pres, past, part string) Table {
		return Table{Lemma: lemma, Present: pres, Past: past,
			Participle: part}
	}
	for _, c := range []struct {
		name, lang, class string
		tables            []Table
		want              []string // nil: ours
		is                int
	}{
		{"-ir in Old Norse", "nn", "namnord", masculine("fvagjest"), nil, 1},
		{"-aðr is one of them", "nn", "namnord", masculine("fvanad"), nil, 1},
		{"nothing known, masculine", "nn", "namnord", masculine("gvusk"),
			nil, 0},
		{"always -ar", "nn", "namnord", masculine("fvagjest"),
			[]string{"ar"}, 0},
		{"always -er", "nn", "namnord", masculine("gvusk"),
			[]string{"er"}, 1},
		{"-ar in Old Norse, feminine", "nn", "namnord", []Table{
			noun("fvareim", "fvareima", "fvareimer", "fvareimene"),
			noun("fvareim", "fvareima", "fvareimar", "fvareimane")}, nil, 1},
		{"feminine, and its own plural", "nn", "namnord", []Table{
			noun("gvokk", "gvokken", "gvokkar", "gvokkane"),
			noun("gvokk", "gvokka", "gvokker", "gvokkene")}, nil, 1},
		{"feminine wins over -ar", "nn", "namnord", []Table{
			noun("gvokk", "gvokken", "gvokkar", "gvokkane"),
			noun("gvokk", "gvokka", "gvokker", "gvokkene")},
			[]string{"ar"}, 1},
		{"masculine", "nn", "namnord", []Table{
			noun("gvokk", "gvokka", "gvokker", "gvokkene"),
			noun("gvokk", "gvokken", "gvokkar", "gvokkane")},
			[]string{"m"}, 1},
		{"feminine or neuter: as the dictionary", "nn", "namnord", []Table{
			noun("gvøyr", "gvøyret", "gvøyr", "gvøyra"),
			noun("gvøyr", "gvøyra", "gvøyrer", "gvøyrene")}, nil, 0},
		{"another vowel", "nn", "namnord", []Table{
			noun("gvarn", "gvarnet", "gvarn", "gvarna"),
			noun("gvarn", "gvarnet", "gvorn", "gvorna")}, nil, 1},
		{"no other vowel", "nn", "namnord", []Table{
			noun("gvus", "gvusa", "gvyser", "gvysene"),
			noun("gvus", "gvusa", "gvus", "gvusene")},
			[]string{"no-umlaut"}, 1},
		{"a foreign plural is not umlaut", "nn", "namnord", []Table{
			noun("gvonto", "gvontoen", "gvontoar", "gvontoane"),
			noun("gvonto", "gvontoen", "gvonti", "gvontiane")}, nil, 0},
		{"a-verb", "nn", "gjerningord", []Table{
			verb("gvuke", "gvuker", "gvukte", "gvukt"),
			verb("gvuke", "gvukar", "gvuka", "gvuka")}, nil, 1},
		{"no a-verb in Old Norse", "nn", "gjerningord", []Table{
			verb("fvafeste", "fvafestar", "fvafesta", "fvafesta"),
			verb("fvafeste", "fvafester", "fvafeste", "fvafest")}, nil, 1},
		{"-er goes with it", "nn", "gjerningord", []Table{
			verb("fvaflytte", "fvaflyttar", "fvaflytte", "fvaflytt"),
			verb("fvaflytte", "fvaflytter", "fvaflytte", "fvaflytt")}, nil, 1},
		{"strong", "nn", "gjerningord", []Table{
			verb("gva", "gvar", "gvok", "gvatt"),
			verb("gva", "gvek", "gvok", "gveke")}, nil, 1},
		{"weak", "nn", "gjerningord", []Table{
			verb("gva", "gvek", "gvok", "gveke"),
			verb("gva", "gvar", "gvok", "gvatt")}, []string{"weak"}, 1},
		{"adjective", "nn", "kjenneord", []Table{
			{Lemma: "gvopen", Neuter: "gvopent"},
			{Lemma: "gvopen", Neuter: "gvope"}}, nil, 1},
		{"feminine in Nynorsk", "nb", "namnord", []Table{
			noun("fvajente", "fvajenten", "fvajenter", "fvajentene"),
			noun("fvajente", "fvajenta", "fvajenter", "fvajentene")}, nil, 1},
		{"not feminine there", "nb", "namnord", []Table{
			noun("gvokk", "gvokka", "gvokker", "gvokkene"),
			noun("gvokk", "gvokken", "gvokker", "gvokkene")}, nil, 1},
		{"never with -ing", "nb", "namnord", []Table{
			noun("gvikning", "gvikninga", "gvikninger", "gvikningene"),
			noun("gvikning", "gvikningen", "gvikninger", "gvikningene")},
			nil, 1},
		{"neuter plural", "nb", "namnord", []Table{
			noun("gvus", "gvuset", "gvus", "gvusa"),
			noun("gvus", "gvuset", "gvus", "gvusene")}, nil, 1},
		{"children", "nb", "namnord", []Table{
			noun("gvubarn", "gvubarnet", "gvubarn", "gvubarnene"),
			noun("gvubarn", "gvubarnet", "gvubarn", "gvubarna")}, nil, 1},
		{"eyes", "nb", "namnord", []Table{
			noun("gvuøye", "gvuøyet", "gvuøyer", "gvuøya"),
			noun("gvuøye", "gvuøyet", "gvuøyer", "gvuøyene"),
			noun("gvuøye", "gvuøyet", "gvuøyne", "gvuøynene")}, nil, 2},
		{"eyes, always -ene", "nb", "namnord", []Table{
			noun("gvuøye", "gvuøyet", "gvuøyer", "gvuøyene"),
			noun("gvuøye", "gvuøyet", "gvuøyne", "gvuøynene")},
			[]string{"def-ene"}, 1},
		{"-et", "nb", "gjerningord", []Table{
			verb("gvaste", "gvaster", "gvasta", "gvasta"),
			verb("gvaste", "gvaster", "gvastet", "gvastet")}, nil, 1},
		{"one table", "nn", "namnord", masculine("gvusk")[:1], nil, 0},
		{"no table", "nn", "namnord", nil, nil, 0},
	} {
		marks := Marks(c.lang, c.class, c.tables)
		if got := Choose(marks, Valid(c.lang, c.want),
			Ours(c.lang, marks)); got != c.is {
			t.Errorf("%s: table %d, want %d; marks %v", c.name, got, c.is,
				marks)
		}
	}
}

func TestOurs(t *testing.T) {
	for _, c := range []struct {
		lang  string
		marks [][]string
		is    int
	}{
		{"nn", nil, -1}, {"nn", [][]string{{"er"}}, -1},
		{"nn", [][]string{{"ar"}, {"er", "norse"}}, 1},
		{"nb", [][]string{{"usual-def"}, {"usual-def"}}, 0},
	} {
		if got := Ours(c.lang, c.marks); got != c.is {
			t.Errorf("%v: %d", c.marks, got)
		}
	}
}

// A word that is only in the plural has no gender to choose.
func TestOnlyPlural(t *testing.T) {
	got := Marks("nb", "namnord", []Table{
		{Lemma: "gvøns", Plural: "gvøns", PluralDef: "gvønsa"},
		{Lemma: "gvøns", Plural: "gvøns", PluralDef: "gvønsene"}})
	if Ours("nb", got) != 1 || slices.Contains(got[0], "m") {
		t.Errorf("%v", got)
	}
}

// A mark that all the tables have is no help in choosing.
func TestMarksSetApart(t *testing.T) {
	got := Marks("nn", "namnord", []Table{
		{Lemma: "gvusk", Def: "gvusken", Plural: "gvuskar"},
		{Lemma: "gvusk", Def: "gvusken", Plural: "gvusker"}})
	if !slices.Equal(got[0], []string{"ar", "norse"}) ||
		!slices.Equal(got[1], []string{"er"}) {
		t.Errorf("%v", got)
	}
}

func TestValid(t *testing.T) {
	for _, c := range []struct{ want, is []string }{
		{nil, Default("nn")},
		{[]string{"rubbish", "inf-e", "er"}, []string{"f", "umlaut", "er",
			"strong", "norse-past", "short-neuter", "inf-e"}},
	} {
		if got := Valid("nn", c.want); !slices.Equal(got, c.is) {
			t.Errorf("%v: %v, want %v", c.want, got, c.is)
		}
	}
	for lang, all := range rows { // every row has a default, its first way
		if len(all) != len(defaults[lang]) {
			t.Errorf("%s: %d rows", lang, len(all))
		}
		for _, r := range all {
			if !slices.Contains(defaults[lang], r.Ways[0].Mark) {
				t.Errorf("%s, %s: %s is not ours", lang, r.Name,
					r.Ways[0].Mark)
			}
		}
	}
}

func TestChooseForm(t *testing.T) {
	for _, c := range []struct {
		forms []string
		want  string
		is    string
	}{
		{[]string{"gvaste", "gvasta"}, "inf-a", "gvasta"},
		{[]string{"gvaste", "gvasta"}, "inf-e", "gvaste"},
		{[]string{"gvast", "gvaste", "gvasta"}, "inf-a", "gvast"},
		{[]string{"gvå"}, "inf-a", "gvå"},
		{nil, "inf-a", ""},
	} {
		if got := ChooseForm(c.forms, []string{c.want}); got != c.is {
			t.Errorf("%v %s: %q", c.forms, c.want, got)
		}
	}
}

// A word that only looks like one in the list.
func TestLastPart(t *testing.T) {
	for w, want := range map[string]string{"gjest": "er", "hotellgjest": "er",
		"klegg": "", "sleng": "", "vulkanøy": "ar", "gvusk": "", "elv": "ar",
		"dugnad": "er"} {
		if got := lastPart(plurals, w, 2); got != want {
			t.Errorf("%s: %q, want %q", w, got, want)
		}
	}
}

// What the phone is held to as well.
func TestVectors(t *testing.T) {
	var f struct {
		Defaults map[string][]string
		Tables   []struct {
			Why    string
			Chosen []string
			Marks  [][]string
			// Default is our table; missing in answers from before it.
			Default *int
			Table   int
		}
		Forms []struct {
			Why    string
			Chosen []string
			Forms  []struct {
				Form, Mark string
				Default    bool
			}
			Form string
		}
	}
	if err := json.Unmarshal(vectors.Inflection, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Defaults) != 2 || len(f.Tables) == 0 || len(f.Forms) == 0 {
		t.Fatalf("%+v", f)
	}
	for lang, marks := range f.Defaults {
		if !slices.Equal(marks, Default(lang)) {
			t.Errorf("%s: %v", lang, Default(lang))
		}
	}
	for _, c := range f.Tables {
		ours := -1
		if c.Default != nil {
			ours = *c.Default
		}
		if got := Choose(c.Marks, c.Chosen, ours); got != c.Table {
			t.Errorf("%s: table %d", c.Why, got)
		}
	}
	for _, c := range f.Forms {
		var forms []string
		for _, x := range c.Forms {
			forms = append(forms, x.Form)
			if len(c.Forms) > 1 && FormMark(x.Form) != x.Mark {
				t.Errorf("%s: mark %q", x.Form, FormMark(x.Form))
			}
			if x.Default && ChooseForm(forms, Default("nn")) != x.Form {
				t.Errorf("%s is not ours", x.Form)
			}
		}
		if got := ChooseForm(forms, c.Chosen); got != c.Form {
			t.Errorf("%s: %q", c.Why, got)
		}
	}
}
