package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"aasen/internal/grunn"
)

// Loggen skal segja at nokon kom fram og kva dei fekk, og ikkje kven dei
// er, kva bok det var, kva dei slo upp eller kor lang tid det tok.
func TestAPILog(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	phone := x.phone(ownerID)
	x.in(friendID, "Kari", false)
	path := filepath.Join(t.TempDir(), "api.log")
	x.h = grunn.Handler(grunnSti, logRequests(x.g, newAPILog(path)))

	x.do("GET", "/api/v1/library?q=løynd", "", "", phone...)
	x.do("GET", "/api/v1/books/eiga.zip", owner, "")
	x.do("POST", "/api/v1/lookup", "",
		`{"book":"eiga","form":"løynd"}`, phone...)
	x.do("GET", "/api/v1/library", "", "",
		"Authorization", "Bearer gale-teiknet")
	x.do("GET", "/api/v1/l%C3%B8ynd%0Ab", "", "", phone...)
	x.do("GET", "/readers", owner, "") // ikkje til /api/v1
	x.do("GET", "/api/v1/excerpts", "", "", x.phone(friendID)...)

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const start = `^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(Z|[+-]\d\d:\d\d) `
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	want := []string{`/api/v1/library 200$`,
		`/api/v1/books/\{\w+\} 200$`, `/api/v1/lookup 502$`,
		`/api/v1/ 401$`, `/api/v1/ 404$`,
		`/api/v1/excerpts 200$`}
	if len(lines) != len(want) {
		t.Fatalf("%d linor:\n%s", len(lines), raw)
	}
	for i, w := range want {
		if !regexp.MustCompile(start + w).MatchString(lines[i]) {
			t.Errorf("%q", lines[i])
		}
	}
}

func TestAPILogRotates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "api.log")
	if err := os.WriteFile(path, []byte("gamal\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	l := newAPILog(path)
	l.max = 20
	for _, s := range []string{"ein\n", "tvo\n", "tri\n", "fire\n",
		"fem\n"} {
		if err := l.write(s); err != nil {
			t.Fatal(err)
		}
	}
	for f, want := range map[string]string{
		path + ".1": "gamal\nein\ntvo\ntri\n", path: "fire\nfem\n"} {
		if raw, _ := os.ReadFile(f); string(raw) != want {
			t.Errorf("%s: %q", filepath.Base(f), raw)
		}
	}
}
