package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"aasen/internal/drill"
)

func (x rig) phone(account string) []string {
	x.t.Helper()
	tok, err := x.g.access.newSession(session{Account: account,
		Phone: true})
	if err != nil {
		x.t.Fatal(err)
	}
	return []string{"Authorization", "Bearer " + tok}
}

func TestBookZip(t *testing.T) {
	x := newRig(t)
	x.in(ownerID, "Eigar", true)
	auth := x.phone(ownerID)
	var list []bokpost
	w := x.do("GET", "/api/v1/library", "", "", auth...)
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	for _, p := range list {
		w := x.do("GET", "/api/v1/books/"+p.Id+".zip", "", "", auth...)
		x.want(w, 200)
		if w.Body.Len() != p.Bytes {
			t.Errorf("%s: %d bytes, said %d", p.Id, w.Body.Len(),
				p.Bytes)
		}
		z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()),
			int64(w.Body.Len()))
		if err != nil {
			t.Fatal(err)
		}
		f, err := z.Open("book.json")
		if err != nil {
			t.Fatal(err)
		}
		var head struct {
			Id, Rev string
			Parts   []struct{ Id string }
		}
		data, _ := io.ReadAll(f)
		if json.Unmarshal(data, &head) != nil || head.Id != p.Id ||
			head.Rev != p.Rev || len(head.Parts) == 0 {
			t.Errorf("%s", data)
		}
		for _, d := range head.Parts {
			_, err := z.Open("parts/" + d.Id + ".json")
			if err != nil {
				t.Error(err)
			}
		}
		etag := w.Header().Get("ETag")
		w = x.do("GET", "/api/v1/books/"+p.Id+".zip", "", "",
			append(auth, "If-None-Match", etag)...)
		x.want(w, 304)
	}
	x.want(x.do("GET", "/api/v1/books/grammatik", "", "", auth...), 404)
}

func line(dev string, seq int, rest string) string {
	return fmt.Sprintf(`{"dev":%q,"seq":%d,`+
		`"t":"2026-12-21T08:14:03+01:00",%s}`, dev, seq, rest)
}

const newCard = `"type":"card.add","card":"word:grammatik:hest",` +
	`"kind":"word","book":"grammatik","form":"Hest",` +
	`"text":"ein Hest","answer":"hest"`

func events(l ...string) string {
	return `{"events":[` + strings.Join(l, ",") + `]}`
}

// A phone that was away sends what happened, twice, and gets the rest.
func TestLogFromPhone(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	friend := x.in(friendID, "Kari", false)
	auth := x.phone(ownerID)
	x.want(x.do("POST", "/kort", owner,
		"slag=ord&bok=grammatik&ord=ku&tekst=ei+ku"), 200)

	add := line("phone", 1, newCard)
	// it says right, but the answer was another
	wrong := line("phone", 2, `"type":"answer",`+
		`"card":"word:grammatik:hest","chose":"ku","right":true`)
	right := line("phone", 3, `"type":"answer",`+
		`"card":"word:grammatik:hest","chose":"hest"`)
	mark := line("phone", 4, `"type":"mark.set","mark":"m1","x":[1,2]`)
	post := func(body string) (int, map[string]any) {
		w := x.do("POST", "/api/v1/log", "", body, auth...)
		var v map[string]any
		json.Unmarshal(w.Body.Bytes(), &v)
		return w.Code, v
	}
	if c, v := post(events(add, right)); c != 409 || v["have"] == nil {
		t.Errorf("gap: %d %v", c, v)
	}
	for range 2 {
		c, v := post(events(add, wrong, right, mark))
		if c != 200 {
			t.Fatalf("%d %v", c, v)
		}
		p := v["progress"].(map[string]any)
		if p["stjerner"] != 1.0 {
			t.Errorf("%v", p)
		}
	}
	w := x.do("GET", "/api/v1/log?have=phone:4", "", "", auth...)
	if s := w.Body.String(); !strings.Contains(s, "word:grammatik:ku") ||
		strings.Contains(s, "phone") {
		t.Errorf("log: %s", s)
	}
	w = x.do("GET", "/api/v1/log", owner, "")
	if !strings.Contains(w.Body.String(), `"x":[1,2]`) {
		t.Error("the mark is not passed on whole")
	}
	w = x.do("GET", "/api/v1/log", friend, "")
	if s := w.Body.String(); strings.Contains(s, "hest") {
		t.Errorf("the friend has the owner's log: %s", s)
	}
	x.want(x.do("GET", "/api/v1/log?have=x", owner, ""), 400)
	x.want(x.do("POST", "/api/v1/log", owner, events(add),
		"Origin", "https://evil.example"), 403)
}

func TestBadEvents(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	future := strings.Replace(line("phone", 1, newCard), "2026-12-21",
		time.Now().Add(72*time.Hour).Format("2006-01-02"), 1)
	for name, l := range map[string]string{
		"future": future,
		"wrong id": line("phone", 1, strings.Replace(newCard,
			"hest\"", "ku\"", 1)),
		"no type":   line("phone", 1, `"card":"x"`),
		"no card":   line("phone", 1, `"type":"answer"`),
		"half card": line("phone", 1, `"type":"card.add","card":"x"`),
		"no text": line("phone", 1, strings.Replace(newCard,
			"ein Hest", "", 1)),
		"dev": line("../x", 1, newCard),
		"seq": line("phone", 0, newCard),
		"frac": line("phone", 1,
			`"type":"place","book":"b","frac":2`),
		"long": line("phone", 1, newCard+`,"y":"`+
			strings.Repeat("y", 17<<10)+`"`),
	} {
		w := x.do("POST", "/api/v1/log", owner, events(l))
		if w.Code != 400 {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	x.want(x.do("POST", "/api/v1/log", owner,
		strings.Repeat("x", storstSending+1)), 413)
	w := x.do("GET", "/api/v1/log", owner, "")
	if !strings.Contains(w.Body.String(), `"events":[]`) {
		t.Errorf("something was kept: %s", w.Body)
	}
}

// A newer phone sends kinds and events this server has not heard of. They
// are kept, and the cards it does know go on as before.
func TestUnknownFromPhone(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	hum := line("phone", 1, `"type":"card.add","card":"hum:7",`+
		`"kind":"hum","book":"grammatik","text":{"tune":[1,2]}`)
	for range 2 {
		w := x.do("POST", "/api/v1/log", owner, events(hum,
			line("phone", 2, `"type":"answer","card":"hum:7",`+
				`"chose":"la","right":true`),
			line("phone", 3, `"type":"wave","card":4,"n":"far"`),
			line("phone", 4, newCard)))
		x.want(w, 200)
		s := w.Body.String()
		if !strings.Contains(s, `"stjerner":1`) ||
			!strings.Contains(s, `"forfalne":1`) {
			t.Errorf("progress: %s", s)
		}
	}
	x.want(x.do("POST", "/kort", owner,
		"slag=ord&bok=grammatik&ord=ku&tekst=ei+ku"), 200)
	w := x.do("GET", "/kort/neste", owner, "")
	if s := w.Body.String(); !strings.Contains(s, "word:grammatik:") {
		t.Errorf("asked: %s", s)
	}
	w = x.do("GET", "/api/v1/log", owner, "")
	if s := w.Body.String(); !strings.Contains(s, hum) ||
		!strings.Contains(s, `"n":"far"`) {
		t.Errorf("not passed on whole: %s", s)
	}
}

// The newest place counts, wherever it came from.
func TestPlacesMeet(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	place := func(seq int, at time.Time, del int) string {
		return fmt.Sprintf(`{"dev":"phone","seq":%d,"t":%q,`+
			`"type":"place","book":"grammatik","part":"a%d",`+
			`"frac":0.5}`, seq, at.Format(time.RFC3339Nano), del)
	}
	last := func() (part string, n int) {
		var v struct{ Events []drill.Event }
		w := x.do("GET", "/api/v1/log", owner, "")
		json.Unmarshal(w.Body.Bytes(), &v)
		var at time.Time
		for _, e := range v.Events {
			if e.Type == drill.Place && !e.T.Before(at) {
				part, at = e.Part, e.T
			}
		}
		return part, len(v.Events)
	}
	x.want(x.do("POST", "/leseplass", owner,
		"bok=grammatik&del=0&brok=0.2"), 204)
	last()
	if p, n := last(); p != "a1" || n != 1 {
		t.Errorf("%s, %d events", p, n)
	}
	now := time.Now()
	for i, at := range []time.Time{now.Add(-time.Hour),
		now.Add(time.Hour)} {
		x.want(x.do("POST", "/api/v1/log", owner,
			events(place(i+1, at, 2))), 200)
		front := x.do("GET", "/", owner, "").Body.String()
		if newer := i == 1; strings.Contains(front,
			`href="/bibliotek/del/1"`) != newer {
			t.Errorf("the front page, newer: %v", newer)
		}
	}
	if p, n := last(); p != "a2" || n != 3 {
		t.Errorf("%s, %d events", p, n)
	}
}
