// Package ordindex writes the index slaaupp finds words with, in a file
// of articles with one JSON object per line.
//
// An index line is «language TAB form TAB offset,offset…», with the form
// in lower case. The lines are sorted by their first two fields, byte by
// byte: slaaupp finds them by halving the file.
package ordindex

import (
	"bufio"
	"encoding/json"
	"io"
	"slices"
	"strconv"
	"strings"
)

// Writer writes articles, and remembers where each one starts.
type Writer struct {
	out    *bufio.Writer
	at     int64
	places map[string][]int64
}

func New(articles io.Writer) *Writer {
	return &Writer{out: bufio.NewWriter(articles),
		places: map[string][]int64{}}
}

// Add lets the next article be found by the form.
func (w *Writer) Add(lang, form string) {
	key := lang + "\t" + strings.ToLower(form)
	if p := w.places[key]; len(p) == 0 || p[len(p)-1] != w.at {
		w.places[key] = append(p, w.at)
	}
}

// Article writes one article; call Add for its forms first.
func (w *Writer) Article(a any) error {
	line, err := json.Marshal(a)
	if err != nil {
		return err
	}
	w.at += int64(len(line)) + 1
	_, err = w.out.Write(append(line, '\n'))
	return err
}

// Finish flushes the articles and writes the index.
func (w *Writer) Finish(index io.Writer) error {
	if err := w.out.Flush(); err != nil {
		return err
	}
	keys := make([]string, 0, len(w.places))
	for k := range w.places {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	idx := bufio.NewWriter(index)
	for _, k := range keys {
		idx.WriteString(k)
		for i, p := range w.places[k] {
			sep := byte(',')
			if i == 0 {
				sep = '\t'
			}
			idx.WriteByte(sep)
			idx.WriteString(strconv.FormatInt(p, 10))
		}
		idx.WriteByte('\n')
	}
	return idx.Flush()
}
