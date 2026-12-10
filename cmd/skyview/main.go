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
	addr := flag.String("addr", envOr("SKYVIEW_ADDR", "127.0.0.1:8080"), "HTTP listen address")
	workspace := flag.String("workspace", envOr("SKYVIEW_WORKSPACE", "./workspace"), "server data directory for workspaces and managed projects")
	mode := flag.String("mode", envOr("SKYVIEW_MODE", "single-user"), "deployment mode: single-user or multi-user")
	basePath := flag.String("base-path", os.Getenv("SKYVIEW_BASE_PATH"), "optional application URL prefix, for example /skyview")
	selfModel := flag.Bool("self-model", false, "edit this checkout's SkyView architecture project in place (standalone loopback only)")
	selfModelPath := flag.String("self-model-path", "", "architecture directory of a SkyView checkout (requires -self-model)")
	localFolderApprovals := flag.Bool("local-folder-approvals", false, "load local operating-system folder approvals in native standalone mode")
	var localProjects, localRoots projectFlags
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
	listener, err := listenHTTP(*addr, len(localRoots) != 0 || architectureRoot != nil || *localFolderApprovals)
	if err != nil {
		log.Fatal(err)
	}
	defer listener.Close()

	var handler http.Handler
	switch *mode {
	case "single-user":
		handler = localHandler(ctx, *workspace, localProjects, localRoots, architectureRoot, *localFolderApprovals)
	case "multi-user":
		handler, err = server.NewHostedWithIndexing(ctx, *workspace, os.Getenv("SKYVIEW_ACCOUNTS_FILE"), os.Getenv("SKYVIEW_PUBLIC_URL"))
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
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      150 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	fmt.Printf("SkyView — SysML v2 workbench\n")
	fmt.Printf("  listening on http://%s\n", listener.Addr())
	fmt.Printf("  mode         %s\n", *mode)
	fmt.Printf("  workspace    %s\n", *workspace)

	stopped := make(chan error, 1)
	go func() { stopped <- httpServer.Serve(listener) }()
	select {
	case err := <-stopped:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server: %v", err)
		}
	case <-ctx.Done():
		stop()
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
		return nil, fmt.Errorf("resolve HTTP listen address: %w", err)
	}
	if loopbackOnly && !resolved.IP.IsLoopback() {
		return nil, errors.New("local folder access and -self-model require a loopback -addr, such as 127.0.0.1:8080")
	}
	listener, err := net.ListenTCP("tcp", resolved)
	if err != nil {
		return nil, fmt.Errorf("listen for HTTP: %w", err)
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
