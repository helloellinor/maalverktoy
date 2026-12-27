package epub

// Mappa med bøkene: kva filer som er der, og det som er retta for hand
// i tavlone attmed deim.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Fil er éi bok i mappa. Finst ho baade som .md og .epub, gjeld .md,
// for ho hev sidetali; Reserve er den andre.
type Fil struct {
	Id      string // filnamnet utan ending
	Stig    string
	Reserve string
	Retting Retting
}

// Filer er bøkene i mappa, etter filnamnet. Feilen gjeld tavlone;
// bøkene er med same kva.
func Filer(mappe string) ([]Fil, error) {
	stader := map[string]*Fil{}
	for _, slag := range []string{".md", ".epub"} {
		stigar, err := filepath.Glob(filepath.Join(mappe, "*"+slag))
		if err != nil {
			return nil, err
		}
		for _, s := range stigar {
			id := strings.TrimSuffix(filepath.Base(s), slag)
			if f := stader[id]; f != nil {
				f.Reserve = s
			} else {
				stader[id] = &Fil{Id: id, Stig: s}
			}
		}
	}
	aar, feil := lesAar(filepath.Join(mappe, Aartavla))
	rett, err := lesRettingar(filepath.Join(mappe, Rettetavla))
	feil = errors.Join(feil, err)
	var ut []Fil
	for id, f := range stader {
		f.Retting = rett[id]
		if f.Retting.Aar == "" {
			f.Retting.Aar = aar[id]
		}
		ut = append(ut, *f)
	}
	for id := range rett {
		if stader[id] == nil {
			feil = errors.Join(feil, fmt.Errorf(
				"%s: inga bok heiter %q", Rettetavla, id))
		}
	}
	sort.Slice(ut, func(i, j int) bool { return ut[i].Id < ut[j].Id })
	return ut, feil
}

// Les les boki, og reservefili um den fyrste ikkje let seg lesa.
// Rettingane er ikkje gjorde her.
func (f Fil) Les() (*Bok, error) {
	b, err := lesFil(f.Stig)
	if err != nil && f.Reserve != "" {
		if r, err2 := lesFil(f.Reserve); err2 == nil {
			return r, nil
		}
	}
	return b, err
}

func lesFil(stig string) (*Bok, error) {
	if strings.HasSuffix(stig, ".md") {
		return LesMd(stig)
	}
	return Les(stig)
}

// Aartavla er fila attmed bøkene der aari er skrivne for hand: kvar
// line er filnamnet utan ending og aaret verket vart skrive. Ei EPUB
// fører berre naar utgaava kom, og det er eit anna aar.
const Aartavla = "aar.txt"

// Rettetavla er fila attmed bøkene med det som er galt i sjølve filene:
//
//	filnamn utan ending | tittel | forfattar | aar | maal | samling |
//	stavemaate
//
// Ei tom ruta let det som stend i boki vera, og rutone sist kann ein
// lata vera aa skriva. Maalet er ein kode: «nn», «nb», «en», eller «da»
// for dansk og for norsk i den gamle danske stavingi. Samlingi er
// hylla boki stend paa, med namnet slik det skal lesast. Tvo forfattarar
// er skrivne «A & B». Stavemaaten er «old» eller «new», naar teksti
// ikkje svarar rett sjølv.
const Rettetavla = "books.txt"

// Retting er det som skal gjelda i staden for det boki sjølv segjer.
type Retting struct {
	Tittel, Forfattar, Aar, Maal, Samling string
	Spelling                              string // «old», «new» eller tomt
}

// Rett set rettingane inn i boki. Maalet er ikkje med: Bok.Maal er merket
// i fili, og den som reknar ut maalet, lyt sjaa baae.
func (b *Bok) Rett(r Retting) {
	for _, p := range []struct {
		felt *string
		ny   string
	}{{&b.Tittel, r.Tittel}, {&b.Forfattar, r.Forfattar},
		{&b.Aar, r.Aar}} {
		if p.ny != "" {
			*p.felt = p.ny
		}
	}
}

var (
	reAar  = regexp.MustCompile(`^\d{3,4}$`)
	reMaal = regexp.MustCompile(`^[a-z]{2,3}$`)
)

// tavleliner er linone i ei tavle. Det som stend etter «#», er
// merknader. Nummeret paa lina fylgjer med, til feilmeldingane.
func tavleliner(sti string, f func(nr int, l string) error) error {
	raatt, err := os.ReadFile(sti)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var feil error
	for i, l := range strings.Split(string(raatt), "\n") {
		l, _, _ = strings.Cut(l, "#")
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		if err := f(i+1, l); err != nil {
			feil = errors.Join(feil, fmt.Errorf("%s, line %d: %w",
				filepath.Base(sti), i+1, err))
		}
	}
	return feil
}

func lesAar(sti string) (map[string]string, error) {
	ut := map[string]string{}
	err := tavleliner(sti, func(nr int, l string) error {
		f := strings.Fields(l)
		if len(f) != 2 || !reAar.MatchString(f[1]) {
			return errors.New("vil ha «namn aar»")
		}
		ut[f[0]] = f[1]
		return nil
	})
	return ut, err
}

func lesRettingar(sti string) (map[string]Retting, error) {
	ut := map[string]Retting{}
	err := tavleliner(sti, func(nr int, l string) error {
		f := strings.Split(l, "|")
		for i := range f {
			f[i] = rein(f[i])
		}
		n := len(f)
		f = append(f, "", "", "", "", "", "")
		if n < 2 || n > 7 || f[0] == "" ||
			f[3] != "" && !reAar.MatchString(f[3]) ||
			f[4] != "" && !reMaal.MatchString(f[4]) ||
			f[6] != "" && f[6] != "old" && f[6] != "new" {
			return errors.New("vil ha " +
				"«namn | tittel | forfattar | aar | " +
				"maal | samling | old/new»")
		}
		ut[f[0]] = Retting{f[1], f[2], f[3], f[4], f[5], f[6]}
		return nil
	})
	return ut, err
}
