package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"aasen/internal/drill"
)

func (x rig) oldWords(cookie string) (v oldView) {
	x.t.Helper()
	w := x.do("GET", "/oldwords/now", cookie, "")
	x.want(w, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		x.t.Fatal(err)
	}
	return v
}

func (x rig) act(cookie, act, word string) (v oldView) {
	x.t.Helper()
	w := x.do("POST", "/oldwords", cookie, url.Values{"act": {act},
		"word": {word}}.Encode())
	x.want(w, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		x.t.Fatal(err)
	}
	return v
}

func TestOldWordList(t *testing.T) {
	all := oldWordsAll()
	if len(all.keys) != 646 || len(all.known) != 646 {
		t.Fatalf("%d words, %d keys", len(all.keys), len(all.known))
	}
	used, compared := map[string]bool{}, []string{}
	for _, w := range all.words {
		if w.Word == "" || w.ID == "" || w.Meaning == "" ||
			w.Norse == "" || !slices.Contains(oldThemes, w.Theme) {
			t.Errorf("not whole: %+v", w)
		}
		if w.Compared {
			compared = append(compared, w.Word)
		}
		used[w.Theme] = true
	}
	slices.Sort(compared)
	if strings.Join(compared, " ") != "gjæv øyen" {
		t.Errorf("only compared: %v", compared)
	}
	if len(used) != len(oldThemes) {
		t.Errorf("%d themes are used", len(used))
	}
}

// What a reader keeps is on disk before the answer comes, in a file of
// its own, and is there after a restart. The cards are not touched.
func TestOldWordsSaved(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	x.want(x.do("POST", "/kort", owner,
		"slag=ord&bok=grammatik&ord=hest&tekst=ein+hest"), 200)
	cards, err := os.ReadFile(filepath.Join(x.cards, drill.LogFile))
	if err != nil {
		t.Fatal(err)
	}
	before := time.Now().Add(-time.Second)
	first := x.oldWords(owner).Now.Word
	v := x.act(owner, oldKeep, first)
	if !v.Done || !slices.Equal(v.Kept, []string{first}) ||
		v.Now.Word == first {
		t.Fatalf("after the first: %+v", v)
	}
	second := v.Now.Word
	v = x.act(owner, oldPass, second)

	var file struct {
		Kept map[string]struct {
			Kept time.Time
			Due  int
		}
		Seen []string
	}
	raw, err := os.ReadFile(filepath.Join(x.cards, "oldwords.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	k := file.Kept[first]
	if len(file.Kept) != 1 || k.Due != 1+backFirst ||
		k.Kept.Before(before) || k.Kept.After(time.Now()) ||
		!slices.Equal(file.Seen, []string{first, second}) {
		t.Errorf("the file: %s", raw)
	}
	again, err := readDrawer(x.cards).get()
	if err != nil || again.Rev != v.Rev || again.Now != v.Now ||
		!slices.Equal(again.Kept, v.Kept) {
		t.Errorf("after a restart: %+v, want %+v (%v)", again, v, err)
	}
	after, _ := os.ReadFile(filepath.Join(x.cards, drill.LogFile))
	if string(after) != string(cards) {
		t.Error("the card log was changed")
	}
	page := x.do("GET", "/oldwords", owner, "", asPage...)
	x.want(page, 200)
	if s := page.Body.String(); !strings.Contains(s, `"`+first+`"`) ||
		!strings.Contains(s, oldWordsName) {
		t.Error("the page lacks the state or its name")
	}
	if s := x.do("GET", "/", owner, "").Body.String(); !strings.Contains(s,
		`href="/bibliotek/oldwords"`) {
		t.Error("no way in from the front page")
	}
}

func TestOldWordsApart(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	friend := x.in(friendID, "Kari", false)
	first := x.oldWords(owner).Now.Word
	x.act(owner, oldKeep, first)
	v := x.oldWords(friend)
	if len(v.Kept) != 0 || v.Now.Word != first {
		t.Errorf("the friend has the owner's: %+v", v)
	}
	x.act(friend, oldPass, first)
	second := x.oldWords(friend).Now.Word
	x.act(friend, oldKeep, second)
	if v := x.oldWords(owner); !slices.Equal(v.Kept, []string{first}) {
		t.Errorf("the owner: %v", v.Kept)
	}
	if v := x.oldWords(friend); !slices.Equal(v.Kept, []string{second}) {
		t.Errorf("the friend: %v", v.Kept)
	}
	f := filepath.Join(x.cards, "decks", friendID, "oldwords.json")
	if _, err := os.Stat(f); err != nil {
		t.Error(err)
	}
}

func TestOldWordsSignedOut(t *testing.T) {
	x := newRig(t)
	word := oldWordsAll().keys[0]
	x.want(x.do("GET", "/oldwords", "", "", asPage...), 303)
	x.want(x.do("GET", "/oldwords/now", "", ""), 401)
	x.want(x.do("POST", "/oldwords", "", "act=keep&word="+word), 401)
	if _, err := os.Stat(filepath.Join(x.cards,
		"oldwords.json")); !os.IsNotExist(err) {
		t.Errorf("something was saved: %v", err)
	}
}

// What can't be saved is not kept, and the page is told.
func TestOldWordsNotSaved(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	was := x.oldWords(owner)
	good := x.b.drawer.path
	// a file where the folder should be
	x.b.drawer.path = filepath.Join(good, "no", "oldwords.json")
	if err := os.WriteFile(good, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	w := x.do("POST", "/oldwords", owner, "act=keep&word="+was.Now.Word)
	x.want(w, http.StatusInternalServerError)
	if v := x.oldWords(owner); v.Rev != was.Rev || v.Now != was.Now ||
		len(v.Kept) != 0 {
		t.Errorf("changed without being saved: %+v", v)
	}
	x.b.drawer.path = good
	if v := x.act(owner, oldKeep, was.Now.Word); len(v.Kept) != 1 {
		t.Errorf("the next try: %+v", v)
	}
	for _, body := range []string{"act=keep&word=tull:1", "act=keep",
		"act=eat&word=" + was.Now.Word} {
		x.want(x.do("POST", "/oldwords", owner, body), 400)
	}
}

// A file that can't be read is left as it is.
func TestOldWordsBrokenFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "oldwords.json")
	const half = `{"rev":3,"kept":{"ljom:17699":{"ke`
	if err := os.WriteFile(path, []byte(half), 0o600); err != nil {
		t.Fatal(err)
	}
	o := readDrawer(dir)
	if _, err := o.get(); err == nil {
		t.Error("an unreadable drawer is shown as empty")
	}
	if _, err := o.do(oldKeep, oldWordsAll().keys[0], 0,
		time.Now()); err == nil {
		t.Error("it was written over")
	}
	if raw, _ := os.ReadFile(path); string(raw) != half {
		t.Errorf("now %s", raw)
	}
}

// drawerAt is a new drawer, and do in it without a clock.
func drawerAt(t *testing.T) (*drawerFile, func(string, string) oldView) {
	o := readDrawer(t.TempDir())
	return o, func(act, word string) oldView {
		t.Helper()
		v, err := o.do(act, word, o.has.Rev, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

// A kept word is back after eight cards, with two new ones between those
// that come back, and then rests 40, 120, 360 and at most 1000 cards.
func TestOldWordsComeBack(t *testing.T) {
	o, do := drawerAt(t)
	first := o.has.Now.Word
	do(oldKeep, first)
	kept := o.has.Kept[first].Kept
	cards := 1
	for !o.has.Now.Back {
		do(oldPass, o.has.Now.Word)
		if cards++; cards > 20 {
			t.Fatal("it never came back")
		}
	}
	if o.has.Now.Word != first || cards != 1+backFirst {
		t.Errorf("%s back after %d", o.has.Now.Word, cards)
	}
	do(oldSoon, first)
	if k := o.has.Kept[first]; k.Due != o.has.Turned+backSoon ||
		k.Rests != 0 {
		t.Errorf("soon: %+v at %d", k, o.has.Turned)
	}
	for i, want := range []int{40, 120, 360, 1000, 1000} {
		o.has.Now = &oldCard{Word: first, Back: true}
		do(oldRest, first)
		if k := o.has.Kept[first]; k.Due != o.has.Turned+want ||
			k.Rests != i+1 || !k.Kept.Equal(kept) {
			t.Errorf("rest %d: %+v at %d", i+1, k, o.has.Turned)
		}
	}
}

func TestOldWordsUndo(t *testing.T) {
	o, do := drawerAt(t)
	first := o.has.Now.Word
	start := o.has.clone()
	for _, act := range []string{oldKeep, oldPass} {
		if v := do(act, first); !v.Undo {
			t.Errorf("%s can't be undone", act)
		}
		v := do(oldAgain, "")
		if !v.Done || v.Undo || v.Now.Word != first || len(v.Kept) != 0 ||
			len(o.has.Seen) != 0 || o.has.Turned != start.Turned ||
			o.has.Fresh != start.Fresh {
			t.Errorf("%s undone: %+v", act, o.has)
		}
	}
	// Another device has answered since: nothing to take back here.
	do(oldKeep, first)
	rev := o.has.Rev
	do(oldPass, o.has.Now.Word)
	if v, _ := o.do(oldAgain, "", rev, time.Now()); v.Done {
		t.Error("undid what the other device did")
	}
	// A word from the drawer goes back to how it rested.
	o.has.Now = &oldCard{Word: first, Back: true}
	was := o.has.Kept[first]
	do(oldRest, first)
	do(oldAgain, "")
	if o.has.Kept[first] != was || !o.has.Now.Back {
		t.Errorf("%+v, want %+v", o.has.Kept[first], was)
	}
}

// Two devices can have the same card in front.
func TestOldWordsTwoDevices(t *testing.T) {
	o, do := drawerAt(t)
	first := o.has.Now.Word
	now := do(oldPass, first).Now
	// The other one still shows the first word, and keeps it.
	if v := do(oldKeep, first); !slices.Equal(v.Kept, []string{first}) ||
		v.Now != now || v.Undo {
		t.Errorf("%+v", v)
	}
	kept := o.has.Kept[first]
	for _, act := range []string{oldKeep, oldPass, oldRest, oldSoon,
		oldTake} {
		if v := do(act, first); v.Done || o.has.Kept[first] != kept {
			t.Errorf("%s again: %+v", act, o.has.Kept[first])
		}
	}
	// Let go in the drawer, it does not come as a new word again.
	if v := do(oldDrop, first); len(v.Kept) != 0 || !v.Done {
		t.Errorf("dropped: %+v", v)
	}
	// Taken from the drawer, the card in front is another.
	if v := do(oldTake, now.Word); v.Now == now || v.Undo {
		t.Errorf("taken: %+v", v)
	}
}

func TestOldWordsToTheEnd(t *testing.T) {
	o, do := drawerAt(t)
	first := o.has.Now.Word
	for range oldWordsAll().keys {
		do(oldPass, o.has.Now.Word)
	}
	if o.has.Now.Word != first || o.has.Now.Back || len(o.has.Seen) != 0 {
		t.Errorf("not from the top again: %+v", o.has.Now)
	}
	o, do = drawerAt(t)
	for !o.has.Now.Back {
		do(oldKeep, o.has.Now.Word)
		for range 2 {
			if !o.has.Now.Back {
				do(oldPass, o.has.Now.Word)
			}
		}
	}
	// With all seen, only the drawer is left, and not the same card twice.
	o.has.Seen = slices.Clone(oldWordsAll().keys)
	for range 20 {
		was := o.has.Now.Word
		v := do(oldSoon, was)
		if !v.Now.Back || v.Now.Word == was {
			t.Fatalf("%+v after %s", v.Now, was)
		}
	}
}
