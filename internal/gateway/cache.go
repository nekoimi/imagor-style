package gateway

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

func validatorPrefix(target *url.URL) string {
	digest := sha256.Sum256([]byte(target.String()))
	return fmt.Sprintf("is-%x-", digest[:16])
}

func scopedETag(target *url.URL, upstream string) string {
	weak := ""
	if strings.HasPrefix(upstream, "W/") {
		weak = "W/"
	}
	return weak + `"` + validatorPrefix(target) + base64.RawURLEncoding.EncodeToString([]byte(upstream)) + `"`
}

func upstreamETag(target *url.URL, tag string) string {
	tag = strings.TrimPrefix(strings.TrimSpace(tag), "W/")
	prefix := `"` + validatorPrefix(target)
	if !strings.HasPrefix(tag, prefix) || !strings.HasSuffix(tag, `"`) {
		return ""
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimSuffix(strings.TrimPrefix(tag, prefix), `"`))
	if err != nil {
		return ""
	}
	value := string(decoded)
	opaque := strings.TrimPrefix(value, "W/")
	if len(opaque) < 2 || opaque[0] != '"' || opaque[len(opaque)-1] != '"' {
		return ""
	}
	for _, char := range opaque[1 : len(opaque)-1] {
		if char < 0x21 || char == '"' || char == 0x7f {
			return ""
		}
	}
	return value
}

func rewriteValidators(in, out *http.Request, target *url.URL) {
	// An origin modification date cannot identify a style release, so never
	// forward If-Modified-Since from the stable URL to the current rendition.
	var matches []string
	for _, tag := range strings.Split(in.Header.Get("If-None-Match"), ",") {
		if strings.TrimSpace(tag) == "*" {
			matches = []string{"*"}
			break
		}
		if original := upstreamETag(target, tag); original != "" {
			matches = append(matches, original)
		}
	}
	if len(matches) > 0 {
		out.Header.Set("If-None-Match", strings.Join(matches, ", "))
	}
	if value := in.Header.Get("If-Range"); value != "" {
		if original := upstreamETag(target, value); original != "" && !strings.HasPrefix(value, "W/") {
			out.Header.Set("If-Range", original)
		} else {
			out.Header.Del("Range")
		}
	}
}
