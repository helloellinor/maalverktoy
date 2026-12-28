package main

// Upphavet og endingane til kvar ordklassa, i lookup.jsonl og i svaret til
// telefonen (SPEC.md, Lookups). Det er det same som lappen syner fraa
// /soga, og det vert hugsa i uppslagsminnet attmed tydingane. Difor stend
// det berre paa ord nokon hev trykt paa: ordi i ei bok ein tek med, vert
// ikkje spurde um upphavet (ahead.go).

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
)

type wordHistory struct {
	Origins []lineOrigin `json:",omitempty"`
	Endings []lineEnding `json:",omitempty"`
	// Late: ei ordbok vanta. Det gjeld no, men neste gong spyr me att.
	Late bool `json:",omitempty"`
	// Edition er utgaava av reglane her. Eit gamalt svar gjeld til det nye
	// kjem.
	Edition int `json:",omitempty"`
}

// 1: kvar ordklassa er spurd um etter sitt eige grunnord, og «nom.» er
// ikkje eit norrønt ord.
// 2: danske pronomen hev formene sine («min, mit, mine»).
// 3: dei andre formene er med («jenten» og «jenta»).
// 4: dei heile tabellane er med, so lesaren kann velja (inflection.go).
// 5: det ordbøkene segjer um upphavet, er med («NAOB av norrønt heimr»).
const historyEdition = 5

// whole segjer um me kann bruka svaret utan aa spyrja att.
func (h *wordHistory) whole() bool {
	return !h.Late && h.Edition == historyEdition
}

// lift segjer at eit gamalt svar er godt nok: 2 er berre ny for dei danske
// pronomeni, 3 for ord som hev endingar, 4 for deim som hev fleire former
// aa velja i, og 5 for deim som hev eit upphav. Resten skal ikkje hentast
// att.
func (h *wordHistory) lift(heads map[string]danishHead) {
	_, pronoun := heads["pronomen"]
	_, determiner := heads["determinativ"]
	if h.Edition == 1 && !pronoun && !determiner {
		h.Edition = 2
	}
	if h.Edition == 2 && len(h.Endings) == 0 {
		h.Edition = 3
	}
	if h.Edition == 3 && !slices.ContainsFunc(h.Endings,
		func(e lineEnding) bool { return len(e.Alt) > 0 }) {
		h.Edition = 4
	}
	if h.Edition == 4 && len(h.Origins) == 0 {
		h.Edition = 5
	}
}

// knowsMore segjer um h, som er hugsa, er betre enn det nye svaret: der
// vantar det ei ordbok.
func (h *wordHistory) knowsMore(than *wordHistory) bool {
	return h != nil && than.Late && (!h.Late ||
		len(than.Origins)+len(than.Endings) <
			len(h.Origins)+len(h.Endings))
}

type lineOrigin struct {
	Class  string        `json:"class,omitempty"`
	Gender string        `json:"gender,omitempty"`
	Word   string        `json:"word,omitempty"` // grunnforma i dag
	Chain  []lineOldWord `json:"chain"`
	// Notes er linone under stega paa lappen, i same rekkja.
	Notes []lineNote `json:"notes,omitempty"`
}

// lineNote er kva éi ordbok segjer um upphavet.
type lineNote struct {
	Source string `json:"source"` // namnet lappen syner: «NAOB»
	Text   string `json:"text"`
}

// lineOldWord er eitt steg attende, det yngste fyrst som i chain.
type lineOldWord struct {
	uppslagsledd
	Time string `json:"time,omitempty"`
	// Weak: berre Wiktionary hev steget.
	Weak bool `json:"weak,omitempty"`
}

type lineEnding struct {
	Class  string   `json:"class,omitempty"`
	Gender string   `json:"gender,omitempty"`
	Lang   string   `json:"lang,omitempty"`
	Text   string   `json:"text"`  // «-en, -ar, -ane»
	Forms  []string `json:"forms"` // «dag, dagen, dagar, dagane»
	// Alt[i] er dei andre maatane aa skriva Forms[i] paa.
	Alt [][]string `json:"alt,omitempty"`
	// Tables er dei heile tabellane, naar det er fleire.
	Tables []endingTable `json:"tables,omitempty"`
	// Chosen er formene lesaren vil ha. Det stend berre i svaret til
	// honom, og vert aldri hugsa.
	Chosen *chosenEnding `json:"chosen,omitempty"`
}

// withoutOthers tek burt danske endingar av eit anna ord fraa eit gøymt
// svar. Soga vert daa henta att naar nokon trykkjer paa ordet.
func (h *wordHistory) withoutOthers(heads map[string]danishHead) {
	n := len(h.Endings)
	h.Endings = slices.DeleteFunc(h.Endings, func(e lineEnding) bool {
		head := heads[e.Class].Danish
		return e.Lang == "dansk" && head != "" && len(e.Forms) > 0 &&
			!sameDanish(e.Forms[0], head)
	})
	if len(h.Endings) < n {
		h.Edition = 0
	}
}

// historyWait er berre nok til at eit upphav me alt hev, kjem med. Eit nytt
// vert henta medan telefonen syner tydingi, og hugsa til han spyr att.
var historyWait = 20 * time.Millisecond

// splitClass skil «namnord · hankjøn».
func splitClass(s string) (class, gender string) {
	class, gender, _ = strings.Cut(s, " · ")
	return class, gender
}

func historyOf(s Soga) *wordHistory {
	h := &wordHistory{Late: s.Late, Edition: historyEdition}
	for _, u := range s.Upphav {
		o := lineOrigin{Word: u.Ord}
		o.Class, o.Gender = splitClass(u.Klassa)
		for _, l := range u.Stamme {
			o.Chain = append(o.Chain, lineOldWord{
				uppslagsledd{l.Maal, l.Ord, l.Glose}, l.Tid, l.Svak})
		}
		for _, n := range u.Notar {
			o.Notes = append(o.Notes, lineNote{n.Kjelda, n.Tekst})
		}
		h.Origins = append(h.Origins, o)
	}
	for _, t := range s.Boygning {
		text := t.Endingar()
		if text == "" {
			continue
		}
		e := lineEnding{Text: text, Forms: t.Former, Alt: t.Alt,
			Lang: t.Lang, Tables: t.endingTables()}
		e.Class, e.Gender = splitClass(t.Klassa)
		h.Endings = append(h.Endings, e)
	}
	return h
}

// origins er upphavet til kvar ordklassa. I dei danske bøkene kjenner
// uppslaget det alt, òg for dei andre ordi med same forma: soga er berre
// um det vanlegaste, so «lever» fekk verbet «leve» og ikkje leveri.
func (s Ordside) origins() []lineOrigin {
	var known, ut []lineOrigin
	if s.History != nil {
		known = s.History.Origins
	}
	for class, chain := range s.Chains {
		if slices.ContainsFunc(known, func(o lineOrigin) bool {
			return o.Class == class
		}) {
			continue
		}
		o := lineOrigin{Class: class}
		for _, k := range chain {
			o.Chain = append(o.Chain, lineOldWord{
				uppslagsledd: uppslagsledd{k.Maal, k.Ord, k.Tyding},
				Time:         maaltid[k.Maal]})
		}
		if len(o.Chain) > 0 {
			ut = append(ut, o)
		}
	}
	slices.SortFunc(ut, func(a, b lineOrigin) int {
		return strings.Compare(a.Class, b.Class)
	})
	return append(slices.Clone(known), ut...)
}

// sogaOf er soga til eit uppslag, som flisene syner henne.
func (b *Bibliotek) sogaOf(ctx context.Context, side Ordside, dict string,
	quotes bool) (Soga, bool) {
	if isForeign(dict) {
		return foreignSoga(side), side.Feil == ""
	}
	word := strings.ToLower(cmp.Or(side.Norwegian, side.grunnform()))
	if word == "" {
		return Soga{}, false
	}
	more := make(chan []classStory, 1)
	danish := make(chan map[string]classStory, 1)
	go func() {
		if dict == "non" {
			more <- nil
			return
		}
		more <- b.otherClasses(ctx, side, word, dict)
	}()
	go func() { danish <- b.danishStories(ctx, side, dict) }()
	s, ok := b.soga(ctx, word, dict, quotes)
	if dict == "non" {
		s = berreNorrønt(s, word)
	}
	if other := <-more; ok {
		s = s.withClasses(other)
	}
	if da := <-danish; ok {
		s = s.withDanish(da)
	}
	now, there := b.minne.hent(dict + "|" + side.Ord)
	if ok && there && len(side.Kjelder) > 0 &&
		now.grunnform() == side.grunnform() &&
		maps.Equal(now.Heads, side.Heads) {
		b.minne.addHistory(dict+"|"+side.Ord, historyOf(s))
	}
	return s, ok
}

// classStory er soga til grunnordet i ei ordklassa.
type classStory struct {
	class string
	soga  Soga
	ok    bool
	// other: grunnordet er eit anna ord enn det som stend i boki. «han»
	// er det for «hans», men «meg» er berre «mig» i ny stavemaate.
	other bool
}

// mostStories er so mange grunnord me spyr um attaat det vanlegaste.
const mostStories = 3

// otherClasses hentar soga til dei ordklassone som hev eit anna grunnord
// enn word: «mig» er «meg» som pronomen, og «lever» er baade «leve» og
// leveri. Soga til word veit ingen ting um deim.
func (b *Bibliotek) otherClasses(ctx context.Context, side Ordside,
	word, dict string) []classStory {
	var ut []classStory
	at := map[string][]int{} // etter grunnordet
	for _, p := range side.Plator() {
		h := side.Heads[p.Klassa]
		w := strings.ToLower(cmp.Or(h.Norwegian, p.Lemma))
		if p.Klassa == "" || w == "" || w == word ||
			at[w] == nil && len(at) == mostStories {
			continue
		}
		at[w] = append(at[w], len(ut))
		ut = append(ut, classStory{class: p.Klassa,
			other: side.Form != "" || slices.Contains(side.Lemmas, w)})
	}
	var wait sync.WaitGroup
	for w, places := range at {
		wait.Add(1)
		go func() {
			defer wait.Done()
			s, ok := b.soga(ctx, w, dict, false)
			for _, i := range places {
				ut[i].soga, ut[i].ok = s, ok
			}
		}()
	}
	wait.Wait()
	return ut
}

// danishStories hentar soga til dei danske grunnordi, etter ordklassa. Det
// er berre bøygningi me vil ha: upphavet stend rikare under det norske.
func (b *Bibliotek) danishStories(ctx context.Context, side Ordside,
	dict string) map[string]classStory {
	ut := map[string]classStory{}
	at := map[string][]string{} // grunnordet -> klassone
	for _, p := range side.Plator() {
		w := strings.ToLower(side.Heads[p.Klassa].Danish)
		if w != "" && (at[w] != nil || len(at) < mostStories) {
			at[w] = append(at[w], p.Klassa)
		}
	}
	var wait sync.WaitGroup
	var lock sync.Mutex
	for w, classes := range at {
		wait.Add(1)
		go func() {
			defer wait.Done()
			s, ok := b.soga(ctx, w, dict, false)
			lock.Lock()
			defer lock.Unlock()
			for _, c := range classes {
				ut[c] = classStory{class: w, soga: s, ok: ok}
			}
		}()
	}
	wait.Wait()
	return ut
}

// withDanish set den danske bøygningi fremst i kvar ordklassa, og det
// danske ordet øvst i upphavet. Danske former av eit anna ord vert ikkje
// med: «ås» er ikkje ei form av «å». Daa stend dei norske fremst.
func (s Soga) withDanish(stories map[string]classStory) Soga {
	if len(stories) == 0 {
		return s
	}
	s.Upphav, s.Boygning = slices.Clone(s.Upphav), slices.Clone(s.Boygning)
	for i := range s.Upphav {
		class, _ := splitClass(s.Upphav[i].Klassa)
		if d, ok := stories[class]; ok {
			s.Upphav[i].Ord = d.class
		}
	}
	for _, class := range slices.Sorted(maps.Keys(stories)) {
		d := stories[class]
		s.Late = s.Late || !d.ok || d.soga.Late
		is := func(t SogaTabell) bool {
			c, _ := splitClass(t.Klassa)
			return c == class
		}
		var danish SogaTabell
		for _, t := range d.soga.Boygning {
			if is(t) && len(danish.Radar) == 0 {
				danish = t.only("dansk").about(d.class)
			}
		}
		// slaaupp set «vor, vort, vore» under determinativ. Kallar alle
		// ordbøkene ordet pronomen, stend formene der.
		if class == "pronomen" && len(danish.Radar) == 0 &&
			stories["determinativ"].class != d.class {
			for _, t := range d.soga.Boygning {
				if t.Klassa == "determinativ" &&
					len(danish.Radar) == 0 {
					danish = t.only("dansk").about(d.class)
					danish.Klassa = class
				}
			}
		}
		if d.ok {
			for i, t := range s.Boygning {
				if is(t) && len(t.only("dansk").about(d.class).
					Radar) == 0 {
					s.Boygning[i] = t.without("dansk", d.class)
				}
			}
			s.Boygning = slices.DeleteFunc(s.Boygning,
				func(t SogaTabell) bool {
					return is(t) && len(t.Radar) == 0
				})
		}
		if len(danish.Radar) == 0 {
			continue
		}
		if i := slices.IndexFunc(s.Boygning, is); i >= 0 {
			s.Boygning[i] = danish.with(s.Boygning[i])
		} else {
			s.Boygning = append(s.Boygning, danish)
		}
	}
	return s
}

// withClasses byter ut upphavet og bøygningi i dei ordklassone som hev sitt
// eige grunnord. Er det eit anna ord, gjeld ikkje det s segjer um klassa.
// Elles gjeld upphavet til ordet sjølv fyrst: «mig» er av «mik».
func (s Soga) withClasses(other []classStory) Soga {
	s.Upphav, s.Boygning = slices.Clone(s.Upphav), slices.Clone(s.Boygning)
	for _, o := range other {
		s.Late = s.Late || !o.ok || o.soga.Late
		is := func(class string) bool {
			c, _ := splitClass(class)
			return c == o.class
		}
		origin := func(u SogaUpphav) bool { return is(u.Klassa) }
		table := func(t SogaTabell) bool { return is(t.Klassa) }
		if o.other {
			s.Upphav = slices.DeleteFunc(s.Upphav, origin)
		}
		if !slices.ContainsFunc(s.Upphav, origin) {
			for _, u := range o.soga.Upphav {
				if origin(u) {
					s.Upphav = append(s.Upphav, u)
				}
			}
		}
		if o.other || slices.ContainsFunc(o.soga.Boygning, table) {
			s.Boygning = slices.DeleteFunc(s.Boygning, table)
		}
		for _, t := range o.soga.Boygning {
			if table(t) {
				s.Boygning = append(s.Boygning, t)
			}
		}
	}
	return s
}

// withHistory legg upphavet og endingane attaat svaret. ok er usant naar
// noko vantar endaa. Er s fraa fyrste umgangen, kann grunnforma vera feil,
// og upphavet lyt venta paa den neste. Paa fyrehand spyr me ikkje: /soga
// kann spyrja Wiktionary um det gamle ordet.
func (b *Bibliotek) withHistory(ctx context.Context, s Ordside,
	book, lang string) (Ordside, bool) {
	dict := b.bokslag(book, lang)
	if isForeign(dict) || len(s.Kjelder) == 0 ||
		s.History != nil && s.History.whole() {
		return s, true
	}
	if isPrefetch(ctx) {
		return s, false
	}
	key := dict + "|" + s.Ord
	free := context.WithoutCancel(ctx)
	c := b.history.start(key, func() Ordside {
		done := s
		if s.Pending == 1 {
			done = b.lookUpNow(free, s.Ord, book, lang, 1)
		}
		ctx, stop := context.WithTimeout(free, lookupLimit)
		defer stop()
		done.History = nil
		if x, ok := b.sogaOf(ctx, done, dict, false); ok {
			done.History = historyOf(x)
		}
		return done
	})
	ctx, stop := context.WithTimeout(ctx, historyWait)
	defer stop()
	if !c.wait(ctx) || c.side.History == nil ||
		c.side.grunnform() != s.grunnform() {
		return s, false
	}
	if s.History.knowsMore(c.side.History) {
		return s, false
	}
	s.History = c.side.History
	return s, !s.History.Late
}
