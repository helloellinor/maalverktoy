package main

import (
	"compress/gzip"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aasen/internal/uib"
)

// Invented words, in the shape of the download.
const sample = `{"7": {"lemmas":[{"lemma":"Skjomre","paradigm_info":[
 {"tags":["NOUN","Fem"],"to":null,"inflection":[
  {"tags":["Sing","Def"],"word_form":"skjomra"}]},
 {"tags":["NOUN","Fem"],"to":"2012-01-01","inflection":[
  {"tags":["Sing","Def"],"word_form":"skjomri"}]}]}],
 "body":{"definitions":[{"type_":"definition","elements":[
  {"type_":"sub_article","lemmas":["i skjomra"]}]}]}},
"8": {"lemmas":[{"lemma":"skjomra","paradigm_info":[
 {"tags":["VERB"],"to":null,"inflection":[]}]}],"body":{}}}`

func download(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, "bm-article.json.gz"))
	if err != nil {
		t.Fatal(err)
	}
	z := gzip.NewWriter(f)
	z.Write([]byte(sample))
	z.Close()
	f.Close()
	err = os.WriteFile(filepath.Join(dir, "bm-concepts.json"),
		[]byte(`{"concepts":{"jf":{"expansion":"jamfør"}}}`), 0o644)
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRun(t *testing.T) {
	n, out, err := run(download(t), "nb", true, 2)
	if err != nil || n != 2 {
		t.Fatal(n, err)
	}
	db, err := sql.Open("sqlite", out)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for key, want := range map[string]string{
		"skjomre": "0:7", "skjomra": "0:8 1:7", "skjomri": "1:7",
		"i skjomra": "2:7",
	} {
		var got string
		err := db.QueryRow(`SELECT group_concat(kind || ':' || id, ' ')
			FROM (SELECT * FROM form WHERE key = ? ORDER BY kind, id)`,
			key).Scan(&got)
		if err != nil || got != want {
			t.Errorf("%s: %q, want %q (%v)", key, got, want, err)
		}
	}
}

// forms are «skjomra Sing Def».
func forms(all ...string) (out []uib.Form) {
	for _, s := range all {
		f, tags, _ := strings.Cut(s, " ")
		out = append(out, uib.Form{Form: f, Tags: tags})
	}
	return out
}

func TestShort(t *testing.T) {
	for _, c := range []struct {
		class, lemma string
		forms        []uib.Form
		want         string
	}{
		{"namnord", "skjomre", forms("skjomre Sing Ind",
			"skjomra Sing Def", "skjomrer Plur Ind",
			"skjomrene Plur Def"), "-a, -er, -ene"},
		{"gjerningord", "fjuke", forms("fjuke Inf",
			"fjukast Inf Pass", "fjuk Pres",
			"fauk Past", "foke <PerfPart>"),
			"fjuk, fauk, foke"},
		{"kjenneord", "skjom", forms("skjom Pos Masc/Fem Ind Sing",
			"skjomt Pos Neuter Ind Sing", "skjome Pos Plur",
			"skjomare Cmp", "skjomast Sup Ind",
			"skjomaste Sup Def"), "-t, -e, -are, -ast"},
		{"biord", "skjomt", forms("skjomt"), ""},
		{"biord", "skjomte", forms("skjomte Pos", "skjomtare Cmp",
			"skjomtast Sup"), "-are, -ast"},
		{"biord", "fjuke", forms("fjuke Pos", "fjøkre Cmp",
			"fjøkst Sup"), "fjøkre, fjøkst"},
	} {
		got := short(uib.Article{Class: c.class,
			Tables: []uib.Table{{Lemma: c.lemma, Forms: c.forms}}})
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.lemma, got, c.want)
		}
	}
	if s := short(uib.Article{}); s != "" {
		t.Errorf("no table: %q", s)
	}
}

// The other tables are other ways to inflect the word.
func TestShortAlternatives(t *testing.T) {
	noun := func(lemma, all string) uib.Table {
		f := strings.Fields(all)
		return uib.Table{Lemma: lemma, Forms: forms(lemma+" Sing Ind",
			f[0]+" Sing Def", f[1]+" Plur Ind", f[2]+" Plur Def")}
	}
	verb := func(lemma, all string) uib.Table {
		f := strings.Fields(all)
		return uib.Table{Lemma: lemma, Forms: forms(lemma+" Inf",
			f[0]+" Pres", f[1]+" Past")}
	}
	for _, c := range []struct {
		class  string
		tables []uib.Table
		want   string
	}{
		{"namnord", []uib.Table{
			noun("gvest", "gvesten gvester gvestene"),
			noun("gvest", "gvesten gvestar gvestane")},
			"-en, -er/-ar, -ene/-ane"},
		{"namnord", []uib.Table{
			noun("gvinte", "gvinten gvinter gvintene"),
			noun("gvinte", "gvinta gvinter gvintene")},
			"-en/-a, -er, -ene"},
		{"gjerningord", []uib.Table{verb("gvike", "gvek gvekk"),
			verb("gvike", "gviker gvekk")}, "gvek/gviker, gvekk"},
		// another way to write the word, with the same endings
		{"namnord", []uib.Table{
			noun("fvamning", "fvamningen fvamninger fvamningene"),
			noun("fvamning", "fvamninga fvamninger fvamningene"),
			noun("fvemning", "fvemningen fvemninger fvemningene"),
			noun("fvemning", "fvemninga fvemninger fvemningene")},
			"-en/-a, -er, -ene"},
		{"namnord", []uib.Table{noun("gvær", "gværet gvær gværa"),
			noun("gver", "gveren gver gvera")},
			"-et/gveren, –, -a"},
		// three ways in one place: only the usual ones
		{"namnord", []uib.Table{
			noun("gvest", "gvesten gvester gvestene"),
			noun("gvest", "gvesta gvestar gvestane"),
			noun("gvest", "gvestet gvest gvesta")}, "-en, -er, -ene"},
		// longer than there is room for
		{"namnord", []uib.Table{
			noun("gvok", "gvoka gvøkjer gvøkjene"),
			noun("gvok", "gvoken gvokkarar gvokkarane")},
			"-a, gvøkjer, gvøkjene"},
	} {
		got := short(uib.Article{Class: c.class, Tables: c.tables})
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.tables[0].Lemma, got, c.want)
		}
	}
}

// A download with too little in it never replaces a good file.
func TestTooFew(t *testing.T) {
	dir := download(t)
	good := filepath.Join(dir, "ordbok-nb.db")
	if err := os.WriteFile(good, []byte("good"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := run(dir, "nb", true, 3); err == nil {
		t.Error("two articles were enough")
	}
	if b, _ := os.ReadFile(good); string(b) != "good" {
		t.Error("the good file is gone")
	}
	if _, _, err := run(dir, "xx", true, 1); err == nil {
		t.Error("no such language, and no error")
	}
}
