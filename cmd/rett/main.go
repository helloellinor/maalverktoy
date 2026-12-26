// Kommandoen rett loggfører ein målfeil og rettinga hans i Målvevet.
//
// Kvar retting vert ei line i mitt/rettingar.jsonl. Fila er rålogg: ho vert
// aldri skriven um, berre lengd. Ho høyrer til den uerstattelege delen av
// Målvevet (sjå oversyn.md, «mitt.db»), og ho skal ein dag driva
// repetisjonskøa: ord ein sjølv har skrive gale, kjem fyrst.
//
//	rett <feil> til <rett> ["grunn"]
//	avløys <lånord> [med <avløysarord>] ["grunn"]
//
// Det fyrste argumentet er gjerninga (rett eller avløys); gjerningsskripta
// i ~/snoggvev/gjerningar set det. Eit lånord utan avløysarord er ope: det
// står i lista til nokon finn eit.
//
// Miljøvariabelen RETT_KVEN seier kven som fann feilen (brukar eller claude).
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Retting struct {
	Tid   string `json:"tid"`
	Feil  string `json:"feil"`
	Rett  string `json:"rett"`
	Grunn string `json:"grunn,omitempty"`
	Kven  string `json:"kven"`
	Slag  string `json:"slag,omitempty"` // tomt = retting; «avløysing» = lånord
}

func logg() string {
	if f := os.Getenv("RETT_LOGG"); f != "" {
		return f
	}
	heim, _ := os.UserHomeDir()
	return filepath.Join(heim, "målvevet", "mitt", "rettingar.jsonl")
}

func main() {
	if len(os.Args) < 2 {
		os.Exit(1)
	}
	gjerning, a := os.Args[1], os.Args[2:]
	if len(a) == 1 && (a[0] == "liste" || a[0] == "alle") {
		b, err := os.ReadFile(logg())
		if err != nil {
			fmt.Println("ingen rettingar endå")
			return
		}
		for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			var r Retting
			if json.Unmarshal([]byte(l), &r) == nil {
				rett := r.Rett
				if rett == "" {
					rett = "?"
				}
				fmt.Printf("%s  %-8s %-10s %s → %s  %s\n", r.Tid[:10], r.Kven, slagnamn(r.Slag), r.Feil, rett, r.Grunn)
			}
		}
		return
	}
	r := Retting{Tid: time.Now().Format(time.RFC3339), Kven: os.Getenv("RETT_KVEN")}
	switch {
	case gjerning == "rett" && len(a) >= 3 && a[1] == "til":
		r.Feil, r.Rett, r.Grunn = a[0], a[2], strings.Join(a[3:], " ")
	case gjerning == "avløys" && len(a) >= 3 && a[1] == "med":
		r.Slag, r.Feil, r.Rett, r.Grunn = "avløysing", a[0], a[2], strings.Join(a[3:], " ")
	case gjerning == "avløys" && len(a) >= 1 && (len(a) < 2 || a[1] != "med"):
		r.Slag, r.Feil, r.Grunn = "avløysing", a[0], strings.Join(a[1:], " ")
	default:
		fmt.Fprintln(os.Stderr, "skriv: rett <feil> til <rett> [\"grunn\"]  eller  avløys <lånord> [med <ord>] [\"grunn\"]")
		os.Exit(1)
	}
	if r.Kven == "" {
		r.Kven = "brukar"
	}
	line, _ := json.Marshal(r)
	if err := os.MkdirAll(filepath.Dir(logg()), 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	f, err := os.OpenFile(logg(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer f.Close()
	f.Write(append(line, '\n'))
	if r.Rett == "" {
		fmt.Printf("loggført: %s (utan avløysarord endå)\n", r.Feil)
	} else {
		fmt.Printf("loggført: %s → %s\n", r.Feil, r.Rett)
	}
}

func slagnamn(s string) string {
	if s == "" {
		return "retting"
	}
	return s
}
