package gateway

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nekoimi/imagor-style/internal/config"
)

func TestImagorModesPreserveProcessingPath(t *testing.T) {
	const source = "https://assets.example/media/%E7%8C%AB%20a%23%25.jpg?token=a%2Bb%2Fc%3D"
	for _, base := range []string{"http://imagor:8000", "http://imagor:8000/proxy%20base/images/"} {
		t.Run(base, func(t *testing.T) {
			cfg := testConfig(base)
			signed := newTestGateway(t, cfg)
			cfg.ImagorUnsafe = true
			unsafe := newTestGateway(t, cfg)
			style := config.GatewayStyle{Width: 64, Format: "png", Filters: []config.ImageFilter{
				{Name: "attachment", Args: []string{"猫 a%.png"}},
				{Name: "watermark", Args: []string{"https://remote.example/images/a.png?x=a%2Bb", "0", "0"}},
				{Name: "image", Args: []string{"https://remote.example/images/b.png"}, ImageParameters: &config.GatewayStyle{Width: 16}},
			}}
			relay := signed.sourceLinkVersion("thumbnail", source, false, "v2")
			if relay != unsafe.sourceLinkVersion("thumbnail", source, false, "v2") {
				t.Fatal("processor mode changed the signed source link")
			}
			path := signed.processingPath(style, relay)
			mac := hmac.New(sha256.New, []byte(cfg.ImagorSecret))
			_, _ = mac.Write([]byte(path))
			for _, tt := range []struct {
				name, prefix string
				gateway      *Gateway
			}{
				{"signed", base64.URLEncoding.EncodeToString(mac.Sum(nil)), signed},
				{"unsafe", "unsafe", unsafe},
			} {
				t.Run(tt.name, func(t *testing.T) {
					target := tt.gateway.target(style, relay)
					want := strings.TrimSuffix(signed.imagor.EscapedPath(), "/") + "/" + tt.prefix + "/" + path
					if target.EscapedPath() != want {
						t.Fatalf("escaped processing path changed: %s, want %s", target.EscapedPath(), want)
					}
					r := httptest.NewRequest(http.MethodGet, target.String(), nil)
					if r.URL.EscapedPath() != want || r.URL.RawQuery != "" {
						t.Fatal("request round trip changed path encoding")
					}
				})
			}
			for _, filter := range []string{"watermark", "image"} {
				start := strings.SplitN(path, filter+"(", 2)[1]
				arg := strings.SplitN(strings.SplitN(start, ")", 2)[0], ",", 2)[0]
				var raw string
				if filter == "watermark" {
					decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(arg, "b64:"))
					if err != nil {
						t.Fatal(err)
					}
					raw = string(decoded)
				} else {
					nested, err := url.QueryUnescape(arg)
					if err != nil {
						t.Fatal(err)
					}
					if !strings.HasPrefix(nested, "fit-in/16x0/filters:quality(80)/b64:") {
						t.Fatalf("nested image gained a request prefix: %s", nested)
					}
					decoded, err := base64.RawURLEncoding.DecodeString(strings.SplitN(nested, "/b64:", 2)[1])
					if err != nil {
						t.Fatal(err)
					}
					raw = string(decoded)
				}
				u, err := url.Parse(raw)
				if err != nil || !strings.HasPrefix(u.Path, "/_source/") {
					t.Fatalf("%s no longer uses signed relay: %s", filter, raw)
				}
				parts := strings.Split(strings.TrimPrefix(u.Path, "/_source/"), "/")
				if len(parts) != 2 || parts[0] != base64.RawURLEncoding.EncodeToString(unsafe.sourceMAC(parts[1])) {
					t.Fatalf("%s relay signature invalid", filter)
				}
			}
		})
	}
}

func TestImagorModesKeepSourceAuthenticationAndPolicy(t *testing.T) {
	for _, unsafe := range []bool{false, true} {
		t.Run(fmt.Sprintf("unsafe=%v", unsafe), func(t *testing.T) {
			var originCalls atomic.Int32
			origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				originCalls.Add(1)
				w.Header().Set("Content-Type", "image/png")
				_, _ = w.Write([]byte("original"))
			}))
			defer origin.Close()
			cfg := testConfig("http://imagor:8000")
			cfg.ImagorUnsafe, cfg.AllowPrivateSources = unsafe, true
			cfg.FetchAllowedSources = []string{origin.URL + "/media/"}
			g := newTestGateway(t, cfg)
			defer g.CloseIdleConnections()
			link, _ := url.Parse(g.sourceLink("thumbnail", origin.URL+"/media/a.png", true))
			parts := strings.Split(strings.TrimPrefix(link.Path, "/_source/"), "/")
			data, _ := base64.RawURLEncoding.DecodeString(parts[1])
			var token sourceToken
			if err := json.Unmarshal(data, &token); err != nil {
				t.Fatal(err)
			}
			token.URL = origin.URL + "/media/tampered.png"
			data, _ = json.Marshal(token)
			wrong := hmac.New(sha256.New, []byte("processor-secret-is-not-app-secret"))
			_, _ = wrong.Write([]byte("imagor-style/source/v1/" + parts[1]))
			for _, tt := range []struct {
				name, path string
				want       int
			}{
				{"valid", link.Path, http.StatusOK},
				{"wrong key", "/_source/" + base64.RawURLEncoding.EncodeToString(wrong.Sum(nil)) + "/" + parts[1], http.StatusForbidden},
				{"tampered payload", "/_source/" + parts[0] + "/" + base64.RawURLEncoding.EncodeToString(data), http.StatusForbidden},
				{"missing signature", "/_source//" + parts[1], http.StatusForbidden},
				{"forged signature", "/_source/invalid/" + parts[1], http.StatusForbidden},
			} {
				t.Run(tt.name, func(t *testing.T) {
					w := httptest.NewRecorder()
					g.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tt.path, nil))
					if w.Code != tt.want {
						t.Fatalf("status = %d, want %d", w.Code, tt.want)
					}
				})
			}
			if originCalls.Load() != 1 {
				t.Fatal("unauthenticated request reached source")
			}
			g.allowed = nil
			w := httptest.NewRecorder()
			g.ServeHTTP(w, httptest.NewRequest(http.MethodGet, link.Path, nil))
			if w.Code != http.StatusForbidden || originCalls.Load() != 1 {
				t.Fatal("valid signature bypassed revoked source allowlist")
			}
		})
	}
}
