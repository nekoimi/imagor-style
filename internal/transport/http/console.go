package httptransport

import (
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"
)

// Only /console is reserved for the SPA; root image and API paths stay intact.
func registerConsole(router *gin.Engine, directory string) {
	redirect := func(c *gin.Context) {
		target := *c.Request.URL
		target.Path = "/console/"
		target.RawPath = ""
		c.Redirect(http.StatusPermanentRedirect, target.String())
	}
	serve := func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("X-Content-Type-Options", "nosniff")
		name := strings.TrimPrefix(c.Request.URL.Path, "/console/")
		if name == "" {
			name = "index.html"
		}
		if !fs.ValidPath(name) || strings.Contains(name, "\\") {
			c.Status(http.StatusNotFound)
			return
		}
		localName, err := filepath.Localize(name)
		if err != nil {
			c.Status(http.StatusNotFound)
			return
		}
		file, err := os.Open(filepath.Join(directory, localName))
		if err != nil {
			if name == "index.html" {
				c.String(http.StatusServiceUnavailable, "console files unavailable; build web/dist or set SERVER_CONSOLE_DIR")
				return
			}
			// Unknown SPA routes use index.html, missing assets never return HTML.
			if filepath.Ext(name) != "" || strings.HasPrefix(name, "assets/") {
				c.Status(http.StatusNotFound)
				return
			}
			name = "index.html"
			file, err = os.Open(filepath.Join(directory, name))
		}
		if err != nil {
			c.String(http.StatusServiceUnavailable, "console files unavailable; build web/dist or set SERVER_CONSOLE_DIR")
			return
		}
		defer func() { _ = file.Close() }()
		info, err := file.Stat()
		if err != nil || info.IsDir() {
			c.Status(http.StatusNotFound)
			return
		}
		c.Header("Cache-Control", "no-cache")
		if strings.HasPrefix(name, "assets/") {
			c.Header("Cache-Control", "public, max-age=31536000, immutable")
		}
		http.ServeContent(c.Writer, c.Request, name, info.ModTime(), file)
	}
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		router.Handle(method, "/console", redirect)
		router.Handle(method, "/console/*path", serve)
	}
}
