package main

// OCR with Apple Vision. The small Swift helper in vision/ocr.swift
// reads page images with the models -lang names and prints one row
// per line of text with its place on the page. skann carries the source
// and compiles it once into the user's cache folder.

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

//go:embed vision/ocr.swift
var visionSource []byte

// visionTool returns the compiled helper, building it with swiftc
// when this version of the source has not been built yet.
func visionTool() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(visionSource)
	dir := filepath.Join(cache, "skann")
	bin := filepath.Join(dir, "ocr-"+hex.EncodeToString(sum[:6]))
	if _, err := os.Stat(bin); err == nil {
		return bin, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	src := filepath.Join(dir, "ocr.swift")
	if err := os.WriteFile(src, visionSource, 0o644); err != nil {
		return "", err
	}
	cmd := exec.Command("swiftc", "-O", src, "-o", bin)
	if b, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("swiftc: %v: %s", err, b)
	}
	return bin, nil
}

// runVision reads every page, ten to a run of the helper, o.jobs runs
// at a time, and writes the OCR file sorted by page. Within a page
// the rows keep Vision's order; assembly sorts them top-down.
func runVision(o nbOptions, pages []nbPage) error {
	dst := o.ocrFile()
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	tool, err := visionTool()
	if err != nil {
		return err
	}
	var batches [][]nbPage
	for i := 0; i < len(pages); i += 10 {
		batches = append(batches, pages[i:min(i+10, len(pages))])
	}
	var mu sync.Mutex
	var rows []string
	err = parallel(batches, o.jobs, func(b []nbPage) error {
		imgs := make([]string, len(b))
		for i, p := range b {
			imgs[i] = filepath.Join(o.dir(), "img", p.num+".jpg")
		}
		cmd := exec.Command(tool, o.lang.visionArgs(imgs)...)
		cmd.Stderr = os.Stderr
		text, err := cmd.Output()
		if err != nil {
			return fmt.Errorf("ocr: %w", err)
		}
		mu.Lock()
		defer mu.Unlock()
		out := strings.TrimSpace(string(text))
		if out != "" {
			rows = append(rows, strings.Split(out, "\n")...)
		}
		fmt.Printf("ocr %s–%s\n", b[0].num, b[len(b)-1].num)
		return nil
	})
	if err != nil {
		return err
	}
	page := func(r string) string {
		p, _, _ := strings.Cut(r, "\t")
		return p
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return page(rows[i]) < page(rows[j])
	})
	text := strings.Join(rows, "\n") + "\n"
	return os.WriteFile(dst, []byte(text), 0o644)
}

// parallel runs fn on every item, at most jobs at once, and returns
// the first error.
func parallel[T any](items []T, jobs int, fn func(T) error) error {
	var wg sync.WaitGroup
	var once sync.Once
	var first error
	sem := make(chan struct{}, max(jobs, 1))
	for _, it := range items {
		wg.Add(1)
		sem <- struct{}{}
		go func(it T) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := fn(it); err != nil {
				once.Do(func() { first = err })
			}
		}(it)
	}
	wg.Wait()
	return first
}
