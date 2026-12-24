package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Wiktionary svarar paa um lag ti spursmaal i minuttet, og so 429 til
// minuttet er ute. Eitt ord kann taka fleire av deim. Dei ordi han ikkje
// svara paa, stend i kø her og vert henta i ro og mak, so dei ligg paa
// disken neste gong nokon spyr. Berre ord nokon hev slege upp, kjem hit.

const (
	// Tri ord i minuttet er høgst seks spursmaal; lesaren fær resten.
	laterPause  = 20 * time.Second
	mostLater   = 500 // ord i køen
	mostTitles  = 50  // det meste Wiktionary tek i eitt
	mostRefused = 30  // paa rad, og so gjev me upp
)

type laterWord struct {
	word string
	page bool // sida vantar, og ikkje tydingane
}

type laterQueue struct {
	pause time.Duration

	sync.Mutex
	waiting []laterWord
	exists  map[string]bool // Wiktionary hev sagt at ordet finst
	running bool
}

var later = &laterQueue{pause: laterPause}

// refused set ordet i køen naar svaret var 429, 5xx eller ingen ting.
func (q *laterQueue) refused(ctx context.Context, w laterWord) {
	if merketI(ctx).mellombels() {
		q.add(w)
	}
}

func (q *laterQueue) add(w laterWord) {
	q.Lock()
	defer q.Unlock()
	for _, x := range q.waiting {
		if x == w {
			return
		}
	}
	if len(q.waiting) >= mostLater {
		return
	}
	q.waiting = append(q.waiting, w)
	if !q.running {
		q.running = true
		go q.run()
	}
}

func (q *laterQueue) run() {
	for refused := 0; ; {
		time.Sleep(q.pause)
		q.Lock()
		if refused >= mostRefused {
			q.waiting = nil
		}
		if len(q.waiting) == 0 {
			q.running, q.exists = false, nil
			q.Unlock()
			return
		}
		first, titles := q.waiting[0], q.unknown()
		q.Unlock()

		ctx, stop := context.WithTimeout(context.WithValue(
			context.Background(), merkenykel{}, &nettmerke{}),
			hentefrist)
		var err error
		if len(titles) > 1 {
			err = q.sort(ctx, titles)
		} else {
			err = first.fetch(ctx)
		}
		again := merketI(ctx).mellombels() || ctx.Err() != nil
		stop()
		if again {
			refused++
			continue
		}
		refused = 0
		if len(titles) > 1 && err == nil {
			continue
		}
		q.drop(func(w laterWord) bool { return w == first })
	}
}

// fetch legg svaret paa disken.
func (w laterWord) fetch(ctx context.Context) (err error) {
	if w.page {
		_, err = wiktionaryParse(ctx, w.word)
	} else {
		_, err = sokWiktionary(ctx, w.word)
	}
	return err
}

// unknown er ordi me ikkje veit um finst. Filnamnet skil ikkje «Per» fraa
// «per», so eit ord med stor bokstav fær ikkje segja at det andre vantar.
func (q *laterQueue) unknown() (titles []string) {
	for _, w := range q.waiting {
		if !w.page && !q.exists[w.word] && len(titles) < mostTitles &&
			w.word == strings.ToLower(w.word) &&
			!strings.ContainsAny(w.word, "|#<>[]{}_") {
			titles = append(titles, w.word)
		}
	}
	return titles
}

func (q *laterQueue) drop(gone func(laterWord) bool) {
	q.Lock()
	defer q.Unlock()
	var left []laterWord
	for _, w := range q.waiting {
		if !gone(w) {
			left = append(left, w)
		}
	}
	q.waiting = left
}

// sort spyr um mange ord i eitt, og hugsar dei som ikkje finst.
func (q *laterQueue) sort(ctx context.Context, titles []string) error {
	missing, err := wiktionaryMissing(ctx, titles)
	if err != nil {
		return err
	}
	for w := range missing {
		if stig, err := bufferFil("wiktionary-tyding", w); err == nil {
			osSkriv(stig, nil)
		}
	}
	q.drop(func(w laterWord) bool { return !w.page && missing[w.word] })
	q.Lock()
	defer q.Unlock()
	if q.exists == nil {
		q.exists = map[string]bool{}
	}
	for _, t := range titles {
		q.exists[t] = true
	}
	return nil
}

// wiktionaryMissing er dei av titles som ikkje hev nokor sida.
func wiktionaryMissing(ctx context.Context,
	titles []string) (map[string]bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		wiktionaryTekstAPI+"?"+url.Values{
			"action":        {"query"},
			"titles":        {strings.Join(titles, "|")},
			"format":        {"json"},
			"formatversion": {"2"},
		}.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", nettNamn)
	resp, err := wiktionaryKlient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("wiktionary svara %s", resp.Status)
	}
	var svar struct {
		Query struct {
			Pages []struct {
				Title   string `json:"title"`
				Missing bool   `json:"missing"`
			} `json:"pages"`
		} `json:"query"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&svar); err != nil {
		return nil, err
	}
	asked := map[string]bool{}
	for _, t := range titles {
		asked[t] = true
	}
	missing := map[string]bool{}
	for _, p := range svar.Query.Pages {
		if p.Missing && asked[p.Title] {
			missing[p.Title] = true
		}
	}
	return missing, nil
}
