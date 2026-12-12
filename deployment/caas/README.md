# Hosted SkyView on Kubernetes

[Deployment options](../README.md)

Hosted SkyView serves SkyView over HTTPS with browser sign-in. Its initial application account
is `root`. Supply a generated password for `root` and one for each additional account through a
Kubernetes Secret. Account changes take effect when the SkyView pod restarts.

Each account has its own projects, layouts and history. The `root` account adopts the existing
volume's workspace when you upgrade an earlier deployment. Other accounts use
`/data/.skyview/users/<name>`. The deployment operator manages accounts through Kubernetes.
Users move models between accounts by exporting and importing project ZIPs.

## Prepare the cluster

Set the hostname in `20-deployment.yaml` and `40-ingress.yaml`. Set the registry image in
`20-deployment.yaml` and `skaffold.yaml`, the storage class in `10-pvc.yaml`, and the ingress class,
HTTPS entrypoint and certificate issuer in `40-ingress.yaml` for your cluster. Set the trusted
proxy addresses and network policy described in [TLS and proxy trust](#tls-and-proxy-trust).
Point the hostname at the ingress and confirm it has a trusted certificate. Keep the SkyView
Service internal to the cluster so browser traffic passes through the HTTPS ingress.

Run these commands from the repository root. Create the namespace first.

```sh
kubectl apply -f deployment/caas/00-namespace.yaml
```

Create an `accounts.json` file outside the repository in a restricted directory. Use a password
manager to generate a unique random password of at least 24 characters per account.
The JSON is an array of objects with `name` and `password` fields. Names use lowercase letters, digits
and hyphens, start with a letter, and are at most 32 characters. Start with `root` and add other accounts
as needed.

```json
[
  {"name": "root", "password": "..."}
]
```

Replace the placeholder with the generated password before creating the Secret.

```sh
kubectl -n skyview create secret generic skyview-accounts \
  --from-file=accounts.json=/secure/path/accounts.json
```

The Secret is mounted read-only. Store a secure backup of the account configuration alongside your
volume recovery procedure. For existing deployments, back up the volume before changing modes.
SkyView derives a separate salted PBKDF2-HMAC-SHA256 verifier for each account at startup.
The deployment Secret still contains the original passwords.

## Deploy

Use the digest of the same official image documented for [standalone Podman](../docker/README.md#verify-the-image),
or build a test image with [the container build script](../docker/). Set the image in the manifest
and grant the cluster pull access where needed.

```sh
kubectl kustomize deployment/caas
kubectl apply -k deployment/caas
kubectl -n skyview rollout status deployment/skyview
```

Open the configured HTTPS address and sign in as `root` in the browser prompt. Use a separate browser
profile or private window to sign in as another account. `curl --user root https://skyview.example.com/api/projects`
prompts for the password when checking the API. `GET /api/health` returns service status for probes.
SkyView limits concurrent password checks. When the sign-in queue is full, HTTP clients receive
`429 Too Many Requests` with a `Retry-After` header.

For development, `make deploy` or `make deploy-dev` uses the [Skaffold configuration](skaffold.yaml)
from the repository root. Its build uses Docker and Skopeo. Authenticate Skopeo to a trusted registry
before running it, for example with `skopeo login registry.example.com`. Use `SKAFFOLD_FLAGS` for
site-specific Skaffold options. `make deploy-dev` keeps the namespace and volume on exit.
A registry with a private CA should be trusted by the builder and cluster.

## TLS and proxy trust

The manifests explicitly use `SKYVIEW_TRANSPORT=proxy`. The Ingress terminates public TLS with
the `skyview-tls` Secret. [Kubernetes Ingress TLS](https://kubernetes.io/docs/concepts/services-networking/ingress/#tls)
describes the Secret format. If a separate process manages certificates, remove the example issuer
annotation and load the Secret from the operator-provided PEM pair:

```sh
kubectl -n skyview create secret tls skyview-tls \
  --cert=/secure/path/fullchain.pem --key=/secure/path/tls.key
```

The ingress controller must preserve the configured public `Host` and replace incoming
`X-Forwarded-Proto` with `https` on its TLS listener. Set `SKYVIEW_PUBLIC_URL` to that HTTPS
origin, without a trailing slash. Set `SKYVIEW_TRUSTED_PROXIES` to the immediate peers' CIDRs,
not the client IP ranges. The manifest's `10.244.0.0/16` is an example pod network. Update the
namespace and pod selectors in `50-network-policy.yaml` to match your controller, for example
Traefik pods in `traefik`. The policy requires a CNI that enforces Kubernetes NetworkPolicy.
This keeps the HTTP backend private and lets only the selected ingress reach application routes.
The application additionally rejects incorrect peer, host or transport information. Its unauthenticated
GET/HEAD health endpoint remains available to probes without forwarding headers.

Configure the ingress controller or Gateway HTTP listener to redirect the configured public hostname
to the HTTPS listener, preserving the request path and query. Route only the HTTPS listener to the
SkyView Service. The HTTP redirect belongs at that edge, since proxy mode expects an already-secure
public request. Enable HSTS at the edge only after the public certificate and HTTPS routing are trusted.

For a Gateway API listener or another reverse proxy, apply the same certificate, origin,
forwarding and backend isolation requirements. Preserve standard HTTP Upgrade and WebSocket
headers if routing WebSocket traffic. The public connection remains `wss://` when upgraded at a TLS listener.

To terminate TLS at SkyView instead, remove the proxy-mode and trusted-proxy settings, mount a
`kubernetes.io/tls` Secret read-only, and set `SKYVIEW_TLS_CERT` and `SKYVIEW_TLS_KEY` to its
`tls.crt` and `tls.key`. Configure probes and the upstream proxy for HTTPS. If the gateway
connects to SkyView over TLS, configure it to verify the backend's certificate and hostname.
Keep private key material in the Secret and restart SkyView after replacing the mounted pair.

## Rotate credentials and back up data

Update the file, apply the Secret, then restart the deployment.

```sh
kubectl -n skyview create secret generic skyview-accounts \
  --from-file=accounts.json=/secure/path/accounts.json --dry-run=client -o yaml | kubectl apply -f -
kubectl -n skyview rollout restart deployment/skyview
kubectl -n skyview rollout status deployment/skyview
```

To revoke access, remove the account from the Secret and restart. Its data stays on the volume.
Re-adding the same username restores access to those files.

Back up the complete `skyview-workspace` volume. The deployment uses one non-root replica and
a `ReadWriteOnce` volume, with the `Recreate` strategy for upgrades. Upgrades and password rotation
briefly interrupt access. Horizontal scaling and shared live project editing are outside this deployment.
