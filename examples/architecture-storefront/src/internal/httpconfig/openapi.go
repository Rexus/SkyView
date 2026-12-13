// SPDX-License-Identifier: MIT

// Package httpconfig connects the example's handlers to reviewed generated contracts.
package httpconfig

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Operation struct {
	Method string
	Path   string
}

type Required struct {
	ID     string
	Method string
	Status int
}

var literalPath = regexp.MustCompile(`^/[A-Za-z0-9._~-]+(?:/[A-Za-z0-9._~-]+)*$`)

func ReadContract(filename string, required ...Required) (map[string]Operation, error) {
	const maxContract = 64 << 10
	file, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxContract+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxContract {
		return nil, fmt.Errorf("generated OpenAPI exceeds %d bytes", maxContract)
	}
	var document struct {
		Version string `json:"openapi"`
		Paths   map[string]map[string]struct {
			ID        string                     `json:"operationId"`
			Responses map[string]json.RawMessage `json:"responses"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		return nil, fmt.Errorf("read generated OpenAPI: %w", err)
	}
	if document.Version != "3.1.1" {
		return nil, fmt.Errorf("expected generated OpenAPI 3.1.1")
	}

	operations := make(map[string]Operation, len(required))
	for _, spec := range required {
		for route, methods := range document.Paths {
			for method, item := range methods {
				if item.ID != spec.ID {
					continue
				}
				if _, exists := operations[spec.ID]; exists ||
					method != strings.ToLower(spec.Method) ||
					(route != "/" && !literalPath.MatchString(route)) || path.Clean(route) != route {
					return nil, fmt.Errorf("unexpected path or method for %s", spec.ID)
				}
				if _, exists := item.Responses[strconv.Itoa(spec.Status)]; !exists {
					return nil, fmt.Errorf("operation %s must have a %d response", spec.ID, spec.Status)
				}
				operations[spec.ID] = Operation{Method: spec.Method, Path: route}
			}
		}
		if _, exists := operations[spec.ID]; !exists {
			return nil, fmt.Errorf("operation %s is missing from %s", spec.ID, filename)
		}
	}
	return operations, nil
}

func Routes(routes map[Operation]http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		route := Operation{Method: r.Method, Path: r.URL.EscapedPath()}
		if handle := routes[route]; handle != nil {
			handle(w, r)
			return
		}
		var methods []string
		for candidate := range routes {
			if candidate.Path == route.Path {
				methods = append(methods, candidate.Method)
			}
		}
		if len(methods) != 0 {
			slices.Sort(methods)
			w.Header().Set("Allow", strings.Join(methods, ", "))
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		} else {
			http.NotFound(w, r)
		}
	})
}

func Server(listen string, handler http.Handler) (*http.Server, error) {
	address, err := netip.ParseAddrPort(listen)
	if err != nil || !address.Addr().Is4() || address.Port() == 0 || address.String() != listen {
		return nil, fmt.Errorf("listen address must be a literal IPv4 address and nonzero port")
	}
	return &http.Server{
		Addr:              listen,
		Handler:           handler,
		ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       15 * time.Second,
		MaxHeaderBytes:    8 << 10,
	}, nil
}
