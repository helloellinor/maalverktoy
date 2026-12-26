package main

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"aasen/internal/grunn"
)

// Loggen skal ikkje fortelja kva nokon las eller slo upp.
func TestRequestLog(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /bok/{id}/{del}", func(w http.ResponseWriter,
		r *http.Request) {
		w.Write([]byte(r.PathValue("id")))
	})
	mux.HandleFunc("GET /ord", func(w http.ResponseWriter,
		r *http.Request) {
		http.Error(w, "nei", http.StatusBadGateway)
	})
	mux.HandleFunc("GET /statisk/", http.NotFound)
	var out bytes.Buffer
	was := log.Writer()
	log.SetOutput(&out)
	defer log.SetOutput(was)
	flags := log.Flags()
	log.SetFlags(0)
	defer log.SetFlags(flags)

	h := grunn.Handler("/bibliotek", logRequests(mux, nil))
	for _, u := range []string{"/bibliotek/bok/dagbok/3?ord=løynd",
		"/bibliotek/ord?ord=løynd", "/bibliotek/statisk/x.css",
		"/bibliotek/løynd"} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET",
			strings.ReplaceAll(u, "ø", "%C3%B8"), nil))
	}
	want := "GET /bok/{id}/{del} 200\nGET /ord 502\n" +
		"GET /statisk/ 404\n- 404\n"
	if out.String() != want {
		t.Errorf("fekk\n%s\nvil ha\n%s", out.String(), want)
	}
}

// Bak innloggingi skal vegane òg ha namn: sida ein loggar inn paa, og
// dei som berre eigaren hev.
func TestRequestLogLogin(t *testing.T) {
	x := newRig(t)
	owner := x.in(ownerID, "Eigar", true)
	friend := x.in(friendID, "Kari", false)
	x.h = grunn.Handler(grunnSti, logRequests(x.g, nil))
	var out bytes.Buffer
	was, flags := log.Writer(), log.Flags()
	log.SetOutput(&out)
	log.SetFlags(0)
	defer log.SetOutput(was)
	defer log.SetFlags(flags)
	x.do("GET", "/login?to=/bok/eiga", "", "")
	x.do("GET", "/readers", owner, "")
	x.do("GET", "/bok/eiga/1", owner, "")
	x.do("GET", "/marks", friend, "")
	x.do("GET", "/bok/eiga/1", "", "", "Accept", "text/html")
	want := "GET /login 200\nGET /readers 200\n" +
		"GET /bok/{id}/{nr} 200\nGET /marks 200\n- 303\n"
	if out.String() != want {
		t.Errorf("fekk\n%s\nvil ha\n%s", out.String(), want)
	}
}
