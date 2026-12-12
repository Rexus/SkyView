package Deployment {
    doc /* SkyView uses the same workbench in the local Go, local container and CaaS deployments.
        The deployment guides own concrete build and operating commands. */
    private import ScalarValues::*;

    part def LocalRuntime {
        doc /* One local operator uses the Go executable or a container mapped to localhost.
            The official OCI image is the default standalone distribution and runs under a
            rootless container engine. Application data stays in a persistent volume and
            explicitly mounted project directories remain editable at their host location.
            Serve HTTPS by default with a persistent local certificate and explicit client trust.
            The operator may supply an existing certificate and key. An optional HTTP listener
            redirects the configured public hostname to the HTTPS origin and preserves the request
            path and query. It does not expose workbench routes or honor forwarding headers.
            Plain HTTP is a deliberate loopback-only development option. The same image also
            supports the hosted mode. */
    }
    part def HostedRuntime {
        doc /* A trusted Kubernetes ingress can terminate TLS for a private backend. Forwarded
            HTTPS requests must match the configured public origin and trusted proxy boundary.
            When enabled, the public HTTP listener redirects at the ingress. The application can
            also serve a mounted TLS certificate directly, with operator-controlled HSTS. Upgraded HTTP
            connections use the same HTTPS and trust boundaries. The application reads account credentials
            from a deployment secret and serves each account through its own workspace catalog.
            Each account has a separately salted password verifier. A bounded verification queue
            limits the password checking work admitted by the service.
            The initial root account adopts the pre-existing persistent workspace.
            Account configuration is administered by the deployment operator. One replica owns
            the filesystem state. Personal Git write credentials and collaborative project
            sharing are separate capabilities. */
        attribute privateResponsesRequireSignIn : Boolean;
        attribute accountsReachOnlyOwnWorkspace : Boolean;
        attribute rootRetainsExistingProjects : Boolean;
    }
    part local : LocalRuntime;
    part hosted : HostedRuntime;

    use case openLocalModel {
        subject deployment : LocalRuntime = local;
        objective { doc /* Start the workbench bound to localhost and open or import a model. */ }
    }
    use case signInToHostedWorkbench {
        subject deployment : HostedRuntime = hosted;
        objective { doc /* Sign in as root or a named account and open that account's projects. */ }
    }
    requirement hostedAccountIsolation {
        subject deployment : HostedRuntime;
        doc /* DP-01: Private responses shall require valid sign-in. Each signed-in account shall
            access only its own workspace and projects. The root account shall retain the existing
            workspace when switching a deployed instance to multi-user mode. */
        require constraint { deployment.privateResponsesRequireSignIn and
            deployment.accountsReachOnlyOwnWorkspace and deployment.rootRetainsExistingProjects }
    }
    verification hostedWorkspaceAccess {
        subject deployment : HostedRuntime;
        objective { verify hostedAccountIsolation; }
    }
}
