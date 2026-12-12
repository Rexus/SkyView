package server

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
)

var accountName = regexp.MustCompile("^[a-z][a-z0-9-]{0,31}$")

type hostedAccount struct {
	verifier hostedVerifier
	handler  http.Handler
}

// NewHosted protects every application route and gives each authenticated user
// a separate catalog and storage root. The initial root account adopts the
// previous deployment's workspace in place.
func NewHosted(workspace, accountsFile, publicURL string) (http.Handler, error) {
	return newHosted(nil, workspace, accountsFile, publicURL)
}

// NewHostedWithIndexing also prepares each account's saved indexes until ctx ends.
func NewHostedWithIndexing(ctx context.Context, workspace, accountsFile, publicURL string) (http.Handler, error) {
	return newHosted(ctx, workspace, accountsFile, publicURL)
}

func newHosted(ctx context.Context, workspace, accountsFile, publicURL string) (http.Handler, error) {
	if _, err := PublicHTTPSOrigin(publicURL); err != nil {
		return nil, err
	}
	if accountsFile == "" {
		return nil, fmt.Errorf("SKYVIEW_ACCOUNTS_FILE is required in multi-user mode")
	}
	raw, err := os.ReadFile(accountsFile)
	if err != nil {
		return nil, fmt.Errorf("read account secret: %w", err)
	}
	var entries []struct{ Name, Password string }
	err = json.Unmarshal(raw, &entries)
	clear(raw)
	if err != nil {
		return nil, fmt.Errorf("account secret must be a JSON array of name and password entries")
	}
	accounts := make(map[string]hostedAccount, len(entries))
	for i := range entries {
		entry := &entries[i]
		if !accountName.MatchString(entry.Name) || !projects.Relative(entry.Name) {
			return nil, fmt.Errorf("account names must be portable lowercase usernames")
		}
		if !validHostedPassword(entry.Password) {
			return nil, fmt.Errorf("account %q requires a generated password of 24–256 characters", entry.Name)
		}
		if _, exists := accounts[entry.Name]; exists {
			return nil, fmt.Errorf("duplicate account %q", entry.Name)
		}
		verifier, err := newHostedVerifier(entry.Password)
		entry.Password = ""
		if err != nil {
			return nil, fmt.Errorf("initialize verifier for account %q: %w", entry.Name, err)
		}
		accounts[entry.Name] = hostedAccount{verifier: verifier}
	}
	if _, ok := accounts["root"]; !ok {
		return nil, fmt.Errorf("multi-user mode requires the root account")
	}
	// Share the process-wide limit on concurrent native Java checks across accounts.
	native := standards.NewRunner(standards.DefaultHome(), os.Getenv("SKYVIEW_SYSML_JAVA"))
	profiles, err := native.LoadProfiles(os.Getenv("SKYVIEW_SYSML_PROFILES"))
	if err != nil {
		return nil, fmt.Errorf("standards bundles: %w", err)
	}
	catalog, err := openOperatorWorkspace(workspace)
	if err != nil {
		return nil, fmt.Errorf("open hosted workspace: %w", err)
	}
	defer catalog.Close()
	apps := make([]*Server, 0, len(accounts))
	for _, name := range slices.Sorted(maps.Keys(accounts)) {
		account := accounts[name]
		if err := seedHostedWorkspace(catalog, name); err != nil {
			return nil, fmt.Errorf("initialize workspace for %q: %w", name, err)
		}
		root := workspace
		if name != "root" {
			root = filepath.Join(workspace, ".skyview", "users", name)
		}
		app := newServer(root, native)
		app.standardProfiles = profiles
		account.handler = app.handler("multi-user", name)
		accounts[name] = account
		apps = append(apps, app)
	}
	if ctx != nil {
		startSourceIndexing(ctx, apps)
	}
	return newHostedAccess(accounts, publicURL), nil
}

// PublicHTTPSOrigin validates the operator-selected origin independently of request headers.
func PublicHTTPSOrigin(value string) (*url.URL, error) {
	origin, err := url.Parse(value)
	if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || value != "https://"+origin.Host {
		return nil, fmt.Errorf("-public-origin (SKYVIEW_PUBLIC_URL) must be an HTTPS origin without a trailing slash")
	}
	return origin, nil
}

func seedHostedWorkspace(catalog *os.Root, name string) error {
	if name == "root" {
		return seedWorkspace(catalog)
	}
	parent := catalog
	for _, directory := range []string{".skyview", "users", name} {
		if err := parent.Mkdir(directory, 0o700); err != nil && !os.IsExist(err) {
			return err
		}
		child, err := (projects.Directory{Root: parent, Child: directory}).Open()
		if err != nil {
			return err
		}
		defer child.Close()
		parent = child
	}
	return seedWorkspace(parent)
}
