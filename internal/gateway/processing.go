package gateway

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/nekoimi/imagor-style/internal/config"
)

func (g *Gateway) authorizeProcessing(style config.GatewayStyle) error {
	for _, f := range style.Filters {
		if f.Name == "expire" {
			expires, _ := strconv.ParseInt(f.Args[0], 10, 64)
			if time.Now().UnixMilli() >= expires {
				return fmt.Errorf("style link expired")
			}
		}
		if f.Name == "watermark" || f.Name == "image" {
			raw := f.Args[0]
			if !strings.HasPrefix(raw, "color:") {
				u, err := config.ParseGatewayURL(raw, true)
				if err != nil || !allowedSource(u, g.allowed) {
					return fmt.Errorf("overlay source not allowed")
				}
			}
		}
		if f.ImageParameters != nil {
			if err := g.authorizeProcessing(*f.ImageParameters); err != nil {
				return err
			}
		}
	}
	return nil
}

// processingPath is the sole compiler for top-level and nested image operations.
func (g *Gateway) processingPath(style config.GatewayStyle, source string) string {
	return g.processingPathScoped(style, source, "", "")
}
func (g *Gateway) processingPathScoped(style config.GatewayStyle, source, sourceStyle, sourceVersion string) string {
	var parts []string
	if style.Output == "meta" {
		parts = append(parts, "meta")
	}
	if style.Trim {
		trim := "trim"
		if style.TrimBy == "bottom-right" {
			trim += ":bottom-right"
		}
		if style.TrimTolerance > 0 {
			trim += ":" + strconv.Itoa(style.TrimTolerance)
		}
		parts = append(parts, trim)
	}
	if c := style.Crop; c != nil {
		parts = append(parts, fmt.Sprintf("%sx%s:%sx%s", number(c.Left), number(c.Top), number(c.Right), number(c.Bottom)))
	}
	switch style.Fit {
	case "cover", "original":
	case "stretch":
		parts = append(parts, "stretch")
	case "full-fit-in", "adaptive-fit-in", "adaptive-full-fit-in":
		parts = append(parts, style.Fit)
	default:
		parts = append(parts, "fit-in")
	}
	if style.Fit != "original" || style.Width != 0 || style.Height != 0 || style.WidthExpression != "" || style.HeightExpression != "" {
		width, height := strconv.Itoa(style.Width), strconv.Itoa(style.Height)
		if style.WidthExpression != "" {
			width = style.WidthExpression
		}
		if style.HeightExpression != "" {
			height = style.HeightExpression
		}
		if style.HFlip {
			width = "-" + width
		}
		if style.VFlip {
			height = "-" + height
		}
		parts = append(parts, width+"x"+height)
	} else if style.HFlip || style.VFlip {
		width, height := "0", "0"
		if style.HFlip {
			width = "-0"
		}
		if style.VFlip {
			height = "-0"
		}
		parts = append(parts, width+"x"+height)
	}
	if p := style.Padding; p != nil {
		parts = append(parts, fmt.Sprintf("%dx%d:%dx%d", p.Left, p.Top, p.Right, p.Bottom))
	}
	horizontal, vertical := style.HAlign, style.VAlign
	if horizontal == "" && (style.Position == "left" || style.Position == "right") {
		horizontal = style.Position
	}
	if vertical == "" && (style.Position == "top" || style.Position == "bottom") {
		vertical = style.Position
	}
	if horizontal != "" && horizontal != "center" {
		parts = append(parts, horizontal)
	}
	if vertical != "" && vertical != "middle" {
		parts = append(parts, vertical)
	}
	if style.Position == "smart" {
		parts = append(parts, "smart")
	}
	var filters []string
	// SVG document mode cannot be combined with image quality or transforms.
	svg := style.Format == "svg"
	for _, f := range style.Filters {
		if f.Name == "format" && f.Args[0] == "svg" {
			svg = true
		}
	}
	if !svg {
		quality := style.Quality
		if quality == 0 {
			quality = 80
		}
		filters = append(filters, fmt.Sprintf("quality(%d)", quality))
	}
	if style.Format != "" {
		filters = append(filters, "format("+style.Format+")")
	}
	// Source URLs inside watermark/image are always rewritten through our relay.
	if parsed, err := url.Parse(source); err == nil && strings.Contains(parsed.Path, "/_source/") {
		segments := strings.Split(parsed.Path, "/")
		payload, _ := base64.RawURLEncoding.DecodeString(segments[len(segments)-1])
		var token sourceToken
		_ = json.Unmarshal(payload, &token)
		sourceStyle, sourceVersion = token.Style, token.Version
	}
	for _, f := range style.Filters {
		args := append([]string(nil), f.Args...)
		for len(args) > 0 && args[len(args)-1] == "" {
			args = args[:len(args)-1]
		}
		if f.Name == "watermark" && len(args) > 4 {
			for len(args) < 6 {
				args = append(args, "none")
			}
			if args[4] == "" {
				args[4] = "none"
			}
			if args[5] == "" {
				args[5] = "none"
			}
		}
		if f.Name == "round_corner" && len(args) == 3 && args[1] == "" {
			args[1] = args[0]
		}
		if f.Name == "watermark" || f.Name == "image" {
			image := args[0]
			if !strings.HasPrefix(image, "color:") {
				image = g.sourceLinkVersion(sourceStyle, image, true, sourceVersion)
			}
			if f.Name == "watermark" {
				args[0] = "b64:" + base64.RawURLEncoding.EncodeToString([]byte(image))
			} else {
				nested := config.GatewayStyle{Fit: "original"}
				if f.ImageParameters != nil {
					nested = *f.ImageParameters
				}
				args[0] = url.QueryEscape(g.processingPathScoped(nested, image, sourceStyle, sourceVersion))
			}
		} else if f.Name == "text" && len(args) > 0 {
			args[0] = "b64:" + base64.RawURLEncoding.EncodeToString([]byte(args[0]))
		}
		for i, value := range args {
			if (f.Name == "text" && i == 3) || f.Name == "attachment" || f.Name == "lang" {
				args[i] = url.QueryEscape(value)
			}
		}
		filters = append(filters, f.Name+"("+strings.Join(args, ",")+")")
	}
	if g.preview && !svg {
		filters = append(filters, "preview()")
	}
	if len(filters) > 0 {
		parts = append(parts, "filters:"+strings.Join(filters, ":"))
	}
	if style.SourceColor != "" {
		source = "color:" + style.SourceColor
	}
	if strings.HasPrefix(source, "color:") {
		parts = append(parts, source)
	} else {
		parts = append(parts, "b64:"+base64.RawURLEncoding.EncodeToString([]byte(source)))
	}
	return strings.Join(parts, "/")
}
func number(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
