// make writes internal/inflection/feminine.txt from the downloads that
// cmd/tolkuib has:
//
//	go run ./internal/inflection/make bøker/nedlasta/uib > \
//		internal/inflection/feminine.txt.new
package main

import (
	"cmp"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"unicode/utf8"

	"aasen/internal/inflection"
	"aasen/internal/uib"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "want the folder with the downloads")
		os.Exit(1)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "make:", err)
		os.Exit(1)
	}
}

func run(dir string) error {
	feminine := map[string]bool{} // the Nynorsk nouns: only feminine?
	err := nouns(dir, "nn", func(a uib.Article) {
		if _, seen := feminine[a.Lemmas[0]]; !seen {
			feminine[a.Lemmas[0]] = a.Gender == "hokjøn"
		}
	})
	if err != nil {
		return err
	}
	var words []string
	err = nouns(dir, "bm", func(a uib.Article) {
		w := a.Lemmas[0]
		if _, known := feminine[w]; known && a.Gender == "samkjøn" {
			words = append(words, w)
		}
	})
	if err != nil {
		return err
	}
	// The short ones first: the long ones are made of them.
	slices.SortFunc(words, func(a, b string) int {
		return cmp.Or(utf8.RuneCountInString(a)-utf8.RuneCountInString(b),
			cmp.Compare(a, b))
	})
	list := map[string]string{}
	for _, w := range slices.Compact(words) {
		if inflection.FeminineIn(list, w) == feminine[w] {
			continue
		}
		if feminine[w] {
			list[w] = "yes"
			if !inflection.FeminineIn(list, w) {
				delete(list, w) // «regning»: never
				continue
			}
			fmt.Println(w)
		} else {
			list[w] = "no"
			fmt.Println("-" + w)
		}
	}
	return nil
}

func nouns(dir, name string, take func(uib.Article)) error {
	cf, err := os.Open(filepath.Join(dir, name+"-concepts.json"))
	if err != nil {
		return err
	}
	defer cf.Close()
	c, err := uib.ReadConcepts(cf)
	if err != nil {
		return err
	}
	f, err := os.Open(filepath.Join(dir, name+"-article.json.gz"))
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	return uib.Read(z, c, func(a uib.Article) error {
		if a.Class == "namnord" {
			take(a)
		}
		return nil
	})
}
