package server

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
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
	origin, err := url.Parse(publicURL)
	if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil ||
		origin.Path != "" || origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" ||
		publicURL != "https://"+origin.Host {
		return nil, fmt.Errorf("SKYVIEW_PUBLIC_URL must be an HTTPS origin without a trailing slash")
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
	apps := make([]*Server, 0, len(accounts))
	for _, name := range slices.Sorted(maps.Keys(accounts)) {
		account := accounts[name]
		root := workspace
		if name != "root" {
			root, err = projects.Resolve(workspace, ".skyview/users/"+name)
			if err != nil {
				return nil, fmt.Errorf("account workspace %q: %w", name, err)
			}
		}
		app := newServer(root, native)
		app.standardProfiles = profiles
		if err := app.ensureWorkspace(); err != nil {
			return nil, fmt.Errorf("initialize workspace for %q: %w", name, err)
		}
		account.handler = app.handler(false, "multi-user", name)
		accounts[name] = account
		apps = append(apps, app)
	}
	if ctx != nil {
		startSourceIndexing(ctx, apps)
	}
	return newHostedAccess(accounts, publicURL), nil
}
