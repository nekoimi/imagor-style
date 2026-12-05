package gateway

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/nekoimi/imagor-style/internal/config"
)

// imagor loads originals through this signed relay, so every origin redirect
// and actual TCP destination is checked here, including DNS rebinding attempts.
type sourceToken struct {
	Preview    bool   `json:"p,omitempty"`
	SourceBase string `json:"b,omitempty"`
	Style      string `json:"s"`
	URL        string `json:"u"`
	Fetch      bool   `json:"f,omitempty"`
	Version    string `json:"v,omitempty"`
}

func (g *Gateway) sourceMAC(payload string) []byte {
	mac := hmac.New(sha256.New, g.secret)
	_, _ = mac.Write([]byte("imagor-style/source/v1/" + payload))
	return mac.Sum(nil)
}

func (g *Gateway) sourceLink(style, source string, fetch bool) string {
	return g.sourceLinkVersion(style, source, fetch, "")
}

func (g *Gateway) sourceLinkVersion(style, source string, fetch bool, version string) string {
	token := sourceToken{Style: style, URL: source, Fetch: fetch, Version: version, Preview: g.preview}
	if g.preview && !fetch {
		token.SourceBase = g.styles[style].revisions[version].SourceURL
	}
	data, _ := json.Marshal(token)
	payload := base64.RawURLEncoding.EncodeToString(data)
	u := *g.sourceBase
	u.Path = strings.TrimSuffix(u.Path, "/") + "/_source/" +
		base64.RawURLEncoding.EncodeToString(g.sourceMAC(payload)) + "/" + payload
	u.RawPath = ""
	return u.String()
}

func (g *Gateway) serveSource(w http.ResponseWriter, r *http.Request) {
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/_source/"), "/")
	if len(parts) != 2 || r.URL.RawQuery != "" || r.URL.ForceQuery {
		fail(w, r, "invalid source request", http.StatusBadRequest)
		return
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || !hmac.Equal(sig, g.sourceMAC(parts[1])) {
		fail(w, r, "invalid source signature", http.StatusForbidden)
		return
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[1])
	var token sourceToken
	if err != nil || json.Unmarshal(data, &token) != nil {
		fail(w, r, "invalid source token", http.StatusBadRequest)
		return
	}
	if token.Preview {
		permitted := false
		for _, name := range g.previewStyles {
			if name == token.Style {
				permitted = true
				break
			}
		}
		if !permitted {
			fail(w, r, "preview style unavailable", http.StatusNotFound)
			return
		}
	}
	published, exists := g.styles[token.Style]
	if !exists && !token.Preview {
		fail(w, r, "style not found", http.StatusNotFound)
		return
	}
	source, err := config.ParseGatewayURL(token.URL, true)
	allowed := g.allowed
	if !token.Fetch {
		if token.Preview {
			permitted := false
			for _, base := range g.previewSources {
				if base == token.SourceBase {
					permitted = true
					break
				}
			}
			if !permitted {
				fail(w, r, "preview source unavailable", http.StatusForbidden)
				return
			}
			base, parseErr := config.ParseGatewayURL(token.SourceBase, false)
			if parseErr != nil {
				fail(w, r, "invalid preview source", http.StatusForbidden)
				return
			}
			allowed = []*url.URL{base}
		} else {
			revision := token.Version
			if revision == "" {
				revision = published.active
			}
			snapshot, ok := published.revisions[revision]
			if !ok || snapshot.SourceURL == "" {
				fail(w, r, "style source unavailable", http.StatusNotFound)
				return
			}
			base, _ := config.ParseGatewayURL(snapshot.SourceURL, false)
			allowed = []*url.URL{base}
		}
	}
	if err != nil || !allowedSource(source, allowed) {
		fail(w, r, "source not allowed", http.StatusForbidden)
		return
	}
	g.serveSourceURL(w, r, source, allowed, true)
}

// Direct originals and the signed relay share origin, redirect, and size checks.
func (g *Gateway) serveSourceURL(w http.ResponseWriter, r *http.Request, source *url.URL, allowed []*url.URL, relay bool) {
	ctx, cancel := context.WithTimeout(r.Context(), g.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, r.Method, source.String(), nil)
	if err != nil {
		fail(w, r, "invalid source URL", http.StatusBadRequest)
		return
	}
	req.Header.Set("User-Agent", "imagor-style")
	req.Header.Set("Accept", "image/*, application/pdf")
	if !relay {
		req.Header.Set("Range", r.Header.Get("Range"))
		rewriteValidators(r, req, source)
	}
	client := *g.sourceClient
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("too many origin redirects")
		}
		u, err := config.ParseGatewayURL(next.URL.String(), true)
		if err != nil || !allowedSource(u, allowed) {
			return fmt.Errorf("origin redirect not allowed")
		}
		return nil
	}
	response, err := client.Do(req)
	if err != nil {
		fail(w, r, "source unavailable", http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	if !relay && response.StatusCode == http.StatusNotModified {
		w.Header().Set("Cache-Control", "public, no-cache, must-revalidate")
		if etag := response.Header.Get("ETag"); etag != "" {
			w.Header().Set("ETag", scopedETag(source, etag))
		}
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		status := http.StatusBadGateway
		if response.StatusCode == http.StatusNotFound {
			status = http.StatusNotFound
		}
		fail(w, r, "source unavailable", status)
		return
	}
	contentType := strings.ToLower(strings.Split(response.Header.Get("Content-Type"), ";")[0])
	if !strings.HasPrefix(contentType, "image/") && !(relay && contentType == "application/pdf") {
		fail(w, r, "source is not an image", http.StatusUnsupportedMediaType)
		return
	}
	const maxSourceBytes = 32 << 20
	if response.ContentLength > maxSourceBytes {
		fail(w, r, "source image too large", http.StatusRequestEntityTooLarge)
		return
	}
	for _, key := range []string{"Content-Type", "Content-Length", "ETag", "Last-Modified"} {
		if value := response.Header.Get(key); value != "" {
			w.Header().Set(key, value)
		}
	}
	w.Header().Set("Cache-Control", "private, no-store")
	if !relay {
		w.Header().Set("Cache-Control", "public, no-cache, must-revalidate")
		w.Header().Del("Last-Modified")
		if etag := response.Header.Get("ETag"); etag != "" {
			w.Header().Set("ETag", scopedETag(source, etag))
		}
		for _, key := range []string{"Content-Range", "Accept-Ranges"} {
			if value := response.Header.Get(key); value != "" {
				w.Header().Set(key, value)
			}
		}
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(response.StatusCode)
	if r.Method == http.MethodHead {
		return
	}
	// Abort a chunked response if it exceeds the cap, instead of ending a
	// truncated image normally and allowing imagor to cache it as a full image.
	_, err = io.Copy(w, io.LimitReader(response.Body, maxSourceBytes))
	if err != nil {
		panic(http.ErrAbortHandler)
	}
	var extra [1]byte
	if n, err := response.Body.Read(extra[:]); n > 0 || (err != nil && err != io.EOF) {
		panic(http.ErrAbortHandler)
	}
}

func newSourceClient(cfg config.GatewayConfig) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.ResponseHeaderTimeout = cfg.RequestTimeout
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, err
		}
		if len(addresses) == 0 {
			return nil, fmt.Errorf("source has no IP addresses")
		}
		for _, ip := range addresses {
			if !cfg.AllowPrivateSources && !publicIP(ip) {
				return nil, fmt.Errorf("source network not allowed")
			}
		}
		var lastErr error
		for _, ip := range addresses {
			// Dial the checked IP directly. TLS still uses the original hostname.
			conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
			lastErr = err
		}
		return nil, lastErr
	}
	return &http.Client{Transport: transport, Timeout: cfg.RequestTimeout}
}

var blockedNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
}

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.Zone() != "" {
		return false
	}
	for _, prefix := range blockedNetworks {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}
