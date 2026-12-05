package management

import "github.com/gin-gonic/gin"

type sourceRequest struct {
	Revision  int64  `json:"revision"`
	Name      string `json:"name"`
	Label     string `json:"label"`
	SourceURL string `json:"source_url"`
	Enabled   bool   `json:"enabled"`
}

// createSource godoc
// @Summary Create a reusable image source
// @Tags management
// @Produce json
// @Security BearerAuth
// @Accept json
// @Param body body management.sourceRequest true "Source settings"
// @Success 200 {object} resp.JsonResponse
// @Router /management/sources [post]
func (h *Handler) createSource(c *gin.Context) (any, error) {
	var request sourceRequest
	if err := bind(c, &request); err != nil {
		return nil, err
	}
	return h.Store.Mutate(c.Request.Context(), request.Revision, func(catalog *Catalog) error {
		if catalog.Sources[request.Name] != nil {
			return conflict("源站已存在")
		}
		catalog.Sources[request.Name] = &Source{Label: request.Label, SourceURL: request.SourceURL, Enabled: request.Enabled}
		return nil
	})
}

// updateSource godoc
// @Summary Update source settings
// @Tags management
// @Produce json
// @Security BearerAuth
// @Accept json
// @Param source path string true "source"
// @Param body body management.sourceRequest true "Source settings"
// @Success 200 {object} resp.JsonResponse
// @Router /management/sources/{source} [put]
func (h *Handler) updateSource(c *gin.Context) (any, error) {
	var request sourceRequest
	if err := bind(c, &request); err != nil {
		return nil, err
	}
	return h.Store.Mutate(c.Request.Context(), request.Revision, func(catalog *Catalog) error {
		source := catalog.Sources[c.Param("source")]
		if source == nil {
			return missing()
		}
		source.Label, source.SourceURL, source.Enabled = request.Label, request.SourceURL, request.Enabled
		return nil
	})
}

// deleteSource godoc
// @Summary Delete an unreferenced source
// @Tags management
// @Produce json
// @Security BearerAuth
// @Accept json
// @Param source path string true "source"
// @Param body body map[string]int true "Catalog revision"
// @Success 200 {object} resp.JsonResponse
// @Router /management/sources/{source} [delete]
func (h *Handler) deleteSource(c *gin.Context) (any, error) {
	var request struct {
		Revision int64 `json:"revision"`
	}
	if err := bind(c, &request); err != nil {
		return nil, err
	}
	return h.Store.Mutate(c.Request.Context(), request.Revision, func(catalog *Catalog) error {
		if catalog.Sources[c.Param("source")] == nil {
			return missing()
		}
		if catalog.DefaultSource == c.Param("source") {
			return conflict("请先取消或更换默认源站，再删除")
		}
		for _, style := range catalog.Styles {
			if style.Source == c.Param("source") {
				return conflict("源站仍被样式草稿引用，不能删除")
			}
			for _, version := range style.Versions {
				if version.Source == c.Param("source") {
					return conflict("源站仍被发布历史引用，不能删除；可以暂停")
				}
			}
		}
		delete(catalog.Sources, c.Param("source"))
		return nil
	})
}

type settingsRequest struct {
	Revision            int64    `json:"revision"`
	DefaultSource       string   `json:"default_source"`
	FetchAllowedSources []string `json:"fetch_allowed_sources"`
}

// updateSettings godoc
// @Summary Set the default source and global remote fetch allowlist
// @Tags management
// @Produce json
// @Security BearerAuth
// @Accept json
// @Param body body management.settingsRequest true "Default source and fetch_allowed_sources"
// @Success 200 {object} resp.JsonResponse
// @Router /management/settings [put]
func (h *Handler) updateSettings(c *gin.Context) (any, error) {
	var request settingsRequest
	if err := bind(c, &request); err != nil {
		return nil, err
	}
	return h.Store.Mutate(c.Request.Context(), request.Revision, func(catalog *Catalog) error {
		catalog.DefaultSource = request.DefaultSource
		catalog.FetchAllowedSources = request.FetchAllowedSources
		return nil
	})
}
