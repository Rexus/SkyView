package server

import (
	"context"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/Rexus/SkyView"
	"github.com/Rexus/SkyView/internal/standards"
)

var updatesCache struct {
	sync.Mutex
	expires time.Time
	value   standards.ReleaseUpdates
}

func handleReleaseUpdates(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if os.Getenv("SKYVIEW_OFFLINE") == "1" {
		writeJSON(w, http.StatusOK, standards.ReleaseUpdates{Disabled: true})
		return
	}
	updatesCache.Lock()
	if time.Now().After(updatesCache.expires) {
		// This result is shared across accounts and survives the first caller
		// closing the menu. Both upstream requests have a short common deadline.
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		updatesCache.value = standards.DiscoverUpdates(ctx, skyview.Current().Version)
		cancel()
		ttl := 30 * time.Minute
		if updatesCache.value.Published == nil || updatesCache.value.App == nil {
			ttl = 5 * time.Minute
		}
		updatesCache.expires = time.Now().Add(ttl)
	}
	result := updatesCache.value
	updatesCache.Unlock()
	writeJSON(w, http.StatusOK, result)
}
