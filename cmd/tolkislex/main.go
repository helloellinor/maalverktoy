// tolkislex downloads ISLEX (edition 2026-02) and writes the files slaaupp
// looks words up in; see README.md.
//
//	go run ./cmd/tolkislex
//	go run ./cmd/tolkislex -inn ISLEX_2026-02.zip -ut islex-tolka.ndjson
package main

import (
	"archive/zip"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"aasen/internal/islex"
	"aasen/internal/nedlasting"
)

const (
	source = "https://repository.clarin.is/repository/xmlui/bitstream/" +
		"handle/20.500.12537/376/ISLEX_2026-02.zip"
	defaultIn  = "bøker/nedlasta/islex/ISLEX_2026-02.zip"
	defaultOut = "bøker/nedlasta/islex/islex-tolka.ndjson"
)

func main() {
	in := flag.String("inn", defaultIn,
		"the zip; downloaded when it is not there")
	out := flag.String("ut", defaultOut,
		"the NDJSON file to write; the index gets .idx after the name")
	flag.Parse()
	n, err := run(*in, *out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "tolkislex:", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "%d articles in %s\n", n, *out)
}

func run(in, out string) (int, error) {
	if err := nedlasting.Fetch(source, in); err != nil {
		return 0, err
	}
	z, err := zip.OpenReader(in)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", in, err)
	}
	defer z.Close()
	for _, f := range z.File {
		if strings.HasSuffix(f.Name, ".xml") {
			return convert(f, out)
		}
	}
	return 0, fmt.Errorf("no XML file in %s", in)
}

func convert(f *zip.File, out string) (n int, err error) {
	xml, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer xml.Close()
	err = nedlasting.WritePair(out, func(articles, index io.Writer) error {
		n, err = islex.Write(xml, articles, index)
		if err == nil && n == 0 {
			err = fmt.Errorf("no articles in %s", f.Name)
		}
		return err
	})
	return n, err
}
