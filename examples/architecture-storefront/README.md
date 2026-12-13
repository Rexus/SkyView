# Architecture storefront

A synthetic storefront for tracing a customer checkout from native SysML types and ports to
service code and verification. The [system model](models/Storefront.sysml) owns the checkout
sequence, HTTP bindings and local deployment. The [assurance model](models/StorefrontAssurance.sysml)
connects four requirements to their responsible service usages and intended verification cases.

The project uses Unrestricted SysML and the vendored SkyViewAaC library. SkyView emits the
HTTP contracts, placeholder services and topology from the model. The example's developer-owned
services read route paths from those generated contracts and provide the checkout behavior.

## Validate the model

From this example's root, use the SkyView workbench or the standalone CLI with the formal
toolchain selected by [the standards pin](skyview.standards.json).

```sh
skyview repo validate
skyview repo contract
skyview repo generate
skyview repo generate -apply
skyview repo verify
```

The [methodology lock](.skyview.methodology.json) records the source version and digest for
[SkyViewAaC](models/libraries/SkyViewAaC.sysml). Use the project files together when copying the
example so validation and realization extraction use the same definitions.

## Run the reference on Linux

| Model responsibility | Developer-owned code |
| --- | --- |
| Gateway routes queries and observes acceptance | [Go gateway](src/gateway/cmd/main.go) |
| Catalog owns the synthetic product data | [Go catalogue service](src/catalog/cmd/main.go) |
| Ordering prepares and retains accepted receipts | [C# ordering service](src/ordering/Program.cs) |

With Go 1.25 or newer, the .NET 10 SDK and Python 3 available, build into a disposable directory
from the example root. Run the services from that root so their default contract file paths resolve.
Replace `$run` with the same absolute directory when using separate terminals.

```sh
run="$(mktemp -d)"
go -C src test ./...
go -C src build -o "$run/catalog" ./catalog/cmd
go -C src build -o "$run/gateway" ./gateway/cmd
dotnet build src/ordering/Ordering.csproj -o "$run/ordering" -p:BaseIntermediateOutputPath="$run/obj/"
```

In a standalone copy from the Examples workspace or ZIP, initialize the Go source module once
before the build commands. A checkout of the SkyView repository already supplies its parent module.

```sh
test -e src/go.mod || (set -C; cat src/go.mod.template > src/go.mod)
```

Start the catalogue, gateway and ordering processes in separate terminals. The four default
listeners use loopback ports 48950–48953. The gateway's customer listener exposes browse, submit
and status operations. Ordering delivers acceptance directly to the distinct event listener.

```sh
"$run/catalog"
"$run/gateway"
STOREFRONT_RECEIPT_DIR="$run/receipts" dotnet "$run/ordering/Ordering.dll"
```

The Go commands accept explicit listener and contract options. The gateway also accepts
`-catalog-url` and `-ordering-url` to connect the operator-selected origins for the generated
topology. Set `STOREFRONT_ORDERING_LISTEN` and `STOREFRONT_EVENT_ORIGIN` for the ordering process
when using different ports. Only one Ordering process uses a receipt directory at a time.

## Check the runtime

Run the independent customer API check against the active gateway. It resolves all six connector
routes from the generated topology and OpenAPI files before sending the synthetic requests.

```sh
python3 -B tests/smoke.py --port 48950 --order-key checkout-smoke-01
python3 -B tests/ordering.py --assembly "$run/ordering/Ordering.dll"
```

The customer check observes the catalogue, acknowledgement, matching event and rejected quantity.
The ordering check starts its own service and event receiver, inspects the receipt at delivery,
then restarts ordering with the same test store. It checks that an identical request returns the
original receipt and that a conflicting request leaves the stored record and observed event intact.
During a failed delivery the receipt remains stored and Ordering returns 503. Retrying the same
order key allows delivery to complete. The event projection handles an identical repeated delivery.

From the example root, set `SKYVIEW_BIN`, `SKYVIEW_SYSML_HOME` and `SKYVIEW_SYSML_JAVA` to the
validated binary, bundle directory and Java executable. Run `bash tests/regeneration.sh <new-results>`
to verify a modeled gateway route change in a disposable copy. The test checks stale output
refusal, sync and repeat publication, independent drift findings for OpenAPI and topology, and
restoration from the retained backup. It records the developer source hashes before and after.

## License inventory

The example is original [MIT-licensed](LICENSE) work. The vendored SkyViewAaC source retains its
[license](licenses/skyview-aac/LICENSE) and [notice](licenses/skyview-aac/NOTICE).

| Component | Role | License |
| --- | --- | --- |
| [Go standard library](https://github.com/golang/go/blob/master/LICENSE) | Gateway and catalogue source | BSD-3-Clause |
| [.NET 10 runtime](https://github.com/dotnet/runtime/blob/release/10.0/LICENSE.TXT) | Ordering source | MIT |
| [Python standard library](https://docs.python.org/3/license.html) | Independent smoke runner | PSF and bundled notices |
| [Podman](https://github.com/podman-container-tools/podman/blob/main/LICENSE) | Intended rootless test deployment | Apache-2.0 |

Runtime image and transitive package evidence belongs with the qualified deployment.
