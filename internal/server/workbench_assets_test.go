package server

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStandaloneCachesOnlyFingerprintedWorkbenchAssets(t *testing.T) {
	app := New(t.TempDir())
	assets, err := fs.ReadDir(distFS, "dist/assets")
	if err != nil {
		t.Fatal(err)
	}
	var bundle string
	for _, file := range assets {
		if name := "assets/" + file.Name(); immutableWorkbenchAsset.MatchString(name) {
			bundle = "/" + name
			break
		}
	}
	if bundle == "" {
		t.Fatal("embedded workbench has no fingerprinted bundle")
	}
	standalone := app.Handler()
	hosted := app.handler("multi-user", "test")
	for _, tc := range []struct {
		name, path, want string
		handler          http.Handler
	}{
		{"project document", "/?project=example", "no-store", standalone},
		{"native bundle", bundle, "private, max-age=31536000, immutable", standalone},
		{"unversioned artwork", "/skyview.svg", "", standalone},
		{"missing bundle", "/assets/missing-12345678.js", "no-store", standalone},
		{"project API", "/api/about", "no-store", standalone},
		{"hosted bundle", bundle, "", hosted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			tc.handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != tc.want {
				t.Fatalf("got status %d and Cache-Control %q", response.Code, response.Header().Get("Cache-Control"))
			}
		})
	}
}
