# SkyView native installation and Go development

[Deployment options](../README.md)

Run a single-user workbench over HTTPS. The native executable binds to localhost by default.

## Official native binaries

Download the Linux AMD64 or Windows AMD64 archive and `SHA256SUMS` from the
[SkyView release](https://github.com/Rexus/SkyView/releases). Verify the archive against the published
checksum and the release attestation. On Linux, compare it with `sha256sum <archive>`. In PowerShell, use
`Get-FileHash <archive> -Algorithm SHA256`. For publisher verification, use
`gh attestation verify <archive> --repo Rexus/SkyView`.

Extract the archive and run `./skyview -addr 127.0.0.1:8081 -workspace /path/to/workspace` on Linux.
Use `skyview.exe` and a Windows path on Windows. Set up JDK 21+ and run `skyview standards-setup` from the
same account for native validation. Keep the workspace path when replacing the binary.

## Go development

Install [Go](https://go.dev/dl/) 1.25 or later. Reopen your terminal after installation so `go` is
on its PATH. The checked-in interface lets you start without Node.js or Nix.

From the repository root:

```sh
go run ./cmd/skyview -addr 127.0.0.1:8081
```

After verifying and trusting the [local certificate](#trust-the-local-certificate), open
[SkyView](https://127.0.0.1:8081). Choose the **Examples** workspace to browse bundled projects, then
open Grid, Diagram, Requirements or Code. Stop the server with Ctrl+C.
See [projects](../../docs/projects.md) for ZIP uploads, repository snapshots and local folders.

`-workspace ./my-workspace` chooses the persistent workspace root (default `./workspace`).
To expose an existing model directory or checkout, add `-project NAME=PATH`; see the
[local project guide](../../docs/projects.md#local-folders). Paths are relative to where you start the app.

To build and run an executable on Windows, from the repository root:

```powershell
go build -o bin/skyview.exe ./cmd/skyview
./bin/skyview.exe -addr 127.0.0.1:8081
```

On Linux or macOS:

```sh
go build -o bin/skyview ./cmd/skyview
./bin/skyview -addr 127.0.0.1:8081
```

For a build that checks for a newer published OMG release and bundles the local checker, run
`bash deployment/go/build.sh` from the repository root with Node.js and JDK 21+ installed. Run
`bin/local/skyview -addr 127.0.0.1:8081` afterward. Set `SYSML_CHANNEL=latest` to include preview standards,
or `SYSML_CHANNEL=locked` for the recorded release. See [build channels](../../docs/standards.md#build-channels).
Raw `go build` uses the current lock and leaves native-check setup separate.

On a clean checkout, install JDK 21 or later and run these commands from the same account that
starts SkyView. The checker uses the JDK in `JAVA_HOME` when available, or Java on your PATH.

```sh
go run ./cmd/skyview standards-setup
go run ./cmd/skyview standards-info
```

Restart SkyView after changing Java settings. If it reports **SysML checker unavailable**,
open **Project settings** from the warning to see the cause. The workbench can still open and
display project files while you set up the checker.

Keep `LICENSE`, `CREDITS.md` and `THIRD_PARTY_NOTICES.md` with copies of the executable.
See [Development](../../README.md#development) before changing or rebuilding the interface.

## Trust the local certificate

SkyView generates a self-signed certificate for `localhost`, `127.0.0.1` and `::1` on first start.
It also includes a specific configured listen host or `-public-origin` hostname when provided.
The startup log reports the public certificate's path, SHA-256 fingerprint and expiry.
Confirm the fingerprint against the certificate file before trusting it. For the default workspace,
run from the same directory used to launch SkyView:

```sh
CERT=./workspace/.skyview/tls/certificate.pem
openssl x509 -in "$CERT" -noout -fingerprint -sha256
curl --cacert "$CERT" https://127.0.0.1:8081/api/health
```

An HTTPS health response contains `"status":"ok"`. To open the workbench, explicitly trust
this certificate through your browser or operating system's certificate controls, or use a server
certificate your browser already trusts. `-tls-cert /secure/path/fullchain.pem -tls-key /secure/path/key.pem`
selects an existing matching PEM pair. SkyView checks its validity dates and the configured host on startup.
Use the DNS name in that certificate to open the workbench, and set `-public-origin` to the corresponding
HTTPS origin when the listen address differs.

SkyView reuses `server.pem` after restarts, so established trust persists with the workspace.
Its private key must stay local. Keep the TLS directory in a secure backup if you want to restore the
same trust identity. Use `-tls-dir /path/to/private-directory` to store the generated identity separately.
If the generated certificate expires or its hostname changes, stop SkyView, move the TLS directory aside,
restart and verify the replacement fingerprint before updating client trust. The workspace models stay in place.

### Redirect a legacy HTTP address

Start a separate redirect listener and specify the HTTPS origin clients use. For example, from a checkout:

```sh
go run ./cmd/skyview -addr 127.0.0.1:8081 \
  -public-origin https://127.0.0.1:8081 -http-redirect-addr 127.0.0.1:8082
```

`SKYVIEW_PUBLIC_URL` and `SKYVIEW_HTTP_REDIRECT_ADDR` are the equivalent environment settings.
The listener returns `308` with the original path and query for the configured hostname. It rejects
other hosts and forwarded redirect headers. The redirect listener has no workbench or sign-in routes.
Start API calls and other requests containing credentials or project data at the HTTPS URL directly.

Enable `-hsts` or `SKYVIEW_HSTS=true` only when clients already trust your supplied certificate and
the configured DNS origin will remain HTTPS. HSTS is off by default and unavailable with the generated
certificate or a loopback origin. With TLS terminated upstream, configure redirects and HSTS at the gateway.

To run the Vite development proxy, pass `-transport http` to SkyView. Cleartext mode works only with a
loopback address and single-user access. Hosted gateways use [explicit proxy mode](../caas/#tls-and-proxy-trust).

## Windows with AlmaLinux WSL

This route runs the Linux Go toolchain while keeping Windows Smart App Control enabled.
It uses the same repository and workspace on your Windows drive; no second checkout or container
is required. A Linux executable built here runs inside WSL.

With an existing `AlmaLinux-10` WSL distribution, install Go once from a PowerShell terminal:

```powershell
wsl -d AlmaLinux-10 --user root --exec dnf install --assumeyes golang
```

Then, from the repository root in PowerShell, start SkyView:

```powershell
wsl -d AlmaLinux-10 --exec bash -c 'go run ./cmd/skyview -addr 127.0.0.1:8081 -tls-dir "$HOME/.local/share/skyview/tls"'
```

The TLS directory stays on the native Linux filesystem, which supports private permissions even
when the workspace is on a Windows volume. Keep that terminal open, follow the certificate trust
steps using the logged certificate path, and visit [SkyView](https://127.0.0.1:8081) in your Windows browser.
Press Ctrl+C in the terminal to stop it. WSL inherits the current repository directory, so the
default `./workspace` is the same folder used by the Windows checkout. Stop any other SkyView
instance using port 8081 before starting this one.

To run the checks from the same PowerShell directory:

```powershell
wsl -d AlmaLinux-10 --exec go test -timeout 90s . ./cmd/... ./internal/... ./examples/...
wsl -d AlmaLinux-10 --exec go vet . ./cmd/... ./internal/... ./examples/...
```

If you use a different distribution name, find it with `wsl --list --quiet` and replace
`AlmaLinux-10` in the commands. The installation command above applies to AlmaLinux.
Windows-native `.exe` files remain subject to Windows Application Control; Git commit signing
does not sign those executables.

See [source validation and workspace recovery](../../docs/local-development.md).
