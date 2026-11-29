package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
)

func TestNativeDraftSnapshotPreservesProjectAndIsolation(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	s.native = standards.NewRunner(t.TempDir(), "java")
	s.writeFile("Draft.sysml", "package Saved;")
	nested := filepath.Join(root, "projects", "unrelated")
	os.MkdirAll(nested, 0755)
	os.WriteFile(filepath.Join(nested, "Sibling.sysml"), []byte("package Sibling;"), 0644)
	draft := "package Unsaved;"
	files, err := s.nativeSnapshot("Draft.sysml", &draft)
	if err != nil || files["Draft.sysml"] != draft {
		t.Fatalf("snapshot: %v %v", files, err)
	}
	for name := range files {
		if name == "projects/unrelated/Sibling.sysml" {
			t.Fatal("legacy root included another project")
		}
	}
	got, _ := s.readFile("Draft.sysml")
	if got != "package Saved;" {
		t.Fatal("draft was saved")
	}
	body, _ := json.Marshal(map[string]string{"content": draft})
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/api/files/Draft.sysml/validate-native", bytes.NewReader(body)))
	var result standards.Result
	if err = json.Unmarshal(rr.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if rr.Code != 200 || result.Status != "unavailable" || result.Error == "" || result.SourceSHA256 != standards.SnapshotHash(files) {
		t.Fatalf("misleading missing-tool result: %s", rr.Body.String())
	}
}

func TestStandardsMissingPinAndOfflineDiscovery(t *testing.T) {
	t.Setenv("SKYVIEW_OFFLINE", "1")
	s := newServer(t.TempDir(), nil)
	pin := standardsPin{Release: "2025-12", Lock: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}
	raw, _ := json.Marshal(pin)
	if err := os.WriteFile(filepath.Join(s.workspace, standardsFile), raw, 0644); err != nil {
		t.Fatal(err)
	}
	mux := s.Handler()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/projects/workspace/standards", nil))
	var got projectStandards
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.State != "unavailable" ||
		got.Bundle.Release != pin.Release || got.LockSHA256 != pin.Lock {
		t.Fatalf("missing pin was replaced by the default: %s", rec.Body)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/standards/updates", nil))
	var updates standards.ReleaseUpdates
	if err := json.Unmarshal(rec.Body.Bytes(), &updates); err != nil || !updates.Disabled ||
		updates.Published != nil || updates.App != nil {
		t.Fatalf("offline update state is misleading: %s", rec.Body)
	}
}

func TestCheckedBundleSelectionPreservesProject(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires the installed pinned checker")
	}
	s := newServer(t.TempDir(), standards.NewRunner(standards.DefaultHome(), "java"))
	target := standards.Pinned().Version
	for _, fixture := range []struct {
		name, source string
		want         int
	}{
		{"invalid", "package Invalid { part usage : MissingType; }", http.StatusUnprocessableEntity},
		{"valid", "package Valid { part def Controller; }", http.StatusOK},
	} {
		info, err := projects.Create(s.projectRoot(), projects.Manifest{Name: fixture.name},
			map[string][]byte{"Model.sysml": []byte(fixture.source)})
		if err != nil {
			t.Fatal(err)
		}
		request, _ := json.Marshal(map[string]string{"release": target})
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/api/projects/"+info.ID+"/standards", bytes.NewReader(request)))
		if rec.Code != fixture.want {
			t.Fatalf("%s status %d: %s", fixture.name, rec.Code, rec.Body)
		}
		path := filepath.Join(s.projectRoot(), info.ID)
		content, err := os.ReadFile(filepath.Join(path, "Model.sysml"))
		if err != nil || string(content) != fixture.source {
			t.Fatalf("standards selection changed %s source", fixture.name)
		}
		pin, err := os.ReadFile(filepath.Join(path, standardsFile))
		if fixture.want != http.StatusOK && !os.IsNotExist(err) {
			t.Fatalf("failed selection wrote a pin: %s", pin)
		}
		if fixture.want == http.StatusOK {
			var stored standardsPin
			if err != nil || json.Unmarshal(pin, &stored) != nil || stored.Release != target || stored.Lock != s.native.LockSHA256() {
				t.Fatalf("successful selection did not persist exact lock: %s", pin)
			}
		}
	}
}

func TestStandardsFooterIdentityReportsUnavailableTruthfully(t *testing.T) {
	s := New(t.TempDir())
	s.native = standards.NewRunner(t.TempDir(), "java")
	rr := httptest.NewRecorder()
	s.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/standards", nil))
	var info standards.Identity
	if err := json.Unmarshal(rr.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if rr.Code != 200 || info.State != "unavailable" || info.Error == "" || info.Release.Version != standards.Pinned().Version || info.LockSHA256 == "" || info.AdapterSHA256 == "" {
		t.Fatalf("misleading identity: %s", rr.Body.String())
	}
	if rr.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("live version result can become stale in cache")
	}
}
