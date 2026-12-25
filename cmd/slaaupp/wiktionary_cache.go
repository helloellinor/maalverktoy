package main

// Det Wiktionary hev svara, vert aldri spurt um att. Wiktionary skil
// «Polish» fraa «polish», so filnamnet gjer det òg. Spør tvo um same ordet
// i same stundi, ventar den eine paa den andre. Lesaren gjeng denne vegen
// for engelske ord òg, so det er eitt lager og éi pausa etter 429.

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

// wiktionaryFile er bufferFil, men store bokstavar fær eit merke framfyre
// seg: disken paa Mac-en skil ikkje «Per» fraa «per».
func wiktionaryFile(folder, word string) string {
	var b strings.Builder
	for _, r := range word {
		if low := strings.ToLower(string(r)); low != string(r) {
			b.WriteByte('^')
		}
		b.WriteRune(r)
	}
	path, err := bufferFil(folder, b.String())
	if err != nil {
		return ""
	}
	return path
}

// wiktionaryGøymt segjer um baae svari paa ordet ligg i lageret, so eit
// uppslag ikkje treng nettet.
func wiktionaryGøymt(word string) bool {
	return wiktionaryFinst("wiktionary-tyding", word) &&
		wiktionarySidaGøymd(word)
}

func wiktionarySidaGøymd(word string) bool {
	return wiktionaryFinst("wiktionary", word)
}

func wiktionaryFinst(folder, word string) bool {
	path := wiktionaryFile(folder, word)
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

// sharing held éin spurnad um gongen for kvar nykel.
type sharing struct {
	sync.Mutex
	busy map[string]chan struct{}
}

var wiktionaryShare sharing

// take ventar til ingen annan spyr um key. Den som fær sleppa til, lyt
// sjaa i lageret fyrst, og kalla release etterpaa.
func (s *sharing) take(ctx context.Context, key string) (release func(),
	err error) {
	for {
		s.Lock()
		c := s.busy[key]
		if c == nil {
			if s.busy == nil {
				s.busy = map[string]chan struct{}{}
			}
			c = make(chan struct{})
			s.busy[key] = c
			s.Unlock()
			return func() {
				s.Lock()
				delete(s.busy, key)
				s.Unlock()
				close(c)
			}, nil
		}
		s.Unlock()
		select {
		case <-c:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// wiktionaryRoute er GET /wiktionary?word=&lang=: svaret fraa Wiktionary som
// det er, paa alle maal. Er lang eit av maali paa disken («sv») og ordet
// ligg der, kjem det derifraa, paa det eine maalet. 204 naar ordet ikkje finst der, 503 naar me ikkje
// veit det no.
func wiktionaryRoute(limit time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		word := strings.TrimSpace(r.URL.Query().Get("word"))
		if word == "" {
			http.Error(w, "inkje ord", http.StatusBadRequest)
			return
		}
		if raw, ok := wiktionaryRaatt(r.URL.Query().Get("lang"),
			word); ok {
			if len(raw) == 0 {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			w.Header().Set("Content-Type", jsonSlag)
			w.Write(raw)
			return
		}
		raw, err := spyrNett(r.Context(), vakt, "wiktionary", limit,
			func(ctx context.Context) ([]byte, error) {
				return wiktionaryTydingar(ctx, word)
			})
		if erSein(err) {
			// han kann kvila, òg
			later.add(r.Context(), laterWord{word: word})
		}
		switch {
		case errors.Is(err, context.Canceled):
		case err != nil:
			log.Println("wiktionary:", err)
			http.Error(w, "Wiktionary svarar ikkje",
				http.StatusServiceUnavailable)
		case len(raw) == 0:
			w.WriteHeader(http.StatusNoContent)
		default:
			w.Header().Set("Content-Type", jsonSlag)
			w.Write(raw)
		}
	}
}
