# Standalone SkyView with rootless Podman

[Deployment options](../README.md) · [SkyView releases](https://github.com/Rexus/SkyView/releases)

Run the official Linux AMD64 OCI image as your regular user. It includes the web workbench,
Java and the native SysML checker. Podman uses the same image as Docker and hosted Kubernetes.

## Start SkyView

1. Install Podman. On Windows or macOS with Podman Desktop or the Podman CLI, initialize a
   Linux VM once with `podman machine init` and start it with `podman machine start`.
   Run the examples below in a shell on the Linux host or VM.
2. Set `IMAGE` to the tag from the release you want, then run SkyView.

   ```sh
   IMAGE=ghcr.io/rexus/skyview:v0.15.0
   podman pull "$IMAGE"
   podman run -d --name skyview \
     --userns=keep-id:uid=65532,gid=65532 --user 65532:65532 \
     -p 127.0.0.1:8081:8080 -v skyview-workspace:/data:U "$IMAGE"
   ```

3. [Verify and trust your certificate](#trust-the-local-certificate), then open
   [SkyView](https://127.0.0.1:8081). Use `podman logs skyview`, `podman stop skyview`
   and `podman start skyview` to manage the container.

`8081` is the host port. `8080` is the port inside the image. The loopback binding keeps
single-user mode local. For the Podman VM, use its localhost forwarding on the desktop host.
Pods and containers require neither privileged execution nor access to an engine socket.

## Trust the local certificate

SkyView generates a self-signed HTTPS certificate by default and stores it in the named volume.
Run on the Podman host or client after the container starts:

```sh
podman logs skyview
podman cp skyview:/data/.skyview/tls/certificate.pem ./skyview-certificate.pem
openssl x509 -in ./skyview-certificate.pem -noout -fingerprint -sha256
curl --cacert ./skyview-certificate.pem https://127.0.0.1:8081/api/health
```

Confirm the fingerprint matches `TLS SHA-256` in the logs and that the health response has
`"status":"ok"`. Explicitly trust the verified certificate in your browser or operating system
before opening the workbench, or mount a certificate pair already trusted by your browser.
Export only `certificate.pem`. The associated private key stays in the volume. The same volume
preserves the certificate across restarts and image upgrades. Releases before v0.15 use HTTP by default.

## Mount an existing project

Create a dedicated directory containing your model and its companion files. Set `PROJECT`
to its absolute path on the Linux host where Podman runs. For a remote client or VM, verify
the directory exists on that host.

```sh
PROJECT="$HOME/models/airframe"
podman run -d --name skyview \
  --userns=keep-id:uid=65532,gid=65532 --user 65532:65532 \
  -p 127.0.0.1:8081:8080 -v skyview-workspace:/data:U \
  -v "$PROJECT:/projects/airframe:Z" "$IMAGE" -project airframe=/projects/airframe
```

Use this in place of the first launch, or stop and remove the previous container first.
Select **airframe** in **Projects**. Edits write to the mounted files. Repeat both `-v` and
`-project` for each additional directory, with distinct names and container paths.

- `keep-id` maps your host UID/GID to the image's UID/GID 65532. Ensure the starting user can
  read and write the mounted directory and its files.
- The `:U` suffix adjusts ownership only in the SkyView named volume. Keep it off bind mounts
  to avoid changing ownership of your host files.
- `:Z` gives a directory a private SELinux label. Use it for a dedicated project directory.
  Leave it out when SELinux is disabled. Use `:z` if multiple confined containers intentionally
  share the directory. Append `,ro` for a read-only container mount.
- Mount specific project directories. `-project` names a path inside the container.
  The managed workspace, catalog and drafts live under `/data`.

See the [Podman volume and user namespace reference](https://docs.podman.io/en/stable/markdown/podman-run.1.html)
for mount options and mapping details.

## Back up and upgrade

1. Save your changes and stop SkyView. Export the named volume and back up any mounted
   project directories using your host backup process.

   ```sh
   podman stop skyview
   podman volume export --output skyview-workspace.tar skyview-workspace
   ```

2. Pull the replacement release. Remove the stopped container with `podman rm skyview`,
   then repeat the launch command with the new image, the same volume and any project mounts.
3. Open SkyView and confirm that the workspace and your projects are present. To recover
   from the export, import it into a fresh volume and use that volume in the launch command.

   ```sh
   podman volume create skyview-workspace-restored
   podman volume import skyview-workspace-restored skyview-workspace.tar
   ```

## Verify the image

The [release notes](https://github.com/Rexus/SkyView/releases) record each image digest.
Verify that exact digest with an authenticated [GitHub CLI](https://cli.github.com/) session,
then use the digest reference in the launch command.

```sh
DIGEST='sha256:<digest-from-release-notes>'
IMAGE="ghcr.io/rexus/skyview@$DIGEST"
gh attestation verify "oci://$IMAGE" --repo Rexus/SkyView
podman pull "$IMAGE"
```

This checks the image against its publisher attestation. The **Official** badge identifies
the stamped build. To display the selected digest in **About SkyView**, add
`-e "SKYVIEW_IMAGE_DIGEST=$DIGEST"` to the launch command. About labels this value as supplied
by the deployment and reports artifact verification separately.

## Configuration and HTTPS

| Purpose | Flag or environment variable | Image default |
| --- | --- | --- |
| Listen address inside the container | `-addr` or `SKYVIEW_ADDR` | `0.0.0.0:8080` |
| Writable workspace | `-workspace` or `SKYVIEW_WORKSPACE` | `/data` |
| Access mode | `-mode` or `SKYVIEW_MODE` | `single-user` |
| Transport | `-transport` or `SKYVIEW_TRANSPORT` | `https` |
| Supply a mounted PEM certificate and key | `-tls-cert` / `-tls-key` or `SKYVIEW_TLS_CERT` / `SKYVIEW_TLS_KEY` | Generated pair |
| Public HTTPS origin for redirect | `-public-origin` or `SKYVIEW_PUBLIC_URL` | Unset |
| Separate HTTP redirect listener | `-http-redirect-addr` or `SKYVIEW_HTTP_REDIRECT_ADDR` | Off |
| HSTS with a supplied trusted certificate | `-hsts` or `SKYVIEW_HSTS` | Off |
| Authorize a mounted project | Repeatable `-project NAME=PATH` | No external projects |
| Optional URL prefix (v0.6+) | `-base-path` or `SKYVIEW_BASE_PATH` | Root URL |
| Native checker installation | `SKYVIEW_SYSML_HOME` | `/opt/sysml` |
| Optional displayed digest (v0.6+) | `SKYVIEW_IMAGE_DIGEST` | Unset |

Keep single-user access published on loopback. For shared access use
[hosted multi-user mode](../caas/) with trusted TLS.
For a local bridge-networked container with HTTPS published as `127.0.0.1:8081:8080`, add
`-e SKYVIEW_PUBLIC_URL=https://127.0.0.1:8081 -e SKYVIEW_HTTP_REDIRECT_ADDR=0.0.0.0:8082`
and `-p 127.0.0.1:8082:8082` to expose an optional redirect on port 8082. Keep the public origin at
the client-facing HTTPS port. Use the HTTPS URL directly for credentials and project data.
The [local folder picker setup](../../docs/projects.md#local-folders) uses host networking and an
explicit loopback address.
Live Git uses a direct loopback connection to a standalone instance. Use the [native installation](../go/),
or on Linux replace the port publishing flag with `--network host -e SKYVIEW_ADDR=127.0.0.1:8081`.
In that mode the process binds directly to the host's loopback interface. The standard bridge-networked
container keeps snapshot import and project editing available.
When using a URL prefix, forward the prefix intact and adjust health probes to the prefixed path.

## Docker and Compose

Docker can use the same release image and named volume. Omit the Podman user-namespace
flags and the `:U` suffix for the standard Docker managed-volume setup. Docker and
Podman keep separate local volume and image stores. Host bind mounts on Docker need permissions
appropriate to UID/GID 65532 and any daemon user-namespace mapping.

The equivalent managed-volume Compose file for Docker is:

```yaml
services:
  skyview:
    image: ghcr.io/rexus/skyview:v0.15.0
    ports:
      - "127.0.0.1:8081:8080"
    volumes:
      - skyview-workspace:/data
volumes:
  skyview-workspace:
    name: skyview-workspace
```

## Test or build from source

From the repository root, `SYSML_CHANNEL=locked CONTAINER_ENGINE=podman bash deployment/docker/build.sh -t localhost/skyview:local`
builds the same image recipe with the recorded toolchain. Use a disposable workspace to test a development build.
Run `bash deployment/docker/verify-rootless.sh` with `curl` and `jq` to test upgrades,
mounted folder access, in-place editing and catalog persistence. HTTPS probes use the exact
public certificate copied from the tested container. Pass the original and replacement
image references to test a specific upgrade.
See the [Go development guide](../go/) for source builds and [maintainer releases](../../docs/maintainer-releases.md)
for publishing.
