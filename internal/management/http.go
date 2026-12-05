package management

import (
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nekoimi/imagor-style/internal/config"
	"github.com/nekoimi/imagor-style/internal/gateway"
	"github.com/nekoimi/imagor-style/internal/pkg/errcode"
	"github.com/nekoimi/imagor-style/internal/pkg/resp"
	"go.uber.org/zap"
)

type Handler struct {
	Store    *Store
	mu       sync.Mutex
	revision int64
	compiled *gateway.Gateway
}

func NewHandler(store *Store) *Handler { return &Handler{Store: store} }

func (h *Handler) Register(protected *gin.RouterGroup, logger *zap.Logger) {
	group := protected.Group("/management")
	group.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() })
	group.GET("/catalog", resp.Handle(h.catalog, logger))
	group.GET("/status", resp.Handle(h.status, logger))
	group.PUT("/settings", resp.Handle(h.updateSettings, logger))
	group.POST("/sources", resp.Handle(h.createSource, logger))
	group.PUT("/sources/:source", resp.Handle(h.updateSource, logger))
	group.DELETE("/sources/:source", resp.Handle(h.deleteSource, logger))
	group.POST("/styles", resp.Handle(h.createStyle, logger))
	group.PUT("/styles/:style", resp.Handle(h.updateStyle, logger))
	group.PUT("/styles/:style/enabled", resp.Handle(h.setStyleEnabled, logger))
	group.POST("/styles/:style/publish", resp.Handle(h.publish, logger))
	group.POST("/styles/:style/restore/:version", resp.Handle(h.restore, logger))
	group.DELETE("/styles/:style", resp.Handle(h.deleteStyle, logger))
	group.POST("/preview", h.preview)
}

// Both public routes and the signed source relay load the committed catalog,
// making updates visible across workers without requiring a restart.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !h.Store.Base.Enabled {
		gateway.ErrorResponse(w, r, "gateway disabled", http.StatusNotFound)
		return
	}
	catalog, err := h.Store.Load(r.Context())
	if err != nil {
		gateway.ErrorResponse(w, r, "gateway configuration unavailable", http.StatusServiceUnavailable)
		return
	}
	h.mu.Lock()
	if h.compiled == nil || h.revision != catalog.Revision {
		compiled, err := gateway.New(h.Store.GatewayConfig(catalog))
		if err != nil {
			h.mu.Unlock()
			gateway.ErrorResponse(w, r, "gateway configuration invalid", http.StatusServiceUnavailable)
			return
		}
		if h.compiled != nil {
			h.compiled.CloseIdleConnections()
		}
		h.compiled = compiled
		h.revision = catalog.Revision
	}
	compiled := h.compiled
	h.mu.Unlock()
	compiled.ServeHTTP(w, r)
}

// catalog godoc
// @Summary Get style catalog and gateway settings
// @Tags management
// @Produce json
// @Security BearerAuth
// @Success 200 {object} resp.JsonResponse
// @Router /management/catalog [get]
func (h *Handler) catalog(c *gin.Context) (any, error) { return h.Store.Load(c.Request.Context()) }

// status godoc
// @Summary Get gateway connection status
// @Tags management
// @Produce json
// @Security BearerAuth
// @Success 200 {object} resp.JsonResponse
// @Router /management/status [get]
func (h *Handler) status(c *gin.Context) (any, error) {
	connected := false
	if h.Store.Base.Enabled {
		client := http.Client{Timeout: 3 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodGet, strings.TrimSuffix(h.Store.Base.ImagorURL, "/")+"/", nil)
		if err == nil {
			response, err := client.Do(req)
			if err == nil {
				connected = response.StatusCode < 500
				_ = response.Body.Close()
			}
		}
	}
	return gin.H{"enabled": h.Store.Base.Enabled, "imagor_url": h.Store.Base.ImagorURL, "public_url": h.Store.Base.PublicURL, "connected": connected}, nil
}

type styleRequest struct {
	Revision   int64               `json:"revision"`
	Name       string              `json:"name"`
	Label      string              `json:"label"`
	Group      string              `json:"group"`
	Source     string              `json:"source"`
	Parameters config.GatewayStyle `json:"parameters"`
}

// createStyle godoc
// @Summary Create an independent style draft
// @Tags management
// @Produce json
// @Security BearerAuth
// @Accept json
// @Param body body management.styleRequest true "Style draft; source and group are optional"
// @Success 200 {object} resp.JsonResponse
// @Router /management/styles [post]
func (h *Handler) createStyle(c *gin.Context) (any, error) { return h.saveStyle(c, true) }

// updateStyle godoc
// @Summary Save style draft and metadata
// @Tags management
// @Produce json
// @Security BearerAuth
// @Accept json
// @Param style path string true "style"
// @Param body body management.styleRequest true "Style draft"
// @Success 200 {object} resp.JsonResponse
// @Router /management/styles/{style} [put]
func (h *Handler) updateStyle(c *gin.Context) (any, error) { return h.saveStyle(c, false) }
func (h *Handler) saveStyle(c *gin.Context, create bool) (any, error) {
	var request styleRequest
	if err := bind(c, &request); err != nil {
		return nil, err
	}
	return h.Store.Mutate(c.Request.Context(), request.Revision, func(catalog *Catalog) error {
		name := c.Param("style")
		if create {
			name = request.Name
		}
		style := catalog.Styles[name]
		if create {
			if style != nil {
				return conflict("样式标识已存在")
			}
			style = &Style{Enabled: true, Versions: []Version{}}
			catalog.Styles[name] = style
		} else if style == nil {
			return missing()
		}
		style.Label, style.Group, style.Source, style.Draft = request.Label, strings.TrimSpace(request.Group), request.Source, request.Parameters
		return nil
	})
}

// setStyleEnabled godoc
// @Summary Pause or resume a style immediately
// @Tags management
// @Produce json
// @Security BearerAuth
// @Accept json
// @Param style path string true "style"
// @Param body body map[string]interface{} true "revision and enabled"
// @Success 200 {object} resp.JsonResponse
// @Router /management/styles/{style}/enabled [put]
func (h *Handler) setStyleEnabled(c *gin.Context) (any, error) {
	var request struct {
		Revision int64 `json:"revision"`
		Enabled  bool  `json:"enabled"`
	}
	if err := bind(c, &request); err != nil {
		return nil, err
	}
	return h.Store.Mutate(c.Request.Context(), request.Revision, func(catalog *Catalog) error {
		style := catalog.Styles[c.Param("style")]
		if style == nil {
			return missing()
		}
		style.Enabled = request.Enabled
		return nil
	})
}

// publish godoc
// @Summary Publish parameters and effective source as an immutable snapshot
// @Tags management
// @Produce json
// @Security BearerAuth
// @Accept json
// @Param style path string true "style"
// @Param body body map[string]int true "Catalog revision"
// @Success 200 {object} resp.JsonResponse
// @Router /management/styles/{style}/publish [post]
func (h *Handler) publish(c *gin.Context) (any, error) {
	var request struct {
		Revision int64 `json:"revision"`
	}
	if err := bind(c, &request); err != nil {
		return nil, err
	}
	return h.Store.Mutate(c.Request.Context(), request.Revision, func(catalog *Catalog) error {
		style := catalog.Styles[c.Param("style")]
		if style == nil {
			return missing()
		}
		if !style.Enabled {
			return conflict("请先启用样式")
		}
		if len(style.Versions) >= 1000 {
			return invalid("版本数量已达上限")
		}
		source, sourceURL, err := h.Store.DraftSource(catalog, style)
		if err != nil {
			return err
		}
		if len(style.Versions) > 0 {
			last := style.Versions[len(style.Versions)-1]
			if reflect.DeepEqual(last.Parameters, style.Draft) && last.Source == source && last.SourceURL == sourceURL {
				return conflict("草稿参数和源站与最新版本相同，无需重复发布")
			}
		}
		next := 1
		for _, version := range style.Versions {
			number, _ := strconv.Atoi(strings.TrimPrefix(version.Revision, "v"))
			if number >= next {
				next = number + 1
			}
		}
		if next > 999999999 {
			return invalid("版本编号已达上限")
		}
		style.Versions = append(style.Versions, Version{Revision: fmt.Sprintf("v%d", next), Parameters: style.Draft.Clone(), Source: source, SourceURL: sourceURL, PublishedAt: time.Now().UTC()})
		return nil
	})
}

// restore godoc
// @Summary Restore a historical release into draft without affecting live requests
// @Tags management
// @Produce json
// @Security BearerAuth
// @Accept json
// @Param style path string true "style"
// @Param version path string true "version"
// @Param body body map[string]int true "Catalog revision"
// @Success 200 {object} resp.JsonResponse
// @Router /management/styles/{style}/restore/{version} [post]
func (h *Handler) restore(c *gin.Context) (any, error) {
	var request struct {
		Revision int64 `json:"revision"`
	}
	if err := bind(c, &request); err != nil {
		return nil, err
	}
	return h.Store.Mutate(c.Request.Context(), request.Revision, func(catalog *Catalog) error {
		style := catalog.Styles[c.Param("style")]
		if style == nil {
			return missing()
		}
		for _, version := range style.Versions {
			if version.Revision == c.Param("version") {
				if version.Source != "" {
					source := catalog.Sources[version.Source]
					if source == nil || source.SourceURL != version.SourceURL {
						return conflict("历史源站地址已变更，请先创建地址相同的源站再手动保存草稿")
					}
				}
				if version.Source == "" && catalog.DefaultSource != "" {
					return conflict("历史版本未配置源站，请在草稿中手动确认当前回源设置")
				}
				style.Draft, style.Source = version.Parameters.Clone(), version.Source
				return nil
			}
		}
		return missing()
	})
}

// deleteStyle godoc
// @Summary Delete an unpublished style
// @Tags management
// @Produce json
// @Security BearerAuth
// @Accept json
// @Param style path string true "style"
// @Param body body map[string]int true "Catalog revision"
// @Success 200 {object} resp.JsonResponse
// @Router /management/styles/{style} [delete]
func (h *Handler) deleteStyle(c *gin.Context) (any, error) {
	var request struct {
		Revision int64 `json:"revision"`
	}
	if err := bind(c, &request); err != nil {
		return nil, err
	}
	return h.Store.Mutate(c.Request.Context(), request.Revision, func(catalog *Catalog) error {
		style := catalog.Styles[c.Param("style")]
		if style == nil {
			return missing()
		}
		if len(style.Versions) > 0 {
			return conflict("已发布的样式不能删除，可以暂停")
		}
		delete(catalog.Styles, c.Param("style"))
		return nil
	})
}

func bind(c *gin.Context, target any) error {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
	if err := c.ShouldBindJSON(target); err != nil {
		return invalid("请求参数无效: " + err.Error())
	}
	return nil
}

// preview godoc
// @Summary Preview a saved draft or historical release
// @Tags management
// @Produce image/webp,image/png,image/jpeg
// @Security BearerAuth
// @Accept json
// @Param body body map[string]string true "See docs/management.md for fields"
// @Success 200 {file} binary
// @Router /management/preview [post]
func (h *Handler) preview(c *gin.Context) {
	var request struct {
		Style     string `json:"style"`
		ImagePath string `json:"image_path"`
		SourceURL string `json:"source_url"`
		Version   string `json:"version"`
	}
	if err := bind(c, &request); err != nil {
		writeError(c, err)
		return
	}
	if request.ImagePath == "" && request.SourceURL == "" {
		writeError(c, invalid("请填写图片路径或完整原图 URL"))
		return
	}
	if request.ImagePath != "" && request.SourceURL != "" {
		writeError(c, invalid("图片路径和完整原图 URL 不能同时填写"))
		return
	}
	if request.ImagePath != "" {
		if strings.HasPrefix(request.ImagePath, "//") || strings.Contains(request.ImagePath, "://") {
			writeError(c, invalid("请填写源站下的图片路径；完整 HTTP(S) 地址请选择“完整原图 URL（fetch）”"))
			return
		}
		// A single leading slash is a convenient object-path notation, not an
		// absolute URL. Still append it under the configured origin directory.
		request.ImagePath = strings.TrimPrefix(request.ImagePath, "/")
		if strings.TrimSpace(request.ImagePath) == "" {
			writeError(c, invalid("请填写具体的图片文件路径"))
			return
		}
	}
	if !h.Store.Base.Enabled {
		writeError(c, conflict("图片网关未启用"))
		return
	}
	catalog, err := h.Store.Load(c.Request.Context())
	if err != nil {
		writeError(c, err)
		return
	}
	style := catalog.Styles[request.Style]
	if style == nil {
		writeError(c, missing())
		return
	}
	if !style.Enabled {
		writeError(c, conflict("样式已暂停"))
		return
	}
	parameters := style.Draft
	revision := "v1"
	sourceID, sourceURL, sourceErr := h.Store.DraftSource(catalog, style)
	if request.Version != "" && request.Version != "draft" {
		found := false
		for _, version := range style.Versions {
			if version.Revision == request.Version {
				parameters = version.Parameters
				sourceID, sourceURL, sourceErr = version.Source, version.SourceURL, nil
				if source := catalog.Sources[sourceID]; sourceID != "" && (source == nil || !source.Enabled) {
					sourceErr = conflict("源站已暂停")
				}
				revision = version.Revision
				found = true
				break
			}
		}
		if !found {
			writeError(c, missing())
			return
		}
	}
	if request.SourceURL == "" && sourceErr != nil {
		writeError(c, sourceErr)
		return
	}
	cfg := h.Store.GatewayConfig(catalog)
	cfg.Preview = true
	cfg.Styles[request.Style] = map[string]config.GatewaySnapshot{revision: {GatewayStyle: parameters, SourceURL: sourceURL}}
	g, err := gateway.New(cfg)
	if err != nil {
		writeError(c, err)
		return
	}
	defer g.CloseIdleConnections()
	r := c.Request.Clone(c.Request.Context())
	r.Method = http.MethodGet
	r.Body = nil
	r.ContentLength = 0
	// The image path is a plain object key, escaped once per path segment.
	parts := strings.Split(request.ImagePath, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	r.URL = &url.URL{Path: "/" + request.ImagePath, RawPath: "/" + strings.Join(parts, "/"), RawQuery: url.Values{"style": {request.Style}}.Encode()}
	if request.SourceURL != "" {
		r.URL = &url.URL{Path: "/fetch/" + request.Style, RawQuery: url.Values{"url": {request.SourceURL}}.Encode()}
	}
	g.ServeHTTP(privateWriter{c.Writer}, r)
}

type privateWriter struct{ http.ResponseWriter }

func (w privateWriter) WriteHeader(status int) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.ResponseWriter.WriteHeader(status)
}
func (w privateWriter) Write(data []byte) (int, error) {
	w.Header().Set("Cache-Control", "private, no-store")
	return w.ResponseWriter.Write(data)
}
func (w privateWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func writeError(c *gin.Context, err error) {
	if app, ok := resp.IsAppError(err); ok {
		resp.AppErr(c, app)
	} else {
		resp.ErrorWithMsg(c, 500, errcode.Internal, "操作失败，请重试")
	}
}
