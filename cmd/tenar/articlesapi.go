package main

// Saving from outside the reader: a Safari Shortcut, or an app's share
// menu. ARTICLES.md has the steps.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"strings"

	"aasen/internal/article"
)

const maxPost = 14 << 20 // a whole page from the browser, at most

// ownPages turns away what other sites make the browser send. A
// Shortcut or an app is no browser and says nothing about sites.
func ownPages(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Sec-Fetch-Site") {
		case "", "none", "same-origin":
			r.Body = http.MaxBytesReader(w, r.Body, maxPost)
			h(w, r)
		default:
			http.Error(w, "wrong origin", http.StatusForbidden)
		}
	}
}

// savedAnswer is what POST /api/v1/articles answers. Message is ready
// to show to the reader as it is.
type savedAnswer struct {
	Id      string `json:"id,omitempty"`
	Title   string `json:"title,omitempty"`
	Site    string `json:"site,omitempty"`
	Minutes int    `json:"minutes,omitempty"`
	Extent  string `json:"extent,omitempty"`
	New     bool   `json:"new"`
	Error   string `json:"error,omitempty"`
	Message string `json:"message"`
}

// saveFromOutside takes {url, html?} as JSON or as a form. html is the
// page as the reader's own browser has it, logged in or not.
func (b *Bibliotek) saveFromOutside(w http.ResponseWriter,
	r *http.Request) {
	var in struct {
		URL  string `json:"url"`
		HTML string `json:"html"`
	}
	kind := r.Header.Get("Content-Type")
	if strings.HasPrefix(kind, "application/json") {
		err := json.NewDecoder(r.Body).Decode(&in)
		if err != nil {
			answer(w, http.StatusBadRequest, savedAnswer{
				Error:   "invalid JSON",
				Message: "Vart ikkje lagra."})
			return
		}
	} else {
		in.URL, in.HTML = r.FormValue("url"), r.FormValue("html")
	}
	e, isNew, err := b.articles.Save(r.Context(),
		findAddress(in.URL), in.HTML)
	if err != nil {
		log.Printf("article: %v", err)
		text, status := saveFailure(err)
		answer(w, status, savedAnswer{Error: err.Error(),
			Message: text})
		return
	}
	answer(w, http.StatusOK, savedAnswer{Id: e.Id(),
		Title: e.Title(), Site: e.Site, Minutes: e.Minutes(),
		Extent: e.Extent(), New: isNew,
		Message: savedMessage(e, isNew)})
}

func answer(w http.ResponseWriter, status int, a savedAnswer) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(a)
}

func savedMessage(e *article.Entry, isNew bool) string {
	what := "Lagra"
	if !isNew {
		what = "Låg der alt"
	}
	switch e.Extent() {
	case article.Opening:
		what += ", men berre starten"
	case article.Unsure:
		what += ", men kanskje berre starten"
	}
	return fmt.Sprintf("%s: %s · %d min", what, e.Title(),
		e.Minutes())
}

// saveFailure says why an article was not saved, in the reader's words.
func saveFailure(err error) (string, int) {
	switch {
	case errors.Is(err, article.ErrNoText):
		return "Fann ingen artikkel på sida.",
			http.StatusUnprocessableEntity
	case errors.Is(err, article.ErrAddress):
		return "Dette er inga nettadresse.", http.StatusBadRequest
	}
	return "Fekk ikkje tak i sida.", http.StatusBadGateway
}

var addressRE = regexp.MustCompile(`https?://[^\s<>"]+`)

// findAddress finds the link in what was shared: some apps send the
// title and the link as one text.
func findAddress(s string) string {
	if m := addressRE.FindString(s); m != "" {
		return m
	}
	return s
}
