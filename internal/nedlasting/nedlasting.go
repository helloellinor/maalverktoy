// Package nedlasting fetches a dictionary and writes the two files
// slaaupp reads from it.
package nedlasting

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

// Fetch downloads the file, unless it is there already.
func Fetch(url, to string) error {
	if _, err := os.Stat(to); err == nil || !os.IsNotExist(err) {
		return err
	}
	fmt.Fprintln(os.Stderr, "downloading", url)
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	return replace(to, func(w io.Writer) error {
		_, err := io.Copy(w, resp.Body)
		return err
	})
}

// WritePair writes the articles, and the index with .idx after the name.
// Both get temporary names first, so a running slaaupp never reads half a
// dictionary.
func WritePair(out string, write func(articles, index io.Writer) error) error {
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	return replace(out, func(articles io.Writer) error {
		return replace(out+".idx", func(index io.Writer) error {
			return write(articles, index)
		})
	})
}

func replace(path string, write func(io.Writer) error) error {
	f, err := os.Create(path + ".tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := write(f); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
