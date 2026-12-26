package main

import (
	"compress/gzip"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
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
