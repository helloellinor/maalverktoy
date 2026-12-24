package main

import "net/http"

// rootIcons er ikoni nettlesaren leitar etter paa eigi hand, øvst i
// adressa. Dei ligg i statisk/, og er opne for alle, som innloggingi.
var rootIcons = []string{"favicon.ico", "favicon.svg",
	"apple-touch-icon.png"}

// iconRoutes er vegane til deim. h er den som svarar.
func iconRoutes(mux *http.ServeMux, h http.Handler) {
	for _, name := range rootIcons {
		mux.Handle("GET /"+name, h)
	}
}

func serveIcon(w http.ResponseWriter, r *http.Request) {
	r2 := r.Clone(r.Context())
	r2.URL.Path = assetPath + r.URL.Path[1:]
	serveAsset(w, r2)
}
