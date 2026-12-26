package main

// Telefonen hentar ordi til ei bok han tek med, medan dei kjem. Heile
// lista er mange megabyte, so han fær eit merke med kvart svar, og sender
// det som since neste gong. Daa kjem berre det som er nytt.

import (
	"fmt"
	"hash/fnv"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// stampNew set minnet til aa merkja nye svar med tidi.
func (m *uppslagsminne) stampNew() {
	m.Lock()
	defer m.Unlock()
	m.stampLoaded()
}

// stampLoaded er stampNew naar minnet er laast.
func (m *uppslagsminne) stampLoaded() {
	m.stamps = true
	for _, s := range m.ord {
		m.last = max(m.last, s.Stamp)
	}
}

// stamp merkjer s. Merki er tidi, so eit ord som vart burte daa tenaren
// datt, fær eit nyare naar det kjem att. Dei veks alltid, ogso um klokka
// gjeng attende. Eit svar som er det same som fyrr, held merket sitt.
func (m *uppslagsminne) stamp(old, s Ordside) Ordside {
	s.Stamp = old.Stamp
	old.Articles = s.Articles // det ser ikkje telefonen
	if old.Stamp > 0 && reflect.DeepEqual(old, s) {
		return s
	}
	m.last = max(m.last+1, time.Now().UnixMilli())
	s.Stamp = m.last
	return s
}

// cursor les merket since, og gjev det som skal sendast neste gong. after
// er -1 naar heile lista skal med. Fyrste luten av merket er formene i
// boki og utgaava av svari: er noko av det nytt, er gamle svar ogso nye
// for telefonen.
func (m *uppslagsminne) cursor(forms []ordform,
	since string) (after int64, next string) {
	h := fnv.New64a()
	fmt.Fprintln(h, pakkeform, ordutgaave)
	for _, f := range forms {
		fmt.Fprintln(h, f.nykel())
	}
	list := strconv.FormatUint(h.Sum64(), 36)
	m.Lock()
	last := m.last
	m.Unlock()
	after = -1
	was, at, _ := strings.Cut(since, "-")
	n, err := strconv.ParseInt(at, 10, 64)
	if err == nil && was == list && n >= 0 && n <= last {
		after = n
	}
	return after, list + "-" + strconv.FormatInt(last, 10)
}
