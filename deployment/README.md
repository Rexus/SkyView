# SkyView deployments

SkyView uses the same application in two modes.

| Deployment | Mode | Storage |
| --- | --- | --- |
| [Official OCI image with rootless Podman](docker/) | Single-user HTTPS on localhost | A named volume and optional project mounts |
| [Official native binary or Go development](go/) | Single-user HTTPS on localhost | A local workspace directory |
| [Hosted Kubernetes](caas/) | Multi-user sign-in over HTTPS | One persistent volume with a workspace per account |

Use the same official image with Podman, Docker and Kubernetes. Set the deployment mode for
the intended access model.

See the [architecture](../architecture/README.md#deployment) for account and storage boundaries.
Use [project export and import](../docs/projects.md) to move a project between deployments.
