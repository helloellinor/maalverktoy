package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func TestDictionaryFile(t *testing.T) {
	x := newRig(t)
	x.in(ownerID, "Eigar", true)
	auth := x.phone(ownerID)
	const at = "/api/v1/dictionaries/"
	x.want(x.do("GET", at+"nn", "", "", auth...), 404) // no folder

	dir := t.TempDir()
	x.b.dictionaries = newDictionaryFiles(dir)
	write := func(s string) string {
		// as the builder does: a new file in the place of the old one
		tmp := filepath.Join(dir, "tmp")
		if err := os.WriteFile(tmp, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		err := os.Rename(tmp, filepath.Join(dir, "ordbok-nn.db"))
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(s))
		return `"` + hex.EncodeToString(sum[:]) + `"`
	}
	for _, body := range []string{"skjomre", "skjomre og dis"} {
		tag := write(body)
		w := x.do("GET", at+"nn", "", "", append(auth,
			"Accept-Encoding", "gzip")...)
		x.want(w, 200)
		// a packed answer would not be what the sum is of
		if w.Body.String() != body || w.Header().Get("ETag") != tag ||
			w.Header().Get("Content-Encoding") != "" {
			t.Errorf("%q %v", w.Body, w.Header())
		}
		x.want(x.do("GET", at+"nn", "", "",
			append(auth, "If-None-Match", tag)...), 304)
		w = x.do("GET", at+"nn", "", "", append(auth,
			"Range", "bytes=4-6", "If-Range", tag)...)
		x.want(w, 206)
		if w.Body.String() != body[4:7] {
			t.Errorf("%q", w.Body)
		}
	}
	for _, bad := range []string{"sv", "NN", "nn.db"} {
		x.want(x.do("GET", at+bad, "", "", auth...), 404)
	}
	// No folder is none, and not the one the program stands in.
	t.Chdir(dir)
	if f, _, err := newDictionaryFiles("").open("nn"); err == nil {
		f.Close()
		t.Error("a file from the folder the program stands in")
	}
	if w := x.do("GET", at+"nn", "", ""); w.Code == 200 {
		t.Error("open to all without a token")
	}
}
