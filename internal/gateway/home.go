package gateway

import (
	_ "embed"
	"net/http"
)

//go:embed home.html
var homeHTML []byte

func serveHome(w http.ResponseWriter, r *http.Request) {
	errorHeaders(w.Header(), "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Del("Vary")
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(homeHTML)
	}
}
