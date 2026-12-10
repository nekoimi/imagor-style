package config

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// GatewayConfig is a startup snapshot. Publish a new style revision instead of
// changing an existing revision; public links use the highest published revision.
type GatewayConfig struct {
	// Runtime-only preview relay permissions, never loaded from YAML.
	Preview             bool                                  `mapstructure:"-"`
	PreviewSourceURLs   []string                              `mapstructure:"-"`
	PreviewStyles       []string                              `mapstructure:"-"`
	Enabled             bool                                  `mapstructure:"enabled"`
	ImagorURL           string                                `mapstructure:"imagor_url"`
	ImagorUnsafe        bool                                  `mapstructure:"imagor_unsafe"`
	ImagorSecret        string                                `mapstructure:"imagor_secret"`
	PublicURL           string                                `mapstructure:"public_url"`
	SourceBaseURL       string                                `mapstructure:"source_base_url"`
	DefaultSourceURL    string                                `mapstructure:"default_source_url"`
	AllowPrivateSources bool                                  `mapstructure:"allow_private_sources"`
	RequestTimeout      time.Duration                         `mapstructure:"request_timeout"`
	FetchAllowedSources []string                              `mapstructure:"fetch_allowed_sources"`
	Styles              map[string]map[string]GatewaySnapshot `mapstructure:"styles"`
}

// GatewaySnapshot binds an immutable published transformation to its origin.
type GatewaySnapshot struct {
	GatewayStyle `mapstructure:",squash"`
	SourceURL    string `mapstructure:"source_url"`
}

type GatewayStyle struct {
	SourceColor      string        `mapstructure:"source_color" json:"source_color,omitempty"`
	Width            int           `mapstructure:"width" json:"width"`
	Height           int           `mapstructure:"height" json:"height"`
	Fit              string        `mapstructure:"fit" json:"fit"`
	Position         string        `mapstructure:"position" json:"position"`
	Quality          int           `mapstructure:"quality" json:"quality"`
	Format           string        `mapstructure:"format" json:"format"`
	Output           string        `mapstructure:"output" json:"output,omitempty"`
	HAlign           string        `mapstructure:"h_align" json:"h_align,omitempty"`
	VAlign           string        `mapstructure:"v_align" json:"v_align,omitempty"`
	HFlip            bool          `mapstructure:"h_flip" json:"h_flip,omitempty"`
	VFlip            bool          `mapstructure:"v_flip" json:"v_flip,omitempty"`
	Trim             bool          `mapstructure:"trim" json:"trim,omitempty"`
	TrimBy           string        `mapstructure:"trim_by" json:"trim_by,omitempty"`
	TrimTolerance    int           `mapstructure:"trim_tolerance" json:"trim_tolerance,omitempty"`
	Crop             *CropRegion   `mapstructure:"crop" json:"crop,omitempty"`
	Padding          *ImagePadding `mapstructure:"padding" json:"padding,omitempty"`
	WidthExpression  string        `mapstructure:"width_expression" json:"width_expression,omitempty"`
	HeightExpression string        `mapstructure:"height_expression" json:"height_expression,omitempty"`
	Filters          []ImageFilter `mapstructure:"filters" json:"filters,omitempty"`
}
type CropRegion struct {
	Left   float64 `mapstructure:"left" json:"left"`
	Top    float64 `mapstructure:"top" json:"top"`
	Right  float64 `mapstructure:"right" json:"right"`
	Bottom float64 `mapstructure:"bottom" json:"bottom"`
}
type ImagePadding struct {
	Left   int `mapstructure:"left" json:"left"`
	Top    int `mapstructure:"top" json:"top"`
	Right  int `mapstructure:"right" json:"right"`
	Bottom int `mapstructure:"bottom" json:"bottom"`
}
type ImageFilter struct {
	Name            string        `mapstructure:"name" json:"name"`
	Args            []string      `mapstructure:"args" json:"args"`
	ImageParameters *GatewayStyle `mapstructure:"image_parameters" json:"image_parameters,omitempty"`
}

var (
	gatewayName     = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,62}$`)
	gatewayRevision = regexp.MustCompile(`^v[1-9][0-9]{0,8}$`)
)

func (g GatewayConfig) Validate() error {
	if !g.Enabled {
		return nil
	}
	if g.PublicURL != "" {
		if _, err := ParseGatewayURL(g.PublicURL, false); err != nil {
			return fmt.Errorf("gateway public_url: %w", err)
		}
	}
	if _, err := ParseGatewayURL(g.ImagorURL, false); err != nil {
		return fmt.Errorf("gateway imagor_url: %w", err)
	}
	// The signed /_source/ relay requires this secret even when imagor accepts unsafe requests.
	if isPlaceholder(g.ImagorSecret) {
		return fmt.Errorf("gateway imagor_secret is required")
	}
	if _, err := ParseGatewayURL(g.SourceBaseURL, false); err != nil {
		return fmt.Errorf("gateway source_base_url: %w", err)
	}
	if g.RequestTimeout <= 0 || g.RequestTimeout > 2*time.Minute {
		return fmt.Errorf("gateway request_timeout must be between 0 and 2m")
	}
	if g.DefaultSourceURL != "" {
		if _, err := ParseGatewayURL(g.DefaultSourceURL, false); err != nil {
			return fmt.Errorf("gateway default_source_url: %w", err)
		}
	}
	for _, raw := range g.FetchAllowedSources {
		if _, err := ParseGatewayURL(raw, false); err != nil {
			return fmt.Errorf("gateway fetch source: %w", err)
		}
	}
	for name, revisions := range g.Styles {
		if !gatewayName.MatchString(name) || len(revisions) == 0 {
			return fmt.Errorf("invalid or empty gateway style %q", name)
		}
		for revision, snapshot := range revisions {
			if !gatewayRevision.MatchString(revision) {
				return fmt.Errorf("invalid gateway style revision %q", revision)
			}
			if err := snapshot.GatewayStyle.Validate(); err != nil {
				return fmt.Errorf("gateway style %s/%s: %w", name, revision, err)
			}
			if snapshot.SourceURL != "" {
				if _, err := ParseGatewayURL(snapshot.SourceURL, false); err != nil {
					return fmt.Errorf("gateway style source: %w", err)
				}
			}
		}
	}

	return nil
}

// ParseGatewayURL rejects URL authority tricks and ambiguous paths. The returned
// URL retains escaped path bytes and the original query string for signed URLs.
func ParseGatewayURL(raw string, allowQuery bool) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		u.User != nil || u.Fragment != "" || strings.Contains(raw, "#") || u.Opaque != "" ||
		(!allowQuery && (u.RawQuery != "" || u.ForceQuery)) {
		return nil, fmt.Errorf("expected an absolute HTTP(S) URL without credentials, fragment or disallowed query")
	}
	if err := ValidateGatewayPath(u.EscapedPath()); err != nil {
		return nil, err
	}
	return u, nil
}

// ValidateGatewayPath checks nested escaping too, so origin-side decoding cannot
// turn an apparently relative object key into a parent-directory traversal.
func ValidateGatewayPath(escaped string) error {
	current := escaped
	for range 16 {
		if strings.ContainsAny(current, "\\\x00\r\n") || strings.Contains(current, "//") {
			return fmt.Errorf("ambiguous image path")
		}
		for _, ch := range current {
			if ch < 32 || ch == 127 {
				return fmt.Errorf("control characters in image path")
			}
		}
		for _, segment := range strings.Split(current, "/") {
			if segment == "." || segment == ".." {
				return fmt.Errorf("dot segments in image path")
			}
		}
		decoded, err := url.PathUnescape(current)
		if err != nil || decoded == current {
			return nil // A literal percent in an already decoded filename is valid.
		}
		current = decoded
	}
	return fmt.Errorf("excessive image path escaping")
}
