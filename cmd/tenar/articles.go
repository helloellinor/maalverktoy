package main

// The reading list: web articles saved to read here, kept apart from
// the books. An article opens in the same reader as a book, with lookup
// and cards. How they are saved is in internal/article; how to save one
// from Safari or the phone is in ARTICLES.md.
//
// The list belongs to the owner. friendView does not name it, so a
// friend has none, and gets no routes to it.

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"aasen/internal/article"
	"aasen/internal/epub"
)

// listName is a working label: the user has not chosen the name yet
// (Leseliste, Lesnad or Gøymt).
const listName = "Leseliste"

// The articles are other people's text: the folder is outside git.
var articleDir = flag.String("articles", "bøker/artiklar",
	"mappa med dei lagra artiklane (utanfor git)")

func init() {
	bibliotekFunc["listName"] = func() string { return listName }
	bibliotekFunc["day"] = nynorskDay
}

func (b *Bibliotek) openArticles() {
	b.articles = article.Open(*articleDir)
	log.Printf("%d artiklar i %s", b.articles.Len(), *articleDir)
}

// article finds a saved article, also when there is no list.
func (b *Bibliotek) article(id string) (*article.Entry, bool) {
	if b.articles == nil {
		return nil, false
	}
	return b.articles.Get(id)
}

// anyBook gives the book with this id. An article is a book with one
// part, so cards can be made from it like from any other.
func (b *Bibliotek) anyBook(id string) *epub.Bok {
	if bk := b.bok[id]; bk != nil {
		return bk
	}
	e, ok := b.article(id)
	if !ok {
		return nil
	}
	part := epub.Kapittel{Tittel: e.Site, Tekst: e.Part.Text()}
	return &epub.Bok{Id: e.Id, Tittel: e.Title,
		Forfattar: e.Byline(), Maal: e.Lang,
		Kapittel: []epub.Kapittel{part}}
}

// articleKind is the order of sources for an article: Norwegian has
// its own, Danish goes with Ibsen, and the rest are foreign.
func (b *Bibliotek) articleKind(id string) (string, bool) {
	e, ok := b.article(id)
	if !ok {
		return "", false
	}
	if e.Lang == "da" {
		return "ibsen", true
	}
	return e.Lang, true
}

// ---- Pages -----------------------------------------------------------

type articleTab struct {
	Status, Name string
	On           bool
}

type articleList struct {
	Tabs    []articleTab
	Status  string
	Entries []*article.Entry
	Failed  string // why the last link was not saved
	Address string // that link
	Due     int    // cards due
}

type articlePage struct {
	*article.Entry
	Due int // cards due
}

var tabNames = [][2]string{{article.Unread, "Ulesne"},
	{article.Read, "Lesne"}, {article.Archived, "Arkiv"}}

func (b *Bibliotek) articleList(status string) articleList {
	if status != article.Read && status != article.Archived {
		status = article.Unread
	}
	l := articleList{Status: status, Entries: b.articles.List(status),
		Due: b.kort.forfalne()}
	for _, t := range tabNames {
		on := t[0] == status
		l.Tabs = append(l.Tabs, articleTab{t[0], t[1], on})
	}
	return l
}

var months = strings.Fields("januar februar mars april mai juni juli " +
	"august september oktober november desember")

func nynorskDay(s string) string {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d. %s %d", t.Day(), months[t.Month()-1],
		t.Year())
}

func (b *Bibliotek) articleRoutes(mux *http.ServeMux,
	show func(http.ResponseWriter, string, any)) {
	if b.articles == nil {
		return
	}
	mux.HandleFunc("GET /articles", func(w http.ResponseWriter,
		r *http.Request) {
		show(w, "articles.html", b.articleList(r.FormValue("status")))
	})
	mux.HandleFunc("GET /articles/{id}", func(w http.ResponseWriter,
		r *http.Request) {
		e, ok := b.article(r.PathValue("id"))
		if !ok {
			http.NotFound(w, r)
			return
		}
		show(w, "article.html", articlePage{e, b.kort.forfalne()})
	})
	mux.HandleFunc("GET /articles/{id}/img/{name}", b.articlePicture)
	mux.HandleFunc("POST /articles", ownPages(func(
		w http.ResponseWriter, r *http.Request) {
		addr := r.FormValue("url")
		_, _, err := b.articles.Save(r.Context(), findAddress(addr), "")
		if err != nil {
			log.Printf("article: %v", err)
			l := b.articleList(article.Unread)
			l.Failed, _ = saveFailure(err)
			l.Address = addr
			show(w, "articles.html", l)
			return
		}
		http.Redirect(w, r, veg("/articles"), http.StatusSeeOther)
	}))
	mux.HandleFunc("POST /articles/{id}", ownPages(b.changeArticle))
	mux.HandleFunc("POST /api/v1/articles",
		ownPages(b.saveFromOutside))
}

func (b *Bibliotek) articlePicture(w http.ResponseWriter,
	r *http.Request) {
	file, ok := b.articles.Picture(r.PathValue("id"),
		r.PathValue("name"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, file)
}

// changeArticle sets what the form names: status, author or place.
func (b *Bibliotek) changeArticle(w http.ResponseWriter,
	r *http.Request) {
	id := r.PathValue("id")
	e, ok := b.article(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	r.ParseForm()
	form := r.PostForm
	status, block := form.Get("status"), form.Get("block")
	switch status {
	case "", article.Unread, article.Read, article.Archived:
	default:
		http.Error(w, "unknown status", http.StatusBadRequest)
		return
	}
	if block != "" && !e.Part.Has(block) {
		http.Error(w, "unknown block", http.StatusBadRequest)
		return
	}
	offset, _ := strconv.Atoi(form.Get("offset"))
	err := b.articles.Update(id, func(s *article.State) {
		if status != "" {
			s.Status = status
		}
		if form.Has("author") {
			s.Author = oneLine(form.Get("author"), 200)
		}
		if form.Has("block") {
			s.Block, s.Offset = block, max(0, offset)
		}
	})
	if err != nil {
		log.Printf("article %s: %v", id, err)
		http.Error(w, "vart ikkje lagra",
			http.StatusInternalServerError)
		return
	}
	to := veg("/articles?status=%s", e.State.Status)
	if form.Has("block") {
		w.WriteHeader(http.StatusNoContent)
		return
	} else if form.Has("author") {
		to = veg("/articles/%s", id)
	}
	http.Redirect(w, r, to, http.StatusSeeOther)
}

func oneLine(s string, most int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	return string(r[:min(len(r), most)])
}
