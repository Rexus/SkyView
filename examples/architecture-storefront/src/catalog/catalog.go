// SPDX-License-Identifier: MIT

// Package catalog owns the storefront's synthetic catalogue.
package catalog

import (
	"encoding/json"
	"net/http"
	"net/url"
)

type Entry struct {
	SKU            string `json:"sku"`
	Title          string `json:"title"`
	UnitPriceMinor int64  `json:"unitPriceMinor"`
	Currency       string `json:"currency"`
}

func Query(w http.ResponseWriter, r *http.Request) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(query) != 1 || len(query["sku"]) != 1 || query["sku"][0] == "" {
		http.Error(w, "expected a single sku", http.StatusBadRequest)
		return
	}
	entry, found := Lookup(query["sku"][0])
	if !found {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(entry)
}

func Lookup(sku string) (Entry, bool) {
	if sku != "desk-lamp" {
		return Entry{}, false
	}
	return Entry{
		SKU:            "desk-lamp",
		Title:          "Desk lamp",
		UnitPriceMinor: 2500,
		Currency:       "SEK",
	}, true
}
