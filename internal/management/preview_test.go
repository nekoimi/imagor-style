package management

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/nekoimi/imagor-style/internal/config"
)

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
