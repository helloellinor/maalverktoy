// skann hentar sider frå ei PDF-skanning i høg oppløysing, binariserer dei,
// og køyrer OCR med tesseracts frk-modell (LSTM-fraktur).
//
// Han treng tre program utanfor Go:
//
//	pdftoppm   brew install poppler
//	magick     brew install imagemagick
//	tesseract  brew install tesseract tesseract-lang   (frk-modellen)
//
// Utdatamappa er den attreis og sanalyse les frå.
//
// Med -nb hentar han i staden ei bok fraa nb.no, les ho med Apple
// Vision og set ho saman til tekst; sjaa nb.go.
package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	pdf := flag.String("pdf", "", "sti til PDF-fila")
	utmappe := flag.String("ut", "bøker/sider", "mappe for utdata (det attreis og sanalyse les)")
	fraSide := flag.Int("fra", 1, "fyrste side")
	tilSide := flag.Int("til", 1, "siste side")
	sprak := flag.String("sprak", "frk", "tesseract-spraakmodell")
	// Ei bok fraa nb.no i staden for ei PDF; sjaa nb.go.
	var nb nbOptions
	flag.StringVar(&nb.id, "nb", "",
		"nb.no id, e.g. digibok_2007032901031 (instead of -pdf)")
	flag.StringVar(&nb.slug, "slug", "", "file name for the book")
	flag.StringVar(&nb.shelf, "shelf", "bøker/vesaas",
		"folder for the finished text, e.g. bøker/haff")
	lang := flag.String("lang", "nn",
		"language of the book: nn or nb (with -nb)")
	flag.StringVar(&nb.work, "work", "bøker/nb",
		"folder for manifest, page images and OCR")
	flag.IntVar(&nb.jobs, "jobs", 4, "OCR runs at once")
	flag.DurationVar(&nb.pause, "pause", time.Second,
		"pause between pages from nb.no")
	flag.Float64Var(&nb.blank, "blank", breakGap,
		"gap that counts as a blank line, in line heights")
	words := flag.String("words", "",
		"extra word lists for check, comma-separated")
	flag.BoolVar(&nb.lookup, "lookup", false,
		"ask ord.uib.no about words no list knows")
	steps := flag.String("steps", "fetch,ocr,assemble,check,epub",
		"nb steps to run, comma-separated")
	flag.Parse()

	if nb.id != "" {
		var ok bool
		if nb.lang, ok = languages[*lang]; !ok {
			stopp(fmt.Errorf("-lang wants nn or nb, not %q", *lang))
		}
		nb.steps = map[string]bool{}
		for _, s := range strings.Split(*steps, ",") {
			nb.steps[strings.TrimSpace(s)] = true
		}
		if *words != "" {
			nb.words = strings.Split(*words, ",")
		}
		if err := runNB(nb); err != nil {
			stopp(err)
		}
		return
	}
	if *pdf == "" {
		fmt.Fprintln(os.Stderr, "treng -pdf eller -nb")
		os.Exit(1)
	}

	if err := os.MkdirAll(*utmappe, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	var feila, lukkast int
	for side := *fraSide; side <= *tilSide; side++ {
		if err := handsamSide(*pdf, *utmappe, side, *sprak); err != nil {
			fmt.Fprintf(os.Stderr, "side %d: %v\n", side, err)
			feila++
			// Manglar eit av programma, feilar kvar einaste side. Aa halde
			// fram til siste sida og so avslutte med 0 ville sagt at OCR-en
			// gjekk bra medan mappa er tom.
			if feila >= 3 && lukkast == 0 {
				stopp(fmt.Errorf("dei tre fyrste sidene feila og ingen gjekk gjennom - er pdftoppm, magick og tesseract installerte?"))
			}
			continue
		}
		lukkast++
		fmt.Printf("side %d ferdig\n", side)
	}
	if lukkast == 0 {
		stopp(fmt.Errorf("ingen sider vart skanna"))
	}
	fmt.Printf("%d sider skanna, %d feila\n", lukkast, feila)
}

func stopp(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

func handsamSide(pdf, utmappe string, side int, sprak string) error {
	namn := fmt.Sprintf("side-%03d", side)
	prefiks := filepath.Join(utmappe, namn)

	if err := køyr("pdftoppm", "-png", "-r", "400", "-f", fmt.Sprint(side), "-l", fmt.Sprint(side), pdf, prefiks); err != nil {
		return fmt.Errorf("pdftoppm: %w", err)
	}

	png, err := finnRaaBilete(prefiks)
	if err != nil {
		return err
	}

	bw := prefiks + "-bw.png"
	if err := køyr("magick", png, "-colorspace", "Gray", "-normalize", "-threshold", "55%", bw); err != nil {
		return fmt.Errorf("magick: %w", err)
	}

	if err := køyr("tesseract", bw, prefiks, "-l", sprak, "--oem", "1", "--psm", "3"); err != nil {
		return fmt.Errorf("tesseract: %w", err)
	}

	return nil
}

// pdftoppm legg sidetalet til prefikset sjølv, med talet paddar avhengig
// av kor mange sider PDF-en har totalt - difor let vi han fortelje oss
// filnamnet i staden for å gjette padding sjølve.
func finnRaaBilete(prefiks string) (string, error) {
	treff, err := filepath.Glob(prefiks + "-*.png")
	if err != nil {
		return "", err
	}
	if len(treff) == 0 {
		return "", fmt.Errorf("fann ikkje utdata frå pdftoppm for %s", prefiks)
	}
	return treff[0], nil
}

func køyr(namn string, arg ...string) error {
	cmd := exec.Command(namn, arg...)
	cmd.Stderr = os.Stderr
	return cmd.Run()
}
