package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

const safariRift = "../../safari/rift"

// The extension runs the reader's own rift.js. Safari takes a folder and
// nothing outside it, so a copy lies there, and the two must be the same.
func TestSafariHasTheSameRift(t *testing.T) {
	reader, err := statisk.ReadFile("statisk/rift.js")
	if err != nil {
		t.Fatal(err)
	}
	copied, err := os.ReadFile(filepath.Join(safariRift, "rift.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(reader, copied) {
		t.Error("they differ: cp cmd/tenar/statisk/rift.js safari/rift/")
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
	if len(files) != 7 {
		t.Errorf("%d files: %q", len(files), files)
	}
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(safariRift, f)); err != nil {
			t.Error(err)
		}
	}
}
