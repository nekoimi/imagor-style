package management

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/nekoimi/imagor-style/internal/config"
)

func TestPublicAndPreviewUseConfiguredImagorMode(t *testing.T) {
	for _, unsafe := range []bool{false, true} {
		t.Run(fmt.Sprintf("unsafe=%v", unsafe), func(t *testing.T) {
			var calls int
			processor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				parts := strings.SplitN(strings.TrimPrefix(r.URL.EscapedPath(), "/processor/"), "/", 2)
				if len(parts) != 2 {
					t.Error("processor base path lost")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				prefix := "unsafe"
				if !unsafe {
					mac := hmac.New(sha256.New, []byte("test-secret"))
					_, _ = mac.Write([]byte(parts[1]))
					prefix = base64.URLEncoding.EncodeToString(mac.Sum(nil))
				}
				if parts[0] != prefix {
					t.Errorf("processor prefix = %q, want %q", parts[0], prefix)
				}
				raw, err := base64.RawURLEncoding.DecodeString(strings.SplitN(parts[1], "/b64:", 2)[1])
				if err != nil {
					t.Error(err)
				}
				link, err := url.Parse(string(raw))
				if err != nil {
					t.Error(err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				sourceParts := strings.Split(strings.TrimPrefix(link.Path, "/_source/"), "/")
				if len(sourceParts) != 2 {
					t.Error("missing source signature")
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				mac := hmac.New(sha256.New, []byte("test-secret"))
				_, _ = mac.Write([]byte("imagor-style/source/v1/" + sourceParts[1]))
				if sourceParts[0] != base64.RawURLEncoding.EncodeToString(mac.Sum(nil)) {
					t.Error("processor mode changed source authentication")
				}
				w.Header().Set("Content-Type", "image/png")
				_, _ = w.Write([]byte("image"))
			}))
			defer processor.Close()
			store, router := testManagement(t, processor.URL+"/processor")
			store.Base.ImagorUnsafe = unsafe
			token := setupAdmin(t, store, router)
			doJSON(t, router, "POST", "/v1/management/sources", token, map[string]any{"revision": 1, "name": "assets", "source_url": "https://images.example/media/", "enabled": true}, 200)
			doJSON(t, router, "PUT", "/v1/management/settings", token, map[string]any{"revision": 2, "default_source": "assets", "fetch_allowed_sources": []string{"https://images.example/media/"}}, 200)
			doJSON(t, router, "POST", "/v1/management/styles", token, map[string]any{"revision": 3, "name": "avatar", "parameters": config.GatewayStyle{Width: 64}}, 200)
			doJSON(t, router, "POST", "/v1/management/styles/avatar/publish", token, map[string]any{"revision": 4}, 200)
			for _, version := range []string{"draft", "v1"} {
				for _, source := range []map[string]string{
					{"image_path": "folder/猫 a#%.png"},
					{"source_url": "https://images.example/media/a.png?token=a%2Bb"},
				} {
					source["style"], source["version"] = "avatar", version
					doJSON(t, router, "POST", "/v1/management/preview", token, source, 200)
				}
			}
			doJSON(t, router, "POST", "/v1/management/preview", "", map[string]string{"style": "avatar", "image_path": "a.png"}, 401)
			for _, path := range []string{
				"/folder/%E7%8C%AB%20a%23%25.png?style=avatar",
				"/fetch/avatar?url=" + url.QueryEscape("https://images.example/media/a.png?token=a%2Bb"),
			} {
				w := httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
				if w.Code != http.StatusOK || w.Body.String() != "image" {
					t.Fatalf("public request: %d %s", w.Code, w.Body.String())
				}
			}
			doJSON(t, router, "POST", "/v1/management/preview", token, map[string]string{"style": "avatar", "source_url": "https://evil.example/a.png"}, 403)
			if calls != 6 {
				t.Fatalf("processor calls = %d, want 6", calls)
			}
		})
	}
}

func TestPreviewAcceptsOptionalLeadingSlashUnderSourceDirectory(t *testing.T) {
	var targets []string
	processor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targets = append(targets, r.URL.Path)
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("image"))
	}))
	defer processor.Close()
	store, router := testManagement(t, processor.URL)
	token := setupAdmin(t, store, router)
	doJSON(t, router, "POST", "/v1/management/sources", token, map[string]any{"revision": 1, "name": "assets", "source_url": "https://images.example/media/", "enabled": true}, 200)
	doJSON(t, router, "PUT", "/v1/management/settings", token, map[string]any{"revision": 2, "default_source": "assets"}, 200)
	doJSON(t, router, "POST", "/v1/management/styles", token, map[string]any{"revision": 3, "name": "avatar", "parameters": config.GatewayStyle{Width: 64}}, 200)
	preview := func(body map[string]string, status int, message string) {
		t.Helper()
		body["style"] = "avatar"
		data, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", "/v1/management/preview", bytes.NewReader(data))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != status || (message != "" && !strings.Contains(w.Body.String(), message)) {
			t.Fatalf("preview %v: %d %s", body, w.Code, w.Body.String())
		}
	}
	for _, path := range []string{"folder/猫 a#%.png", "/folder/猫 a#%.png"} {
		preview(map[string]string{"image_path": path}, 200, "")
	}
	if len(targets) != 2 || targets[0] != targets[1] {
		t.Fatal("leading slash changed the image target")
	}
	encoded := strings.Split(targets[0], "/b64:")[1]
	raw, _ := base64.RawURLEncoding.DecodeString(encoded)
	link, _ := url.Parse(string(raw))
	payload, _ := base64.RawURLEncoding.DecodeString(strings.Split(link.Path, "/")[3])
	var source struct {
		URL string `json:"u"`
	}
	if err := json.Unmarshal(payload, &source); err != nil {
		t.Fatal(err)
	}
	if source.URL != "https://images.example/media/folder/%E7%8C%AB%20a%23%25.png" {
		t.Fatalf("source directory or filename changed: %s", source.URL)
	}
	preview(map[string]string{}, 422, "请填写图片路径或完整原图 URL")
	preview(map[string]string{"image_path": "a.png", "source_url": "https://images.example/a.png"}, 422, "不能同时填写")
	preview(map[string]string{"image_path": "/"}, 422, "具体的图片文件路径")
	preview(map[string]string{"image_path": "   "}, 422, "具体的图片文件路径")
	preview(map[string]string{"image_path": "https://images.example/a.png"}, 422, "请选择")
	preview(map[string]string{"image_path": "//images.example/a.png"}, 422, "请选择")
	preview(map[string]string{"image_path": "/../outside.png"}, 400, "")
	preview(map[string]string{"source_url": "/a.png"}, 400, "")
	if len(targets) != 2 {
		t.Fatal("invalid preview request reached processor")
	}
}
