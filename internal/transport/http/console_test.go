package httptransport

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestConsoleSubpathAssetsAndGatewayIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	directory := t.TempDir()
	if err := os.Mkdir(filepath.Join(directory, "assets"), 0700); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"index.html": "<html>console</html>", "assets/index-abcd.js": "console.log('app')"} {
		if err := os.WriteFile(filepath.Join(directory, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	router := gin.New()
	registerConsole(router, directory)
	router.GET("/v1/test", func(c *gin.Context) { c.String(200, "api") })
	router.NoRoute(func(c *gin.Context) { c.String(418, "image gateway") })
	for _, tc := range []struct {
		method, path string
		status       int
		body, cache  string
	}{
		{"GET", "/console", 308, "", ""},
		{"GET", "/console/", 200, "<html>console</html>", "no-cache"},
		{"GET", "/console/styles/avatar", 200, "<html>console</html>", "no-cache"},
		{"GET", "/console/settings", 200, "<html>console</html>", "no-cache"},
		{"GET", "/console/assets/index-abcd.js", 200, "console.log('app')", "public, max-age=31536000, immutable"},
		{"HEAD", "/console/assets/index-abcd.js", 200, "", "public, max-age=31536000, immutable"},
		{"GET", "/console/assets/missing.js", 404, "", "no-store"},
		{"GET", "/console/assets/", 404, "", "no-store"},
		{"GET", "/console/../go.mod", 404, "", "no-store"},
		{"GET", "/console/%2e%2e/go.mod", 404, "", "no-store"},
		{"GET", "/console/a%5c..%5cgo.mod", 404, "", "no-store"},
		{"GET", "/console-other/a.jpg?style=avatar", 418, "image gateway", ""},
		{"GET", "/uploads/a.jpg?style=avatar", 418, "image gateway", ""},
		{"GET", "/fetch/avatar?url=https://example.com/a.jpg", 418, "image gateway", ""},
		{"GET", "/v1/test", 200, "api", ""},
	} {
		t.Run(tc.method+tc.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
			if w.Code != tc.status || w.Header().Get("Cache-Control") != tc.cache || tc.status != 308 && w.Body.String() != tc.body {
				t.Fatalf("got %d %q %q", w.Code, w.Header().Get("Cache-Control"), w.Body.String())
			}
			if tc.status == 308 && w.Header().Get("Location") != "/console/" {
				t.Fatalf("unexpected redirect: %s", w.Header().Get("Location"))
			}
		})
	}
}

func TestConsoleUnavailableDoesNotFallbackToGateway(t *testing.T) {
	router := gin.New()
	registerConsole(router, t.TempDir())
	router.NoRoute(func(c *gin.Context) { c.String(418, "image gateway") })
	for _, path := range []string{"/console/", "/console/styles/new"} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 503 || !strings.Contains(w.Body.String(), "console files unavailable") {
			t.Fatalf("missing console build: %d %s", w.Code, w.Body.String())
		}
	}
}
