package gateway

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/nekoimi/imagor-style/internal/config"
)

func TestProcessingCompilerGeometryAndOrderedFilters(t *testing.T) {
	g := newTestGateway(t, testConfig("http://imagor:8000"))
	style := config.GatewayStyle{Width: 400, Height: 300, Fit: "adaptive-full-fit-in", HFlip: true, VFlip: true, HAlign: "left", VAlign: "bottom", Trim: true, TrimBy: "bottom-right", TrimTolerance: 20, Crop: &config.CropRegion{Left: 0.1, Top: 0.2, Right: 0.9, Bottom: 0.8}, Padding: &config.ImagePadding{Left: 10, Top: 20, Right: 30, Bottom: 40}, Format: "jxl", Quality: 90, Filters: []config.ImageFilter{{Name: "fill", Args: []string{"auto"}}, {Name: "rotate", Args: []string{"45"}}, {Name: "text", Args: []string{"中文 (a,b): % + /\n第二行", "right-20", "bottom", "sans-bold-24", "white"}}, {Name: "strip_exif"}}}
	if err := style.Validate(); err != nil {
		t.Fatal(err)
	}
	target := g.target(style, g.sourceLinkVersion("thumbnail", "https://assets.example/media/a.jpg", false, "v2"))
	path := target.EscapedPath()
	if !strings.Contains(path, "trim:bottom-right:20/0.1x0.2:0.9x0.8/adaptive-full-fit-in/-400x-300/10x20:30x40/left/bottom/filters:quality(90):format(jxl):fill(auto):rotate(45):text(b64:") || !strings.Contains(path, "):strip_exif()/b64:") {
		t.Fatalf("unexpected compiled path: %s", path)
	}
	// Ensure percent-escaped arguments roundtrip through net/url rather than
	// becoming double-escaped or changing the bytes that imagor verifies.
	style.Filters = []config.ImageFilter{{Name: "attachment", Args: []string{"中文 name (1).jpg"}}}
	target = g.target(style, "https://assets.example/a.jpg")
	r := httptest.NewRequest("GET", target.String(), nil)
	if r.URL.EscapedPath() != target.EscapedPath() {
		t.Fatal("escaped transformation path did not roundtrip")
	}
}

func TestOverlaySourcesUseRelayAndRevocation(t *testing.T) {
	cfg := testConfig("http://imagor:8000")
	g := newTestGateway(t, cfg)
	style := config.GatewayStyle{Width: 200, Height: 200, Filters: []config.ImageFilter{{Name: "watermark", Args: []string{"https://remote.example/images/logo.png?token=a%2Bb", "right", "bottom", "20", "30", "30"}}, {Name: "image", Args: []string{"https://remote.example/images/overlay.png", "0", "0", "0", "multiply"}, ImageParameters: &config.GatewayStyle{Width: 40, Height: 40, Fit: "contain", Filters: []config.ImageFilter{{Name: "grayscale"}}}}}}
	if err := style.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := g.authorizeProcessing(style); err != nil {
		t.Fatal(err)
	}
	compiled := g.processingPath(style, g.sourceLinkVersion("thumbnail", "https://assets.example/media/a.png", false, "v2"))
	encoded := strings.SplitN(strings.SplitN(compiled, "watermark(b64:", 2)[1], ",", 2)[0]
	raw, _ := base64.RawURLEncoding.DecodeString(encoded)
	link, _ := url.Parse(string(raw))
	payload, _ := base64.RawURLEncoding.DecodeString(strings.Split(link.Path, "/")[3])
	var token sourceToken
	_ = json.Unmarshal(payload, &token)
	if !token.Fetch || token.Style != "thumbnail" || token.URL != "https://remote.example/images/logo.png?token=a%2Bb" {
		t.Fatalf("watermark bypassed relay: %+v", token)
	}
	nestedEscaped := strings.SplitN(strings.SplitN(compiled, "image(", 2)[1], ",", 2)[0]
	nested, _ := url.QueryUnescape(nestedEscaped)
	if !strings.Contains(nested, "fit-in/40x40/filters:quality(80):grayscale()/b64:") {
		t.Fatalf("nested image processing lost: %s", nested)
	}
	cfg.FetchAllowedSources = nil
	revoked := newTestGateway(t, cfg)
	if revoked.authorizeProcessing(style) == nil {
		t.Fatal("revoked watermark source permitted")
	}
	w := httptest.NewRecorder()
	revoked.ServeHTTP(w, httptest.NewRequest("GET", link.RequestURI(), nil))
	if w.Code != 403 {
		t.Fatal("signed overlay relay survived allowlist revocation")
	}
}

func TestMetadataParamsColorAndExpiry(t *testing.T) {
	calls := 0
	processor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if !strings.Contains(r.URL.Path, "/meta/") {
			t.Error("missing metadata prefix")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"width":100,"blurhash":"test"}`))
	}))
	defer processor.Close()
	cfg := testConfig(processor.URL)
	cfg.Styles["thumbnail"]["v2"] = config.GatewaySnapshot{SourceURL: "https://assets.example/media/", GatewayStyle: config.GatewayStyle{Width: 100, Output: "meta", Filters: []config.ImageFilter{{Name: "blurhash", Args: []string{"4", "3"}}}}}
	g := newTestGateway(t, cfg)
	w := httptest.NewRecorder()
	g.ServeHTTP(w, httptest.NewRequest("GET", "/a.jpg?style=thumbnail", nil))
	if w.Code != 200 || w.Header().Get("Cache-Control") != "private, no-store" || !strings.Contains(w.Body.String(), "blurhash") {
		t.Fatalf("meta response: %d %s", w.Code, w.Body.String())
	}
	snapshot := cfg.Styles["thumbnail"]["v2"]
	snapshot.Output = "params"
	snapshot.Filters = nil
	cfg.Styles["thumbnail"]["v2"] = snapshot
	g = newTestGateway(t, cfg)
	w = httptest.NewRecorder()
	g.ServeHTTP(w, httptest.NewRequest("GET", "/a.jpg?style=thumbnail", nil))
	if w.Code != 200 || calls != 1 || strings.Contains(w.Body.String(), "_source") || !strings.Contains(w.Body.String(), "parameters") {
		t.Fatal("params leaked signed URLs or called processor")
	}
	style := config.GatewayStyle{Width: 100, Height: 100, SourceColor: "none"}
	if !strings.HasSuffix(g.processingPath(style, "https://example.com/a.png"), "/color:none") {
		t.Fatal("color canvas not generated")
	}
	style.Filters = []config.ImageFilter{{Name: "expire", Args: []string{"1"}}}
	if g.authorizeProcessing(style) == nil {
		t.Fatal("expired style permitted")
	}
	response := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/html"}}, Request: httptest.NewRequest("GET", "http://imagor/a", nil)}
	response.Request = response.Request.WithContext(context.WithValue(response.Request.Context(), outputKey{}, "meta"))
	if filterResponse(response) == nil {
		t.Fatal("non-JSON metadata accepted")
	}
}
