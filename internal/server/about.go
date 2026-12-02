package server

import (
	"net/http"
	"os"
	"regexp"

	"github.com/Rexus/SkyView"
)

var imageDigestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func aboutHandler(mode, account string) http.HandlerFunc {
	digest := os.Getenv("SKYVIEW_IMAGE_DIGEST")
	if !imageDigestPattern.MatchString(digest) {
		digest = ""
	}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, struct {
			Build       skyview.Build `json:"build"`
			Mode        string        `json:"mode"`
			Account     string        `json:"account"`
			ImageDigest string        `json:"imageDigest,omitempty"`
		}{skyview.Current(), mode, account, digest})
	}
}

func legalNoticeHandler(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		http.ServeFileFS(w, r, skyview.LegalNotices, name)
	}
}
