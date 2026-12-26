package main

import (
	"path/filepath"
	"strings"
)

// language is what differs between a Nynorsk and a Bokmål book.
// -lang picks one; give the same -lang when single steps are run
// again.
type language struct {
	code   string   // for the EPUB
	vision []string // Vision's models, the book's own first
	ocr    string   // file name for the OCR rows
	alsoOg bool     // «og» before a stop is «òg»; Bokmål has no «òg»
}

var languages = map[string]language{
	"nn": {"nn", []string{"nn-NO", "nb-NO"}, "ocr.tsv", true},
	// A file of its own, so a book read with the wrong model is
	// read again and not taken from disk.
	"nb": {"nb", []string{"nb-NO", "nn-NO"}, "ocr-nb.tsv", false},
}

// visionArgs are the arguments for one run of the OCR helper.
func (l language) visionArgs(images []string) []string {
	return append([]string{"--use", strings.Join(l.vision, ",")},
		images...)
}

func (o nbOptions) ocrFile() string {
	return filepath.Join(o.dir(), o.lang.ocr)
}
