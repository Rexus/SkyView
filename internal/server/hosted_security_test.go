package server

import (
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenOperatorWorkspaceCreatesTheRequestedDirectory(t *testing.T) {
	workspace := filepath.Join(t.TempDir(), "parent", "workspace")
	root, err := openOperatorWorkspace(workspace + string(os.PathSeparator))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	expected, err := os.Stat(workspace)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(expected, opened) {
		t.Fatalf("opened a different workspace: %v", err)
	}
}

func TestHostedWorkspaceRejectsAliasedAccount(t *testing.T) {
	workspace := t.TempDir()
	users := filepath.Join(workspace, ".skyview", "users")
	if err := os.MkdirAll(users, 0o700); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(users, "bob")
	if err := os.Mkdir(other, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(users, "alice")); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	root, err := os.OpenRoot(workspace)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := seedHostedWorkspace(root, "alice"); err == nil {
		t.Fatal("aliased account directory was accepted")
	}
	if entries, err := os.ReadDir(other); err != nil || len(entries) != 0 {
		t.Fatalf("account initialization wrote to the other workspace: %v, %v", entries, err)
	}
}

func TestHostedAccountIsolationThroughHTTPSIngress(t *testing.T) {
	workspace := t.TempDir()
	const source = "package RootOnly;"
	if err := os.WriteFile(filepath.Join(workspace, "root-only.sysml"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	accounts := writeTestAccounts(t, "[{\"name\":\"root\",\"password\":\""+testRootPassword+
		"\"},{\"name\":\"alice\",\"password\":\""+testUserPassword+"\"}]")
	backend := httptest.NewUnstartedServer(nil)
	backendURL := &url.URL{Scheme: "http", Host: backend.Listener.Addr().String()}
	ingress := httptest.NewUnstartedServer(httputil.NewSingleHostReverseProxy(backendURL))
	ingress.TLS = &tls.Config{MinVersion: tls.VersionTLS12}
	ingress.StartTLS()
	defer ingress.Close()
	handler, err := NewHosted(workspace, accounts, ingress.URL)
	if err != nil {
		t.Fatal(err)
	}
	backend.Config.Handler = handler
	backend.Start()
	defer backend.Close()

	request := func(user, password string, status int) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, ingress.URL+"/api/files/root-only.sysml/download", nil)
		if err != nil {
			t.Fatal(err)
		}
		if user != "" {
			req.SetBasicAuth(user, password)
		}
		resp, err := ingress.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { resp.Body.Close() })
		if resp.StatusCode != status || resp.TLS == nil || resp.TLS.Version < tls.VersionTLS12 {
			t.Fatalf("HTTPS ingress returned %d for %q, want %d over TLS", resp.StatusCode, user, status)
		}
		if resp.Header.Get("Strict-Transport-Security") == "" || resp.Header.Get("Cache-Control") != "no-store" {
			t.Fatal("HTTPS ingress omitted hosted response protections")
		}
		if resp.Header.Get("Cross-Origin-Opener-Policy") != "same-origin" ||
			resp.Header.Get("Cross-Origin-Resource-Policy") != "same-origin" ||
			resp.Header.Get("Permissions-Policy") == "" {
			t.Fatal("hosted response omitted browser isolation policies")
		}
		return resp
	}
	anonymous := request("", "", http.StatusUnauthorized)
	if anonymous.Header.Get("WWW-Authenticate") == "" {
		t.Fatal("anonymous client did not receive the sign-in challenge")
	}
	request("alice", testUserPassword, http.StatusNotFound)
	root := request("root", testRootPassword, http.StatusOK)
	data, err := io.ReadAll(root.Body)
	if err != nil || string(data) != source {
		t.Fatalf("root account could not read its own source: %q, %v", data, err)
	}
}
