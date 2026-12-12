package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestHTTPSDefaultKeepsTrustedIdentity(t *testing.T) {
	workspace := t.TempDir()
	var certificate []byte
	for i := 0; i < 2; i++ {
		config, err := newTransport("https", "single-user", "", "", "", "", "")
		if err != nil {
			t.Fatal(err)
		}
		address, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		if err := config.prepare(workspace, "127.0.0.1:0", address.Addr()); err != nil {
			address.Close()
			t.Fatal(err)
		}
		public, err := os.ReadFile(config.certFile)
		if err != nil || bytes.Contains(public, []byte("PRIVATE KEY")) {
			t.Fatalf("expected certificate-only trust file, got %v", err)
		}
		if i == 0 {
			certificate = public
		} else if !bytes.Equal(public, certificate) {
			t.Fatal("server public key changed across restart")
		}
		if runtime.GOOS != "windows" {
			info, err := os.Stat(filepath.Join(filepath.Dir(config.certFile), privatePEM))
			if err != nil || info.Mode().Perm() != 0o600 {
				t.Fatalf("expected private key mode 0600, got %v: %v", info, err)
			}
		}
		server := &http.Server{TLSConfig: config.config, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.TLS == nil {
				t.Error("request reached the HTTPS handler in cleartext")
			}
			w.WriteHeader(http.StatusNoContent)
		})}
		stopped := make(chan error, 1)
		go func() { stopped <- config.serve(server, address) }()
		base := "https://" + address.Addr().String()
		client := &http.Client{Timeout: 5 * time.Second}
		if response, err := client.Get(base + "/api/health"); err == nil {
			response.Body.Close()
			t.Error("generated certificate was trusted without configuring a trust root")
		}
		roots := x509.NewCertPool()
		if !roots.AppendCertsFromPEM(public) {
			t.Error("could not load generated certificate")
		}
		httpTransport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}
		client.Transport = httpTransport
		response, err := client.Get(base + "/api/health")
		if err != nil {
			t.Error(err)
		} else {
			response.Body.Close()
			if response.StatusCode != http.StatusNoContent || response.TLS.Version < tls.VersionTLS12 {
				t.Errorf("unexpected verified TLS response: %s %d", response.Status, response.TLS.Version)
			}
		}
		httpTransport.CloseIdleConnections()
		server.Close()
		if err := <-stopped; err != http.ErrServerClosed {
			t.Fatal(err)
		}
	}
}

func TestGeneratedCertificateConcurrentStartup(t *testing.T) {
	workspace := t.TempDir()
	var wait sync.WaitGroup
	var results [8]string
	for i := range results {
		wait.Go(func() {
			pair, _, err := loadLocalCertificate(workspace, "", "localhost", time.Now())
			if err != nil {
				t.Error(err)
				return
			}
			results[i] = string(pair.Leaf.Raw)
		})
	}
	wait.Wait()
	for _, result := range results {
		if result == "" || result != results[0] {
			t.Fatal("concurrent first starts did not use the same persistent identity")
		}
	}
}

func TestConfiguredCertificateDiagnostics(t *testing.T) {
	workspace := t.TempDir()
	now := time.Now()
	pair, certFile, err := loadLocalCertificate(workspace, "", "test.skyview.invalid", now)
	if err != nil {
		t.Fatal(err)
	}
	keyFile := filepath.Join(filepath.Dir(certFile), privatePEM)
	config, err := newTransport("https", "multi-user", "https://test.skyview.invalid", certFile, keyFile, "", "")
	if err != nil {
		t.Fatal(err)
	}
	address := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8081}
	if err := config.prepare(workspace, "127.0.0.1:8081", address); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pair.Leaf.Raw, config.config.Certificates[0].Leaf.Raw) {
		t.Fatal("server ignored the configured certificate")
	}
	if err := checkCertificate(pair, "unknown.skyview.invalid", now); err == nil || !strings.Contains(err.Error(), "does not cover") {
		t.Fatalf("expected hostname diagnostics, got %v", err)
	}
	if err := checkCertificate(pair, "localhost", now.AddDate(2, 0, 0)); err == nil || !strings.Contains(err.Error(), "not valid") {
		t.Fatalf("expected expiry diagnostics, got %v", err)
	}
	config.keyFile = certFile
	if err := config.prepare(workspace, "127.0.0.1:8081", address); err == nil || !strings.Contains(err.Error(), "load -tls-cert and -tls-key") {
		t.Fatalf("expected invalid key diagnostics, got %v", err)
	}
	if _, err := newTransport("http", "multi-user", "https://test.skyview.invalid", "", "", "", ""); err == nil {
		t.Fatal("hosted credentials would be sent over cleartext HTTP")
	}
}

func TestGeneratedCertificateInNestedConfiguredDirectory(t *testing.T) {
	workspace := t.TempDir()
	directory := filepath.Join(t.TempDir(), "nested", "tls")
	_, certificate, err := loadLocalCertificate(workspace, directory, "localhost", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if certificate != filepath.Join(directory, publicPEM) {
		t.Fatalf("certificate published outside the configured directory: %s", certificate)
	}
	if _, err := os.Stat(filepath.Join(workspace, ".skyview", "tls")); !os.IsNotExist(err) {
		t.Fatalf("unexpected default TLS directory: %v", err)
	}
	if runtime.GOOS != "windows" {
		for _, path := range []string{filepath.Dir(directory), directory} {
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm() != 0o700 {
				t.Fatalf("expected private TLS directory %s, got %v: %v", path, info, err)
			}
		}
	}
}

func TestHTTPSRedirectPreservesPathAndUsesConfiguredOrigin(t *testing.T) {
	config, err := newTransport("https", "single-user", "https://test.skyview.invalid:8443", "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	redirect, err := config.redirectServer()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, host, header, value string
		status                    int
	}{
		{"configured host on HTTP port", "test.skyview.invalid:8080", "", "", http.StatusPermanentRedirect},
		{"different host", "different.invalid", "", "", http.StatusBadRequest},
		{"user info in host", "other.invalid@test.skyview.invalid", "", "", http.StatusBadRequest},
		{"forwarded authority", "test.skyview.invalid", "Forwarded", "host=different.invalid", http.StatusBadRequest},
		{"forwarded host", "test.skyview.invalid", "X-Forwarded-Host", "different.invalid", http.StatusBadRequest},
		{"forwarded TLS request", "test.skyview.invalid", "X-Forwarded-Proto", "https", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/skyview/api/draft%2Fname?view=model%2Fcontext", strings.NewReader("unforwarded body"))
			request.Host = tc.host
			if tc.header != "" {
				request.Header.Set(tc.header, tc.value)
			}
			response := httptest.NewRecorder()
			redirect.Handler.ServeHTTP(response, request)
			if response.Code != tc.status {
				t.Fatalf("got HTTP %d want %d", response.Code, tc.status)
			}
			location := response.Header().Get("Location")
			if tc.status == http.StatusPermanentRedirect {
				if location != "https://test.skyview.invalid:8443/skyview/api/draft%2Fname?view=model%2Fcontext" || response.Body.Len() != 0 {
					t.Fatalf("unexpected redirect destination or body: %q, %q", location, response.Body)
				}
			} else if location != "" {
				t.Fatalf("rejected request received a redirect to %q", location)
			}
			if response.Header().Get("Set-Cookie") != "" || response.Header().Get("Strict-Transport-Security") != "" {
				t.Fatal("the cleartext listener issued a cookie or HSTS header")
			}
		})
	}
}

func TestHTTPSRedirectRequiresNativeTLSAndPublicOrigin(t *testing.T) {
	for _, tc := range []struct{ mode, access, public string }{
		{"https", "single-user", ""},
		{"http", "single-user", "https://test.skyview.invalid"},
		{"proxy", "multi-user", "https://test.skyview.invalid"},
	} {
		config, err := newTransport(tc.mode, tc.access, tc.public, "", "", "", "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := config.redirectServer(); err == nil {
			t.Errorf("unexpected redirect for mode %s with origin %q", tc.mode, tc.public)
		}
	}
}

func TestHSTSRequiresExplicitNativeCertificateAndDNSOrigin(t *testing.T) {
	config, err := newTransport("https", "single-user", "https://test.skyview.invalid", "server.crt", "server.key", "", "")
	if err != nil {
		t.Fatal(err)
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	request := httptest.NewRequest(http.MethodGet, "https://test.skyview.invalid", nil)
	response := httptest.NewRecorder()
	config.wrap(handler, "").ServeHTTP(response, request)
	if response.Header().Get("Strict-Transport-Security") != "" {
		t.Fatal("HSTS was enabled by default")
	}
	if err := config.enableHSTS(); err != nil {
		t.Fatal(err)
	}
	response = httptest.NewRecorder()
	config.wrap(handler, "").ServeHTTP(response, request)
	if response.Header().Get("Strict-Transport-Security") != "max-age=31536000" {
		t.Fatal("HSTS was not set after explicit enablement")
	}
	for _, tc := range []struct{ access, mode, public, cert, key string }{
		{"single-user", "https", "https://test.skyview.invalid", "", ""},
		{"single-user", "https", "https://localhost", "server.crt", "server.key"},
		{"single-user", "https", "https://[::1]", "server.crt", "server.key"},
		{"multi-user", "proxy", "https://test.skyview.invalid", "", ""},
		{"single-user", "http", "https://test.skyview.invalid", "", ""},
	} {
		config, err := newTransport(tc.mode, tc.access, tc.public, tc.cert, tc.key, "", "")
		if err != nil {
			t.Fatal(err)
		}
		if err := config.enableHSTS(); err == nil {
			t.Errorf("unexpected HSTS with mode %s, origin %s and cert %q", tc.mode, tc.public, tc.cert)
		}
	}
}

func TestProxyKeepsTransportBoundary(t *testing.T) {
	config, err := newTransport("proxy", "multi-user", "https://test.skyview.invalid", "", "", "", "192.0.2.0/24")
	if err != nil {
		t.Fatal(err)
	}
	handler := config.wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}), "/skyview")
	for _, tc := range []struct {
		path, host, peer string
		protocol         []string
		status           int
	}{
		{"/skyview/api/health", "10.0.0.2", "10.0.0.1:5000", nil, 204},
		{"/skyview/api/projects", "test.skyview.invalid:443", "192.0.2.4:5000", []string{"https"}, 204},
		{"/skyview/api/projects", "test.skyview.invalid", "10.0.0.1:5000", []string{"https"}, 403},
		{"/skyview/api/projects", "test.skyview.invalid", "192.0.2.4:5000", nil, 400},
		{"/skyview/api/projects", "test.skyview.invalid", "192.0.2.4:5000", []string{"https", "http"}, 400},
		{"/skyview/api/projects", "unrelated.invalid", "192.0.2.4:5000", []string{"https"}, 400},
	} {
		request := httptest.NewRequest(http.MethodGet, "http://"+tc.host+tc.path, nil)
		request.RemoteAddr = tc.peer
		request.Header["X-Forwarded-Proto"] = tc.protocol
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != tc.status {
			t.Errorf("%s %s via %s: got HTTP %d want %d", tc.host, tc.path, tc.peer, response.Code, tc.status)
		}
	}
}

func TestTrustedTLSProxyPassesWebSocketUpgrade(t *testing.T) {
	origin, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer origin.Close()
	backend := httptest.NewUnstartedServer(nil)
	defer backend.Close()
	config, err := newTransport("proxy", "multi-user", "https://"+origin.Addr().String(), "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		t.Fatal(err)
	}
	clientKey := base64.StdEncoding.EncodeToString(nonce[:])
	// RFC 6455 specifies SHA-1 for the WebSocket handshake response.
	acceptHash := sha1.Sum([]byte(clientKey + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	accept := base64.StdEncoding.EncodeToString(acceptHash[:])
	backend.Config.Handler = config.wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Upgrade") != "websocket" || r.Header.Get("Origin") != config.public.String() ||
			r.Header.Get("Sec-WebSocket-Key") != clientKey {
			http.Error(w, "incorrect WebSocket upgrade headers", http.StatusBadRequest)
			return
		}
		connection, stream, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer connection.Close()
		fmt.Fprintf(stream, "HTTP/1.1 101 Switching Protocols\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Accept: %s\r\n\r\n", accept)
		if err := stream.Flush(); err != nil {
			t.Error(err)
		}
	}), "")
	backend.Start()
	upstream, err := url.Parse(backend.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := &httputil.ReverseProxy{Rewrite: func(request *httputil.ProxyRequest) {
		request.SetURL(upstream)
		request.Out.Host = request.In.Host
		request.SetXForwarded()
	}}
	keyPair, _, err := loadLocalCertificate(t.TempDir(), "", "127.0.0.1", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	edge := &http.Server{Handler: proxy, TLSConfig: &tls.Config{Certificates: []tls.Certificate{keyPair}, MinVersion: tls.VersionTLS12}}
	defer edge.Close()
	go edge.ServeTLS(origin, "", "")
	pool := x509.NewCertPool()
	pool.AddCert(keyPair.Leaf)
	client, err := tls.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second}, "tcp", origin.Addr().String(), &tls.Config{RootCAs: pool})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if err := client.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintf(client, "GET /synthetic-upgrade HTTP/1.1\r\nHost: %s\r\nOrigin: %s\r\nConnection: Upgrade\r\nUpgrade: websocket\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n", config.public.Host, config.public, clientKey); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(client), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusSwitchingProtocols || response.Header.Get("Sec-WebSocket-Accept") != accept {
		t.Fatalf("TLS ingress did not preserve the synthetic WebSocket upgrade: %s", response.Status)
	}
}
