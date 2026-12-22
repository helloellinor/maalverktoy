package article

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"aasen/internal/bok"
)

// Save saves the article at an address. page is the page as the
// reader's own browser has it, or "" to fetch it from the web. The
// second result is false when the article was there already.
//
// A saved article is not touched again, with one exception: an opening
// gives way to more of the article, saved from where the reader is
// logged in. The opening is kept beside it.
func (s *Store) Save(ctx context.Context, addr,
	page string) (*Entry, bool, error) {
	u, err := CleanURL(addr)
	if err != nil {
		return nil, false, err
	}
	old, there := s.Get(idOf(u))
	if there && (page == "" || !old.Partial()) {
		return old, false, nil
	}
	loggedIn := page != ""
	if !loggedIn {
		page, u, err = s.fetchPage(ctx, u)
		if err != nil {
			return nil, false, err
		}
		// a short link has led to the real address
		if u, err = CleanURL(u.String()); err != nil {
			return nil, false, err
		}
		if e, ok := s.Get(idOf(u)); ok {
			return e, false, nil
		}
	}
	doc, err := parsePage(page)
	if err != nil {
		return nil, false, err
	}
	d, err := read(doc, u, loggedIn)
	if err != nil {
		return nil, false, err
	}
	if there && d.meta.Words <= old.Words {
		return old, false, nil
	}
	if d.meta.Published == "" && d.feed != "" {
		d.meta.Published = s.feedDay(ctx, d.feed, u)
	}
	d.book.Aar = yearOf(d.meta.Published)
	d.book.Id = idOf(u)
	e, err := s.freeze(ctx, d)
	return e, err == nil, err
}

// yearOf is the year in 2006-01-02, or 0.
func yearOf(day string) int {
	year, _, _ := strings.Cut(day, "-")
	n, _ := strconv.Atoi(year)
	return n
}

// freeze fetches the pictures and puts the copy in its place, whole or
// not at all.
func (s *Store) freeze(ctx context.Context, d *draft) (*Entry, error) {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp(s.dir, ".new-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp) // gone already when all went well
	pictures := filepath.Join(tmp, "img")
	if err := os.Mkdir(pictures, 0o700); err != nil {
		return nil, err
	}
	s.copyPictures(ctx, d.blocks, pictures)

	part := bok.Del{Id: partId, Tittel: d.book.Tittel}
	for _, b := range d.blocks {
		if b.Slag == bok.Figure && b.Picture == nil &&
			len(b.Bitar) == 0 {
			continue // no picture came, and no caption either
		}
		part.Blokker = append(part.Blokker, b)
	}
	d.book.Delar = []bok.Del{part}
	d.meta.Saved = s.now().UTC().Truncate(time.Second)
	return s.place(tmp, &Entry{Meta: d.meta, frozen: d.book,
		State: State{Status: Unread}})
}

// place gives the blocks their ids and moves the copy from tmp to where
// it belongs. Blocks that were in the opening keep the id they had, so
// the reading place and the cards hold when the rest comes.
func (s *Store) place(tmp string, e *Entry) (*Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := e.frozen.Id
	dir := filepath.Join(s.dir, id)
	old, there := s.entries[id]
	if there {
		if !old.Partial() || e.Words <= old.Words {
			c := *old // saved twice at the same time
			return &c, nil
		}
		e.State = old.State
	}
	e.setModel()
	err := errors.Join(
		bok.GjevIdar(e.frozen, filepath.Join(s.dir, "ids")),
		writeJSON(filepath.Join(tmp, "book.json"), e.frozen),
		writeJSON(filepath.Join(tmp, "article.json"), e.Meta),
		writeJSON(filepath.Join(tmp, "state.json"), e.State))
	if err != nil {
		return nil, err
	}
	if there {
		kept := filepath.Join(s.dir, ".old-"+id+"-"+
			old.Saved.Format("20060102T150405"))
		if err := os.Rename(dir, kept); err != nil {
			return nil, err
		}
	}
	if err := os.Rename(tmp, dir); err != nil {
		return nil, err
	}
	s.entries[id] = e
	c := *e
	return &c, nil
}

// copyPictures fetches the pictures at once, a few at a time: the
// papers' links to them run out.
func (s *Store) copyPictures(ctx context.Context, blocks []*bok.Blokk,
	dir string) {
	var wait sync.WaitGroup
	slots := make(chan struct{}, 4)
	n := 0
	for _, b := range blocks {
		if b.Picture == nil {
			continue
		}
		if n == maxPictures {
			b.Picture = nil
			continue
		}
		n++
		name := filepath.Join(dir, fmt.Sprint(n))
		wait.Add(1)
		go func() {
			defer wait.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			if err := s.copyPicture(ctx, b, name); err != nil {
				addr, _, _ := strings.Cut(b.Picture.Src, "?")
				log.Printf("picture %s: %v", addr, err)
				b.Picture = nil
			}
		}()
	}
	wait.Wait()
}

func (s *Store) copyPicture(ctx context.Context, b *bok.Blokk,
	name string) error {
	p, err := s.fetchPicture(ctx, b.Picture.Src)
	if err != nil {
		return err
	}
	if p.width < smallPicture && len(b.Bitar) == 0 {
		return errors.New("small and without a caption: decoration")
	}
	name += p.ext
	if err := os.WriteFile(name, p.data, 0o600); err != nil {
		return err
	}
	b.Picture.Src = filepath.Base(name)
	b.Picture.Width, b.Picture.Height = p.width, p.height
	return nil
}
