package server

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStandaloneWorkspaceRequiresSameOriginInBrowser(t *testing.T) {
	api := New(t.TempDir()).Handler()
	for _, tc := range []struct {
		name, host, origin, site string
		status                   int
	}{
		{"browser on local address", "localhost:8080", "http://localhost:8080", "same-origin", http.StatusOK},
		{"local API client", "127.0.0.1:8080", "", "", http.StatusOK},
		{"unrelated origin", "localhost:8080", "https://other.example", "", http.StatusForbidden},
		{"cross-site browser", "localhost:8080", "", "cross-site", http.StatusForbidden},
		{"unrelated name on loopback", "other.example", "", "", http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "http://"+tc.host+"/api/projects", nil)
			local := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8080}
			r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, local))
			r.Header.Set("Origin", tc.origin)
			r.Header.Set("Sec-Fetch-Site", tc.site)
			w := httptest.NewRecorder()
			api.ServeHTTP(w, r)
			if w.Code != tc.status || w.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatalf("standalone API returned %d and CORS %q, want %d without CORS",
					w.Code, w.Header().Get("Access-Control-Allow-Origin"), tc.status)
			}
		})
	}
}
