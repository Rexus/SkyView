// SPDX-License-Identifier: MIT

package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/Rexus/SkyView/examples/architecture-storefront/src/internal/httpconfig"
)

const requestLimit = 8 << 10

type Gateway struct {
	catalogue   url.URL
	ordering    url.URL
	transport   *http.Transport
	acceptances Acceptances
}

func New(catalogueOrigin string, catalogue httpconfig.Operation, orderingOrigin string, ordering httpconfig.Operation) (*Gateway, error) {
	catalogueURL, err := providerURL(catalogueOrigin, catalogue.Path)
	if err != nil {
		return nil, fmt.Errorf("catalogue origin: %w", err)
	}
	orderingURL, err := providerURL(orderingOrigin, ordering.Path)
	if err != nil {
		return nil, fmt.Errorf("ordering origin: %w", err)
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &Gateway{
		catalogue: catalogueURL,
		ordering:  orderingURL,
		transport: transport,
	}, nil
}

func providerURL(origin, route string) (url.URL, error) {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Scheme != "http" || parsed.Hostname() == "" || parsed.User != nil ||
		(parsed.Path != "" && parsed.Path != "/") || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" {
		return url.URL{}, fmt.Errorf("expected an explicit HTTP service origin")
	}
	port, err := strconv.Atoi(parsed.Port())
	if err != nil || port < 1 || port > 65535 {
		return url.URL{}, fmt.Errorf("expected a service port in 1..65535")
	}
	parsed.Path = route
	return *parsed, nil
}

func (g *Gateway) Browse(w http.ResponseWriter, r *http.Request) {
	sku, ok := singleQuery(r, "sku")
	if !ok {
		http.Error(w, "expected one sku", http.StatusBadRequest)
		return
	}
	g.forward(w, r, g.catalogue, url.Values{"sku": {sku}}, nil, http.StatusOK, http.StatusNotFound, http.StatusBadRequest)
}

type orderSubmission struct {
	OrderKey string `json:"orderKey"`
	SKU      string `json:"sku"`
	Quantity int64  `json:"quantity"`
}

func (g *Gateway) Submit(w http.ResponseWriter, r *http.Request) {
	var order orderSubmission
	if !decodeBody(w, r, &order, "orderKey", "sku", "quantity") || order.OrderKey == "" || order.SKU == "" {
		http.Error(w, "invalid order submission", http.StatusBadRequest)
		return
	}
	body, _ := json.Marshal(order)
	g.forward(w, r, g.ordering, nil, body, http.StatusCreated, http.StatusBadRequest,
		http.StatusConflict, http.StatusServiceUnavailable)
}

func (g *Gateway) Receive(w http.ResponseWriter, r *http.Request) {
	var event OrderAccepted
	if !decodeBody(w, r, &event, "receiptId", "orderKey", "sku", "quantity") ||
		event.ReceiptID == "" || event.OrderKey == "" || event.SKU == "" || event.Quantity <= 0 {
		http.Error(w, "invalid order event", http.StatusBadRequest)
		return
	}
	if !g.acceptances.Observe(event) {
		http.Error(w, "order key already has a different acceptance", http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (g *Gateway) Status(w http.ResponseWriter, r *http.Request) {
	key, ok := singleQuery(r, "orderKey")
	if !ok {
		http.Error(w, "expected one orderKey", http.StatusBadRequest)
		return
	}
	event, found := g.acceptances.Find(key)
	if !found {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(event)
}

func (g *Gateway) forward(w http.ResponseWriter, r *http.Request, provider url.URL, query url.Values, body []byte, success int, failures ...int) {
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, r.Method, provider.String(), bytes.NewReader(body))
	if err != nil {
		http.Error(w, "service request unavailable", http.StatusBadGateway)
		return
	}
	// The configured provider determines the destination. Shopper input is query data.
	request.URL.RawQuery = query.Encode()
	request.Header.Set("Accept", "application/json")
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	destination := *request.URL
	destination.RawQuery = ""
	if destination != g.catalogue && destination != g.ordering {
		http.Error(w, "service destination unavailable", http.StatusBadGateway)
		return
	}
	// Make one transport request to the configured endpoint without following redirects.
	response, err := g.transport.RoundTrip(request)
	if err != nil {
		http.Error(w, "service unavailable", http.StatusBadGateway)
		return
	}
	defer response.Body.Close()
	if response.StatusCode != success {
		for _, allowed := range failures {
			if response.StatusCode == allowed {
				http.Error(w, http.StatusText(allowed), allowed)
				return
			}
		}
		http.Error(w, "unexpected service status", http.StatusBadGateway)
		return
	}
	payload, err := io.ReadAll(io.LimitReader(response.Body, requestLimit+1))
	contentType, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || len(payload) > requestLimit || contentType != "application/json" || !json.Valid(payload) {
		http.Error(w, "invalid service response", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(success)
	_, _ = w.Write(payload)
}

func singleQuery(r *http.Request, field string) (string, bool) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(query) != 1 || len(query[field]) != 1 {
		return "", false
	}
	value := query.Get(field)
	return value, value != "" && len(value) <= 128
}

func decodeBody(w http.ResponseWriter, r *http.Request, target any, names ...string) bool {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/json" {
		return false
	}
	reader := http.MaxBytesReader(w, r.Body, requestLimit)
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil {
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	first, err := decoder.Token()
	if err != nil || first != json.Delim('{') {
		return false
	}
	fields := make(map[string]bool, len(names))
	for _, name := range names {
		fields[name] = true
	}
	for decoder.More() {
		token, err := decoder.Token()
		if name, ok := token.(string); err != nil || !ok || !fields[name] {
			return false
		} else {
			delete(fields, name)
		}
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil || bytes.Equal(value, []byte("null")) {
			return false
		}
	}
	if last, err := decoder.Token(); err != nil || last != json.Delim('}') || len(fields) != 0 {
		return false
	}
	return errors.Is(decoder.Decode(new(json.RawMessage)), io.EOF) && json.Unmarshal(data, target) == nil
}
