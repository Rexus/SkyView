#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""Exercise the customer boundary of a disposable storefront deployment."""

import argparse
import http.client
import json
import re
import time
from pathlib import Path
from urllib.parse import urlencode


def call(port, method, path, body=None):
    headers = {"Accept": "application/json"}
    if body is not None:
        body = json.dumps(body).encode()
        headers["Content-Type"] = "application/json"
    conn = http.client.HTTPConnection("127.0.0.1", port, timeout=3)
    try:
        conn.request(method, path, body=body, headers=headers)
        response = conn.getresponse()
        payload = response.read(65537)
        if len(payload) > 65536:
            raise RuntimeError(f"{method} {path}: response exceeded 64 KiB")
        if response.status >= 400:
            return response.status, None
        if response.getheader("Content-Type", "").split(";", 1)[0].strip() != "application/json":
            raise RuntimeError(f"{method} {path}: expected application/json")
        return response.status, json.loads(payload)
    finally:
        conn.close()


def expect(port, method, path, expected, body=None):
    status, data = call(port, method, path, body)
    if status != expected:
        raise RuntimeError(f"{method} {path}: expected {expected}, received {status}")
    return data


def same_record(actual, expected):
    return (
        isinstance(actual, dict)
        and actual.keys() == expected.keys()
        and all(type(actual[name]) is type(value) and actual[name] == value for name, value in expected.items())
    )


def operation_path(contract, name, method, status):
    with Path(contract).open("rb") as stream:
        contents = stream.read(65537)
    if len(contents) > 65536:
        raise RuntimeError(f"{contract}: generated contract exceeds 64 KiB")
    document = json.loads(contents)
    paths = [
        path
        for path, methods in document["paths"].items()
        if methods.get(method, {}).get("operationId") == name
        and str(status) in methods[method]["responses"]
    ]
    if len(paths) != 1:
        raise RuntimeError(f"{contract}: expected one {method} operation {name} with response {status}")
    return paths[0]


def topology_routes(topology, gateway_contract):
    with topology.open("rb") as stream:
        contents = stream.read(65537)
    if len(contents) > 65536:
        raise RuntimeError(f"{topology}: generated topology exceeds 64 KiB")
    document = json.loads(contents)
    expected_deployments = {
        "Storefront::gatewayPlacement": ("Storefront::Gateway", "gateway"),
        "Storefront::catalogPlacement": ("Storefront::Catalog", "catalog"),
        "Storefront::orderingPlacement": ("Storefront::Ordering", "ordering"),
    }
    deployments = {
        entry["relationship"]["qualifiedName"]: (entry["component"], entry["targetAlias"])
        for entry in document["deployments"]
        if entry["runtime"] == "local" and entry["module"] == entry["targetAlias"]
    }
    if document["version"] != 1 or len(document["deployments"]) != 3 or deployments != expected_deployments:
        raise RuntimeError("generated storefront deployment differs from its three native local allocations")

    links = {
        "browseFromCustomer": ("", "gateway", "browseCatalog", "GET", 200),
        "checkoutFromCustomer": ("", "gateway", "submitOrder", "POST", 201),
        "statusToCustomer": ("", "gateway", "observeOrder", "GET", 200),
        "catalogLookup": ("gateway", "catalog", "lookupCatalogEntry", "GET", 200),
        "orderSubmission": ("gateway", "ordering", "acceptOrder", "POST", 201),
        "acceptedEventDelivery": ("ordering", "gateway", "receiveOrderAccepted", "POST", 204),
    }
    if len(document["connections"]) != len(links):
        raise RuntimeError("generated topology differs from the six native storefront connectors")
    routes = {}
    for connection in document["connections"]:
        identity = connection["relationship"]["qualifiedName"]
        connector = identity.removeprefix("Storefront::StorefrontSystem::")
        if connector not in links or identity == connector or connector in routes:
            raise RuntimeError(f"unexpected storefront connector {identity}")
        source, module, operation, method, status = links[connector]
        provider = connection["provider"]
        if (connection.get("sourceModule", ""), provider["module"], provider["operationId"], provider["method"]) != (
            source, module, operation, method,
        ):
            raise RuntimeError(f"generated runtime binding differs for {identity}")
        contract = gateway_contract if module == "gateway" else topology.parent / module / "openapi.json"
        resolved = operation_path(contract, operation, method.lower(), status)
        if provider["path"] != resolved:
            raise RuntimeError(f"generated OpenAPI and topology paths disagree for {identity}")
        routes[connector] = resolved
    return routes


def smoke(port, key, routes):
    catalogue = routes["browseFromCustomer"]
    order_path = routes["checkoutFromCustomer"]
    status_path = routes["statusToCustomer"]
    event_path = routes["acceptedEventDelivery"]
    sku = "desk-lamp"
    entry = expect(port, "GET", catalogue + "?" + urlencode({"sku": sku}), 200)
    if not same_record(entry, {"sku": sku, "title": "Desk lamp", "unitPriceMinor": 2500, "currency": "SEK"}):
        raise RuntimeError("SHOP-01: returned catalogue entry differs from the fixture")
    expect(port, "GET", catalogue + "?sku=unknown-item", 404)

    order = {"orderKey": key, "sku": sku, "quantity": 2}
    receipt = expect(port, "POST", order_path, 201, order)
    receipt_id = receipt.get("receiptId") if isinstance(receipt, dict) else None
    if not isinstance(receipt_id, str) or not receipt_id:
        raise RuntimeError("checkout: expected a receipt ID")
    if not same_record(receipt, {**order, "receiptId": receipt_id}):
        raise RuntimeError("checkout: receipt fields differ from the submitted values")

    observe_path = status_path + "?" + urlencode({"orderKey": key})
    for _ in range(10):
        state, event = call(port, "GET", observe_path)
        if state != 404:
            break
        time.sleep(0.1)
    if state != 200 or not same_record(event, receipt):
        raise RuntimeError("event observation: expected the acceptance event for the acknowledged receipt")
    expect(port, "POST", event_path, 404, receipt)

    refused = {"orderKey": key + "-invalid", "sku": sku, "quantity": 0}
    expect(port, "POST", order_path, 400, refused)
    expect(port, "GET", status_path + "?" + urlencode({"orderKey": refused["orderKey"]}), 404)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--port", type=int, required=True, help="published loopback gateway port")
    parser.add_argument("--order-key", required=True, help="unique synthetic key for this run")
    parser.add_argument("--gateway-contract", default="generated/aac/gateway/openapi.json", type=Path)
    parser.add_argument("--topology", default="generated/aac/http-topology.json", type=Path)
    args = parser.parse_args()
    if not 1 <= args.port <= 65535:
        parser.error("--port must be in 1..65535")
    if not re.fullmatch(r"[a-z0-9][a-z0-9-]{0,47}", args.order_key):
        parser.error("--order-key must contain 1–48 lowercase letters, digits or hyphens")
    routes = topology_routes(args.topology, args.gateway_contract)
    smoke(args.port, args.order_key, routes)
    print("Observed the catalogue fixture, order acknowledgement, acceptance event, and invalid-order refusal.")


if __name__ == "__main__":
    main()
