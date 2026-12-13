#!/usr/bin/env python3
# SPDX-License-Identifier: MIT
"""Verify Ordering persistence and receipt event publication on Linux."""

import argparse
import contextlib
from hashlib import sha256
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import os
from pathlib import Path
import socket
import subprocess
import tempfile
import threading
import time

from smoke import expect, operation_path, same_record


def free_port():
    with socket.socket() as test_socket:
        test_socket.bind(("127.0.0.1", 0))
        return test_socket.getsockname()[1]


@contextlib.contextmanager
def ordering(dotnet, assembly, port, store, event_port, own_contract, gateway_contract):
    config = {
        **os.environ,
        "STOREFRONT_ORDERING_LISTEN": f"127.0.0.1:{port}",
        "STOREFRONT_ORDERING_CONTRACT": str(own_contract),
        "STOREFRONT_GATEWAY_CONTRACT": str(gateway_contract),
        "STOREFRONT_EVENT_ORIGIN": f"http://127.0.0.1:{event_port}",
        "STOREFRONT_RECEIPT_DIR": str(store),
    }
    with tempfile.TemporaryFile() as logs:
        child = subprocess.Popen([dotnet, str(assembly)], env=config, stdout=logs, stderr=subprocess.STDOUT)
        try:
            ready_by = time.monotonic() + 10
            while time.monotonic() < ready_by and child.poll() is None:
                try:
                    with socket.create_connection(("127.0.0.1", port), timeout=0.25):
                        break
                except OSError:
                    time.sleep(0.05)
            else:
                logs.seek(0)
                raise RuntimeError("Ordering failed to start:\n" + logs.read(4096).decode(errors="replace"))
            yield
        finally:
            if child.poll() is None:
                child.terminate()
                try:
                    child.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    child.kill()
                    child.wait(timeout=5)


def receipt_file(store, order_key):
    return store / (sha256(order_key.encode()).hexdigest() + ".json")


def run(dotnet, assembly, own_contract, gateway_contract, store):
    order_path = operation_path(own_contract, "acceptOrder", "post", 201)
    event_path = operation_path(gateway_contract, "receiveOrderAccepted", "post", 204)
    published = []
    order_key = "isolated-order"

    class Events(BaseHTTPRequestHandler):
        def do_POST(self):
            if self.path != event_path:
                self.send_error(404)
                return
            length = int(self.headers.get("Content-Length", "0"))
            if not 0 < length <= 8192:
                self.send_error(400)
                return
            event = json.loads(self.rfile.read(length))
            stored = receipt_file(store, order_key)
            if not stored.is_file() or not same_record(event, json.loads(stored.read_text())):
                self.send_error(409, "event arrived without a matching stored receipt")
                return
            published.append(event)
            self.send_response(204)
            self.end_headers()

        def log_message(self, *_):
            pass

    request = {"orderKey": order_key, "sku": "desk-lamp", "quantity": 2}
    invalid = {"orderKey": "invalid-order", "sku": "desk-lamp", "quantity": 0}
    with ThreadingHTTPServer(("127.0.0.1", 0), Events) as receiver:
        port = free_port()
        serving = threading.Thread(target=receiver.serve_forever)
        serving.start()
        try:
            args = (dotnet, assembly, port, store, receiver.server_port, own_contract, gateway_contract)
            with ordering(*args):
                expect(port, "POST", order_path, 400, invalid)
                if receipt_file(store, invalid["orderKey"]).exists() or published:
                    raise RuntimeError("SHOP-04: invalid order created a receipt or event")
                receipt = expect(port, "POST", order_path, 201, request)
                saved = receipt_file(store, order_key).read_bytes()
                if not same_record(json.loads(saved), receipt) or published != [receipt]:
                    raise RuntimeError("SHOP-02/03: expected a persisted receipt and one matching event")
            with ordering(*args):
                if not same_record(expect(port, "POST", order_path, 201, request), receipt):
                    raise RuntimeError("restarted service did not return the same receipt")
                expect(port, "POST", order_path, 409, {**request, "quantity": 3})
                if receipt_file(store, order_key).read_bytes() != saved or published != [receipt]:
                    raise RuntimeError("restart or conflicting request changed the receipt or replayed its event")
        finally:
            receiver.shutdown()
            serving.join()
    print("Observed receipt storage before delivery, process restart, and refusal without a receipt.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--dotnet", default="dotnet")
    parser.add_argument("--assembly", required=True, type=Path)
    parser.add_argument("--ordering-contract", default="generated/aac/ordering/openapi.json", type=Path)
    parser.add_argument("--gateway-contract", default="generated/aac/gateway/openapi.json", type=Path)
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="skyview-ordering-") as directory:
        run(args.dotnet, args.assembly.resolve(strict=True), args.ordering_contract.resolve(strict=True),
            args.gateway_contract.resolve(strict=True), Path(directory))
