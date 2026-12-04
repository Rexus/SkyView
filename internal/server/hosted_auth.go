package server

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"runtime"
	"strings"
)

const (
	hostedPasswordRounds = 600_000
	hostedAuthCapacity   = 32
)

var errHostedAuthBusy = errors.New("sign-in verification is busy")

type hostedVerifier struct {
	salt [16]byte
	key  [sha256.Size]byte
}

func validHostedPassword(password string) bool {
	return len(password) >= 24 && len(password) <= 256 && strings.TrimSpace(password) == password
}

func newHostedVerifier(password string) (hostedVerifier, error) {
	var verifier hostedVerifier
	if _, err := rand.Read(verifier.salt[:]); err != nil {
		return verifier, err
	}
	key, err := verifier.derive(password)
	copy(verifier.key[:], key)
	return verifier, err
}

func (v hostedVerifier) derive(password string) ([]byte, error) {
	// PBKDF2-HMAC-SHA256 uses OWASP's recommended work factor for this algorithm.
	return pbkdf2.Key(sha256.New, password, v.salt[:], hostedPasswordRounds, len(v.key))
}

type hostedAccess struct {
	accounts  map[string]hostedAccount
	publicURL string
	admitted  chan struct{}
	workers   chan struct{}
}

func newHostedAccess(accounts map[string]hostedAccount, publicURL string) *hostedAccess {
	return &hostedAccess{
		accounts: accounts, publicURL: publicURL,
		admitted: make(chan struct{}, hostedAuthCapacity),
		workers:  make(chan struct{}, min(4, runtime.GOMAXPROCS(0))),
	}
}

func (h *hostedAccess) verify(ctx context.Context, password string, verifier hostedVerifier) (bool, error) {
	select {
	case h.admitted <- struct{}{}:
		defer func() { <-h.admitted }()
	default:
		return false, errHostedAuthBusy
	}
	select {
	case h.workers <- struct{}{}:
		defer func() { <-h.workers }()
	case <-ctx.Done():
		return false, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	key, err := verifier.derive(password)
	return err == nil && subtle.ConstantTimeCompare(key, verifier.key[:]) == 1, err
}

func (h *hostedAccess) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	setBrowserSecurityHeaders(w.Header())
	w.Header().Set("Strict-Transport-Security", "max-age=31536000")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	if r.URL.Path == "/api/health" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "skyview"})
		return
	}
	if requestOrigin := r.Header.Get("Origin"); requestOrigin != "" && requestOrigin != h.publicURL {
		writeError(w, http.StatusForbidden, "cross-origin request", nil)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		fetchSite := r.Header.Get("Sec-Fetch-Site")
		if fetchSite != "" && fetchSite != "same-origin" {
			writeError(w, http.StatusForbidden, "cross-origin request", nil)
			return
		}
	}
	name, password, supplied := r.BasicAuth()
	if !supplied || !validHostedPassword(password) {
		challengeHosted(w)
		return
	}
	account, exists := h.accounts[name]
	if !exists {
		// Check an equally costly verifier for unknown names so a well-formed
		// credential attempt cannot cheaply distinguish them by timing.
		account = h.accounts["root"]
	}
	valid, err := h.verify(r.Context(), password, account.verifier)
	if errors.Is(err, errHostedAuthBusy) {
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusTooManyRequests, errHostedAuthBusy.Error(), nil)
		return
	}
	if r.Context().Err() != nil {
		return
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "sign-in verification unavailable", nil)
		return
	}
	if !exists || !valid {
		challengeHosted(w)
		return
	}
	account.handler.ServeHTTP(w, r)
}

func challengeHosted(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", "Basic realm=\"SkyView\", charset=\"UTF-8\"")
	writeError(w, http.StatusUnauthorized, "sign in to SkyView", nil)
}
