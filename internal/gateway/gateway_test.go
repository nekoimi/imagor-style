package gateway

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nekoimi/imagor-style/internal/config"
)

func testConfig(imagor string) config.GatewayConfig {
	return config.GatewayConfig{
		Enabled: true, ImagorURL: imagor, ImagorSecret: "test-secret",
		SourceBaseURL: "http://gateway:8080", RequestTimeout: time.Second,
		FetchAllowedSources: []string{"https://remote.example/images/"},
		Styles: map[string]map[string]config.GatewaySnapshot{"thumbnail": {
			"v1": {SourceURL: "https://assets.example/media/", GatewayStyle: config.GatewayStyle{Width: 300, Quality: 80}},
			"v2": {SourceURL: "https://assets.example/media/", GatewayStyle: config.GatewayStyle{Width: 400, Height: 400, Fit: "cover", Position: "top", Format: "webp", Quality: 85}},
		}},
	}
}

func newTestGateway(t *testing.T, cfg config.GatewayConfig) *Gateway {
	t.Helper()
	g, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestGatewayVersionsEscapingAndImageResponse(t *testing.T) {
	for _, tt := range []struct{ revision, transform string }{
		{"v1", "fit-in/300x0/filters:quality(80)"},
		{"v2", "400x400/top/filters:quality(85):format(webp)"},
	} {
		t.Run(tt.revision, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				parts := strings.SplitN(strings.TrimPrefix(r.URL.EscapedPath(), "/"), "/", 2)
				mac := hmac.New(sha256.New, []byte("test-secret"))
				_, _ = mac.Write([]byte(parts[1]))
				if parts[0] != base64.URLEncoding.EncodeToString(mac.Sum(nil)) {
					t.Error("invalid imagor HMAC-SHA256 signature")
				}
				if !strings.HasPrefix(parts[1], tt.transform+"/b64:") {
					t.Errorf("wrong transform: %s", parts[1])
				}
				raw, err := base64.RawURLEncoding.DecodeString(strings.Split(parts[1], "/b64:")[1])
				if err != nil {
					t.Error(err)
				}
				u, err := url.Parse(string(raw))
				if err != nil {
					t.Error(err)
				}
				payload, _ := base64.RawURLEncoding.DecodeString(strings.Split(u.Path, "/")[3])
				if !strings.Contains(string(payload), `https://assets.example/media/products/%E7%8C%AB%20a%23%25.jpg`) {
					t.Errorf("source URL changed: %s", payload)
				}
				if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("X-Forwarded-Host") != "" {
					t.Error("caller credentials leaked")
				}
				if r.Header.Get("Accept") != "image/webp" {
					t.Error("Accept not forwarded")
				}
				w.Header().Set("Content-Type", "image/webp")
				w.Header().Set("Cache-Control", "public, max-age=60")
				w.Header().Set("ETag", `"image-v1"`)
				w.Header().Set("Vary", "Accept")
				w.Header().Set("Set-Cookie", "internal-secret=1")
				_, _ = w.Write([]byte("image bytes"))
			}))
			defer upstream.Close()
			cfg := testConfig(upstream.URL)
			revisions := cfg.Styles["thumbnail"]
			for name := range revisions {
				if name != tt.revision {
					delete(revisions, name)
				}
			}
			g := newTestGateway(t, cfg)
			req := httptest.NewRequest("GET", "/products/%E7%8C%AB%20a%23%25.jpg?style=thumbnail", nil)
			req.Header.Set("Accept", "image/webp")
			req.Header.Set("Authorization", "Bearer private")
			req.Header.Set("Cookie", "session=private")
			req.Header.Set("X-Forwarded-Host", "untrusted.example")
			w := httptest.NewRecorder()
			g.ServeHTTP(w, req)
			if w.Code != 200 || w.Body.String() != "image bytes" || w.Header().Get("Set-Cookie") != "" ||
				w.Header().Get("ETag") == `"image-v1"` || w.Header().Get("Cache-Control") != "public, no-cache, must-revalidate" || w.Header().Get("Vary") != "Accept" {
				t.Fatalf("unexpected response: %d %v %s", w.Code, w.Header(), w.Body.String())
			}
		})
	}
}

func TestGatewayRejectsAmbiguousAndUnconfiguredRequests(t *testing.T) {
	var calls atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls.Add(1) }))
	defer upstream.Close()
	g := newTestGateway(t, testConfig(upstream.URL))
	for _, tt := range []struct {
		path   string
		status int
	}{
		{"/unknown/thumbnail/a.jpg", 404},
		{"/v1/a.jpg?style=missing", 404},
		{"/?style=thumbnail", 400},
		{"/../secret?style=thumbnail", 400},
		{"/%252e%252e/secret?style=thumbnail", 400},
		{"/%2f%2fsecret?style=thumbnail", 400},
		{"/a%5cb.jpg?style=thumbnail", 400},
		{"/a.jpg?style=thumbnail&w=9999", 400},
		{"/fetch/thumbnail", 400},
		{"/fetch/thumbnail?url=https://evil.example/a.jpg", 403},
		{"/fetch/thumbnail?url=https://remote.example.evil/images/a.jpg", 403},
		{"/fetch/thumbnail?url=https://remote.example/images-other/a.jpg", 403},
		{"/fetch/thumbnail?url=https://remote.example/images/%252e%252e/a.jpg", 400},
		{"/fetch/thumbnail?url=https://remote.example/images/a.jpg&url=https://evil.example/a.jpg", 400},
		{"/fetch/thumbnail?url=https://remote.example/images/a.jpg&width=1", 400},
		{"/_source/invalid/payload", 403},
	} {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest("GET", tt.path, nil))
		if w.Code != tt.status {
			t.Errorf("%s: got %d, want %d", tt.path, w.Code, tt.status)
		}
	}
	w := httptest.NewRecorder()
	g.ServeHTTP(w, httptest.NewRequest("POST", "/a.jpg?style=thumbnail", nil))
	if w.Code != 405 || calls.Load() != 0 {
		t.Fatal("invalid requests reached imagor")
	}
}

func TestFetchQueryPreservedAndPrivateCache(t *testing.T) {
	const original = "https://remote.example/images/a.jpg?signature=a%2Bb%2Fc%3D&key=x+y&expires=123"
	var gotSource string
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.SplitN(r.URL.Path, "/b64:", 2)[1]
		raw, _ := base64.RawURLEncoding.DecodeString(path)
		gotSource = string(raw)
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=31536000")
		_, _ = w.Write([]byte("png"))
	}))
	defer origin.Close()
	g := newTestGateway(t, testConfig(origin.URL))
	w := httptest.NewRecorder()
	g.ServeHTTP(w, httptest.NewRequest("GET", "/fetch/thumbnail?"+url.Values{"url": {original}}.Encode(), nil))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	u, _ := url.Parse(gotSource)
	raw, _ := base64.RawURLEncoding.DecodeString(strings.Split(u.Path, "/")[3])
	if !strings.Contains(string(raw), strings.ReplaceAll(original, "&", `\u0026`)) {
		t.Fatalf("signed source query changed: %s", raw)
	}
	cfg := testConfig(origin.URL)
	cfg.FetchAllowedSources = nil
	w = httptest.NewRecorder()
	newTestGateway(t, cfg).ServeHTTP(w, httptest.NewRequest("GET", "/fetch/thumbnail?url="+url.QueryEscape(original), nil))
	if w.Code != 403 {
		t.Fatal("fetch enabled without an allowlist")
	}
}

func TestProxyConditionalRequestsErrorsAndTimeout(t *testing.T) {
	for _, tt := range []struct {
		name           string
		upstream, want int
		method         string
	}{
		{"head", 200, 200, "HEAD"}, {"not modified", 304, 304, "GET"},
		{"missing", 404, 404, "GET"}, {"redirect", 302, 502, "GET"},
		{"processor error", 500, 500, "GET"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != tt.method || r.Header.Get("If-None-Match") != `"cached"` {
					t.Error("conditional/method not forwarded")
				}
				w.Header().Set("Content-Type", "image/png")
				w.Header().Set("Location", "http://internal.invalid/private")
				w.WriteHeader(tt.upstream)
				if tt.method != "HEAD" {
					_, _ = w.Write([]byte("private origin details"))
				}
			}))
			defer server.Close()
			w := httptest.NewRecorder()
			req := httptest.NewRequest(tt.method, "/a.jpg?style=thumbnail", nil)
			cfg := testConfig(server.URL)
			g := newTestGateway(t, cfg)
			target := g.target(g.styles["thumbnail"].revisions["v2"].GatewayStyle, g.sourceLinkVersion("thumbnail", "https://assets.example/media/a.jpg", false, "v2"))
			req.Header.Set("If-None-Match", scopedETag(target, `"cached"`))
			g.ServeHTTP(w, req)
			if w.Code != tt.want || w.Header().Get("Location") != "" {
				t.Fatalf("unexpected response %d %v", w.Code, w.Header())
			}
			if tt.want >= 400 && strings.Contains(w.Body.String(), "private origin") {
				t.Fatal("processor error details leaked")
			}
		})
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer server.Close()
	cfg := testConfig(server.URL)
	cfg.RequestTimeout = 20 * time.Millisecond
	w := httptest.NewRecorder()
	newTestGateway(t, cfg).ServeHTTP(w, httptest.NewRequest("GET", "/a.jpg?style=thumbnail", nil))
	if w.Code != 504 {
		t.Fatalf("timeout: got %d", w.Code)
	}
}

func TestSourceRelayRedirectPolicyAndEndToEnd(t *testing.T) {
	var sourceCalls atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sourceCalls.Add(1)
		switch r.URL.Path {
		case "/media/redirect.jpg":
			http.Redirect(w, r, "/outside/secret.jpg", 302)
		case "/media/allowed.jpg":
			http.Redirect(w, r, "/media/final.jpg", 302)
		default:
			if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
				t.Error("credentials leaked to source")
			}
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte("original png"))
		}
	}))
	defer origin.Close()
	cfg := testConfig("http://imagor:8000")
	for revision, snapshot := range cfg.Styles["thumbnail"] {
		snapshot.SourceURL = origin.URL + "/media/"
		cfg.Styles["thumbnail"][revision] = snapshot
	}
	cfg.FetchAllowedSources = []string{origin.URL + "/media/"}
	cfg.AllowPrivateSources = true // Local test origin only.
	g := newTestGateway(t, cfg)
	relay := httptest.NewServer(g)
	defer relay.Close()
	g.sourceBase, _ = url.Parse(relay.URL)
	for _, tt := range []struct {
		path string
		want int
	}{
		{"redirect.jpg", 502}, {"allowed.jpg", 200}, {"final.jpg", 200},
	} {
		link := g.sourceLink("thumbnail", origin.URL+"/media/"+tt.path, false)
		response, err := http.Get(link)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, response.Body)
		_ = response.Body.Close()
		if response.StatusCode != tt.want {
			t.Errorf("%s: %d", tt.path, response.StatusCode)
		}
	}
	if sourceCalls.Load() != 4 {
		t.Errorf("disallowed redirect reached origin: %d calls", sourceCalls.Load())
	}
	processor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := base64.RawURLEncoding.DecodeString(strings.SplitN(r.URL.Path, "/b64:", 2)[1])
		response, err := http.Get(string(raw))
		if err != nil {
			t.Error(err)
			w.WriteHeader(502)
			return
		}
		defer response.Body.Close()
		w.Header().Set("Content-Type", response.Header.Get("Content-Type"))
		_, _ = io.Copy(w, response.Body)
	}))
	defer processor.Close()
	g.imagor, _ = url.Parse(processor.URL)
	response, err := http.Get(relay.URL + "/final.jpg?style=thumbnail")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	if response.StatusCode != 200 || string(data) != "original png" {
		t.Fatalf("full relay chain: %d %s", response.StatusCode, data)
	}
}

func TestSourcePrivateNetworksBlocked(t *testing.T) {
	for _, raw := range []string{"127.0.0.1", "10.0.0.1", "192.168.1.1", "169.254.169.254", "0.0.0.0", "100.64.0.1", "::1", "::ffff:127.0.0.1", "fc00::1", "64:ff9b::7f00:1", "2002:7f00:1::"} {
		if publicIP(netip.MustParseAddr(raw)) {
			t.Errorf("private/reserved network allowed: %s", raw)
		}
	}
	if !publicIP(netip.MustParseAddr("8.8.8.8")) || !publicIP(netip.MustParseAddr("2606:4700:4700::1111")) {
		t.Fatal("public address rejected")
	}
	var reached atomic.Bool
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { reached.Store(true) }))
	defer origin.Close()
	cfg := testConfig("http://imagor:8000")
	for revision, snapshot := range cfg.Styles["thumbnail"] {
		snapshot.SourceURL = origin.URL + "/"
		cfg.Styles["thumbnail"][revision] = snapshot
	}
	g := newTestGateway(t, cfg)
	link, _ := url.Parse(g.sourceLink("thumbnail", origin.URL+"/a.jpg", false))
	w := httptest.NewRecorder()
	g.ServeHTTP(w, httptest.NewRequest("GET", link.RequestURI(), nil))
	if w.Code != 502 || reached.Load() {
		t.Fatal("loopback origin connection was not blocked")
	}
}

func TestStyleSnapshotsAreCopied(t *testing.T) {
	cfg := testConfig("http://imagor:8000")
	g := newTestGateway(t, cfg)
	cfg.Styles["thumbnail"]["v1"] = config.GatewaySnapshot{GatewayStyle: config.GatewayStyle{Width: 999}}
	if g.styles["thumbnail"].revisions["v1"].Width != 300 {
		t.Fatal("published style snapshot changed with caller configuration")
	}
}

func TestSourceRelayContentLimitsAndHead(t *testing.T) {
	for _, tt := range []struct {
		name, method string
		length       int64
		contentType  string
		want         int
	}{
		{"head", "HEAD", 12, "image/png", 200},
		{"too large", "GET", 33 << 20, "image/png", 413},
		{"markup", "GET", 12, "text/html", 415},
	} {
		t.Run(tt.name, func(t *testing.T) {
			origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != tt.method {
					t.Error("source method changed")
				}
				w.Header().Set("Content-Type", tt.contentType)
				w.Header().Set("Content-Length", fmt.Sprint(tt.length))
				w.WriteHeader(200)
			}))
			defer origin.Close()
			cfg := testConfig("http://imagor:8000")
			cfg.AllowPrivateSources = true
			for revision, snapshot := range cfg.Styles["thumbnail"] {
				snapshot.SourceURL = origin.URL + "/"
				cfg.Styles["thumbnail"][revision] = snapshot
			}
			g := newTestGateway(t, cfg)
			link, _ := url.Parse(g.sourceLink("thumbnail", origin.URL+"/image.png", false))
			w := httptest.NewRecorder()
			g.ServeHTTP(w, httptest.NewRequest(tt.method, link.RequestURI(), nil))
			if w.Code != tt.want {
				t.Errorf("got %d, want %d", w.Code, tt.want)
			}
			if tt.method == "HEAD" && w.Body.Len() != 0 {
				t.Fatal("HEAD returned body")
			}
		})
	}
}
