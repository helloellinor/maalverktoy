package ordstore

import (
	"bytes"
	"compress/zlib"
	"database/sql"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

type word struct {
	Lemma string `json:"lemma"`
	Text  string `json:"text"`
}

func write(t *testing.T, order []int64) string {
	t.Helper()
	s := New()
	for _, id := range order {
		l := fmt.Sprintf("skjom%d", id)
		if err := s.Add(id, l, word{l, "eit <glim> & meir"}); err != nil {
			t.Fatal(err)
		}
		s.Form(l, Headword, id)
		s.Form(l, Inflected, id) // the table has it as well
		s.Form(" Skjomra ", Inflected, id)
		s.Form("", Inflected, id)
	}
	s.Form("i skjomra", Phrase, 2)
	path := filepath.Join(t.TempDir(), "ord.db")
	err := s.Write(path, map[string]string{"lang": "nn", "date": "x"})
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func open(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func find(t *testing.T, db *sql.DB, key string) (out [][2]int64) {
	t.Helper()
	rows, err := db.Query(
		`SELECT kind, id FROM form WHERE key = ? ORDER BY kind, id`, key)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var r [2]int64
		if err := rows.Scan(&r[0], &r[1]); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// A form that several articles have, finds them all.
func TestFormsFindAll(t *testing.T) {
	db := open(t, write(t, []int64{1, 2, 3}))
	for key, want := range map[string][][2]int64{
		"skjomra":   {{Inflected, 1}, {Inflected, 2}, {Inflected, 3}},
		"skjom2":    {{Headword, 2}},
		"i skjomra": {{Phrase, 2}},
		"":          nil,
	} {
		if got := find(t, db, key); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %v, want %v", key, got, want)
		}
	}
}

// The phone unpacks an article with the dictionary in the file.
func TestUnpack(t *testing.T) {
	db := open(t, write(t, []int64{1, 2}))
	var dict, data []byte
	var format int
	for _, q := range []struct {
		sql string
		to  any
	}{
		{`SELECT value FROM meta WHERE name = 'dictionary'`, &dict},
		{`SELECT value FROM meta WHERE name = 'format'`, &format},
		{`SELECT data FROM article WHERE id = 2`, &data},
	} {
		if err := db.QueryRow(q.sql).Scan(q.to); err != nil {
			t.Fatal(q.sql, err)
		}
	}
	z, err := zlib.NewReaderDict(bytes.NewReader(data), dict)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"lemma":"skjom2","text":"eit <glim> & meir"}`
	if string(got) != want || format != Format {
		t.Errorf("format %d: %s", format, got)
	}
}

// The phone fetches a file again only when it is another one.
func TestSameBytes(t *testing.T) {
	a, err := os.ReadFile(write(t, []int64{1, 2, 3}))
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(write(t, []int64{3, 1, 2}))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Error("the same articles gave two different files")
	}
}

func TestKey(t *testing.T) {
	for in, want := range map[string]string{
		" SkjÅmre\n": "skjåmre", "a\u030a": "å", "òg": "òg", "og": "og",
	} {
		if got := Key(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
