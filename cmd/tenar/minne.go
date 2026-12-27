package main

// Uppslagsminnet: kvart ord som er slege upp, med svaret, i minnet og
// paa disk. Same ordet andre gongen kjem med ein gong, og ordi ein
// hev slege upp, finst framleis naar ordbøkene paa nettet ikkje svarar.

import (
	"cmp"
	"encoding/binary"
	"encoding/json"
	"hash/fnv"
	"log"
	"maps"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"aasen/internal/endings"
)

// utanMistenkte tek NAOB og Mållekken ut or svar fraa fyre utgaava 3. Dei
// kunde gjeva ein artikkel som berre hadde ordet i eit sitat, og svaret
// segjer ikkje kven av deim det gjeld. Ordet vert spurt um paa nytt.
func utanMistenkte(s Ordside) Ordside {
	if s.Utg < 3 {
		s.Kjelder = slices.DeleteFunc(s.Kjelder,
			func(k Ordkjelda) bool {
				return k.Kjelde == "naob" ||
					k.Kjelde == "maallekken"
			})
	}
	return s
}

// vantarSmaaord segjer um svaret er fraa fyrr smaaordi fekk ordklassa.
// Daa var «meg» berre verbet «mige», og det er betre aa spyrja paa nytt.
func vantarSmaaord(nykel string, s Ordside) bool {
	if s.Utg >= 4 {
		return false
	}
	slag, ord, _ := strings.Cut(nykel, "|")
	r := vanlegRekkja(slag, ord)
	return len(r) > 0 && !slices.Contains([]string{"namnord",
		"gjerningord", "kjenneord", "biord"}, r[0])
}

// misstBokstav segjer um svaret kann vera um eit anna ord: fyre utgaava 5
// kasta ei av ordbøkene ò, ó og ô, so «òg» var bokstaven G.
func misstBokstav(nykel string, s Ordside) bool {
	return s.Utg < 5 && !strings.HasPrefix(nykel, "non|") &&
		strings.ContainsAny(nykel, "òóôÒÓÔ")
}

// liftEdition: utgaava 6 er berre ny for dei danske bøkene, 7 berre for
// ord i Grammatikken som ingi norsk ordbok forklaarar, og 8 berre for ord
// utan tyding som hev ein annan stavemaate. 9 er berre ny for ord som fekk
// upphavet or Wiktionary, men ikkje tydingi, og for danske ord utan tyding:
// daa vert Wiktionary spurd.
func liftEdition(nykel string, s Ordside) int {
	slag, ord, _ := strings.Cut(nykel, "|")
	switch {
	case s.Utg < 5, s.Utg == 5 && slag == "ibsen",
		s.Utg < 7 && slag == "aasen" &&
			!explainedNorwegian(s.Kjelder),
		s.Utg < 8 && slag != "non" && !isForeign(slag) &&
			!explained(s.Kjelder, "") &&
			len(kandidatar(ord)[0]) > 1,
		s.Utg < 9 && !s.answers() && (slag == "ibsen" &&
			len(s.Lemmas) > 0 || slices.ContainsFunc(s.Kjelder,
			func(k Ordkjelda) bool {
				return k.Kjelde == "wiktionary" &&
					len(k.Uppslag) > 0
			})):
		return s.Utg
	}
	return ordutgaave
}

// chainMayHaveFailed segjer um eit svar fraa fyre utgaava 10 vantar
// upphavet. Daa veit me ikkje um ordet ingi hev, eller um /kjede feila.
func chainMayHaveFailed(nykel string, s Ordside) bool {
	slag, _, _ := strings.Cut(nykel, "|")
	return s.Utg < 10 && len(s.Kjede)+len(s.Chains) == 0 &&
		(kjedeMaal[slag] != nil || foreignChains[slag] != nil)
}

// norwegianFirst segjer um svaret er fraa fyrr danske bøker fekk det
// danske ordet fyrst. Utgaava segjer det ikkje aaleine: heim hadde alt svar
// av utgaava 10 daa, men utan Heads.
func norwegianFirst(nykel string, s Ordside) bool {
	slag, ord, _ := strings.Cut(nykel, "|")
	return slag == "ibsen" && (s.Utg < 10 || len(s.Heads) == 0 &&
		(len(s.Lemmas) > 0 || nyForm[ord] != ""))
}

// withoutExamples segjer um svaret er fraa fyrr dømi kom med: daa hadde
// ingi tyding namnet paa ordboki si. Framande ord hev berre Wiktionary,
// og han hev ingi døme her.
func (s Ordside) withoutExamples() bool {
	return slices.ContainsFunc(s.Kjelder, func(k Ordkjelda) bool {
		return k.Kjelde != "wiktionary" && slices.ContainsFunc(k.Uppslag,
			func(u Uppslag) bool {
				return len(u.Tydingar) > 0 && u.Ordbok == ""
			})
	})
}

// withoutOwn segjer um svaret er fraa fyrr spraaket fekk si eigi ordbok
// (ownDictionary): daa var det berre Wiktionary.
func withoutOwn(nykel string, s Ordside) bool {
	slag, _, _ := strings.Cut(nykel, "|")
	source := ownDictionary[slag]
	return source != "" && !slices.ContainsFunc(s.Kjelder,
		func(k Ordkjelda) bool { return k.Kjelde == source })
}

// oldGermanic er dei skrivne maali som kjem etter dei attskapte.
var oldGermanic = []string{"norrønt", "gamalsvensk", "gamaldansk",
	"gamalengelsk", "gamalsaksisk", "gamalhøgtysk", "lågtysk"}

// turnsBack segjer um eit upphav gjeng fram i tidi att: eit norrønt ord
// attum det urgermanske. Fyrr tok /kjede med ord som sida berre jamførte
// med.
func (s Ordside) turnsBack() bool {
	wrong := func(chain []Kjedeledd) bool {
		i := slices.IndexFunc(chain, func(l Kjedeledd) bool {
			return strings.HasPrefix(l.Ord, "*") &&
				strings.HasPrefix(l.Maal, "ur")
		})
		return i >= 0 && slices.ContainsFunc(chain[i:],
			func(l Kjedeledd) bool {
				return slices.Contains(oldGermanic, l.Maal)
			})
	}
	for _, chain := range s.Chains {
		if wrong(chain) {
			return true
		}
	}
	return wrong(s.Kjede)
}

// withoutCut tek burt dei danske tydingane i uppslag der DanNet hadde
// korta av nokor, og segjer um det var noko slikt. Dei heile kjem naar nokon
// trykkjer paa ordet.
func (s Ordside) withoutCut() (Ordside, bool) {
	cut := func(t string) bool { return strings.HasSuffix(t, "…") }
	found := false
	s.Kjelder = slices.Clone(s.Kjelder)
	for i, k := range s.Kjelder {
		if k.Kjelde != "dansk" {
			continue
		}
		k.Uppslag = slices.Clone(k.Uppslag)
		for j, u := range k.Uppslag {
			if !slices.ContainsFunc(u.Tydingar, cut) {
				continue
			}
			found = true
			// Dei heile er helst bitydningar, og skal ikkje standa
			// aaleine.
			u.Tydingar, u.Doeme, u.Tal = nil, nil, 0
			k.Uppslag[j] = u
		}
		if slices.ContainsFunc(k.Linor, cut) {
			found = true
			k.Linor = slices.DeleteFunc(slices.Clone(k.Linor), cut)
		}
		s.Kjelder[i] = k
	}
	return s, found
}

type uppslagsminne struct {
	sync.Mutex
	sti   string
	ord   map[string]Ordside
	skitt bool
	merke []ordmerke // etter forma; nil naar noko er nytt

	stamps bool  // set Stamp paa nye svar
	last   int64 // den siste

	writing sync.Mutex
}

// ordmerke er kva svar me hev paa ei form, til merket paa bokpakkone.
type ordmerke struct {
	form uint32 // formtal
	svar uint64
	byte int // um lag det svaret tek i pakka
}

// summen skifter naar svaret paa ei av formene gjer det, eller eit nytt
// kjem til. Formene er sorterte (pakkehovud).
func (m *uppslagsminne) summen(former []byte) (sum uint64, n int) {
	m.Lock()
	if m.merke == nil {
		m.merke = make([]ordmerke, 0, len(m.ord))
		for nykel, s := range m.ord {
			slag, form, _ := strings.Cut(nykel, "|")
			raatt, _ := json.Marshal(ordform{slag, form}.line(s))
			h := fnv.New64a()
			h.Write(raatt)
			m.merke = append(m.merke, ordmerke{formtal(nykel),
				h.Sum64(), len(raatt) / 4})
		}
		slices.SortFunc(m.merke, func(a, b ordmerke) int {
			return cmp.Compare(a.form, b.form)
		})
	}
	merke := m.merke
	m.Unlock()
	for i := 0; len(former) >= 4 && i < len(merke); {
		f := binary.BigEndian.Uint32(former)
		switch {
		case f < merke[i].form:
			former = former[4:]
		default:
			if f == merke[i].form {
				sum += merke[i].svar
				n += merke[i].byte
			}
			i++
		}
	}
	return sum, n
}

func lesMinne(mappe string) *uppslagsminne {
	return readStore(filepath.Join(mappe, "uppslag.json"), storeWrite)
}

// storeWrite er det stuttaste millom kvar gong ei fil med svar vert
// skrivi: ho vert skrivi heil, og eitt trykk skal ikkje kosta det. Naar
// tenaren vert stogga, skriv han det som stend att (writeOnStop).
const storeWrite = time.Minute

// stores er alle minni som er opna.
var stores struct {
	sync.Mutex
	all []*uppslagsminne
}

func writeStores() {
	stores.Lock()
	defer stores.Unlock()
	for _, m := range stores.all {
		m.write()
	}
}

// writeOnStop skriv minni fyrst naar nokon stoggar tenaren, og let so
// signalet verka som det elles gjer.
func writeOnStop() {
	c := make(chan os.Signal, 1)
	signal.Notify(c, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	go func() {
		s := <-c
		signal.Reset() // den andre gongen stoggar han straks
		writeStores()
		syscall.Kill(os.Getpid(), s.(syscall.Signal))
	}()
}

// readStore les eit minne. every er tidi millom kvar gong fili vert
// skrivi: ho vert skrivi heil.
func readStore(path string, every time.Duration) *uppslagsminne {
	m := &uppslagsminne{sti: path, ord: map[string]Ordside{}}
	m.Lock()
	m.load(every)
	m.Unlock()
	return m
}

// load les fili. m er laast so lenge.
func (m *uppslagsminne) load(every time.Duration) {
	raatt, err := os.ReadFile(m.sti)
	if err == nil {
		if err := json.Unmarshal(raatt, &m.ord); err != nil {
			log.Printf("uppslag: %v", err)
		}
	}
	stamp := int64(0)
	for _, s := range m.ord {
		stamp = max(stamp, s.Stamp)
	}
	for nykel, s := range m.ord {
		if vantarSmaaord(nykel, s) || misstBokstav(nykel, s) {
			delete(m.ord, nykel)
			continue
		}
		// Lesaren ser det gamle svaret med ein gong, og upphavet og
		// dømi vert henta attum naar nokon trykkjer paa ordet.
		s.Late = s.Late || chainMayHaveFailed(nykel, s) ||
			s.withoutExamples() || norwegianFirst(nykel, s) ||
			withoutOwn(nykel, s) || s.turnsBack()
		if s.savedSplit() { // «min» paa tvo faner
			s.Late = true
			if s.History != nil {
				s.History.Edition = 0
			}
		}
		// Rekkja paa ordbøkene kann me retta med det same.
		if slag, _, _ := strings.Cut(nykel, "|"); s.Utg < 10 ||
			norwegianFirst(nykel, s) {
			sortSources(s.Kjelder, kjeldeRekkje[slag])
		}
		if whole, found := s.withoutCut(); found {
			s = whole
			s.Late = true
			if s.Stamp > 0 { // telefonen skal faa det rette svaret
				stamp = max(stamp+1, time.Now().UnixMilli())
				s.Stamp = stamp
			}
			m.skitt = true
		}
		if s.History != nil { // reglane for endingane kann vera nye
			s.History.lift(s.Heads)
			s.History.withoutOthers(s.Heads)
			for i, e := range s.History.Endings {
				s.History.Endings[i].Text = endings.Three(e.Class,
					e.Forms, e.Alt)
			}
		}
		s.Utg = liftEdition(nykel, s)
		m.ord[nykel] = utanMistenkte(s)
	}
	stores.Lock()
	stores.all = append(stores.all, m)
	stores.Unlock()
	go m.skrivJamt(every)
}

func (m *uppslagsminne) hent(nykel string) (Ordside, bool) {
	m.Lock()
	defer m.Unlock()
	s, ok := m.ord[nykel]
	return s, ok
}

// legg tek vare paa eit svar. Ein feil vert ikkje gøymd: neste gong
// spør me ordbøkene att. Eit svar der ei ordbok vantar, tek ikkje plassen
// til eit heilt, og eit nytt svar veit aldri mindre enn det seine som laag
// her. Svaret er det som gjeld no.
func (m *uppslagsminne) legg(nykel string, s Ordside) Ordside {
	if s.Feil != "" {
		return s
	}
	m.Lock()
	defer m.Unlock()
	old, ok := m.ord[nykel]
	if ok && s.Late && !old.Late {
		return s
	}
	if ok && old.Utg == s.Utg && old.answers() && !s.answers() {
		s = s.withMeaning(old)
	}
	if s.History == nil && old.grunnform() == s.grunnform() {
		s.History = old.History
		// Endingane fylgjer dei danske grunnordi. Er dei nye, lyt me
		// spyrja att, og det gamle stend so lenge.
		if h := old.History; h != nil &&
			!maps.Equal(old.Heads, s.Heads) {
			again := *h
			again.Edition = 0
			s.History = &again
		}
	}
	if m.stamps {
		s = m.stamp(old, s)
	}
	m.ord[nykel] = s
	m.skitt = true
	m.merke = nil
	return s
}

// withMeaning legg det old visste um tydingi attaat s, som ingi hev.
func (s Ordside) withMeaning(old Ordside) Ordside {
	s.Form, s.Kjelder = old.Form, slices.Clone(s.Kjelder)
	for _, k := range old.Kjelder {
		k.Uppslag = slices.DeleteFunc(slices.Clone(k.Uppslag),
			func(u Uppslag) bool { return len(u.Tydingar) == 0 })
		if !slices.ContainsFunc(k.Linor, numbered) {
			k.Linor = nil
		}
		if len(k.Uppslag)+len(k.Linor) == 0 {
			continue
		}
		i := slices.IndexFunc(s.Kjelder, func(x Ordkjelda) bool {
			return x.Kjelde == k.Kjelde
		})
		if i < 0 {
			s.Kjelder = append(s.Kjelder, k)
			continue
		}
		k.Uppslag = append(k.Uppslag, s.Kjelder[i].Uppslag...)
		s.Kjelder[i] = k
	}
	return s
}

// addHistory legg upphavet og endingane attaat eit ord som alt stend her.
// Vantar ei ordbok, tek det ikkje plassen til noko som veit meir.
func (m *uppslagsminne) addHistory(key string, h *wordHistory) {
	m.Lock()
	defer m.Unlock()
	s, ok := m.ord[key]
	if !ok || reflect.DeepEqual(s.History, h) {
		return
	}
	if s.History.knowsMore(h) {
		return
	}
	s.History = h
	m.ord[key] = s
	m.skitt = true
	m.merke = nil
}

// skrivJamt skriv fila naar noko er nytt.
func (m *uppslagsminne) skrivJamt(every time.Duration) {
	for range time.Tick(every) {
		m.write()
	}
}

func (m *uppslagsminne) write() {
	m.writing.Lock() // tvo skriv ikkje i den same .tmp-fili
	defer m.writing.Unlock()
	m.Lock()
	if !m.skitt {
		m.Unlock()
		return
	}
	raatt, err := json.Marshal(m.ord)
	m.skitt = false
	m.Unlock()
	if err == nil {
		err = writeAtomic(m.sti, raatt)
	}
	if err != nil {
		log.Printf("uppslag: %v", err)
		m.Lock()
		m.skitt = true // freistar att
		m.Unlock()
	}
}

func writeAtomic(sti string, raatt []byte) error {
	if err := os.MkdirAll(filepath.Dir(sti), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(sti+".tmp", raatt, 0o644); err != nil {
		return err
	}
	return os.Rename(sti+".tmp", sti)
}
