// SPDX-License-Identifier: MIT

// Package gateway owns the transient projection of received order events.
package gateway

import "sync"

type OrderAccepted struct {
	ReceiptID string `json:"receiptId"`
	OrderKey  string `json:"orderKey"`
	SKU       string `json:"sku"`
	Quantity  int64  `json:"quantity"`
}

type Acceptances struct {
	mu         sync.RWMutex
	byOrderKey map[string]OrderAccepted
}

// Observe accepts repeated delivery of the same event while protecting the
// first receipt identity recorded for an order key.
func (a *Acceptances) Observe(event OrderAccepted) bool {
	if event.OrderKey == "" || event.ReceiptID == "" || event.SKU == "" || event.Quantity <= 0 {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if prior, ok := a.byOrderKey[event.OrderKey]; ok {
		return prior == event
	}
	if a.byOrderKey == nil {
		a.byOrderKey = make(map[string]OrderAccepted)
	}
	a.byOrderKey[event.OrderKey] = event
	return true
}

func (a *Acceptances) Find(orderKey string) (OrderAccepted, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	event, ok := a.byOrderKey[orderKey]
	return event, ok
}
