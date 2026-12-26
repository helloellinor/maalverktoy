// Package nedlasting fetches a dictionary and writes the two files
// slaaupp reads from it.
package nedlasting

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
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

// client gives up on a server that has stopped talking. The largest file
// is 20 MB, and takes seconds.
var client = &http.Client{Timeout: 10 * time.Minute}

// Refresh downloads the file when the server has a newer one. The file gets
// the time the server gives it.
func Refresh(url, to string) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	// As it is, also when it is packed.
	req.Header.Set("Accept-Encoding", "identity")
	if st, err := os.Stat(to); err == nil {
		req.Header.Set("If-Modified-Since",
			st.ModTime().UTC().Format(http.TimeFormat))
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return nil
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", url, resp.Status)
	}
	fmt.Fprintln(os.Stderr, "downloading", url)
	err = replace(to, func(w io.Writer) error {
		_, err := io.Copy(w, resp.Body)
		return err
	})
	if err != nil {
		return err
	}
	m, err := http.ParseTime(resp.Header.Get("Last-Modified"))
	if err != nil {
		return nil // then it is only fetched again next time
	}
	return os.Chtimes(to, m, m)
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
