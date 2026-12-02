package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Rexus/SkyView"
)

func TestAboutShowsAuthenticatedDeploymentAndSharedBuild(t *testing.T) {
	local := New(t.TempDir()).Handler()
	secret := writeTestAccounts(t, "[{\"name\":\"root\",\"password\":\""+testRootPassword+
		"\"},{\"name\":\"alice\",\"password\":\""+testUserPassword+"\"}]")
	hosted, err := NewHosted(t.TempDir(), secret, testPublicURL)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		h                    http.Handler
		name, password, mode string
		account              string
		status               int
	}{
		{local, "", "", "single-user", "local", 200},
		{hosted, "", "", "", "", 401},
		{hosted, "root", testRootPassword, "multi-user", "root", 200},
		{hosted, "alice", testUserPassword, "multi-user", "alice", 200},
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/about", nil)
		if tc.name != "" {
			req.SetBasicAuth(tc.name, tc.password)
		}
		w := httptest.NewRecorder()
		tc.h.ServeHTTP(w, req)
		if w.Code != tc.status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("about status or caching was wrong for %q: %d", tc.name, w.Code)
		}
		if w.Code != http.StatusOK {
			continue
		}
		var out struct {
			Account string
			Mode    string
			Build   skyview.Build
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil ||
			out.Account != tc.account || out.Mode != tc.mode || out.Build != skyview.Current() {
			t.Fatalf("unexpected about data for %q: %+v %v", tc.name, out, err)
		}
		if out.Build.Copyright != "© SkyView" {
			t.Fatalf("unexpected copyright label: %q", out.Build.Copyright)
		}
		for _, file := range []string{"LICENSE", "CREDITS.md"} {
			want, err := skyview.LegalNotices.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodGet, "/"+file, nil)
			if tc.name != "" {
				req.SetBasicAuth(tc.name, tc.password)
			}
			w := httptest.NewRecorder()
			tc.h.ServeHTTP(w, req)
			if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" ||
				w.Body.String() != string(want) {
				t.Fatalf("unexpected notice response for %q: %s returned %d", tc.name, file, w.Code)
			}
		}
	}
}

func TestAboutOnlyExposesWellFormedOperatorImageDigest(t *testing.T) {
	for _, input := range []string{"", "unexpected-config", "sha256:" + strings.Repeat("a", 64)} {
		t.Setenv("SKYVIEW_IMAGE_DIGEST", input)
		w := httptest.NewRecorder()
		aboutHandler("single-user", "local").ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/about", nil))
		var report struct {
			ImageDigest string `json:"imageDigest"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		expected := ""
		if strings.HasPrefix(input, "sha256:") {
			expected = input
		}
		if report.ImageDigest != expected {
			t.Fatalf("image digest = %q, want %q", report.ImageDigest, expected)
		}
	}
}
