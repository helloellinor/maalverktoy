package main

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"aasen/internal/grunn"
)

// Ikoni ligg baade øvst og under grunnstigen.
func TestIcons(t *testing.T) {
	mux, err := vegar(time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	h := grunn.Handler("/ordbok", mux)
	get := func(p string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", p, nil))
		return w
	}
	for p, kind := range map[string]string{
		"/favicon.ico": "image/x-icon", "/favicon.svg": "image/svg+xml",
		"/apple-touch-icon.png": "image/png"} {
		for _, g := range []string{"", "/ordbok"} {
			w := get(g + p)
			if w.Code != 200 || w.Body.Len() < 200 ||
				w.Header().Get("Content-Type") != kind {
				t.Errorf("%s: %d %v", g+p, w.Code, w.Header())
			}
		}
	}
	// Lenkjone er relative, so dei held baade øvst og under grunnstigen.
	if b := get("/ordbok/").Body.String(); !strings.Contains(b,
		`href="favicon.svg"`) {
		t.Error("sida lenkjar ikkje til ikonet")
	}
}
