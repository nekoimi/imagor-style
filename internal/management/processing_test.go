package management

import (
	"context"
	"reflect"
	"testing"

	"github.com/nekoimi/imagor-style/internal/config"
)

func TestAdvancedProcessingSurvivesPublishEditRestoreAndRestart(t *testing.T) {
	store, router := testManagement(t, "https://imagor.example")
	token := setupAdmin(t, store, router)
	write := func(method, path string, body map[string]any, want int) {
		t.Helper()
		catalog, err := store.Load(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		body["revision"] = catalog.Revision
		doJSON(t, router, method, "/v1/management"+path, token, body, want)
	}
	read := func() *Style {
		t.Helper()
		catalog, err := store.Load(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return catalog.Styles["composite"]
	}
	parameters := config.GatewayStyle{
		Width: 400, Height: 300, Fit: "cover", HAlign: "right", VAlign: "bottom",
		Crop:    &config.CropRegion{Right: 0.9, Bottom: 0.8},
		Padding: &config.ImagePadding{Left: 12, Top: 8},
		Filters: []config.ImageFilter{
			{Name: "text", Args: []string{"你好，世界", "center", "bottom"}},
			{Name: "image", Args: []string{"https://assets.example/logo.png", "right", "top"}, ImageParameters: &config.GatewayStyle{
				Width: 40, Height: 40, Fit: "contain", Filters: []config.ImageFilter{{Name: "grayscale"}},
			}},
		},
	}
	write("POST", "/styles", map[string]any{"name": "composite", "parameters": parameters}, 200)
	write("POST", "/styles/composite/publish", map[string]any{}, 200)
	if !reflect.DeepEqual(read().Versions[0].Parameters, parameters) {
		t.Fatal("publishing lost advanced parameters")
	}
	changed := parameters.Clone()
	changed.Crop.Left = 0.1
	changed.Padding.Top = 20
	changed.Filters[0].Args[0] = "已修改"
	changed.Filters[1].ImageParameters.Filters[0].Name = "invert"
	write("PUT", "/styles/composite", map[string]any{"parameters": changed}, 200)
	if !reflect.DeepEqual(read().Versions[0].Parameters, parameters) {
		t.Fatal("editing nested draft parameters changed the live version")
	}
	write("POST", "/styles/composite/publish", map[string]any{}, 200)
	write("POST", "/styles/composite/publish", map[string]any{}, 409)
	write("POST", "/styles/composite/restore/v1", map[string]any{}, 200)
	style := read()
	if !reflect.DeepEqual(style.Draft, parameters) || !reflect.DeepEqual(style.Versions[1].Parameters, changed) {
		t.Fatal("restore lost nested parameters or changed the live version")
	}
	write("POST", "/styles/composite/publish", map[string]any{}, 200)
	if err := store.Initialize(); err != nil {
		t.Fatal(err)
	}
	style = read()
	if len(style.Versions) != 3 || !reflect.DeepEqual(style.Versions[2].Parameters, parameters) {
		t.Fatal("restart lost advanced version history")
	}
}
