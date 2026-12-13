// SPDX-License-Identifier: MIT

package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/examples/architecture-storefront/src/internal/httpconfig"
)

func TestRoutesToConfiguredProviders(t *testing.T) {
	catalogue := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/catalogue-v2" || r.URL.Query().Get("sku") != "desk-lamp" {
			t.Errorf("unexpected catalogue request %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"sku":"desk-lamp","title":"Desk lamp","unitPriceMinor":2500,"currency":"SEK"}`))
	}))
	defer catalogue.Close()

	ordering := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/orders-v2" {
			t.Errorf("unexpected order request %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var submission orderSubmission
		if !decodeBody(w, r, &submission, "orderKey", "sku", "quantity") ||
			submission != (orderSubmission{OrderKey: "smoke", SKU: "desk-lamp", Quantity: 2}) {
			t.Errorf("unexpected order payload %+v", submission)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"receiptId":"r-1","orderKey":"smoke","sku":"desk-lamp","quantity":2}`))
	}))
	defer ordering.Close()

	g, err := New(catalogue.URL, httpconfig.Operation{Path: "/catalogue-v2"},
		ordering.URL, httpconfig.Operation{Path: "/orders-v2"})
	if err != nil {
		t.Fatal(err)
	}
	browse := httptest.NewRecorder()
	g.Browse(browse, httptest.NewRequest(http.MethodGet, "/products?sku=desk-lamp", nil))
	if browse.Code != http.StatusOK || !strings.Contains(browse.Body.String(), "Desk lamp") {
		t.Fatalf("catalogue response %d %q", browse.Code, browse.Body)
	}
	order := httptest.NewRecorder()
	g.Submit(order, jsonRequest("/checkout", `{"orderKey":"smoke","sku":"desk-lamp","quantity":2}`))
	if order.Code != http.StatusCreated || !strings.Contains(order.Body.String(), "r-1") {
		t.Fatalf("order response %d %q", order.Code, order.Body)
	}
}

func TestPrivateEventAcceptsIdenticalReplayAndRejectsConflictingReceipt(t *testing.T) {
	var g Gateway
	first := `{"receiptId":"r-1","orderKey":"smoke","sku":"desk-lamp","quantity":2}`
	for i, test := range []struct {
		body string
		code int
	}{
		{first, http.StatusNoContent},
		{first, http.StatusNoContent},
		{strings.Replace(first, "r-1", "r-2", 1), http.StatusConflict},
		{strings.Replace(first, `"quantity":2`, `"quantity":2,"quantity":3`, 1), http.StatusBadRequest},
		{strings.Replace(first, `"quantity":2`, `"quantity":null`, 1), http.StatusBadRequest},
		{strings.Replace(first, `"quantity":2`, `"Quantity":2`, 1), http.StatusBadRequest},
	} {
		response := httptest.NewRecorder()
		g.Receive(response, jsonRequest("/private", test.body))
		if response.Code != test.code {
			t.Errorf("case %d returned %d, want %d", i+1, response.Code, test.code)
		}
	}
	status := httptest.NewRecorder()
	g.Status(status, httptest.NewRequest(http.MethodGet, "/status?orderKey=smoke", nil))
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), "r-1") {
		t.Fatalf("recorded event %d %q", status.Code, status.Body)
	}
}

func jsonRequest(path, body string) *http.Request {
	request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	return request
}
