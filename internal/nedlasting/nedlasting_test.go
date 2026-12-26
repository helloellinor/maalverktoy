package nedlasting

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRefresh(t *testing.T) {
	made := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	text, sent, broken := "skjomre", 0, false
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			since, err := http.ParseTime(
				r.Header.Get("If-Modified-Since"))
			if err == nil && !made.After(since) {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			sent++
			w.Header().Set("Last-Modified",
				made.Format(http.TimeFormat))
			if broken {
				w.Header().Set("Content-Length", "999")
			}
			w.Write([]byte(text))
		}))
	defer srv.Close()
	to := filepath.Join(t.TempDir(), "ny", "fil")
	fetch := func(want string, times int) {
		t.Helper()
		if err := Refresh(srv.URL, to); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(to)
		if err != nil || string(got) != want || sent != times {
			t.Errorf("%q, sent %d times, %v", got, sent, err)
		}
	}
	fetch("skjomre", 1)
	fetch("skjomre", 1) // nothing new
	made, text = made.Add(time.Hour), "skjomra"
	fetch("skjomra", 2)

	// One that is cut short leaves the old one where it was.
	made, broken = made.Add(time.Hour), true
	if Refresh(srv.URL, to) == nil {
		t.Error("half a file was taken for a whole one")
	}
	if got, _ := os.ReadFile(to); string(got) != "skjomra" {
		t.Errorf("the old file is gone: %q", got)
	}
}

// A server that stops talking must not hold the builder for ever.
func TestRefreshGivesUp(t *testing.T) {
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) { <-stop }))
	defer srv.Close()
	defer close(stop)
	was := client.Timeout
	client.Timeout = 50 * time.Millisecond
	defer func() { client.Timeout = was }()
	if Refresh(srv.URL, filepath.Join(t.TempDir(), "fil")) == nil {
		t.Error("no answer was taken for a file")
	}
	if was == 0 {
		t.Error("it waits for ever")
	}
}
