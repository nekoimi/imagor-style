package config

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/nekoimi/imagor-style/shared"
)

type FilterArgument struct {
	Key      string   `json:"key"`
	Type     string   `json:"type"`
	Required bool     `json:"required"`
	Min      *float64 `json:"min"`
	Max      *float64 `json:"max"`
	Options  []string `json:"options"`
}
type FilterDefinition struct {
	Name string           `json:"name"`
	Args []FilterArgument `json:"args"`
}

var filterDefinitions = func() map[string]FilterDefinition {
	var definitions []FilterDefinition
	if err := json.Unmarshal(shared.FilterCatalog, &definitions); err != nil {
		panic(err)
	}
	result := map[string]FilterDefinition{}
	for _, definition := range definitions {
		result[definition.Name] = definition
	}
	return result
}()

var colorPattern = regexp.MustCompile(`^(?:[a-zA-Z]+|[0-9a-fA-F]{3,8})$`)
var dimensionPattern = regexp.MustCompile(`^(?:[0-9]+(?:\.[0-9]+)?p?|f(?:ull)?(?:-[0-9]+)?)$`)
var positionPattern = regexp.MustCompile(`^(?:-?[0-9]+(?:\.[0-9]+)?p?|repeat|(?:left|right|top|bottom|center|l|r|t|b)(?:-?[0-9]+)?)$`)
var focalPattern = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)?(?:,[0-9]+(?:\.[0-9]+)?|x[0-9]+(?:\.[0-9]+)?:[0-9]+(?:\.[0-9]+)?x[0-9]+(?:\.[0-9]+)?)$`)

func (s GatewayStyle) Clone() GatewayStyle {
	data, _ := json.Marshal(s)
	var copy GatewayStyle
	_ = json.Unmarshal(data, &copy)
	return copy
}
func (s GatewayStyle) Validate() error { return s.validate(0, false) }
func (s GatewayStyle) validate(depth int, nested bool) error {
	if s.SourceColor != "" && (!colorPattern.MatchString(s.SourceColor) || s.Width == 0 || s.Height == 0) {
		return fmt.Errorf("纯色画布需指定有效颜色和非零宽高")
	}
	if depth > 3 {
		return fmt.Errorf("图片合成最多嵌套 3 层")
	}
	if s.Width < 0 || s.Height < 0 || s.Width > 8192 || s.Height > 8192 {
		return fmt.Errorf("宽高必须为 0–8192")
	}
	if !slices.Contains([]string{"", "contain", "cover", "stretch", "full-fit-in", "adaptive-fit-in", "adaptive-full-fit-in", "original"}, s.Fit) {
		return fmt.Errorf("无效的适应方式")
	}
	if s.Fit == "cover" && (s.Width == 0 || s.Height == 0) {
		return fmt.Errorf("裁剪填充需同时指定宽高")
	}
	if s.Width+s.Height == 0 && s.Fit != "original" && s.Output != "meta" && s.Output != "params" && s.WidthExpression == "" && s.HeightExpression == "" {
		return fmt.Errorf("请指定宽高，或选择保留原尺寸")
	}
	if s.WidthExpression != "" || s.HeightExpression != "" {
		if !nested {
			return fmt.Errorf("父画布尺寸表达式仅用于叠加图")
		}
		for _, expr := range []string{s.WidthExpression, s.HeightExpression} {
			if expr != "" && !regexp.MustCompile(`^(?:f|full)(?:-[0-9]{1,4})?$`).MatchString(expr) {
				return fmt.Errorf("父画布尺寸应为 full 或 full-20")
			}
		}
	}
	if !slices.Contains([]string{"", "center", "top", "bottom", "left", "right", "smart"}, s.Position) {
		return fmt.Errorf("无效裁剪位置")
	}
	if !slices.Contains([]string{"", "left", "center", "right"}, s.HAlign) || !slices.Contains([]string{"", "top", "middle", "bottom"}, s.VAlign) {
		return fmt.Errorf("无效裁剪对齐")
	}
	if s.TrimTolerance < 0 || s.TrimTolerance > 255 || !slices.Contains([]string{"", "top-left", "bottom-right"}, s.TrimBy) {
		return fmt.Errorf("无效去边参数")
	}
	if c := s.Crop; c != nil {
		for _, v := range []float64{c.Left, c.Top, c.Right, c.Bottom} {
			if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 100000 {
				return fmt.Errorf("裁剪坐标超出范围")
			}
		}
		if c.Right <= c.Left || c.Bottom <= c.Top {
			return fmt.Errorf("裁剪右下坐标必须大于左上坐标")
		}
	}
	if p := s.Padding; p != nil {
		for _, v := range []int{p.Left, p.Top, p.Right, p.Bottom} {
			if v < 0 || v > 8192 {
				return fmt.Errorf("留白必须为 0–8192")
			}
		}
	}
	if s.Quality < 0 || s.Quality > 100 {
		return fmt.Errorf("质量必须为 0–100")
	}
	formats := []string{"", "jpeg", "png", "webp", "avif", "gif", "heif", "jxl", "tiff", "jp2", "svg"}
	if !slices.Contains(formats, s.Format) {
		return fmt.Errorf("无效输出格式")
	}
	if !slices.Contains([]string{"", "image", "meta", "params"}, s.Output) || nested && s.Output != "" && s.Output != "image" {
		return fmt.Errorf("无效输出模式")
	}
	if len(s.Filters) > 50 {
		return fmt.Errorf("每层最多 50 个滤镜")
	}
	hasUpscale, hasNoUpscale := false, false
	svg := s.Format == "svg"
	raw := false
	for _, filter := range s.Filters {
		definition, ok := filterDefinitions[filter.Name]
		if !ok {
			return fmt.Errorf("不支持的滤镜 %s", filter.Name)
		}
		if len(filter.Args) > len(definition.Args) {
			return fmt.Errorf("%s 参数过多", filter.Name)
		}
		for i, spec := range definition.Args {
			value := ""
			if i < len(filter.Args) {
				value = filter.Args[i]
			}
			if value == "" {
				if spec.Required {
					return fmt.Errorf("%s 缺少参数 %s", filter.Name, spec.Key)
				}
				continue
			}
			if len(value) > 8192 || strings.ContainsAny(value, "\x00\r\n") && spec.Key != "text" {
				return fmt.Errorf("%s 参数无效", filter.Name)
			}
			valid := true
			switch spec.Type {
			case "number":
				n, err := strconv.ParseFloat(value, 64)
				valid = err == nil && !math.IsNaN(n) && !math.IsInf(n, 0) && (spec.Min == nil || n >= *spec.Min) && (spec.Max == nil || n <= *spec.Max)
				if slices.Contains([]string{"max_bytes", "max_frames", "page", "dpi", "expire", "max_age", "blurhash"}, filter.Name) {
					valid = valid && n == math.Trunc(n)
				}
			case "select":
				valid = slices.Contains(spec.Options, value)
			case "color":
				valid = colorPattern.MatchString(value)
			case "position":
				valid = positionPattern.MatchString(value)
			case "dimension":
				valid = dimensionPattern.MatchString(value)
			case "focal":
				valid = focalPattern.MatchString(value)
			case "url", "image":
				if spec.Type == "image" && strings.HasPrefix(value, "color:") {
					valid = colorPattern.MatchString(strings.TrimPrefix(value, "color:"))
				} else {
					_, err := ParseGatewayURL(value, true)
					valid = err == nil
				}
			}
			if !valid {
				return fmt.Errorf("%s 的 %s 参数无效或超出范围", filter.Name, spec.Key)
			}
		}
		if filter.ImageParameters != nil {
			if filter.Name != "image" {
				return fmt.Errorf("仅 image 滤镜支持嵌套处理")
			}
			if err := filter.ImageParameters.validate(depth+1, true); err != nil {
				return err
			}
		}
		if filter.Name == "upscale" {
			hasUpscale = true
		}
		if filter.Name == "no_upscale" {
			hasNoUpscale = true
		}
		if filter.Name == "format" && len(filter.Args) > 0 && filter.Args[0] == "svg" {
			svg = true
		}
		if filter.Name == "raw" {
			raw = true
		}
		if slices.Contains([]string{"blurhash", "thumbhash", "avgcolor"}, filter.Name) && s.Output != "meta" {
			return fmt.Errorf("%s 需选择元数据 JSON 输出", filter.Name)
		}
	}
	if hasUpscale && hasNoUpscale {
		return fmt.Errorf("允许放大与禁止放大不能同时开启")
	}
	if svg && (s.Fit != "original" || s.Width != 0 || s.Height != 0 || s.Crop != nil || s.Padding != nil || s.Trim || s.HFlip || s.VFlip || s.Quality != 0) {
		return fmt.Errorf("SVG 透传需保留原尺寸、宽高和质量为 0，且不包含裁剪、翻转或留白")
	}
	if svg {
		if s.SourceColor != "" || s.Output == "meta" {
			return fmt.Errorf("SVG 透传只能用于 SVG 原图的图片输出")
		}
		for _, f := range s.Filters {
			if f.Name == "format" && f.Args[0] != "svg" {
				return fmt.Errorf("SVG 透传不能与其他输出格式混用")
			}
			if s.Format != "" && s.Format != "svg" {
				return fmt.Errorf("SVG 透传不能与其他输出格式混用")
			}
			if f.Name != "format" && f.Name != "attachment" && f.Name != "expire" && f.Name != "max_age" && f.Name != "lang" {
				return fmt.Errorf("SVG 透传不能组合图像滤镜")
			}
		}
	}
	if raw && s.Output == "meta" {
		return fmt.Errorf("raw 不能与元数据输出组合")
	}
	return nil
}
