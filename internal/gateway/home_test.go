package gateway

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProjectHomeAndImageErrorsAreSeparate(t *testing.T) {
	g := newTestGateway(t, testConfig("http://imagor:8000"))
	for _, method := range []string{"GET", "HEAD"} {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest(method, "/", nil))
		if w.Code != 200 || w.Header().Get("Content-Type") != "text/html; charset=utf-8" || w.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("home: %d %v", w.Code, w.Header())
		}
		if method == "HEAD" {
			if w.Body.Len() != 0 {
				t.Fatal("HEAD returned body")
			}
			continue
		}
		for _, content := range []string{"imagor-style", "基于 imagor", "使用", "/uploads/a.jpg?style=avatar", "/fetch/avatar?", "URLSearchParams"} {
			if !strings.Contains(w.Body.String(), content) {
				t.Fatalf("missing home content: %s", content)
			}
		}
		for _, hidden := range []string{"/console", "控制台", "HTTP 400", "错误标识", "这里是图片代理入口"} {
			if strings.Contains(w.Body.String(), hidden) {
				t.Fatalf("unexpected home content: %s", hidden)
			}
		}
	}
	for _, path := range []string{"/?style=avatar", "/?", "/uploads/?style=avatar"} {
		w := httptest.NewRecorder()
		g.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 400 {
			t.Fatalf("invalid image route %s returned %d", path, w.Code)
		}
	}
}
