package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"regexp"
	"testing"
)

const safariRift = "../../safari/rift"

// shared are the reader's own files that the extension has a copy of.
var shared = []string{"rift.js", "card.js", "stil.css", "bibliotek.css",
	"fibre.png", "walnut.jpg", "garamond.woff2", "garamond-more.woff2",
	"garamond-kursiv.woff2", "garamond-kursiv-more.woff2"}

// The extension runs the reader's own rift and card, in the reader's own
// dress. Safari takes a folder and nothing outside it, so copies lie
// there, and they must be the same.
func TestSafariHasTheSameFiles(t *testing.T) {
	for _, name := range shared {
		reader, err := statisk.ReadFile("statisk/" + name)
		if err != nil {
			t.Fatal(err)
		}
		copied, err := os.ReadFile(filepath.Join(safariRift, name))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(reader, copied) {
			t.Errorf("they differ: cp cmd/tenar/statisk/%s "+
				"safari/rift/", name)
		}
	}
}

// What the page in the gap loads is there, and what the sheets ask for,
// but for the black letter, which the card never uses.
func TestSafariGapHasItsFiles(t *testing.T) {
	page, err := os.ReadFile(filepath.Join(safariRift, "gap.html"))
	if err != nil {
		t.Fatal(err)
	}
	link := regexp.MustCompile(`(?:src|href)="([^"]+)"`)
	n := 0
	for _, m := range link.FindAllStringSubmatch(string(page), -1) {
		raw, err := os.ReadFile(filepath.Join(safariRift, m[1]))
		if err != nil {
			t.Error(err)
		}
		if filepath.Ext(m[1]) != ".css" {
			continue
		}
		for _, u := range reCSSURL.FindAllStringSubmatch(
			string(raw), -1) {
			if u[1] == "fraktur.woff2" {
				continue
			}
			n++
			_, err := os.Stat(filepath.Join(safariRift, u[1]))
			if err != nil {
				t.Errorf("%s: %v", m[1], err)
			}
		}
	}
	if n < 6 {
		t.Errorf("only %d files in the sheets", n)
	}
}

// The extension sends the languages the reader looks up without a book,
// and no other.
func TestSafariKnowsTheLanguages(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(safariRift, "background.js"))
	if err != nil {
		t.Fatal(err)
	}
	list := regexp.MustCompile(`KNOWN = \[([^\]]+)\]`).FindSubmatch(raw)
	if list == nil {
		t.Fatal("no list")
	}
	known := map[string]bool{}
	for _, m := range regexp.MustCompile(`"(\w+)"`).
		FindAllStringSubmatch(string(list[1]), -1) {
		known[m[1]] = true
		if unknownAlone("", m[1]) {
			t.Errorf("the reader does not take %s", m[1])
		}
	}
	want := []string{"nn", "nb", "da"}
	for lang := range foreignChains {
		want = append(want, lang)
	}
	for _, lang := range want {
		if !known[lang] {
			t.Errorf("the extension does not send %s", lang)
		}
	}
}

// Safari makes the page of the background itself, without a charset, and
// a letter outside ASCII comes out as two wrong ones.
func TestSafariBackgroundIsASCII(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(safariRift, "background.js"))
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range raw {
		if c > 127 {
			t.Fatalf("line %d", 1+bytes.Count(raw[:i], []byte("\n")))
		}
	}
}

// Every file the manifest names is there.
func TestSafariManifest(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(safariRift, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Background struct {
			Scripts []string `json:"scripts"`
		} `json:"background"`
		Options struct {
			Page string `json:"page"`
		} `json:"options_ui"`
		Hosts   []string `json:"host_permissions"`
		Content []struct {
			JS      []string `json:"js"`
			Exclude []string `json:"exclude_matches"`
		} `json:"content_scripts"`
		Pages []struct {
			Resources []string `json:"resources"`
		} `json:"web_accessible_resources"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	files := append(m.Background.Scripts, m.Options.Page)
	for _, c := range m.Content {
		files = append(files, c.JS...)
		// The library has a rift of its own.
		if !slices.Equal(c.Exclude, m.Hosts) || len(m.Hosts) == 0 {
			t.Errorf("runs in the library: %q, not %q", c.Exclude, m.Hosts)
		}
	}
	for _, p := range m.Pages {
		files = append(files, p.Resources...)
	}
	if len(files) != 8 {
		t.Errorf("%d files: %q", len(files), files)
	}
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(safariRift, f)); err != nil {
			t.Error(err)
		}
	}
}
