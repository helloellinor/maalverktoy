package islex

import (
	"bufio"
	"encoding/json"
	"io"
	"slices"
	"strconv"
	"strings"
)

// Write reads the XML and writes the articles and the index.
//
// An index line is «language TAB form TAB offset,offset…», with the form
// in lower case. The lines are sorted by their first two fields, byte by
// byte: slaaupp finds them by halving the file.
func Write(in io.Reader, articles, index io.Writer) (int, error) {
	places := map[string][]int64{}
	add := func(lang, form string, at int64) {
		key := lang + "\t" + strings.ToLower(form)
		if p := places[key]; len(p) == 0 || p[len(p)-1] != at {
			places[key] = append(p, at)
		}
	}
	var addSense func(Sense, int64)
	addSense = func(s Sense, at int64) {
		for lang, forms := range s.Jamningar {
			for _, f := range forms {
				add(lang, f, at)
			}
		}
		for _, u := range s.Under {
			addSense(u, at)
		}
	}

	out := bufio.NewWriter(articles)
	var at int64
	count := 0
	err := Read(in, func(a Article) error {
		line, err := json.Marshal(a)
		if err != nil {
			return err
		}
		add("isl", a.Ord, at)
		for _, f := range a.Former {
			add("isl", f, at)
		}
		for _, s := range a.Tydingar {
			addSense(s, at)
		}
		count++
		at += int64(len(line)) + 1
		_, err = out.Write(append(line, '\n'))
		return err
	})
	if err != nil {
		return 0, err
	}
	if err := out.Flush(); err != nil {
		return 0, err
	}

	keys := make([]string, 0, len(places))
	for k := range places {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	idx := bufio.NewWriter(index)
	for _, k := range keys {
		idx.WriteString(k)
		for i, p := range places[k] {
			sep := byte(',')
			if i == 0 {
				sep = '\t'
			}
			idx.WriteByte(sep)
			idx.WriteString(strconv.FormatInt(p, 10))
		}
		idx.WriteByte('\n')
	}
	return count, idx.Flush()
}
