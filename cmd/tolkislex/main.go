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
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"aasen/internal/islex"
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
	if _, err := os.Stat(in); os.IsNotExist(err) {
		fmt.Fprintln(os.Stderr, "downloading", source)
		if err := download(source, in); err != nil {
			return 0, err
		}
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

// convert writes to temporary names first, so a running slaaupp never
// reads half a dictionary.
func convert(f *zip.File, out string) (int, error) {
	xml, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer xml.Close()
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return 0, err
	}
	articles, err := os.Create(out + ".tmp")
	if err != nil {
		return 0, err
	}
	defer os.Remove(articles.Name())
	defer articles.Close()
	index, err := os.Create(out + ".idx.tmp")
	if err != nil {
		return 0, err
	}
	defer os.Remove(index.Name())
	defer index.Close()

	n, err := islex.Write(xml, articles, index)
	if err != nil {
		return 0, err
	}
	if n == 0 {
		return 0, fmt.Errorf("no articles in %s", f.Name)
	}
	if err := articles.Close(); err != nil {
		return 0, err
	}
	if err := index.Close(); err != nil {
		return 0, err
	}
	if err := os.Rename(articles.Name(), out); err != nil {
		return 0, err
	}
	return n, os.Rename(index.Name(), out+".idx")
}

func download(url, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	f, err := os.Create(to + ".tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if _, err := io.Copy(f, resp.Body); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), to)
}
