package main

// Flyttingi fraa den gamle kortstokken til loggen. Fyrr laag korti i
// kortstokk.json, planen i kort.json og svari i svar.jsonl, som ingen
// las. No er loggen sanningi. Dei gamle filene vert liggjande urørde.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"aasen/internal/drill"
	"aasen/internal/tei"
)

// lesKortstokk opnar loggen i mappa, og lagar honom av dei gamle filene
// fyrste gongen.
func (b *Bibliotek) lesKortstokk(mappe string) *kortstokk {
	err := b.flyttKort(mappe)
	k := &kortstokk{drill.OpenLog(mappe), b}
	if err != nil {
		// Korti finst framleis i den gamle fila; ein tom logg skal
		// ikkje taka staden deira.
		k.Close(err)
	}
	if k.Broken() != nil {
		log.Printf("korti i %s er stengde: %v", mappe, k.Broken())
	}
	return k
}

// gamaltKort er eitt kort i kortstokk.json.
type gamaltKort struct {
	Slag, Bok, Ord, Tekst, Kven string
	Del, Nr                     int
	Skapt                       time.Time
}

func (b *Bibliotek) flyttKort(mappe string) error {
	_, err := os.Stat(filepath.Join(mappe, drill.LogFile))
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	raatt, err := os.ReadFile(filepath.Join(mappe, "kortstokk.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var gamle map[string]gamaltKort
	if err := json.Unmarshal(raatt, &gamle); err != nil {
		return err
	}
	var hendingar []drill.Event
	ny := map[string]string{} // gamal id -> ny id
	for id, g := range gamle {
		c := g.nytt(b.etter[g.Bok])
		ny[id] = c.Id
		hendingar = append(hendingar, c.hending(g.Skapt))
	}
	svar, err := gamleSvar(filepath.Join(mappe, "svar.jsonl"), ny)
	if err != nil {
		return err
	}
	hendingar = append(hendingar, svar...)
	log.Printf("%d kort og %d svar flytte til %s", len(gamle),
		len(svar), drill.LogFile)
	return drill.WriteFirst(mappe, hendingar)
}

func (g gamaltKort) nytt(s *tei.Stykke) Kort {
	c := Kort{Slag: g.Slag, Bok: g.Bok, Del: g.Del, Ord: g.Ord,
		Tekst: g.Tekst, Svar: strings.ToLower(g.Ord)}
	if s != nil && g.Nr > 0 {
		if bl, _, ok := s.Finn(g.Nr); ok {
			c.Blokk = bl.Id
		}
	}
	if g.Slag != "replikk" {
		c.Id = ordkortId(g.Bok, g.Ord)
		return c
	}
	if c.Blokk == "" {
		c.Blokk = "r" + strconv.Itoa(g.Nr)
	}
	c.Id, c.Svar = replikkortId(g.Bok, c.Blokk), g.Kven
	if s != nil {
		c.Svar = s.RolleNamn(g.Kven)
	}
	return c
}

func gamleSvar(sti string, ny map[string]string) ([]drill.Event,
	error) {
	raatt, err := os.ReadFile(sti)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ut []drill.Event
	l := bufio.NewScanner(bytes.NewReader(raatt))
	for l.Scan() {
		var g struct {
			Time   time.Time
			Id     string
			Rett   bool
			Valt   string
			Millis int
		}
		if json.Unmarshal(l.Bytes(), &g) != nil || ny[g.Id] == "" {
			continue // ei halv line, eller eit kort som er burte
		}
		ut = append(ut, drill.Event{T: g.Time, Type: drill.Answer,
			Card: ny[g.Id], Chose: g.Valt, Right: g.Rett,
			Ms: g.Millis})
	}
	return ut, l.Err()
}
