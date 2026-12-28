package main

// Bokpakka: ei heil bok i éi zip-fil, til ein lesar som er for seg sjølv
// (telefonen) og til aa hava med seg utan nett. Ho held boki i den sams
// modellen og dei uppslagi som alt er gjorde i henne. Forma stend i
// SPEC.md.

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"log"
	"slices"
	"sort"
	"strconv"
	"sync"

	"aasen/internal/bok"
)

// pakkeform er kva utgaava av pakka dette er. Han skal aukast naar same
// boki gjev ei onnor pakke enn fyrr.
const pakkeform = 2

// pakkehovud er det ein treng for aa segja kva pakka er, utan aa setja
// henne. For lesaren sine eigne bøker ligg det i katalogen.
type pakkehovud struct {
	Merke string `json:"hash"`  // av delane
	Byte  int    `json:"bytes"` // pakka utan uppslagi, um lag
	// Former er formene i boki, sorterte, fire byte kvar (formtal).
	Former []byte `json:"forms"`
	// OldWords er kor mange av 10 000 ord som er i gamal staving.
	OldWords float64 `json:"oldWords,omitempty"`
}

// pakkar held hovudi til dei bøkene som ikkje er i katalogen. Dei er
// sams for alle som les her: ein ven fær berre dei bøkene han hev i
// modellen sin.
type pakkar struct {
	sync.Mutex
	h map[string]gøymdHovud
}

type gøymdHovud struct {
	av *bok.Bok
	h  pakkehovud
}

// ordform er ei form som stend i boki, og ordbøkene ho skal til.
type ordform struct{ slag, form string }

func (f ordform) nykel() string { return f.slag + "|" + f.form }

// former gjev kvar form i boki éin gong, slik uppslaget spyr um henne.
// slagAv segjer kva ordbøker eit maal i boki gjeng til.
func former(m *bok.Bok, slagAv func(maal string) string) []ordform {
	sett := map[ordform]bool{}
	slaget := map[string]string{} // maal -> ordbøker
	var ut []ordform
	for _, d := range m.Delar {
		for _, bl := range d.Blokker {
			slag, ok := slaget[bl.Maal]
			if !ok {
				slag = slagAv(bl.Maal)
				slaget[bl.Maal] = slag
			}
			for _, o := range reOrd.FindAllString(bl.Tekst(), -1) {
				f := ordform{slag, rettOrd(o)}
				if !sett[f] {
					sett[f] = true
					ut = append(ut, f)
				}
			}
		}
	}
	sort.Slice(ut, func(i, j int) bool {
		return ut[i].nykel() < ut[j].nykel()
	})
	return ut
}

func (b *Bibliotek) former(m *bok.Bok) []ordform {
	return former(m, func(maal string) string {
		return b.bokslag(m.Id, maal)
	})
}

type uppslagsline struct {
	Dict    string         `json:"dict"`
	Form    string         `json:"form"`
	Hit     string         `json:"hit,omitempty"`
	Miss    bool           `json:"miss,omitempty"`
	Heads   []lineHead     `json:"heads,omitempty"`
	Entries []uppslagspost `json:"entries,omitempty"`
	Chain   []uppslagsledd `json:"chain,omitempty"`
	Origins []lineOrigin   `json:"origins,omitempty"`
	Endings []lineEnding   `json:"endings,omitempty"`
	// Late: noko vantar, og eit nytt spursmaal kann gjeva meir.
	Late bool `json:"late,omitempty"`
}

// lineHead er grunnordet i ei ordklassa paa maalet i utgaava, det same som
// stend øvst paa plata paa vevsida.
type lineHead struct {
	Class string `json:"class,omitempty"`
	Word  string `json:"word"`
}

type uppslagspost struct {
	Src    string `json:"src"`
	Book   string `json:"dictionary,omitempty"`
	Lemma  string `json:"lemma,omitempty"`
	Klassa string `json:"class,omitempty"`
	Kjoen  string `json:"gender,omitempty"`
	// Article is for Dutch nouns: «de», «het» or «de/het».
	Article string   `json:"article,omitempty"`
	Senses  []string `json:"senses,omitempty"`
	// Examples[i] er dømi til Senses[i].
	Examples [][]string `json:"examples,omitempty"`
	Count    int        `json:"count,omitempty"` // tydingar i alt
	Origin   []string   `json:"origin,omitempty"`
	Lines    []string   `json:"lines,omitempty"`
}

type uppslagsledd struct {
	Lang  string `json:"lang"`
	Word  string `json:"word"`
	Sense string `json:"sense,omitempty"`
}

// heads er grunnordi i ei dansk bok, i den rekkja klassone kjem i svaret.
// I dei andre bøkene er lemma i uppslagi paa rett maal fraa fyrr.
func (s Ordside) heads() (ut []lineHead) {
	for _, k := range s.Kjelder {
		for _, u := range k.Uppslag {
			h := lineHead{u.Klassa, s.Heads[u.Klassa].Danish}
			if h.Word != "" && !slices.Contains(ut, h) {
				ut = append(ut, h)
			}
		}
	}
	return ut
}

func (f ordform) line(s Ordside) uppslagsline {
	l := uppslagsline{Dict: f.slag, Form: f.form, Hit: s.Form,
		Miss:  len(s.Kjelder) == 0 && len(s.Kjede) == 0,
		Heads: s.heads()}
	for _, k := range s.Kjelder {
		if len(k.Linor) > 0 {
			l.Entries = append(l.Entries,
				uppslagspost{Src: k.Kjelde, Lines: k.Linor})
		}
		for _, u := range k.Uppslag {
			l.Entries = append(l.Entries, uppslagspost{
				Src: k.Kjelde, Book: u.Ordbok, Lemma: u.Lemma,
				Klassa: u.Klassa, Kjoen: u.Kjoen, Article: u.Article,
				Senses: u.Tydingar, Examples: u.Doeme,
				Count: u.Tal, Origin: u.Upphav})
		}
	}
	for _, k := range s.Kjede {
		l.Chain = append(l.Chain, uppslagsledd{k.Maal, k.Ord, k.Tyding})
	}
	l.Late = !s.heil() || s.History != nil && !s.History.whole()
	l.Origins = s.origins()
	if s.History != nil {
		l.Endings = s.History.Endings
	}
	return l
}

// uppslagi er lookup.jsonl: det uppslagsminnet alt veit um ordi i boki.
func (b *Bibliotek) uppslagi(former []ordform) []byte {
	var ut bytes.Buffer
	til := json.NewEncoder(&ut)
	til.SetEscapeHTML(false)
	for _, f := range former {
		if s, ok := b.minne.hent(f.nykel()); ok {
			til.Encode(f.line(s))
		}
	}
	return ut.Bytes()
}

// formtal er forma i 32 bitar. Hev tvo former same talet, skifter
// merket paa pakka ein gong for mykje; det gjer ingen skade.
func formtal(nykel string) uint32 {
	h := fnv.New32a()
	h.Write([]byte(nykel))
	return h.Sum32()
}

// delfiler er delane i boki som JSON, i rekkja.
func delfiler(m *bok.Bok) (ut [][]byte, err error) {
	for _, d := range m.Delar {
		raatt, err := json.Marshal(d)
		if err != nil {
			return nil, err
		}
		ut = append(ut, raatt)
	}
	return ut, nil
}

type teljar int

func (t *teljar) Write(p []byte) (int, error) {
	*t += teljar(len(p))
	return len(p), nil
}

func pakkehovudet(m *bok.Bok, form []ordform) (h pakkehovud, err error) {
	filer, err := delfiler(m)
	if err != nil {
		return h, err
	}
	personar, err := json.Marshal(m.Personar)
	if err != nil {
		return h, err
	}
	sum := sha256.New()
	var n teljar
	z, _ := flate.NewWriter(&n, flate.BestSpeed)
	for _, f := range append(filer, personar) {
		sum.Write(f)
		sum.Write([]byte{0})
		z.Write(f)
	}
	z.Close()
	h.OldWords = oldWords(m)
	h.Merke = hex.EncodeToString(sum.Sum(nil)[:8])
	// Zip legg til namni paa filene, og book.json nemner alle delane.
	h.Byte = int(n) + 400 + 160*len(filer)
	tal := make([]uint32, len(form))
	for i, f := range form {
		tal[i] = formtal(f.nykel())
	}
	slices.Sort(tal)
	for _, t := range slices.Compact(tal) {
		h.Former = binary.BigEndian.AppendUint32(h.Former, t)
	}
	return h, nil
}

// bokpost er boki i /api/v1/library, med merket paa pakka. nil: ho
// finst ikkje. Ei bok or katalogen vert ikkje lesi for dette.
func (b *Bibliotek) bokpost(id string) (*bokpost, error) {
	var p bokpost
	var h pakkehovud
	b.egne.vent() // hylla lyt vera full, so rev ikkje skifter etterpaa
	if o := b.egne.syn(id); o != nil {
		p = bokpost{Id: id, Kind: "book", Title: o.Hovud.Tittel,
			Author: namnFram(o.Hovud.Forfattar), Lang: o.Maal,
			OldSpelling: o.OldSpelling}
		p.Year, _ = strconv.Atoi(o.Hovud.Aar)
		h = o.Pakka
	} else {
		m := b.model(id)
		if m == nil {
			return nil, nil
		}
		p = bokpost{Id: m.Id, Kind: m.Slag, Title: rundS(m.Tittel),
			Author: m.Forf, Lang: m.Maal, Year: m.Aar}
		var err error
		if h, err = b.gøymtHovud(m); err != nil {
			return nil, err
		}
		p.OldSpelling, _ = isOldSpelling(m.Maal, h.OldWords)
		if m.Slag == "play" || m.Slag == "grammar" {
			p.OldSpelling = true // kor stutt stykket enn er
		}
	}
	if bk := b.anyBook(id); bk != nil {
		p.Collection, p.Genre = bk.Samling, bk.Slag
		p.Work = bk.work
		if len(bk.Utgaavor) > 0 { // elles er det berre aaret i fili
			p.Edition = bk.Utgaava
		}
	}
	summen, n := b.minne.summen(h.Former)
	p.Bytes = h.Byte + n
	raatt, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	sum := sha256.New()
	fmt.Fprintf(sum, "%d %s %s %x", pakkeform, raatt, h.Merke, summen)
	p.Rev = hex.EncodeToString(sum.Sum(nil)[:8])
	return &p, nil
}

func (b *Bibliotek) gøymtHovud(m *bok.Bok) (pakkehovud, error) {
	b.pakkar.Lock()
	g, ok := b.pakkar.h[m.Id]
	b.pakkar.Unlock()
	if ok && g.av == m { // ein artikkel kann vera lagra paa nytt
		return g.h, nil
	}
	h, err := pakkehovudet(m, b.former(m))
	if err != nil {
		return h, err
	}
	b.pakkar.Lock()
	b.pakkar.h[m.Id] = gøymdHovud{m, h}
	b.pakkar.Unlock()
	return h, nil
}

// reknHovud reknar ut hovudi til bøkene som ikkje er i katalogen, so
// dei er klaare naar nokon spyr etter biblioteket.
func (b *Bibliotek) reknHovud() {
	for _, m := range b.modell {
		if _, err := b.gøymtHovud(m); err != nil {
			log.Printf("pakke %s: %v", m.Id, err)
		}
	}
}

// orddeling er mynsteret ord i boki skal delast etter.
var orddeling = map[string]string{"da": "da", "nn": "nn", "nb": "nb"}

// pakka set pakka med boki. Berre den som hentar henne, treng det;
// merket og stavemaaten veit bokpost (p).
func (b *Bibliotek) pakka(m *bok.Bok, p *bokpost) ([]byte, error) {
	type delhovud struct {
		Id     string `json:"id"`
		Tittel string `json:"title"`
		Slag   string `json:"kind,omitempty"`
		// Dei same som i bok.Del.
		Section  string `json:"section,omitempty"`
		PartPage bool   `json:"partPage,omitempty"`
	}
	hovud := struct {
		*bok.Bok
		Format int    `json:"format"`
		Rev    string `json:"rev"`
		Hyph   string `json:"hyph,omitempty"`
		// Den same som i lista.
		OldSpelling bool       `json:"oldSpelling,omitempty"`
		Delar       []delhovud `json:"parts"`
	}{Bok: m, Format: 1, Rev: p.Rev, Hyph: orddeling[m.Maal],
		OldSpelling: p.OldSpelling}
	delar, err := delfiler(m)
	if err != nil {
		return nil, err
	}
	var ut bytes.Buffer
	z := zip.NewWriter(&ut)
	legg := func(namn string, data []byte) error {
		w, err := z.Create(namn)
		if err == nil {
			_, err = w.Write(data)
		}
		return err
	}
	for _, d := range m.Delar {
		hovud.Delar = append(hovud.Delar,
			delhovud{d.Id, d.Tittel, d.Slag, d.Section, d.PartPage})
	}
	raatt, err := json.Marshal(hovud)
	if err != nil {
		return nil, err
	}
	err = legg("book.json", raatt)
	for i, d := range m.Delar {
		err = errors.Join(err, legg("parts/"+d.Id+".json", delar[i]))
	}
	err = errors.Join(err,
		legg("lookup.jsonl", b.uppslagi(b.former(m))), z.Close())
	return ut.Bytes(), err
}

// fyll slær upp kvart ord i boki som ikkje er slege upp fyrr, tvo um
// gongen, so heile boki kann lesast utan nett. Det er tusentals
// spursmaal til ordbøkene, so det hender berre naar nokon bed um det
// (-fyll).
func (b *Bibliotek) fyll(ctx context.Context, id string) {
	ctx = context.WithValue(ctx, prefetchKey{}, true) // ingen hev trykt
	m := b.model(id)
	if m == nil {
		log.Printf("fyll: inga bok heiter %q", id)
		return
	}
	var vantar []ordform
	for _, f := range b.former(m) {
		if _, ok := b.minne.hent(f.nykel()); !ok {
			vantar = append(vantar, f)
		}
	}
	log.Printf("fyll: %d ord vantar i %s", len(vantar), id)
	arbeid := make(chan ordform)
	var vent sync.WaitGroup
	for range 2 {
		vent.Add(1)
		go func() {
			defer vent.Done()
			for f := range arbeid {
				b.slaaUpp(ctx, f.form, id, f.slag)
			}
		}()
	}
	for i, f := range vantar {
		if i > 0 && i%250 == 0 {
			log.Printf("fyll: %d av %d", i, len(vantar))
		}
		arbeid <- f
	}
	close(arbeid)
	vent.Wait()
	log.Printf("fyll: %s er ferdig", id)
}
