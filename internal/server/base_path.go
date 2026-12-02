package server

import (
	"context"
	"fmt"
	"net/http"
	"path"
	"regexp"
	"strings"
)

type basePathKey struct{}

var basePathPattern = regexp.MustCompile(`^(/[[:alnum:]_.~-]+)+$`)

// WithBasePath mounts the whole application under an optional URL prefix.
// The reverse proxy forwards requests with that prefix intact.
func WithBasePath(app http.Handler, base string) (http.Handler, error) {
	if base == "" || base == "/" {
		return app, nil
	}
	if !basePathPattern.MatchString(base) || path.Clean(base) != base {
		return nil, fmt.Errorf("base path must be a URL path such as /skyview without a trailing slash")
	}
	prefixed := http.StripPrefix(base, app)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == base && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			to := base + "/"
			if r.URL.RawQuery != "" {
				to += "?" + r.URL.RawQuery
			}
			http.Redirect(w, r, to, http.StatusPermanentRedirect)
			return
		}
		if !strings.HasPrefix(r.URL.Path, base+"/") {
			http.NotFound(w, r)
			return
		}
		prefixed.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), basePathKey{}, base)))
	}), nil
}
