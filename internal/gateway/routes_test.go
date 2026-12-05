package gateway

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/nekoimi/imagor-style/internal/config"
)

func TestPublicRoutesResolveStyleSourceAndRejectLegacyForms(t *testing.T) {
	var token sourceToken
	processor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := base64.RawURLEncoding.DecodeString(strings.Split(r.URL.Path, "/b64:")[1])
		link, _ := url.Parse(string(raw))
		payload, _ := base64.RawURLEncoding.DecodeString(strings.Split(link.Path, "/")[3])
		if err := json.Unmarshal(payload, &token); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = io.WriteString(w, "image")
	}))
	defer processor.Close()
	cfg := testConfig(processor.URL)
	cfg.Styles["avatar"] = map[string]config.GatewaySnapshot{"v1": {GatewayStyle: config.GatewayStyle{Width: 64}, SourceURL: "https://other.example/uploads/"}}
	g := newTestGateway(t, cfg)
	for _, tt := range []struct {
		path   string
		status int
	}{
		{"/uploads/a.jpg?style=avatar", 200},
		{"/a.jpg?style=thumbnail", 200},
		{"/a.jpg", 404},
		{"/a.jpg?", 400},
		{"/a.jpg?style=", 400},
		{"/a.jpg?style=avatar&style=thumbnail", 400},
		{"/a.jpg?style=avatar&w=100", 400},
		{"/a.jpg?style=%zz", 400},
		{"/a.jpg?style=unpublished", 404},
		{"/shop/thumbnail/a.jpg", 404},
		{"/fetch/shop/thumbnail?url=https://remote.example/images/a.jpg", 404},
		{"/fetch/avatar?url=/uploads/a.jpg", 400},
		{"/fetch/avatar?url=//remote.example/images/a.jpg", 400},
		{"/fetch/avatar?url=file:///uploads/a.jpg", 400},
		{"/fetch/avatar?url=https://remote.example/images/a.jpg", 200},
		{"/fetch/avatar/?url=https://remote.example/images/a.jpg", 404},
		{"/%2fsecret?style=avatar", 400},
	} {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest("GET", tt.path, nil))
		if w.Code != tt.status {
			t.Errorf("%s: %d, want %d: %s", tt.path, w.Code, tt.status, w.Body.String())
		}
		if tt.path == "/uploads/a.jpg?style=avatar" && (token.Style != "avatar" || token.URL != "https://other.example/uploads/uploads/a.jpg") {
			t.Fatalf("style resolved to wrong source: %+v", token)
		}
	}
}

func TestDefaultSourceOriginalsBypassProcessorAndRespectSourcePolicy(t *testing.T) {
	var processorCalls int
	processor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { processorCalls++ }))
	defer processor.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/media/redirect.png" {
			http.Redirect(w, r, "https://untrusted.example/a.png", 302)
			return
		}
		if r.URL.Path != "/media/猫 a.png" {
			t.Errorf("unexpected source path: %s", r.URL.Path)
		}
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("caller credentials leaked")
		}
		w.Header().Set("ETag", `"original"`)
		w.Header().Set("Set-Cookie", "secret=1")
		w.Header().Set("Cache-Control", "public, max-age=31536000")
		if r.Header.Get("If-None-Match") == `"original"` {
			w.WriteHeader(304)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = io.WriteString(w, "original bytes")
	}))
	defer origin.Close()
	cfg := testConfig(processor.URL)
	cfg.DefaultSourceURL = origin.URL + "/media/"
	cfg.AllowPrivateSources = true
	g := newTestGateway(t, cfg)
	r := httptest.NewRequest("GET", "/%E7%8C%AB%20a.png", nil)
	r.Header.Set("Authorization", "private")
	r.Header.Set("Cookie", "private")
	w := httptest.NewRecorder()
	g.ServeHTTP(w, r)
	if w.Code != 200 || w.Body.String() != "original bytes" || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Cache-Control") != "public, no-cache, must-revalidate" {
		t.Fatalf("original: %d %v %s", w.Code, w.Header(), w.Body.String())
	}
	r.Header.Set("If-None-Match", w.Header().Get("ETag"))
	w = httptest.NewRecorder()
	g.ServeHTTP(w, r)
	if w.Code != 304 {
		t.Fatal("original validator failed")
	}
	r.Method = "HEAD"
	r.Header.Del("If-None-Match")
	w = httptest.NewRecorder()
	g.ServeHTTP(w, r)
	if w.Code != 200 || w.Body.Len() != 0 {
		t.Fatal("original HEAD failed")
	}
	w = httptest.NewRecorder()
	g.ServeHTTP(w, httptest.NewRequest("GET", "/redirect.png", nil))
	if w.Code != 502 || w.Header().Get("Location") != "" {
		t.Fatal("origin redirect escaped default directory")
	}
	cfg.AllowPrivateSources = false
	g = newTestGateway(t, cfg)
	w = httptest.NewRecorder()
	g.ServeHTTP(w, httptest.NewRequest("GET", "/a.png", nil))
	if w.Code != 502 || processorCalls != 0 {
		t.Fatal("private original permitted or processor invoked")
	}
}
