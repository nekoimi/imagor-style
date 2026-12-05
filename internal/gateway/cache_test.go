package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nekoimi/imagor-style/internal/config"
)

func TestStableURLRevalidatesAgainstActiveRelease(t *testing.T) {
	var requests []*http.Request
	processor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Clone(r.Context()))
		// Deliberately identical validators for different transformation paths.
		w.Header().Set("ETag", `"origin-etag"`)
		w.Header().Set("Last-Modified", "Wed, 01 Jan 2020 00:00:00 GMT")
		w.Header().Set("Expires", "Wed, 01 Jan 2099 00:00:00 GMT")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		if r.Header.Get("If-None-Match") == `"origin-etag"` {
			w.WriteHeader(304)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("image"))
	}))
	defer processor.Close()
	cfg := testConfig(processor.URL)
	delete(cfg.Styles["thumbnail"], "v2")
	g1 := newTestGateway(t, cfg)
	const path = "/products/a.png?style=thumbnail"
	get := func(g *Gateway, etag, modified, ifRange string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		if etag != "" {
			r.Header.Set("If-None-Match", etag)
		}
		if modified != "" {
			r.Header.Set("If-Modified-Since", modified)
		}
		if ifRange != "" {
			r.Header.Set("If-Range", ifRange)
			r.Header.Set("Range", "bytes=0-2")
		}
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		return w
	}
	first := get(g1, "", "", "")
	if first.Code != 200 || first.Header().Get("ETag") == "" {
		t.Fatal("missing scoped validator")
	}
	if first.Header().Get("Cache-Control") != "public, no-cache, must-revalidate" || first.Header().Get("Expires") != "" || first.Header().Get("Last-Modified") != "" {
		t.Fatal("upstream cache lifetime leaked")
	}
	etag1 := first.Header().Get("ETag")
	if response := get(g1, etag1, "", ""); response.Code != 304 || response.Header().Get("ETag") != etag1 || response.Header().Get("Cache-Control") != "public, no-cache, must-revalidate" {
		t.Fatal("same release did not revalidate")
	}
	cfg.Styles["thumbnail"]["v2"] = config.GatewaySnapshot{GatewayStyle: config.GatewayStyle{Width: 600}, SourceURL: "https://assets.example/media/"}
	g2 := newTestGateway(t, cfg)
	second := get(g2, etag1, "Wed, 01 Jan 2020 00:00:00 GMT", etag1)
	if second.Code != 200 || second.Header().Get("ETag") == etag1 {
		t.Fatal("old validator reused after publication")
	}
	last := requests[len(requests)-1]
	if last.Header.Get("If-None-Match") != "" || last.Header.Get("If-Modified-Since") != "" || last.Header.Get("Range") != "" {
		t.Fatal("old release conditional request leaked upstream")
	}
	if requests[0].URL.Path == last.URL.Path {
		t.Fatal("new release reused processor cache path")
	}
	if response := get(g2, second.Header().Get("ETag"), "", ""); response.Code != 304 {
		t.Fatal("new release validator did not revalidate")
	}
	// Numeric ordering must prefer v10 over v2 regardless of Go map ordering.
	cfg.Styles["thumbnail"]["v10"] = config.GatewaySnapshot{GatewayStyle: config.GatewayStyle{Width: 1000}, SourceURL: "https://assets.example/media/"}
	g10 := newTestGateway(t, cfg)
	_ = get(g10, "", "", "")
	if !strings.Contains(requests[len(requests)-1].URL.Path, "1000x0") {
		t.Fatal("latest revision was not selected numerically")
	}
}

func TestVersionLikeDirectoriesRemainPartOfImagePath(t *testing.T) {
	var got string
	processor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Path
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("image"))
	}))
	defer processor.Close()
	g := newTestGateway(t, testConfig(processor.URL))
	w := httptest.NewRecorder()
	g.ServeHTTP(w, httptest.NewRequest("GET", "/v1/folder/a.png?style=thumbnail", nil))
	if w.Code != 200 || !strings.Contains(got, "400x400") {
		t.Fatal("version-like image directory selected an old release")
	}
}
