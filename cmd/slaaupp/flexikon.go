package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var flexikonKlient = nettklient()

// Flexikon er DSL si fullformliste med bøygningsupplysningar — 80 000
// danske lemma, laga av Jørg Asmussen kring aar 2000. Ho er den einaste
// frie danske kjelda som segjer *kva* bøygningsform kvar form er, og utan
// det kann dansk ikkje stillast attmed norskt og svenskt i ein tabell.
//
// `ddo-fullform` hev nyare og ortografisk sikrare former, men ingi merke.
// Difor: DDO til lista yver former, flexikon til tabellen.
const flexikonURL = "https://korpus.dsl.dk/download/flexikon.zip"

const flexikonBuffer = "flexikon.txt"

// Fila er bygd upp slik, med ei stjerna fyre kvart nytt lemma:
//
//	*
//	certifikat
//	S
//	2	certifikat
//	8	certifikatet
//
// Talet er ei bitmaske. Kvar sett bit svarar til ei bøygningsform, og ei
// form kann fylla fleire slott på ein gong: «hus» i fleirtal ubunde og
// eintal ubunde er same ordet. Kva bit tyder kva, skifter med ordklassa —
// sjaa korpus.dsl.dk/resources/details/flexikon.html.
//
// Posisjonane nedanfor er talde frå 0, so bit N hev verdet 1<<N.
var flexikonSlott = map[byte]map[int]slot{
	// Substantiver: 1 sg-ub, 3 sg-bu, 5 pl-ub, 7 pl-bu (2/4/6/8 er genitiv).
	'S': {1: eintUb, 3: eintBu, 5: fleirUb, 7: fleirBu},
	// Verber: 1 inf, 2 pres, 5 pret, 9 perf.part., 15 imperativ.
	// 3/4/6 er passiv og 7/8 presens partisipp — dei lata me liggja.
	'V': {1: infinitiv, 2: presens, 5: preteritum, 9: perfPart, 15: imperativ},
	// Adjektiver: 1 sg-fellekjøn, 3 sg-inkjekjøn, 5 fleirtal,
	// 7 komparativ, 9 superlativ.
	'A': {1: positiv, 3: samInkjekjoen, 5: samFleirtal,
		7: komparativ, 9: superlativ},
	// Pronomen: 1 nominativ, 2 dei hine kasus (3 er genitiv), og for dei
	// som rettar seg etter namnordet: 4 fellekjøn, 6 inkjekjøn,
	// 8 fleirtal (5/7/9 er genitiv).
	'O': {1: nominativ, 2: akkusativ,
		4: samHankjoen, 6: samInkjekjoen, 8: samFleirtal},
}

var flexikonKlassa = map[byte]ordklassa{
	'S': klasseNamnord,
	'V': klasseGjerningord,
	'A': klasseKjenneord,
	'D': klasseBiord,
	'O': klassePronomen,
}

// agrees segjer um formene rettar seg etter namnordet: «min, mit, mine».
// Danskane kallar slike ord pronomen, og nordmennene determinativ. I
// tabellen lyt dei standa i same klassa for aa jamførast.
func agrees(former map[slot][]string) bool {
	return len(former[samHankjoen])+len(former[samInkjekjoen])+
		len(former[samFleirtal]) > 0
}

// flexikonBlocks gjev ei rad for kvart lemma: lemmaet, ordklassa, og so
// «maske\tform» for kvar form.
func flexikonBlocks(path string, row func([]string)) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	var block []string
	done := func() {
		if len(block) > 2 && block[1] != "" {
			row(block)
		}
		block = block[:0]
	}
	started := false
	les := bufio.NewScanner(bufio.NewReaderSize(file, 1<<20))
	les.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for les.Scan() {
		if les.Text() == "*" {
			done()
			started = true
		} else if started {
			block = append(block, les.Text())
		}
	}
	done()
	return les.Err()
}

// flexikonUppslag byggjer paradigmet til kvart lemma. Han tek ei liste,
// av di me alt hava løyst grunnformi gjenom DDO-fullformlista.
func flexikonUppslag(ctx context.Context, lemma []string) ([]Uppslag, error) {
	if len(lemma) == 0 {
		return nil, nil
	}
	stig, err := flexikonKlar(ctx)
	if err != nil {
		return nil, err
	}
	t, err := tableOf(stig, flexikonBlocks, 0)
	if err != nil {
		return nil, err
	}
	var rows []int32
	for _, l := range lemma {
		rows = append(rows, t.find(0, l)...)
	}
	slices.Sort(rows)
	var ut []Uppslag
	for _, i := range slices.Compact(rows) {
		f := t.row(i)
		klassa, kjend := flexikonKlassa[f[1][0]]
		if !kjend {
			continue
		}
		u := nyttUppslag("dansk", nameDDO, f[0], klassa,
			rangDansk)
		// Upphavet stend berre paa ordnet.dk. Hev nokon lagra
		// sida der, tek me han med; elles ikkje.
		u.leggUpphav(ddoUpphav(f[0]))
		for _, l := range f[2:] {
			tal, form, _ := strings.Cut(l, "\t")
			maske, err := strconv.ParseUint(tal, 10, 64)
			if err != nil {
				continue
			}
			for pos, s := range flexikonSlott[f[1][0]] {
				if maske&(1<<uint(pos)) != 0 {
					u.legg(s, form)
				}
			}
		}
		if klassa == klassePronomen && agrees(u.Former) {
			u.Klassa = klasseDeterminativ
		}
		if len(u.Former) > 0 {
			ut = append(ut, *u)
		}
	}
	return ut, nil
}

// flexikonKlar hentar og pakkar ut lista fyrste gongen ho trengst.
func flexikonKlar(ctx context.Context) (string, error) {
	mappa, err := bufferMappa()
	if err != nil {
		return "", err
	}
	stig := filepath.Join(mappa, flexikonBuffer)
	if fi, err := os.Stat(stig); err == nil && fi.Size() > 0 {
		return stig, nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, flexikonURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", nettNamn)

	resp, err := flexikonKlient.Do(req)
	if err != nil {
		return "", fmt.Errorf("henta flexikon: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("korpus.dsl.dk svara %s paa flexikon", resp.Status)
	}

	raatt, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return "", err
	}
	pakke, err := zip.NewReader(bytes.NewReader(raatt), int64(len(raatt)))
	if err != nil {
		return "", fmt.Errorf("opna flexikon: %w", err)
	}

	for _, f := range pakke.File {
		namn := filepath.Base(f.Name)
		// Zip-fila hev ei __MACOSX-mappa med skuggefiler; hopp yver henne.
		if namn != "flexikon.txt" || strings.Contains(f.Name, "__MACOSX") {
			continue
		}
		kjelde, err := f.Open()
		if err != nil {
			return "", err
		}
		raa, err := io.ReadAll(io.LimitReader(kjelde, 64<<20))
		kjelde.Close()
		if err != nil {
			return "", err
		}
		// Fila er ISO-8859-1.
		mellombels := stig + ".nybygd"
		if err := os.WriteFile(mellombels, []byte(latin1Streng(raa)), 0o644); err != nil {
			os.Remove(mellombels)
			return "", err
		}
		return stig, os.Rename(mellombels, stig)
	}
	return "", fmt.Errorf("fann ikkje flexikon.txt i pakka")
}
