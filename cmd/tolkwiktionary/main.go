// tolkwiktionary downloads the Old Norse, Nynorsk, Danish, Swedish,
// Icelandic and Dutch parts of the English Wiktionary from kaikki.org, and
// writes the files slaaupp looks words up in; see README.md.
//
//	go run ./cmd/tolkwiktionary
//	go run ./cmd/tolkwiktionary -berre nl
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"aasen/internal/kaikki"
	"aasen/internal/nedlasting"
)

const (
	defaultDir = "bøker/nedlasta/wiktionary"
	source     = "https://kaikki.org/dictionary/"
)

type part struct{ file, url string }

// nordic goes in wiktionary-tolka.ndjson.
var nordic = []part{
	{"non.jsonl", "Old%20Norse/kaikki.org-dictionary-OldNorse.jsonl"},
	{"nn.jsonl", "Norwegian%20Nynorsk/" +
		"kaikki.org-dictionary-NorwegianNynorsk.jsonl"},
	{"da.jsonl", "Danish/kaikki.org-dictionary-Danish.jsonl"},
	{"sv.jsonl", "Swedish/kaikki.org-dictionary-Swedish.jsonl"},
	{"is.jsonl", "Icelandic/kaikki.org-dictionary-Icelandic.jsonl"},
}

// Dutch has a file of its own beside it, so that one can be put in place
// without the other.
var dutch = []part{
	{"nl.jsonl", "Dutch/kaikki.org-dictionary-Dutch.jsonl"},
}

const dutchFile = "wiktionary-nl.ndjson"

func main() {
	dir := flag.String("mappa", defaultDir,
		"where the downloads are; fetched when they are not there")
	out := flag.String("ut", "", "the NDJSON file to write; "+
		"wiktionary-tolka.ndjson in the folder when not given")
	only := flag.String("berre", "", "nl or norden: write that file only")
	flag.Parse()
	if *out == "" {
		*out = filepath.Join(*dir, "wiktionary-tolka.ndjson")
	}
	files := []struct {
		name, out string
		parts     []part
	}{
		{"norden", *out, nordic},
		{"nl", filepath.Join(filepath.Dir(*out), dutchFile), dutch},
	}
	if *only != "" && *only != "nl" && *only != "norden" {
		fmt.Fprintln(os.Stderr, "tolkwiktionary: -berre is nl or norden")
		os.Exit(2)
	}
	for _, f := range files {
		if *only != "" && *only != f.name {
			continue
		}
		count, err := run(*dir, f.out, f.parts)
		if err != nil {
			fmt.Fprintln(os.Stderr, "tolkwiktionary:", err)
			os.Exit(1)
		}
		for lang, n := range count {
			fmt.Fprintf(os.Stderr, "%6d %s\n", n, lang)
		}
	}
}

func run(dir, out string, parts []part) (count map[string]int,
	err error) {
	var in []io.Reader
	for _, p := range parts {
		path := filepath.Join(dir, p.file)
		if err := nedlasting.Fetch(source+p.url, path); err != nil {
			return nil, err
		}
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		in = append(in, f)
	}
	err = nedlasting.WritePair(out, func(articles, index io.Writer) error {
		count, err = kaikki.Write(in, articles, index)
		if err == nil && len(count) < len(parts) {
			err = fmt.Errorf("a language is missing: %v", count)
		}
		return err
	})
	return count, err
}
