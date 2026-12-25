package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// Kvar nettkjelda hev si eigi stutte tidsgrensa, so ei daud kjelda aldri
// held dei hine att.
//
// Fyrr delte alle kjeldone og alle umgangane éi klokka paa tjuge
// sekund. Daa ISLEX slutta aa svara, brukte ho upp heile klokka: kvart
// nytt ord tok tjuge sekund, og umgangane etterpaa fekk ingi tid att.
//
// No gjeng det slik:
//
//   - Uppslaget ventar ei stutt stund (nettfrist) paa kvar kjelda, og
//     syner det som er klart.
//   - Hentingi gjeng vidare i bakgrunnen til hentefrist. Er kjelda berre
//     treg, ligg svaret i bufferen neste gong.
//   - Kjem det ingen ting daa heller, eller fær me ikkje samband, fær
//     kjelda kvila. Ingen ventar paa ei kvilande kjelda. Me spyr henne i
//     bakgrunnen med jamne millomrom, og ho er med att so snart ho svarar.
//   - Fyrste umgangen fær aldri heile tidi: sjaa fyrsteFrist.

const (
	nettfrist  = 3 * time.Second
	hentefrist = 10 * time.Second
	kviletid   = 3 * time.Minute
)

// seinFeil segjer at kjelda ikkje rakk aa svara, at ho kviler, eller at ho
// svara 429 eller 5xx. Ho kann ha eit svar ein annan gong, so uppslaget er
// ikkje heilt.
type seinFeil struct{ grunn string }

func (f seinFeil) Error() string { return f.grunn }

func erSein(err error) bool {
	var f seinFeil
	return errors.As(err, &f)
}

// nettvakt veit kva kjeldor som kviler.
type nettvakt struct {
	hent, kvil time.Duration

	laas sync.Mutex
	// neste er naar ei kvilande kjelda skal verta spurd att.
	neste map[string]time.Time
}

var vakt = &nettvakt{hent: hentefrist, kvil: kviletid}

// kviler segjer um kjelda kviler, og um tidi er komi til aa prøva henne.
func (v *nettvakt) kviler(namn string) (kviler, prøv bool) {
	v.laas.Lock()
	defer v.laas.Unlock()
	naar, kviler := v.neste[namn]
	if !kviler || time.Now().Before(naar) {
		return kviler, false
	}
	v.neste[namn] = time.Now().Add(v.kvil) // éin prøver um gongen
	return true, true
}

func (v *nettvakt) legg(namn string) {
	v.laas.Lock()
	defer v.laas.Unlock()
	if v.neste == nil {
		v.neste = map[string]time.Time{}
	}
	v.neste[namn] = time.Now().Add(v.kvil)
}

func (v *nettvakt) vekk(namn string) {
	v.laas.Lock()
	defer v.laas.Unlock()
	delete(v.neste, namn)
}

// spyrNett ventar høgst frist paa hent. Ho kjem attende daa, ogso um hent
// ikkje bryr seg um ctx.
func spyrNett[T any](ctx context.Context, v *nettvakt, namn string,
	frist time.Duration,
	hent func(context.Context) (T, error)) (T, error) {
	var tom T
	if ctx.Err() != nil {
		return tom, seinFeil{"det vart ikkje tid til å spyrja"}
	}
	kviler, prøv := v.kviler(namn)
	if kviler && !prøv {
		return tom, seinFeil{"kviler — ho svara ikkje sist"}
	}

	// Hentingi lever lenger enn uppslaget.
	heile := v.hent
	if frist > heile {
		heile = frist
	}
	var merke nettmerke
	inne, stogg := context.WithTimeout(context.WithValue(
		context.WithoutCancel(ctx), merkenykel{}, &merke), heile)
	context.AfterFunc(inne, func() {
		if errors.Is(inne.Err(), context.DeadlineExceeded) {
			v.legg(namn)
		}
	})
	type utfall struct {
		svar T
		feil error
	}
	ut := make(chan utfall, 1)
	go func() {
		defer stogg()
		svar, feil := hent(inne)
		switch {
		case feil != nil && merke.burte.Load():
			v.legg(namn)
			feil = seinFeil{"fekk ikkje samband"}
		case feil != nil && merke.skort.Load():
			feil = seinFeil{feil.Error()}
		case feil == nil && inne.Err() == nil:
			v.vekk(namn)
		}
		ut <- utfall{svar, feil}
	}()
	if prøv {
		return tom, seinFeil{"kviler — me prøver henne no"}
	}

	byrja := time.Now()
	klokka := time.NewTimer(frist)
	defer klokka.Stop()
	select {
	case u := <-ut:
		return u.svar, u.feil
	case <-klokka.C:
	case <-ctx.Done():
		// Lesaren gjekk sin veg: daa treng ingen svaret.
		if errors.Is(ctx.Err(), context.Canceled) {
			stogg()
			return tom, ctx.Err()
		}
	}
	return tom, seinFeil{fmt.Sprintf("svara ikkje innan %.1f s",
		time.Since(byrja).Seconds())}
}

// spyr er den einaste vegen til sok. Dei lokale kjeldone hev ingi eigi
// grensa: fyrste gongen kann dei trenga tid til aa byggja registeret.
func (k kjelde) spyr(ctx context.Context, ord string) (Svar, error) {
	if !k.nett {
		return k.sok(ctx, ord)
	}
	if k.heil != nil && k.heil(ord) {
		return k.sokHeil(ctx, ord)
	}
	frist := k.frist
	if frist == 0 {
		frist = nettfrist
	}
	svar, feil := spyrNett(ctx, vakt, k.namn, frist,
		func(ctx context.Context) (Svar, error) {
			svar, feil := k.sok(ctx, ord)
			if feil != nil || !merketI(ctx).mellombels() {
				return svar, feil
			}
			// Kjelda gav det ho hadde, men ikkje alt. Hadde ho
			// ingen ting, veit me ikkje um ordet finst der.
			if len(svar.Bolkar) == 0 {
				return svar, seinFeil{"kunde ikkje svara no"}
			}
			svar.Sein = true
			return svar, nil
		})
	if k.namn == "wiktionary" && erSein(feil) {
		later.add(ctx, laterWord{word: ord}) // han kann kvila, òg
	}
	// Det som ligg paa disken er betre enn ingen ting. Svaret er framleis
	// seint: resten av maali vantar.
	if k.sokDisk != nil && erSein(feil) {
		disk, err := k.sokDisk(ctx, ord)
		if err == nil && len(disk.Bolkar) > 0 {
			disk.Sein = true
			return disk, nil
		}
	}
	return svar, feil
}

// fyrsteFrist set av tid til umgangane etterpaa: nettfrist, eller halve
// tidi naar ho er knapp. Er ordet bøygt, er det andre umgangen som finn
// det, og daa kann ikkje ei daud kjelda faa bruka upp klokka fyrst.
func fyrsteFrist(ctx context.Context) (context.Context,
	context.CancelFunc) {
	slutt, ok := ctx.Deadline()
	if !ok {
		return context.WithCancel(ctx)
	}
	att := time.Until(slutt)
	attaat := nettfrist
	if att/2 < attaat {
		attaat = att / 2
	}
	return context.WithDeadline(ctx, slutt.Add(-attaat))
}

// merkSein segjer at kjelda ikkje fekk gjort heile arbeidet sitt.
func merkSein(svar []Svar, namn string) {
	for i := range svar {
		if svar[i].Kjelde == namn {
			svar[i].Sein = true
		}
	}
}

// seine gjev namni paa kjeldone som ikkje rakk aa svara.
func seine(svar []Svar) []string {
	var ut []string
	for _, s := range svar {
		if s.Sein {
			ut = append(ut, s.Kjelde)
		}
	}
	return ut
}
