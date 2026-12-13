// SPDX-License-Identifier: MIT

package main

import (
	"flag"
	"log"
	"net"
	"net/http"

	"github.com/Rexus/SkyView/examples/architecture-storefront/src/gateway"
	"github.com/Rexus/SkyView/examples/architecture-storefront/src/internal/httpconfig"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:48950", "customer-facing listener")
	eventListen := flag.String("event-listen", "127.0.0.1:48953", "private event listener")
	contract := flag.String("contract", "generated/aac/gateway/openapi.json", "reviewed gateway OpenAPI")
	catalogueContract := flag.String("catalog-contract", "generated/aac/catalog/openapi.json", "reviewed catalogue OpenAPI")
	orderingContract := flag.String("ordering-contract", "generated/aac/ordering/openapi.json", "reviewed ordering OpenAPI")
	catalogueOrigin := flag.String("catalog-url", "http://127.0.0.1:48951", "catalogue origin")
	orderingOrigin := flag.String("ordering-url", "http://127.0.0.1:48952", "ordering origin")
	flag.Parse()

	catalogue, err := httpconfig.ReadContract(*catalogueContract,
		httpconfig.Required{ID: "lookupCatalogEntry", Method: http.MethodGet, Status: http.StatusOK})
	if err != nil {
		log.Fatal(err)
	}
	ordering, err := httpconfig.ReadContract(*orderingContract,
		httpconfig.Required{ID: "acceptOrder", Method: http.MethodPost, Status: http.StatusCreated})
	if err != nil {
		log.Fatal(err)
	}
	routes, err := httpconfig.ReadContract(*contract,
		httpconfig.Required{ID: "browseCatalog", Method: http.MethodGet, Status: http.StatusOK},
		httpconfig.Required{ID: "submitOrder", Method: http.MethodPost, Status: http.StatusCreated},
		httpconfig.Required{ID: "observeOrder", Method: http.MethodGet, Status: http.StatusOK},
		httpconfig.Required{ID: "receiveOrderAccepted", Method: http.MethodPost, Status: http.StatusNoContent},
	)
	if err != nil {
		log.Fatal(err)
	}
	service, err := gateway.New(*catalogueOrigin, catalogue["lookupCatalogEntry"], *orderingOrigin, ordering["acceptOrder"])
	if err != nil {
		log.Fatal(err)
	}
	public, err := httpconfig.Server(*listen, httpconfig.Routes(map[httpconfig.Operation]http.HandlerFunc{
		routes["browseCatalog"]: service.Browse,
		routes["submitOrder"]:   service.Submit,
		routes["observeOrder"]:  service.Status,
	}))
	if err != nil {
		log.Fatal(err)
	}
	private, err := httpconfig.Server(*eventListen, httpconfig.Routes(map[httpconfig.Operation]http.HandlerFunc{
		routes["receiveOrderAccepted"]: service.Receive,
	}))
	if err != nil {
		log.Fatal(err)
	}
	publicListener, err := net.Listen("tcp4", public.Addr)
	if err != nil {
		log.Fatal(err)
	}
	privateListener, err := net.Listen("tcp4", private.Addr)
	if err != nil {
		_ = publicListener.Close()
		log.Fatal(err)
	}
	go func() { log.Fatal(private.Serve(privateListener)) }()
	log.Fatal(public.Serve(publicListener))
}
