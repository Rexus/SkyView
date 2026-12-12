package main

import (
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/Rexus/SkyView/internal/server"
)

type transport struct {
	mode     string
	public   *url.URL
	certFile string
	keyFile  string
	localDir string
	proxies  []netip.Prefix
	config   *tls.Config
	hsts     bool
}

func newTransport(mode, accessMode, publicOrigin, certFile, keyFile, localDir, trustedProxies string) (transport, error) {
	t := transport{mode: mode, certFile: certFile, keyFile: keyFile, localDir: localDir}
	if (certFile == "") != (keyFile == "") {
		return t, errors.New("configure both -tls-cert and -tls-key")
	}
	if mode != "https" && certFile != "" {
		return t, errors.New("-tls-cert and -tls-key require -transport https")
	}
	if localDir != "" && (mode != "https" || certFile != "") {
		return t, errors.New("-tls-dir applies only to a generated TLS identity in HTTPS mode")
	}
	if mode != "proxy" && trustedProxies != "" {
		return t, errors.New("-trusted-proxies requires -transport proxy")
	}
	if publicOrigin != "" || accessMode == "multi-user" || mode == "proxy" {
		var err error
		t.public, err = server.PublicHTTPSOrigin(publicOrigin)
		if err != nil {
			return t, err
		}
	}
	switch mode {
	case "https":
	case "http":
		if accessMode != "single-user" {
			return t, errors.New("-transport http is available only in single-user loopback development")
		}
	case "proxy":
		if accessMode != "multi-user" {
			return t, errors.New("-transport proxy requires multi-user mode")
		}
		if trustedProxies != "" {
			for _, value := range strings.Split(trustedProxies, ",") {
				prefix, err := netip.ParsePrefix(strings.TrimSpace(value))
				if err != nil || prefix.Bits() == 0 || prefix.Addr().Is4In6() {
					return t, fmt.Errorf("invalid -trusted-proxies CIDR %q; name only the immediate proxy network", value)
				}
				t.proxies = append(t.proxies, prefix.Masked())
			}
		}
	default:
		return t, errors.New("-transport must be https, proxy or http")
	}
	return t, nil
}

func (t *transport) prepare(workspace, configuredAddress string, bound net.Addr) error {
	if t.mode == "proxy" && len(t.proxies) == 0 {
		if address, ok := bound.(*net.TCPAddr); !ok || !address.IP.IsLoopback() {
			return errors.New("a non-loopback proxy backend requires -trusted-proxies for the immediate proxy peers")
		}
	}
	if t.mode != "https" {
		return nil
	}
	host, _, _ := net.SplitHostPort(configuredAddress)
	if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
		host = ""
	}
	if t.public != nil {
		host = t.public.Hostname()
	}
	now := time.Now()
	var pair tls.Certificate
	var err error
	if t.certFile == "" {
		pair, t.certFile, err = loadLocalCertificate(workspace, t.localDir, host, now)
	} else {
		pair, err = tls.LoadX509KeyPair(t.certFile, t.keyFile)
		if err != nil {
			return fmt.Errorf("load -tls-cert and -tls-key: %w", err)
		}
		err = checkCertificate(pair, host, now)
	}
	if err != nil {
		return err
	}
	t.config = &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}
	return nil
}

func (t transport) wrap(handler http.Handler, basePath string) http.Handler {
	if t.hsts {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
			handler.ServeHTTP(w, r)
		})
	}
	if t.mode != "proxy" {
		return handler
	}
	health := strings.TrimRight(basePath, "/") + "/api/health"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == health && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			handler.ServeHTTP(w, r)
			return
		}
		if !t.trustsProxy(r.RemoteAddr) {
			http.Error(w, "request did not come from a trusted TLS proxy", http.StatusForbidden)
			return
		}
		proto := r.Header.Values("X-Forwarded-Proto")
		if len(proto) != 1 || proto[0] != "https" || !sameHTTPSAuthority(r.Host, t.public.Host) {
			http.Error(w, "connect through the configured HTTPS origin", http.StatusBadRequest)
			return
		}
		handler.ServeHTTP(w, r)
	})
}

func (t *transport) enableHSTS() error {
	if t.mode != "https" || t.certFile == "" || t.public == nil {
		return errors.New("-hsts requires native HTTPS, an operator-supplied certificate and -public-origin")
	}
	host := strings.TrimSuffix(strings.ToLower(t.public.Hostname()), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || net.ParseIP(host) != nil {
		return errors.New("-hsts requires a trusted public DNS hostname")
	}
	t.hsts = true
	return nil
}

func (t transport) redirectServer() (*http.Server, error) {
	if t.mode != "https" || t.public == nil {
		return nil, errors.New("-http-redirect-addr requires -transport https and -public-origin")
	}
	return &http.Server{
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       30 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestAuthority, err := url.Parse("http://" + r.Host)
			if err != nil || requestAuthority.Host != r.Host || requestAuthority.User != nil ||
				!strings.EqualFold(requestAuthority.Hostname(), t.public.Hostname()) ||
				len(r.Header.Values("Forwarded")) != 0 || len(r.Header.Values("X-Forwarded-Host")) != 0 ||
				len(r.Header.Values("X-Forwarded-Proto")) != 0 || len(r.Header.Values("X-Forwarded-Port")) != 0 {
				http.Error(w, "connect directly to the configured HTTPS origin", http.StatusBadRequest)
				return
			}
			target := *t.public
			target.Path, target.RawPath = r.URL.Path, r.URL.RawPath
			target.RawQuery, target.ForceQuery = r.URL.RawQuery, r.URL.ForceQuery
			w.Header().Set("Location", target.String())
			w.WriteHeader(http.StatusPermanentRedirect)
		}),
	}, nil
}

func (t transport) trustsProxy(peer string) bool {
	address, err := netip.ParseAddrPort(peer)
	if err != nil {
		return false
	}
	ip := address.Addr().Unmap().WithZone("")
	if len(t.proxies) == 0 {
		return ip.IsLoopback()
	}
	for _, prefix := range t.proxies {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

func sameHTTPSAuthority(request, expected string) bool {
	normalize := func(authority string) string {
		if _, port, err := net.SplitHostPort(authority); err == nil && port == "443" {
			return strings.TrimSuffix(authority, ":443")
		}
		return authority
	}
	return strings.EqualFold(normalize(request), normalize(expected))
}

func (t transport) scheme() string {
	if t.config != nil {
		return "https"
	}
	return "http"
}

func (t transport) serve(s *http.Server, listener net.Listener) error {
	if t.config != nil {
		return s.ServeTLS(listener, "", "")
	}
	return s.Serve(listener)
}

func (t transport) printDetails() {
	if t.config != nil {
		leaf := t.config.Certificates[0].Leaf
		fmt.Printf("  certificate  %s\n", t.certFile)
		fmt.Printf("  TLS SHA-256  %x (expires %s)\n", sha256.Sum256(leaf.Raw), leaf.NotAfter.Format(time.RFC3339))
	}
	if t.mode == "proxy" {
		fmt.Printf("  public URL   %s (TLS at trusted proxy)\n", t.public)
	}
}
