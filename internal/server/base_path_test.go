package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWorkbenchAtConfiguredBasePath(t *testing.T) {
	h, err := WithBasePath(New(t.TempDir()).Handler(), "/tools/skyview")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, contains string
		status         int
	}{
		{"/tools/skyview?project=workspace", "", http.StatusPermanentRedirect},
		{"/tools/skyview/?project=workspace", `<base href="/tools/skyview/">`, http.StatusOK},
		{"/tools/skyview/project/one", `<base href="/tools/skyview/">`, http.StatusOK},
		{"/tools/skyview/skyview.svg", "<svg", http.StatusOK},
		{"/tools/skyview/api/about", `"build":`, http.StatusOK},
		{"/tools/skyview/api/help", "## Open a project", http.StatusOK},
		{"/tools/skyview/CREDITS.md", "[@Rexus]", http.StatusOK},
		{"/api/about", "", http.StatusNotFound},
		{"/tools/skyview-other/api/about", "", http.StatusNotFound},
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != tc.status || !strings.Contains(w.Body.String(), tc.contains) {
			t.Errorf("%s returned %d, want %d containing %q", tc.path, w.Code, tc.status, tc.contains)
		}
		if tc.path == "/tools/skyview/api/help" && strings.Contains(w.Body.String(), "## Sign in to hosted SkyView") {
			t.Error("the standalone guide exposed hosted workflows")
		}
		if tc.status == http.StatusPermanentRedirect && w.Header().Get("Location") != "/tools/skyview/?project=workspace" {
			t.Errorf("unexpected Location: %q", w.Header().Get("Location"))
		}
	}
	for _, invalid := range []string{"//other.host", "tools", "/a/../b", "/a/", "/%2fother", `/a"<script>`} {
		if _, err := WithBasePath(h, invalid); err == nil {
			t.Errorf("accepted invalid prefix %q", invalid)
		}
	}
}
