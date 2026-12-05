// Package management persists editable image configuration and immutable releases.
package management

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/nekoimi/imagor-style/internal/config"
	"github.com/nekoimi/imagor-style/internal/pkg/errcode"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Catalog struct {
	Revision            int64              `json:"revision"`
	DefaultSource       string             `json:"default_source"`
	FetchAllowedSources []string           `json:"fetch_allowed_sources"`
	Sources             map[string]*Source `json:"sources"`
	Styles              map[string]*Style  `json:"styles"`
}
type Source struct {
	Label     string `json:"label"`
	SourceURL string `json:"source_url"`
	Enabled   bool   `json:"enabled"`
}
type Style struct {
	Label    string              `json:"label"`
	Group    string              `json:"group"`
	Source   string              `json:"source"`
	Enabled  bool                `json:"enabled"`
	Draft    config.GatewayStyle `json:"draft"`
	Versions []Version           `json:"versions"`
}
type Version struct {
	Revision    string              `json:"revision"`
	Parameters  config.GatewayStyle `json:"parameters"`
	Source      string              `json:"source"`
	SourceURL   string              `json:"source_url"`
	PublishedAt time.Time           `json:"published_at"`
}
type Row struct {
	ID       int    `gorm:"primaryKey"`
	Revision int64  `gorm:"not null"`
	Payload  string `gorm:"type:text;not null"`
}

func (Row) TableName() string { return "image_catalog" }

type Store struct {
	DB   *gorm.DB
	Base config.GatewayConfig
}

func NewStore(db *gorm.DB, base config.GatewayConfig) *Store { return &Store{DB: db, Base: base} }

func (s *Store) Initialize() error {
	if s.DB == nil {
		return nil
	}
	catalog := Catalog{Revision: 1, Sources: map[string]*Source{}, Styles: map[string]*Style{}, FetchAllowedSources: s.Base.FetchAllowedSources}
	if s.Base.DefaultSourceURL != "" {
		catalog.Sources["default"] = &Source{Label: "默认源站", SourceURL: s.Base.DefaultSourceURL, Enabled: true}
		catalog.DefaultSource = "default"
	}
	origins := map[string]string{}
	if catalog.DefaultSource != "" {
		origins[s.Base.DefaultSourceURL] = "default"
	}
	for name, releases := range s.Base.Styles {
		style := &Style{Label: name, Enabled: true, Versions: []Version{}}
		keys := make([]string, 0, len(releases))
		for revision := range releases {
			keys = append(keys, revision)
		}
		sort.Slice(keys, func(i, j int) bool {
			a, _ := strconv.Atoi(strings.TrimPrefix(keys[i], "v"))
			b, _ := strconv.Atoi(strings.TrimPrefix(keys[j], "v"))
			return a < b
		})
		for _, revision := range keys {
			release := releases[revision]
			sourceID := ""
			if release.SourceURL != "" {
				sourceID = origins[release.SourceURL]
				if sourceID == "" {
					sourceID = fmt.Sprintf("source-%d", len(catalog.Sources)+1)
					catalog.Sources[sourceID] = &Source{Label: sourceID, SourceURL: release.SourceURL, Enabled: true}
					origins[release.SourceURL] = sourceID
				}
			}
			style.Versions = append(style.Versions, Version{Revision: revision, Parameters: release.GatewayStyle, Source: sourceID, SourceURL: release.SourceURL})
			style.Draft = release.GatewayStyle.Clone()
			style.Source = sourceID
		}
		catalog.Styles[name] = style
	}
	data, err := json.Marshal(catalog)
	if err != nil {
		return err
	}
	return s.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&Row{ID: 1, Revision: 1, Payload: string(data)}).Error
}

func (s *Store) Load(ctx context.Context) (*Catalog, error) {
	var row Row
	if err := s.DB.WithContext(ctx).First(&row, 1).Error; err != nil {
		return nil, err
	}
	var catalog Catalog
	if err := json.Unmarshal([]byte(row.Payload), &catalog); err != nil {
		return nil, err
	}
	if catalog.Styles == nil || catalog.Sources == nil {
		return nil, fmt.Errorf("unsupported development catalog; reset image_catalog to initialize the new style model")
	}
	catalog.Revision = row.Revision
	return &catalog, nil
}

// Mutate uses an optimistic compare-and-swap across processes, so concurrent
// editing/publishing cannot lose changes or allocate the same release twice.
func (s *Store) Mutate(ctx context.Context, revision int64, edit func(*Catalog) error) (*Catalog, error) {
	catalog, err := s.Load(ctx)
	if err != nil {
		return nil, err
	}
	if revision != catalog.Revision {
		return nil, conflict("配置已被其他操作更新，请刷新后重试")
	}
	if err := edit(catalog); err != nil {
		return nil, err
	}
	if err := s.Validate(catalog); err != nil {
		return nil, invalid(err.Error())
	}
	catalog.Revision++
	data, err := json.Marshal(catalog)
	if err != nil {
		return nil, err
	}
	if len(data) > 2<<20 {
		return nil, invalid("配置过大")
	}
	result := s.DB.WithContext(ctx).Model(&Row{}).Where("id = ? AND revision = ?", 1, revision).Updates(map[string]any{"revision": catalog.Revision, "payload": string(data)})
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected != 1 {
		return nil, conflict("配置已被其他操作更新，请刷新后重试")
	}
	return catalog, nil
}

func (s *Store) GatewayConfig(c *Catalog) config.GatewayConfig {
	cfg := s.Base
	cfg.DefaultSourceURL = ""
	if source := c.Sources[c.DefaultSource]; source != nil && source.Enabled {
		cfg.DefaultSourceURL = source.SourceURL
	}
	cfg.FetchAllowedSources = c.FetchAllowedSources
	cfg.Styles = map[string]map[string]config.GatewaySnapshot{}
	cfg.PreviewSourceURLs = nil
	cfg.PreviewStyles = nil
	for _, source := range c.Sources {
		if source.Enabled {
			cfg.PreviewSourceURLs = append(cfg.PreviewSourceURLs, source.SourceURL)
		}
	}
	for name, style := range c.Styles {
		if style.Enabled {
			cfg.PreviewStyles = append(cfg.PreviewStyles, name)
		}
		if !style.Enabled || len(style.Versions) == 0 {
			continue
		}
		cfg.Styles[name] = map[string]config.GatewaySnapshot{}
		for _, version := range style.Versions {
			sourceURL := version.SourceURL
			if version.Source != "" {
				if source := c.Sources[version.Source]; source == nil || !source.Enabled {
					sourceURL = ""
				}
			}
			cfg.Styles[name][version.Revision] = config.GatewaySnapshot{GatewayStyle: version.Parameters, SourceURL: sourceURL}
			if sourceURL != "" {
				cfg.PreviewSourceURLs = append(cfg.PreviewSourceURLs, sourceURL)
			}
		}
	}
	return cfg
}

// Resolve the effective draft origin only when publishing or previewing.
// Existing releases retain their source snapshots when defaults or origins change.
func (s *Store) DraftSource(c *Catalog, style *Style) (string, string, error) {
	if style.Draft.SourceColor != "" {
		return "", "", nil
	}
	id := style.Source
	if id == "" {
		id = c.DefaultSource
	}
	if id == "" {
		return "", "", nil
	}
	source := c.Sources[id]
	if source == nil {
		return "", "", invalid("源站不存在")
	}
	if !source.Enabled {
		return "", "", conflict("源站已暂停，请启用后发布或预览")
	}
	return id, source.SourceURL, nil
}

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,62}$`)

func (s *Store) Validate(c *Catalog) error {
	if c.DefaultSource != "" && c.Sources[c.DefaultSource] == nil {
		return fmt.Errorf("默认源站不存在")
	}
	if len(c.Sources) > 100 || len(c.Styles) > 1000 || len(c.FetchAllowedSources) > 20 {
		return fmt.Errorf("配置数量超出限制")
	}
	for _, raw := range c.FetchAllowedSources {
		if _, err := config.ParseGatewayURL(raw, false); err != nil {
			return fmt.Errorf("远程来源地址无效: %w", err)
		}
	}
	for name, source := range c.Sources {
		if !namePattern.MatchString(name) {
			return fmt.Errorf("源站标识需以小写英文字母开头，只能包含小写英文字母、数字、下划线和连字符，长度为 1–63 个字符")
		}
		if source == nil || len(source.Label) > 100 || len(source.SourceURL) > 2048 {
			return fmt.Errorf("源站名称或配置无效")
		}
		if _, err := config.ParseGatewayURL(source.SourceURL, false); err != nil {
			return fmt.Errorf("源站地址无效: %w", err)
		}
	}
	for name, style := range c.Styles {
		if !namePattern.MatchString(name) || style == nil || len(style.Label) > 100 || len(style.Group) > 100 {
			return fmt.Errorf("样式标识或配置无效")
		}
		if style.Source != "" && c.Sources[style.Source] == nil {
			return fmt.Errorf("样式指定的源站不存在")
		}
		if err := style.Draft.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func invalid(detail string) error  { return errcode.NewWithDetail(errcode.Validation, detail) }
func conflict(detail string) error { return errcode.NewWithDetail(errcode.Conflict, detail) }
func missing() error               { return errcode.New(errcode.NotFound) }
