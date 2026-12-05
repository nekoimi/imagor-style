package management

import (
	"bytes"
	"context"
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

func TestUnpublishedDraftPreviewRelayAndRevocation(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = io.WriteString(w, "original")
	}))
	defer origin.Close()
	var relayURL string
	processor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := base64.RawURLEncoding.DecodeString(strings.Split(r.URL.Path, "/b64:")[1])
		relayURL = string(raw)
		response, err := http.Get(relayURL)
		if err != nil {
			t.Error(err)
			w.WriteHeader(502)
			return
		}
		defer response.Body.Close()
		w.Header().Set("Content-Type", response.Header.Get("Content-Type"))
		w.WriteHeader(response.StatusCode)
		_, _ = io.Copy(w, response.Body)
	}))
	defer processor.Close()
	store, router := testManagement(t, processor.URL)
	store.Base.AllowPrivateSources = true
	relay := httptest.NewServer(router)
	defer relay.Close()
	store.Base.SourceBaseURL = relay.URL
	token := setupAdmin(t, store, router)
	doJSON(t, router, "POST", "/v1/management/sources", token, map[string]any{"revision": 1, "name": "assets", "source_url": origin.URL + "/", "enabled": true}, 200)
	doJSON(t, router, "PUT", "/v1/management/settings", token, map[string]any{"revision": 2, "default_source": "assets"}, 200)
	doJSON(t, router, "POST", "/v1/management/styles", token, map[string]any{"revision": 3, "name": "avatar", "parameters": config.GatewayStyle{Width: 64}}, 200)
	body := `{"style":"avatar","image_path":"a.png"}`
	r := httptest.NewRequest("POST", "/v1/management/preview", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != 200 || w.Body.String() != "original" || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatalf("draft relay: %d %s", w.Code, w.Body.String())
	}
	doJSON(t, router, "PUT", "/v1/management/styles/avatar/enabled", token, map[string]any{"revision": 4, "enabled": false}, 200)
	link, _ := url.Parse(relayURL)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", link.RequestURI(), nil))
	if w.Code != 404 {
		t.Fatal("paused draft relay still allowed")
	}
	doJSON(t, router, "PUT", "/v1/management/styles/avatar/enabled", token, map[string]any{"revision": 5, "enabled": true}, 200)
	doJSON(t, router, "PUT", "/v1/management/sources/assets", token, map[string]any{"revision": 6, "source_url": origin.URL + "/", "enabled": false}, 200)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", link.RequestURI(), nil))
	if w.Code != 403 {
		t.Fatal("paused preview source still allowed")
	}
}

func TestIndependentStylePublishingSourcesAndRestore(t *testing.T) {
	var paths []string
	var sources []string
	processor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		raw, _ := base64.RawURLEncoding.DecodeString(strings.Split(r.URL.Path, "/b64:")[1])
		sources = append(sources, string(raw))
		w.Header().Set("Content-Type", "image/png")
		_, _ = io.WriteString(w, "image")
	}))
	defer processor.Close()
	store, router := testManagement(t, processor.URL)
	token := setupAdmin(t, store, router)
	write := func(method, path string, body map[string]any, want int) {
		t.Helper()
		catalog, err := store.Load(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		body["revision"] = catalog.Revision
		doJSON(t, router, method, "/v1/management"+path, token, body, want)
		after, _ := store.Load(context.Background())
		expected := catalog.Revision
		if want == 200 {
			expected++
		}
		if after.Revision != expected {
			t.Fatal("unexpected catalog revision")
		}
	}
	image := func(path string, want int) {
		t.Helper()
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != want {
			t.Fatalf("%s: got %d want %d: %s", path, w.Code, want, w.Body.String())
		}
	}
	preview := func(version string, want int) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"style": "avatar", "version": version, "image_path": "a.jpg"})
		r := httptest.NewRequest("POST", "/v1/management/preview", bytes.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want || (want == 200 && w.Header().Get("Cache-Control") != "private, no-store") {
			t.Fatalf("preview %s: %d %s", version, w.Code, w.Body.String())
		}
	}
	doJSON(t, router, "GET", "/v1/management/catalog", "", nil, 401)
	write("POST", "/styles", map[string]any{"name": "avatar", "label": "头像", "parameters": config.GatewayStyle{Width: 64}}, 200)
	write("POST", "/styles", map[string]any{"name": "avatar", "parameters": config.GatewayStyle{Width: 128}}, 409)
	write("POST", "/styles", map[string]any{"name": "bad", "parameters": config.GatewayStyle{Width: 99999}}, 422)
	write("PUT", "/styles/avatar", map[string]any{"source": "missing", "parameters": config.GatewayStyle{Width: 64}}, 422)
	image("/a.jpg?style=avatar", 404)
	write("POST", "/sources", map[string]any{"name": "assets", "source_url": "https://images.example/media/", "enabled": true}, 200)
	write("POST", "/sources", map[string]any{"name": "other", "source_url": "https://other.example/media/", "enabled": true}, 200)
	write("PUT", "/settings", map[string]any{"default_source": "assets", "fetch_allowed_sources": []string{"https://partner.example/images/"}}, 200)
	write("POST", "/styles/avatar/publish", map[string]any{}, 200)
	image("/a.jpg?style=avatar", 200)
	if !strings.Contains(paths[len(paths)-1], "64x0") {
		t.Fatal("release not applied")
	}
	originalSource := sources[len(sources)-1]
	write("PUT", "/styles/avatar", map[string]any{"label": "头像", "group": "用户", "source": "other", "parameters": config.GatewayStyle{Width: 128}}, 200)
	image("/a.jpg?style=avatar", 200)
	if !strings.Contains(paths[len(paths)-1], "64x0") || sources[len(sources)-1] != originalSource {
		t.Fatal("draft or grouping changed live source/parameters")
	}
	write("PUT", "/settings", map[string]any{"default_source": "other", "fetch_allowed_sources": []string{"https://partner.example/images/"}}, 200)
	write("PUT", "/sources/assets", map[string]any{"source_url": "https://new.example/media/", "enabled": true}, 200)
	image("/a.jpg?style=avatar", 200)
	if sources[len(sources)-1] != originalSource {
		t.Fatal("source settings changed immutable release")
	}
	write("POST", "/styles/avatar/publish", map[string]any{}, 200)
	image("/a.jpg?style=avatar", 200)
	if !strings.Contains(paths[len(paths)-1], "128x0") || sources[len(sources)-1] == originalSource {
		t.Fatal("published source override not applied")
	}
	preview("v1", 200)
	if !strings.Contains(paths[len(paths)-1], "64x0") {
		t.Fatal("historical parameters changed")
	}
	preview("v2", 200)
	if !strings.Contains(paths[len(paths)-1], "128x0") {
		t.Fatal("historical parameters changed")
	}
	write("POST", "/styles/avatar/restore/v1", map[string]any{}, 409)
	write("PUT", "/sources/assets", map[string]any{"source_url": "https://images.example/media/", "enabled": true}, 200)
	write("POST", "/styles/avatar/restore/v1", map[string]any{}, 200)
	image("/a.jpg?style=avatar", 200)
	if !strings.Contains(paths[len(paths)-1], "128x0") {
		t.Fatal("restoring draft changed live release")
	}
	write("POST", "/styles/avatar/publish", map[string]any{}, 200)
	image("/a.jpg?style=avatar", 200)
	if !strings.Contains(paths[len(paths)-1], "64x0") {
		t.Fatal("restored draft was not published")
	}
	write("POST", "/styles/avatar/publish", map[string]any{}, 409)
	write("DELETE", "/styles/avatar", map[string]any{}, 409)
	write("DELETE", "/sources/assets", map[string]any{}, 409)
	write("PUT", "/styles/avatar/enabled", map[string]any{"enabled": false}, 200)
	image("/a.jpg?style=avatar", 404)
	write("POST", "/styles/avatar/publish", map[string]any{}, 409)
	write("PUT", "/styles/avatar/enabled", map[string]any{"enabled": true}, 200)
	write("PUT", "/sources/assets", map[string]any{"source_url": "https://images.example/media/", "enabled": false}, 200)
	image("/a.jpg?style=avatar", 404)
	preview("v1", 409)
	image("/fetch/avatar?url=https%3A%2F%2Fpartner.example%2Fimages%2Fa.jpg", 200)
	write("PUT", "/settings", map[string]any{"default_source": "other", "fetch_allowed_sources": []string{}}, 200)
	image("/fetch/avatar?url=https%3A%2F%2Fpartner.example%2Fimages%2Fa.jpg", 403)
	if err := store.Initialize(); err != nil {
		t.Fatal(err)
	}
	catalog, _ := store.Load(context.Background())
	if len(catalog.Styles["avatar"].Versions) != 3 || catalog.Styles["avatar"].Group != "用户" {
		t.Fatal("restart lost releases or grouping")
	}
	write("POST", "/styles", map[string]any{"name": "temp", "parameters": config.GatewayStyle{Width: 100}}, 200)
	write("DELETE", "/styles/temp", map[string]any{}, 200)
}

func TestFetchOnlyStyleWithoutOriginAndDefaultOriginalSettings(t *testing.T) {
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = io.WriteString(w, "original")
	}))
	defer origin.Close()
	store, router := testManagement(t, origin.URL)
	store.Base.AllowPrivateSources = true
	token := setupAdmin(t, store, router)
	doJSON(t, router, "POST", "/v1/management/styles", token, map[string]any{"revision": 1, "name": "avatar", "parameters": config.GatewayStyle{Width: 64}}, 200)
	doJSON(t, router, "POST", "/v1/management/styles/avatar/publish", token, map[string]any{"revision": 2}, 200)
	doJSON(t, router, "POST", "/v1/management/sources", token, map[string]any{"revision": 3, "name": "assets", "source_url": origin.URL, "enabled": true}, 200)
	doJSON(t, router, "PUT", "/v1/management/settings", "", map[string]any{"revision": 4, "default_source": "assets"}, 401)
	doJSON(t, router, "PUT", "/v1/management/settings", token, map[string]any{"revision": 4, "default_source": "missing"}, 422)
	doJSON(t, router, "PUT", "/v1/management/settings", token, map[string]any{"revision": 4, "default_source": "assets", "fetch_allowed_sources": []string{origin.URL}}, 200)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/a.png", nil))
	if w.Code != 200 || w.Body.String() != "original" {
		t.Fatal("default original not live")
	}
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/a.png?style=avatar", nil))
	if w.Code != 404 {
		t.Fatal("fetch-only release acquired default source without publishing")
	}
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/fetch/avatar?url="+origin.URL+"/a.png", nil))
	if w.Code != 200 {
		t.Fatal("fetch-only style unavailable")
	}
	doJSON(t, router, "POST", "/v1/management/styles/avatar/publish", token, map[string]any{"revision": 5}, 200)
	w = httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/a.png?style=avatar", nil))
	if w.Code != 200 {
		t.Fatal("source inheritance did not publish")
	}
	doJSON(t, router, "DELETE", "/v1/management/sources/assets", token, map[string]any{"revision": 6}, 409)
	doJSON(t, router, "PUT", "/v1/management/settings", token, map[string]any{"revision": 6, "default_source": ""}, 200)
	doJSON(t, router, "DELETE", "/v1/management/sources/assets", token, map[string]any{"revision": 7}, 409)
	doJSON(t, router, "PUT", "/v1/management/styles/avatar", token, map[string]any{"revision": 6, "parameters": config.GatewayStyle{Width: 100}}, 409)
}
