// tolksvensk downloads three Swedish resources from Språkbanken Text, and
// writes the files slaaupp looks words up in; see README.md.
//
//	go run ./cmd/tolksvensk
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"aasen/internal/nedlasting"
	"aasen/internal/spraakbanken"
)

const (
	defaultDir = "bøker/nedlasta/svensk"
	source     = "https://svn.spraakbanken.gu.se/sb-arkiv/pub/lmf/"
)

// In the order spraakbanken.Write takes them.
var parts = []string{"saldom", "dalin", "soederwall"}

func main() {
	dir := flag.String("mappa", defaultDir,
		"where the downloads are; fetched when they are not there")
	out := flag.String("ut", "", "the NDJSON file to write; "+
		"svensk-tolka.ndjson in the folder when not given")
	flag.Parse()
	if *out == "" {
		*out = filepath.Join(*dir, "svensk-tolka.ndjson")
	}
	count, err := run(*dir, *out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "tolksvensk:", err)
		os.Exit(1)
	}
	for lang, n := range count {
		fmt.Fprintf(os.Stderr, "%6d %s\n", n, lang)
	}
}

func run(dir, out string) (count map[string]int, err error) {
	var in []io.Reader
	for _, p := range parts {
		path := filepath.Join(dir, p+".xml")
		err := nedlasting.Fetch(source+p+"/"+p+".xml", path)
		if err != nil {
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
		count, err = spraakbanken.Write(in[0], in[1], in[2],
			articles, index)
		if err == nil && len(count) < len(parts) {
			err = fmt.Errorf("a part is empty: %v", count)
		}
		return err
	})
	return count, err
}
