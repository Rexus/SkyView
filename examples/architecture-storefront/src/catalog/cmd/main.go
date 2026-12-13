// SPDX-License-Identifier: MIT

package main

import (
	"flag"
	"log"
	"net/http"

	"github.com/Rexus/SkyView/examples/architecture-storefront/src/catalog"
	"github.com/Rexus/SkyView/examples/architecture-storefront/src/internal/httpconfig"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:48951", "catalogue listener")
	contract := flag.String("contract", "generated/aac/catalog/openapi.json", "reviewed generated OpenAPI")
	flag.Parse()
	operations, err := httpconfig.ReadContract(*contract, httpconfig.Required{
		ID: "lookupCatalogEntry", Method: http.MethodGet, Status: http.StatusOK,
	})
	if err != nil {
		log.Fatal(err)
	}
	handler := httpconfig.Routes(map[httpconfig.Operation]http.HandlerFunc{operations["lookupCatalogEntry"]: catalog.Query})
	server, err := httpconfig.Server(*listen, handler)
	if err != nil {
		log.Fatal(err)
	}
	log.Fatal(server.ListenAndServe())
}
