package islex

import (
	"io"

	"aasen/internal/ordindex"
)

// Write reads the XML and writes the articles and the index.
func Write(in io.Reader, articles, index io.Writer) (int, error) {
	w := ordindex.New(articles)
	var addSense func(Sense)
	addSense = func(s Sense) {
		for lang, forms := range s.Jamningar {
			for _, f := range forms {
				w.Add(lang, f)
			}
		}
		for _, u := range s.Under {
			addSense(u)
		}
	}
	count := 0
	err := Read(in, func(a Article) error {
		w.Add("isl", a.Ord)
		for _, f := range a.Former {
			w.Add("isl", f)
		}
		for _, s := range a.Tydingar {
			addSense(s)
		}
		count++
		return w.Article(a)
	})
	if err != nil {
		return 0, err
	}
	return count, w.Finish(index)
}
