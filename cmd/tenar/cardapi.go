package main

// The reader's own word card for one who has only a phone's token: the
// extension in Safari (safari/rift). It is the HTML of /ord and /soga,
// from the same code, so there is one card to keep. The word comes in the
// body, as in /api/v1/lookup, so that no log has it.

import (
	"encoding/json"
	"net/http"
	"strconv"
)

// cardQuery is what a card is asked for with, on the web and here.
type cardQuery struct {
	Book   string `json:"book"`
	Lang   string `json:"lang"`
	Form   string `json:"form"`
	Shown  int    `json:"shown"`  // the round on the card (lookup_now.go)
	Quotes bool   `json:"quotes"` // /soga: wait for Wikiquote too

	place ordstad // where in the book; the web only
}

func webCard(r *http.Request) cardQuery {
	v := r.URL.Query()
	q := cardQuery{Book: v.Get("bok"), Lang: v.Get("maal"),
		Form: v.Get("ord"), Quotes: v.Get("quotes") != ""}
	q.Shown, _ = strconv.Atoi(v.Get("shown"))
	q.place = ordstad{Bok: q.Book, Maal: q.Lang, Blokk: v.Get("block"),
		Nr: -1}
	if n, err := strconv.Atoi(v.Get("nth")); err == nil {
		q.place.Nr = n
	}
	return q
}

// readCard reads a query from the body; false: it has said no.
func readCard(w http.ResponseWriter, r *http.Request) (cardQuery, bool) {
	var q cardQuery
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).
		Decode(&q)
	if err != nil || q.Form == "" ||
		reOrd.FindString(q.Form) != q.Form {
		http.Error(w, "want book, lang and one word",
			http.StatusBadRequest)
		return q, false
	}
	q.place = ordstad{Bok: q.Book, Maal: q.Lang, Nr: -1}
	return q, !refuseLang(w, q.Book, q.Lang)
}

// refuseLang says no to a word that has no book and a language we do not
// look up in. Any guess would be kept as the answer.
func refuseLang(w http.ResponseWriter, book, lang string) bool {
	if !unknownAlone(book, lang) {
		return false
	}
	http.Error(w, "no dictionary for this language",
		http.StatusBadRequest)
	return true
}

func (b *Bibliotek) cardRoutes(mux *http.ServeMux,
	vis func(http.ResponseWriter, string, any)) {
	word := func(w http.ResponseWriter, r *http.Request, q cardQuery) {
		side := b.lookUpNow(r.Context(), q.Form, q.Book, q.Lang, q.Shown)
		side.Rekkja = b.klasserekkja(q.Form, q.place, side)
		if side.Late || side.Feil != "" {
			w.Header().Set("X-Late", "1") // card.js
		}
		vis(w, "ord.html", side)
	}
	story := func(w http.ResponseWriter, r *http.Request, q cardQuery) {
		if s, ok := b.findSoga(r.Context(), q); ok {
			if s.Late {
				w.Header().Set("X-Late", "1") // card.js
			}
			vis(w, "soga.html", s.chosen(b.inflections.get()))
		}
	}
	type answer func(http.ResponseWriter, *http.Request, cardQuery)
	for path, give := range map[string]answer{"ord": word, "soga": story} {
		mux.HandleFunc("GET /"+path, func(w http.ResponseWriter,
			r *http.Request) {
			q := webCard(r)
			if !refuseLang(w, q.Book, q.Lang) {
				give(w, r, q)
			}
		})
		mux.HandleFunc("POST "+apiPrefix+path, func(
			w http.ResponseWriter, r *http.Request) {
			if q, ok := readCard(w, r); ok {
				give(w, r, q)
			}
		})
	}
}
