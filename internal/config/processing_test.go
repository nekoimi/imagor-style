package config

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/nekoimi/imagor-style/shared"
)

func TestEveryCatalogFilterHasValidatedConfiguration(t *testing.T) {
	var definitions []struct {
		Name string `json:"name"`
		Args []struct {
			Default string `json:"default"`
		} `json:"args"`
	}
	if err := json.Unmarshal(shared.FilterCatalog, &definitions); err != nil {
		t.Fatal(err)
	}
	if len(definitions) < 45 {
		t.Fatal("incomplete processing catalog")
	}
	for _, definition := range definitions {
		t.Run(definition.Name, func(t *testing.T) {
			style := GatewayStyle{Width: 300, Height: 200, Fit: "contain"}
			filter := ImageFilter{Name: definition.Name}
			for _, arg := range definition.Args {
				filter.Args = append(filter.Args, arg.Default)
			}
			if definition.Name == "expire" {
				filter.Args = []string{"9999999999999"}
			}
			if definition.Name == "blurhash" || definition.Name == "thumbhash" || definition.Name == "avgcolor" {
				style.Output = "meta"
			}
			style.Filters = []ImageFilter{filter}
			if err := style.Validate(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestProcessingValidationAndDeepClone(t *testing.T) {
	for _, style := range []GatewayStyle{
		{Fit: "original", Filters: []ImageFilter{{Name: "unknown"}}},
		{Fit: "original", Filters: []ImageFilter{{Name: "rotate", Args: []string{"NaN"}}}},
		{Fit: "original", Filters: []ImageFilter{{Name: "blur", Args: []string{"-1"}}}},
		{Fit: "original", Filters: []ImageFilter{{Name: "brightness", Args: []string{"101"}}}},
		{Fit: "original", Filters: []ImageFilter{{Name: "page", Args: []string{"1.5"}}}},
		{Fit: "original", Filters: []ImageFilter{{Name: "watermark", Args: []string{"file:///secret", "0", "0", "0"}}}},
		{Fit: "original", Filters: []ImageFilter{{Name: "fill", Args: []string{"white):raw("}}}},
		{Fit: "original", Filters: []ImageFilter{{Name: "text", Args: []string{"hello", "right)/filters:raw(", "0"}}}},
		{Fit: "original", Filters: []ImageFilter{{Name: "blurhash", Args: []string{"4", "3"}}}},
		{Width: 100, Height: 100, Format: "svg"},
		{Fit: "original", Filters: []ImageFilter{{Name: "upscale"}, {Name: "no_upscale"}}},
		{Fit: "original", Crop: &CropRegion{Left: 1, Top: 0, Right: 0.5, Bottom: 1}},
		{Fit: "original", WidthExpression: "full"},
	} {
		if err := style.Validate(); err == nil {
			data, _ := json.Marshal(style)
			t.Errorf("accepted invalid configuration: %s", data)
		}
	}
	style := GatewayStyle{Width: 100, Height: 100, Crop: &CropRegion{Right: 1, Bottom: 1}, Padding: &ImagePadding{Left: 10}, Filters: []ImageFilter{{Name: "text", Args: []string{"original", "0", "0"}}, {Name: "image", Args: []string{"https://example.com/overlay.png", "0", "0"}, ImageParameters: &GatewayStyle{Width: 20, Height: 20, Filters: []ImageFilter{{Name: "grayscale"}}}}}}
	copy := style.Clone()
	copy.Crop.Left = 0.1
	copy.Padding.Left = 20
	copy.Filters[0].Args[0] = "changed"
	copy.Filters[1].ImageParameters.Filters[0].Name = "invert"
	data, _ := json.Marshal(style)
	if strings.Contains(string(data), "changed") || style.Crop.Left != 0 || style.Padding.Left != 10 || style.Filters[1].ImageParameters.Filters[0].Name != "grayscale" {
		t.Fatal("clone mutated original processing configuration")
	}
}
