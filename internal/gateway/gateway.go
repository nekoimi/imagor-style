// Package gateway resolves public style URLs into imagor requests.
package gateway

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/nekoimi/imagor-style/internal/config"
)

type publishedStyle struct {
	revisions map[string]config.GatewaySnapshot
	active    string
}

type Gateway struct {
	preview        bool
	previewSources []string
	previewStyles  []string
	styles         map[string]publishedStyle
	allowed        []*url.URL
	defaultSource  *url.URL
	imagor         *url.URL
	imagorUnsafe   bool
	secret         []byte
	timeout        time.Duration
	proxy          *httputil.ReverseProxy
	sourceBase     *url.URL
	sourceClient   *http.Client
}

type targetKey struct{}
type fetchKey struct{}
type outputKey struct{}
type publicRequestKey struct{}

func (g *Gateway) CloseIdleConnections() {
	if transport, ok := g.proxy.Transport.(*http.Transport); ok {
		transport.CloseIdleConnections()
	}
	if g.sourceClient != nil {
		g.sourceClient.CloseIdleConnections()
	}
}

func New(cfg config.GatewayConfig) (*Gateway, error) {
	if !cfg.Enabled {
		return nil, fmt.Errorf("gateway is disabled")
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	imagor, err := config.ParseGatewayURL(cfg.ImagorURL, false)
	if err != nil {
		return nil, err
	}
	g := &Gateway{styles: map[string]publishedStyle{}, imagor: imagor, imagorUnsafe: cfg.ImagorUnsafe, secret: []byte(cfg.ImagorSecret), timeout: cfg.RequestTimeout}
	g.sourceBase, _ = config.ParseGatewayURL(cfg.SourceBaseURL, false)
	g.sourceClient = newSourceClient(cfg)
	g.preview, g.previewSources = cfg.Preview, append([]string(nil), cfg.PreviewSourceURLs...)
	g.previewStyles = append([]string(nil), cfg.PreviewStyles...)
	if cfg.DefaultSourceURL != "" {
		g.defaultSource, _ = config.ParseGatewayURL(cfg.DefaultSourceURL, false)
	}
	for _, raw := range cfg.FetchAllowedSources {
		base, _ := config.ParseGatewayURL(raw, false)
		g.allowed = append(g.allowed, base)
	}
	for name, revisions := range cfg.Styles {
		style := publishedStyle{revisions: map[string]config.GatewaySnapshot{}}
		latest := 0
		for revision, snapshot := range revisions {
			snapshot.GatewayStyle = snapshot.GatewayStyle.Clone()
			style.revisions[revision] = snapshot
			number, _ := strconv.Atoi(strings.TrimPrefix(revision, "v"))
			if number > latest {
				latest = number
				style.active = revision
			}
		}
		g.styles[name] = style
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil // Internal imagor traffic must not use an ambient proxy.
	transport.ResponseHeaderTimeout = cfg.RequestTimeout
	g.proxy = &httputil.ReverseProxy{
		ErrorLog:  log.New(io.Discard, "", 0),
		Transport: transport,
		Rewrite: func(p *httputil.ProxyRequest) {
			target := p.In.Context().Value(targetKey{}).(*url.URL)
			p.Out.URL = target
			p.Out.Host = target.Host
			p.Out.Header = make(http.Header)
			for _, key := range []string{"Accept", "Range"} {
				if value := p.In.Header.Get(key); value != "" {
					p.Out.Header.Set(key, value)
				}
			}
			rewriteValidators(p.In, p.Out, target)
			p.Out.Header.Set("User-Agent", "imagor-style")
		},
		ModifyResponse: filterResponse,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			status := http.StatusBadGateway
			var timeout net.Error
			if r.Context().Err() == context.DeadlineExceeded || (errors.As(err, &timeout) && timeout.Timeout()) {
				status = http.StatusGatewayTimeout
			}
			fail(w, r, "image processor unavailable", status)
		},
	}
	return g, nil
}

// ServeHTTP accepts GET/HEAD only. Source URLs and client headers never control
// the imagor origin or transformation parameters.
func (g *Gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		fail(w, r, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if len(r.URL.RequestURI()) > 16384 {
		fail(w, r, "image URL too long", http.StatusRequestURITooLong)
		return
	}
	if r.URL.Path == "/" && r.URL.RawQuery == "" && !r.URL.ForceQuery {
		serveHome(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/_source/") {
		g.serveSource(w, r)
		return
	}
	path := strings.TrimPrefix(r.URL.EscapedPath(), "/")
	parts := strings.Split(path, "/")
	isFetch := len(parts) > 0 && parts[0] == "fetch"
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		fail(w, r, "invalid query parameters", http.StatusBadRequest)
		return
	}
	var styleName string
	if isFetch {
		if len(parts) != 2 || parts[1] == "" {
			fail(w, r, "image route not found", http.StatusNotFound)
			return
		}
		styleName = parts[1]
		if len(query) != 1 || len(query["url"]) != 1 || query.Get("url") == "" {
			fail(w, r, "expected exactly one absolute url query parameter", http.StatusBadRequest)
			return
		}
	} else {
		if path == "" {
			fail(w, r, "invalid image path", http.StatusBadRequest)
			return
		}
		if strings.HasSuffix(path, "/") || config.ValidateGatewayPath(path) != nil {
			fail(w, r, "invalid image path", http.StatusBadRequest)
			return
		}
		if len(query) == 0 && !r.URL.ForceQuery && r.URL.RawQuery == "" {
			if g.defaultSource == nil {
				fail(w, r, "default source not configured", http.StatusNotFound)
				return
			}
			source, err := imageSource(g.defaultSource, path)
			if err != nil {
				fail(w, r, "invalid image path", http.StatusBadRequest)
				return
			}
			g.serveSourceURL(w, r, source, []*url.URL{g.defaultSource}, false)
			return
		}
		if len(query) != 1 || len(query["style"]) != 1 || query.Get("style") == "" {
			fail(w, r, "expected exactly one style query parameter", http.StatusBadRequest)
			return
		}
		styleName = query.Get("style")
	}
	published, exists := g.styles[styleName]
	if !exists {
		fail(w, r, "published style not found", http.StatusNotFound)
		return
	}
	revision := published.active
	snapshot := published.revisions[revision]
	var source string
	if isFetch {
		u, err := config.ParseGatewayURL(query.Get("url"), true)
		if err != nil {
			fail(w, r, "expected an absolute HTTP(S) source URL", http.StatusBadRequest)
			return
		}
		if !allowedSource(u, g.allowed) {
			fail(w, r, "source not allowed", http.StatusForbidden)
			return
		}
		source = u.String()
	} else if snapshot.SourceColor != "" {
		source = "color:" + snapshot.SourceColor
	} else {
		if snapshot.SourceURL == "" {
			fail(w, r, "style source not configured or paused", http.StatusNotFound)
			return
		}
		base, _ := config.ParseGatewayURL(snapshot.SourceURL, false)
		u, err := imageSource(base, path)
		if err != nil {
			fail(w, r, "invalid image path", http.StatusBadRequest)
			return
		}
		source = u.String()
	}
	if err := g.authorizeProcessing(snapshot.GatewayStyle); err != nil {
		fail(w, r, err.Error(), http.StatusForbidden)
		return
	}
	if snapshot.Output == "params" {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "private, no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{"style": styleName, "version": revision, "parameters": snapshot.GatewayStyle, "source": source})
		return
	}
	target := g.target(snapshot.GatewayStyle, g.sourceLinkVersion(styleName, source, isFetch, revision))
	ctx, cancel := context.WithTimeout(r.Context(), g.timeout)
	defer cancel()
	ctx = context.WithValue(ctx, targetKey{}, target)
	ctx = context.WithValue(ctx, fetchKey{}, isFetch)
	ctx = context.WithValue(ctx, outputKey{}, snapshot.Output)
	ctx = context.WithValue(ctx, publicRequestKey{}, r)
	g.proxy.ServeHTTP(w, r.WithContext(ctx))
}

// imageSource joins an already validated, escaped object path to an origin directory.
func imageSource(base *url.URL, path string) (*url.URL, error) {
	u := *base
	u.RawPath = strings.TrimSuffix(u.EscapedPath(), "/") + "/" + path
	if err := config.ValidateGatewayPath(u.RawPath); err != nil {
		return nil, err
	}
	decoded, err := url.PathUnescape(u.RawPath)
	if err != nil {
		return nil, err
	}
	u.Path = decoded
	return &u, nil
}

func allowedSource(u *url.URL, allowed []*url.URL) bool {
	for _, base := range allowed {
		prefix := strings.TrimSuffix(base.Path, "/") + "/"
		if u.Scheme == base.Scheme && strings.EqualFold(u.Host, base.Host) && strings.HasPrefix(u.Path, prefix) {
			return true
		}
	}
	return false
}

func (g *Gateway) target(style config.GatewayStyle, source string) *url.URL {
	path := g.processingPath(style, source)
	prefix := "unsafe"
	if !g.imagorUnsafe {
		signer := hmac.New(sha256.New, g.secret)
		_, _ = signer.Write([]byte(path))
		prefix = base64.URLEncoding.EncodeToString(signer.Sum(nil))
	}
	target := *g.imagor
	target.Path, _ = url.PathUnescape(strings.TrimSuffix(g.imagor.EscapedPath(), "/") + "/" + prefix + "/" + path)
	// Preserve the escaped processing path in both modes. In signed mode imagor
	// verifies these exact bytes, including literal filter parentheses.
	target.RawPath = strings.TrimSuffix(g.imagor.EscapedPath(), "/") + "/" + prefix + "/" + path
	return &target
}

var responseHeaders = []string{
	"Content-Type", "Content-Length", "Content-Encoding", "Cache-Control", "ETag",
	"Last-Modified", "Vary", "Expires", "Content-Range", "Accept-Ranges", "Content-Disposition",
}

func filterResponse(r *http.Response) error {
	// ReverseProxy deliberately does not follow redirects. A redirect must not
	// expose an internal signed imagor endpoint to the caller.
	if r.StatusCode >= 300 && r.StatusCode < 400 && r.StatusCode != http.StatusNotModified {
		return fmt.Errorf("unexpected image processor redirect")
	}
	output, _ := r.Request.Context().Value(outputKey{}).(string)
	validType := strings.HasPrefix(r.Header.Get("Content-Type"), "image/")
	if output == "meta" {
		validType = strings.HasPrefix(r.Header.Get("Content-Type"), "application/json")
	}
	if r.StatusCode >= 200 && r.StatusCode < 300 && !validType {
		return fmt.Errorf("unexpected image processor content type")
	}
	headers := make(http.Header)
	for _, key := range responseHeaders {
		for _, value := range r.Header.Values(key) {
			headers.Add(key, value)
		}
	}
	r.Header = headers
	// Stable public URLs must be revalidated after every publication. Keep
	// validators scoped to the exact internal transformation/cache generation.
	r.Header.Set("Cache-Control", "public, no-cache, must-revalidate")
	r.Header.Del("Expires")
	r.Header.Del("Last-Modified")
	if etag := r.Header.Get("ETag"); etag != "" {
		r.Header.Set("ETag", scopedETag(r.Request.URL, etag))
	}
	if fetch, _ := r.Request.Context().Value(fetchKey{}).(bool); fetch || output == "meta" {
		r.Header.Set("Cache-Control", "private, no-store")
	}
	if r.StatusCode >= 400 {
		_ = r.Body.Close()
		request, ok := r.Request.Context().Value(publicRequestKey{}).(*http.Request)
		if !ok {
			request = r.Request
		}
		contentType, body := errorBody(request, "image unavailable", r.StatusCode)
		if request.Method == http.MethodHead {
			body = nil
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		r.ContentLength = int64(len(body))
		r.Header = make(http.Header)
		errorHeaders(r.Header, contentType)
	}
	r.Header.Set("X-Content-Type-Options", "nosniff")
	return nil
}
