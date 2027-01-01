// Command rift puts the Safari extension in a folder that stays: ~/Rift,
// or the one named. Safari loads a temporary extension from where it lies,
// so it should not lie in a checkout that may go away. Run it from the
// root of the repository, the first time and after each change:
//
//	go run ./cmd/rift [folder]
//
// It writes the extension's own files and deletes nothing. Other files in
// the folder are left as they are, and named.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"
)

const source = "safari/rift"

func main() {
	log.SetFlags(0)
	var to string
	switch len(os.Args) {
	case 1:
		home, err := os.UserHomeDir()
		if err != nil {
			log.Fatal(err)
		}
		to = filepath.Join(home, "Rift")
	case 2:
		to = os.Args[1]
	default:
		log.Fatal("usage: go run ./cmd/rift [folder]")
	}
	done, err := install(source, to)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Rift %s in %s: %d files written, %d already the same\n",
		done.version, to, done.written, done.same)
	for _, name := range done.others {
		fmt.Println("left alone:", name)
	}
}

type result struct {
	version       string
	written, same int
	others        []string // in the folder, but not the extension's
}

// install copies the extension to the folder, and checks it there.
func install(from, to string) (result, error) {
	var r result
	if _, err := check(from); err != nil {
		return r, err
	}
	if err := ours(to); err != nil {
		return r, err
	}
	if err := os.MkdirAll(to, 0o755); err != nil {
		return r, err
	}
	files, err := os.ReadDir(from)
	if err != nil {
		return r, err
	}
	mine := map[string]bool{}
	for _, f := range files {
		name := f.Name()
		if strings.HasPrefix(name, ".") {
			continue // .DS_Store
		}
		if !f.Type().IsRegular() {
			return r, fmt.Errorf("%s is not a plain file",
				filepath.Join(from, name))
		}
		mine[name] = true
		raw, err := os.ReadFile(filepath.Join(from, name))
		if err != nil {
			return r, err
		}
		path := filepath.Join(to, name)
		if old, err := os.ReadFile(path); err == nil &&
			bytes.Equal(old, raw) {
			r.same++
			continue
		}
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			return r, err
		}
		r.written++
	}
	there, err := os.ReadDir(to)
	if err != nil {
		return r, err
	}
	for _, f := range there {
		if !mine[f.Name()] && f.Name() != ".DS_Store" {
			r.others = append(r.others, f.Name())
		}
	}
	r.version, err = check(to)
	return r, err
}

// ours says no to a folder that holds something else than Rift.
func ours(dir string) error {
	files, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) || err == nil && len(files) == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	m, err := manifest(dir)
	if err != nil || m.Name != "Rift" {
		return fmt.Errorf("%s holds something else than Rift; "+
			"nothing is written", dir)
	}
	return nil
}

type extension struct {
	Name       string
	Version    string
	Background struct{ Scripts []string }
	Options    struct{ Page string }          `json:"options_ui"`
	Content    []struct{ JS, CSS []string }   `json:"content_scripts"`
	Web        []struct{ Resources []string } `json:"web_accessible_resources"`
}

func manifest(dir string) (extension, error) {
	var m extension
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err == nil {
		err = json.Unmarshal(raw, &m)
	}
	return m, err
}

// check gives the version, when every file the manifest names is there.
func check(dir string) (string, error) {
	m, err := manifest(dir)
	if err != nil {
		return "", err
	}
	names := append([]string{m.Options.Page}, m.Background.Scripts...)
	for _, c := range m.Content {
		names = append(append(names, c.JS...), c.CSS...)
	}
	for _, w := range m.Web {
		names = append(names, w.Resources...)
	}
	for _, name := range names {
		if name == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return "", fmt.Errorf("the manifest names a file "+
				"that is missing: %w", err)
		}
	}
	return m.Version, nil
}
