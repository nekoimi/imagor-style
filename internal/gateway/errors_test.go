package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestImageErrorExplanationsAndNegotiation(t *testing.T) {
	g := newTestGateway(t, testConfig("http://imagor:8000"))
	for _, tc := range []struct {
		path, code, title string
		status            int
	}{
		{"/?style=thumbnail", "invalid_image_path", "图片路径不正确", 400},
		{"/uploads/?style=thumbnail", "invalid_image_path", "图片路径不正确", 400},
		{"/a.jpg?style=missing", "style_unavailable", "样式尚未生效", 404},
		{"/a.jpg?style=thumbnail&w=30", "invalid_style_parameter", "样式参数不正确", 400},
		{"/a.jpg", "default_source_missing", "请指定图片样式", 404},
		{"/fetch/thumbnail?url=/a.jpg", "invalid_source_url", "原图地址不正确", 400},
		{"/fetch/thumbnail?url=https://untrusted.example/a.jpg?secret=do-not-echo", "source_not_allowed", "图片来源未被允许", 403},
	} {
		for _, accept := range []string{"text/html,application/xhtml+xml", "application/json", "image/*", "text/html;q=0,application/json"} {
			t.Run(tc.code+accept, func(t *testing.T) {
				r := httptest.NewRequest("GET", tc.path, nil)
				r.Header.Set("Accept", accept)
				w := httptest.NewRecorder()
				g.ServeHTTP(w, r)
				if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.title) || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Vary") != "Accept" {
					t.Fatalf("%d %s %s", w.Code, w.Header(), w.Body.String())
				}
				if strings.Contains(w.Body.String(), "do-not-echo") || strings.Contains(w.Body.String(), "untrusted.example") {
					t.Fatal("error response exposed caller URL")
				}
				if strings.Contains(w.Body.String(), "/console") || strings.Contains(w.Body.String(), "控制台") {
					t.Fatal("public image error disclosed the management console")
				}
				if strings.Contains(w.Body.String(), "/uploads/a.jpg") || strings.Contains(w.Body.String(), "/fetch/avatar") || strings.Contains(w.Body.String(), `class="examples"`) {
					t.Fatal("error response still contains usage examples")
				}
				if strings.HasPrefix(accept, "text/html,") {
					if !strings.Contains(w.Body.String(), "<!doctype html>") || w.Header().Get("Content-Security-Policy") == "" {
						t.Fatal("missing error page or protection")
					}
				} else if strings.Contains(accept, "application/json") {
					var result struct{ Code, Error string }
					if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Code != tc.code || result.Error == "" {
						t.Fatal("invalid structured error", err)
					}
				} else if !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
					t.Fatal("image request unexpectedly returned HTML")
				}
			})
		}
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest("HEAD", "/uploads/?style=thumbnail", nil)
	r.Header.Set("Accept", "text/html")
	g.ServeHTTP(w, r)
	if w.Code != 400 || w.Body.Len() != 0 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
		t.Fatal("HEAD must preserve headers/status without a response body")
	}
}

func TestUpstreamErrorsUsePublicNegotiationAndDiscardPrivateBody(t *testing.T) {
	for _, status := range []int{404, 500, 504} {
		processor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Content-Disposition", "attachment; filename=private.txt")
			w.Header().Set("ETag", "private-tag")
			w.WriteHeader(status)
			_, _ = w.Write([]byte("<script>secret internal upstream token</script>"))
		}))
		for _, accept := range []string{"text/html", "application/json", "image/*"} {
			g := newTestGateway(t, testConfig(processor.URL))
			r := httptest.NewRequest("GET", "/a.jpg?style=thumbnail", nil)
			r.Header.Set("Accept", accept)
			w := httptest.NewRecorder()
			g.ServeHTTP(w, r)
			if w.Code != status || strings.Contains(w.Body.String(), "secret internal") || w.Header().Get("ETag") != "" || w.Header().Get("Content-Disposition") != "" || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("unsafe upstream response: %d %v %s", w.Code, w.Header(), w.Body.String())
			}
			if accept == "application/json" && !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") || accept == "text/html" && !strings.HasPrefix(w.Header().Get("Content-Type"), "text/html") {
				t.Fatal("lost the public request Accept header")
			}
		}
		processor.Close()
	}
}
