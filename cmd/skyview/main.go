package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Rexus/SkyView/internal/cli"
	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/server"
)

func main() {
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
	}
	addr := flag.String("addr", envOr("SKYVIEW_ADDR", "127.0.0.1:8080"), "workbench listen address")
	workspace := flag.String("workspace", envOr("SKYVIEW_WORKSPACE", "./workspace"), "server data directory for workspaces and managed projects")
	mode := flag.String("mode", envOr("SKYVIEW_MODE", "single-user"), "deployment mode: single-user or multi-user")
	transportMode := flag.String("transport", envOr("SKYVIEW_TRANSPORT", "https"), "transport: https, proxy (hosted TLS termination), or http (local development)")
	publicOrigin := flag.String("public-origin", os.Getenv("SKYVIEW_PUBLIC_URL"), "public HTTPS origin for hosted access or HTTP redirects")
	redirectAddr := flag.String("http-redirect-addr", os.Getenv("SKYVIEW_HTTP_REDIRECT_ADDR"), "optional separate HTTP listener that redirects to -public-origin")
	certFile := flag.String("tls-cert", os.Getenv("SKYVIEW_TLS_CERT"), "PEM server certificate and any intermediates")
	keyFile := flag.String("tls-key", os.Getenv("SKYVIEW_TLS_KEY"), "PEM private key for -tls-cert")
	tlsDirectory := flag.String("tls-dir", os.Getenv("SKYVIEW_TLS_DIR"), "private directory for the generated TLS identity")
	trustedProxies := flag.String("trusted-proxies", os.Getenv("SKYVIEW_TRUSTED_PROXIES"), "comma-separated CIDRs of immediate TLS-terminating proxies")
	basePath := flag.String("base-path", os.Getenv("SKYVIEW_BASE_PATH"), "optional application URL prefix, for example /skyview")
	selfModel := flag.Bool("self-model", false, "edit this checkout's SkyView architecture project in place (standalone loopback only)")
	selfModelPath := flag.String("self-model-path", "", "architecture directory of a SkyView checkout (requires -self-model)")
	localFolderApprovals := flag.Bool("local-folder-approvals", false, "load local operating-system folder approvals in native standalone mode")
	var localProjects, localRoots projectFlags
	hstsDefault, err := strconv.ParseBool(envOr("SKYVIEW_HSTS", "false"))
	if err != nil {
		log.Fatal("SKYVIEW_HSTS must be a boolean")
	}
	hsts := flag.Bool("hsts", hstsDefault, "enable HSTS on native HTTPS with an operator-supplied trusted certificate")
	flag.Var(&localProjects, "project", "expose an existing server directory as NAME=PATH (repeatable)")
	flag.Var(&localRoots, "project-root", "approve a standalone folder root as NAME=PATH (repeatable)")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if *mode == "multi-user" && (len(localProjects) != 0 || len(localRoots) != 0) {
		log.Fatal("-project and -project-root are available in single-user mode only")
	}
	if *localFolderApprovals && (*mode != "single-user" || !projects.NativeFolderApprovals) {
		log.Fatal("-local-folder-approvals requires a native single-user build")
	}
	if *selfModelPath != "" && !*selfModel {
		log.Fatal("-self-model-path requires -self-model")
	}
	transport, err := newTransport(*transportMode, *mode, *publicOrigin, *certFile, *keyFile, *tlsDirectory, *trustedProxies)
	if err != nil {
		log.Fatal(err)
	}
	if *hsts {
		if err := transport.enableHSTS(); err != nil {
			log.Fatal(err)
		}
	}
	var redirect *http.Server
	if *redirectAddr != "" {
		redirect, err = transport.redirectServer()
		if err != nil {
			log.Fatal(err)
		}
	}
	var architectureRoot *os.Root
	if *selfModel {
		if *mode != "single-user" {
			log.Fatal("-self-model requires single-user mode")
		}
		var err error
		architectureRoot, err = openArchitectureCheckout(*selfModelPath)
		if err != nil {
			log.Fatalf("open self-model project: %v", err)
		}
		defer architectureRoot.Close()
		if err := separateArchitectureWorkspace(*workspace, architectureRoot.Name()); err != nil {
			log.Fatal(err)
		}
	}
	requireLoopback := transport.mode == "http" || len(localRoots) != 0 || architectureRoot != nil || *localFolderApprovals
	listener, err := listenHTTP(*addr, requireLoopback)
	if err != nil {
		log.Fatal(err)
	}
	defer listener.Close()
	if err := transport.prepare(*workspace, *addr, listener.Addr()); err != nil {
		log.Fatal(err)
	}
	var redirectListener net.Listener
	if redirect != nil {
		redirectListener, err = listenHTTP(*redirectAddr, requireLoopback)
		if err != nil {
			log.Fatalf("HTTP redirect listener: %v", err)
		}
		defer redirectListener.Close()
	}

	var handler http.Handler
	switch *mode {
	case "single-user":
		handler = localHandler(ctx, *workspace, localProjects, localRoots, architectureRoot, *localFolderApprovals)
	case "multi-user":
		handler, err = server.NewHostedWithIndexing(ctx, *workspace, os.Getenv("SKYVIEW_ACCOUNTS_FILE"), *publicOrigin)
		if err != nil {
			log.Fatal(err)
		}
	default:
		log.Fatal("-mode must be single-user or multi-user")
	}

	handler, err = server.WithBasePath(handler, *basePath)
	if err != nil {
		log.Fatal(err)
	}
	httpServer := &http.Server{
		Handler:           transport.wrap(handler, *basePath),
		TLSConfig:         transport.config,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      150 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	fmt.Printf("SkyView — SysML v2 workbench\n")
	fmt.Printf("  listening on %s://%s\n", transport.scheme(), listener.Addr())
	fmt.Printf("  mode         %s\n", *mode)
	fmt.Printf("  workspace    %s\n", *workspace)
	transport.printDetails()

	stopped := make(chan error, 2)
	if redirect != nil {
		fmt.Printf("  redirects    http://%s to %s\n", redirectListener.Addr(), transport.public)
		go func() { stopped <- redirect.Serve(redirectListener) }()
	}
	go func() { stopped <- transport.serve(httpServer, listener) }()
	select {
	case err := <-stopped:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	case <-ctx.Done():
		stop()
		if redirect != nil {
			if err := redirect.Close(); err != nil {
				log.Printf("HTTP redirect shutdown: %v", err)
			}
		}
		shutdown, cancel := context.WithTimeout(context.Background(), 130*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdown); err != nil {
			log.Printf("server shutdown: %v", err)
		}
	}
}

func listenHTTP(addr string, loopbackOnly bool) (*net.TCPListener, error) {
	resolved, err := net.ResolveTCPAddr("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("resolve listen address: %w", err)
	}
	if loopbackOnly && !resolved.IP.IsLoopback() {
		return nil, errors.New("local folder access, -self-model and -transport http require a loopback -addr, such as 127.0.0.1:8080")
	}
	listener, err := net.ListenTCP("tcp", resolved)
	if err != nil {
		return nil, fmt.Errorf("listen for workbench connections: %w", err)
	}
	return listener, nil
}

func localHandler(ctx context.Context, workspace string, localProjects, localRoots projectFlags, architectureRoot *os.Root, localFolderApprovals bool) http.Handler {
	if _, err := os.Stat(workspace); err != nil {
		if err := os.MkdirAll(workspace, 0o755); err != nil {
			log.Fatalf("create workspace: %v", err)
		}
	}

	app := server.New(workspace)
	for _, entry := range localProjects {
		name, directory, ok := strings.Cut(entry, "=")
		if !ok {
			log.Fatal("-project requires NAME=PATH")
		}
		if err := app.ConfigureProject(name, directory); err != nil {
			log.Fatalf("configure project: %v", err)
		}
	}
	for _, entry := range localRoots {
		name, directory, ok := strings.Cut(entry, "=")
		if !ok {
			log.Fatal("-project-root requires NAME=PATH")
		}
		if err := app.ConfigureProjectRoot(name, directory); err != nil {
			log.Fatalf("configure project root: %v", err)
		}
	}
	if localFolderApprovals {
		if err := app.EnableLocalFolderApprovals(); err != nil {
			log.Fatalf("enable local folder approvals: %v", err)
		}
	}
	if err := app.LoadLocalFolders(); err != nil {
		log.Fatalf("load local projects: %v", err)
	}
	if architectureRoot != nil {
		if err := app.ConfigureSelfModel(architectureRoot); err != nil {
			log.Fatalf("configure self-model project: %v", err)
		}
	}
	app.StartSourceIndexing(ctx)
	return app.Handler()
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

type projectFlags []string

func (p *projectFlags) String() string         { return strings.Join(*p, ", ") }
func (p *projectFlags) Set(value string) error { *p = append(*p, value); return nil }
