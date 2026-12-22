package article

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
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
	if there && d.book.Words <= old.Words {
		return old, false, nil
	}
	if d.book.Published == "" && d.feed != "" {
		d.book.Published = s.feedDay(ctx, d.feed, u)
	}
	d.book.Id = idOf(u)
	e, err := s.freeze(ctx, d)
	return e, err == nil, err
}

// freeze fetches the pictures, gives the blocks their ids, and puts the
// copy in its place whole or not at all.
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
	err = errors.Join(os.Mkdir(pictures, 0o700),
		os.Mkdir(filepath.Join(tmp, "parts"), 0o700))
	if err != nil {
		return nil, err
	}
	s.copyPictures(ctx, d.blocks, pictures)

	part := Part{Id: partId, Title: d.book.Title}
	for _, b := range d.blocks {
		if b.Kind == Figure && b.Src == "" && len(b.Paras) == 0 {
			continue // no picture came, and no caption either
		}
		b.Id = fmt.Sprintf("%s.b%d", partId, len(part.Blocks)+1)
		part.Blocks = append(part.Blocks, b)
	}
	d.book.Parts = []PartRef{{partId, part.Title}}
	d.book.Rev = revOf(part)
	d.book.Saved = s.now().UTC().Truncate(time.Second)
	err = errors.Join(writeJSON(partFile(tmp), part),
		writeJSON(filepath.Join(tmp, "book.json"), d.book))
	if err != nil {
		return nil, err
	}
	return s.place(tmp, &Entry{Book: d.book, Part: part,
		State: State{Status: Unread}})
}

// place moves the finished copy from tmp to where it belongs.
func (s *Store) place(tmp string, e *Entry) (*Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	dir := filepath.Join(s.dir, e.Id)
	if old, ok := s.entries[e.Id]; ok {
		if !old.Partial() || e.Words <= old.Words {
			c := *old // saved twice at the same time
			return &c, nil
		}
		// The place is in the old text; the rest still holds.
		e.State = old.State
		e.State.Block, e.State.Offset = "", 0
		err := writeJSON(filepath.Join(tmp, "state.json"), e.State)
		if err != nil {
			return nil, err
		}
		kept := filepath.Join(s.dir, ".old-"+e.Id+"-"+old.Rev)
		if err := os.Rename(dir, kept); err != nil {
			return nil, err
		}
	}
	if err := os.Rename(tmp, dir); err != nil {
		return nil, err
	}
	s.entries[e.Id] = e
	c := *e
	return &c, nil
}

// copyPictures fetches the pictures at once, a few at a time: the
// papers' links to them run out.
func (s *Store) copyPictures(ctx context.Context, blocks []Block,
	dir string) {
	var wait sync.WaitGroup
	slots := make(chan struct{}, 4)
	n := 0
	for i := range blocks {
		b := &blocks[i]
		if b.Kind != Figure || b.remote == "" || n == maxPictures {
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
				addr, _, _ := strings.Cut(b.remote, "?")
				log.Printf("picture %s: %v", addr, err)
			}
		}()
	}
	wait.Wait()
}

func (s *Store) copyPicture(ctx context.Context, b *Block,
	name string) error {
	p, err := s.fetchPicture(ctx, b.remote)
	if err != nil {
		return err
	}
	if p.width < smallPicture && len(b.Paras) == 0 {
		return errors.New("small and without a caption: decoration")
	}
	name += p.ext
	if err := os.WriteFile(name, p.data, 0o600); err != nil {
		return err
	}
	b.Src = filepath.Base(name)
	b.Width, b.Height = p.width, p.height
	return nil
}
