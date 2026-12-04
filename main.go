package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"strings"

	"github.com/Microsoft/go-winio"
	"github.com/gin-gonic/gin"
	"github.com/jraylan/wsl3-socket/api"
)

// version is set at build time via -ldflags "-X main.version=...".
var version = "dev"

const defaultPipeURI = `\\.\pipe\docker_engine`
const dockerDesktopLinuxEngineURI = `\\.\pipe\dockerDesktopLinuxEngine`

func listenEndpoint(endpoint string) (net.Listener, string, error) {
	switch {
	case strings.HasPrefix(endpoint, `npipe:////./pipe/`):
		pipePath := `\\.\pipe\` + strings.TrimPrefix(endpoint, `npipe:////./pipe/`)
		ln, err := winio.ListenPipe(pipePath, nil)
		return ln, pipePath, err

	case strings.HasPrefix(endpoint, `\\.\pipe\`):
		ln, err := winio.ListenPipe(endpoint, nil)
		return ln, endpoint, err

	case strings.HasPrefix(endpoint, `tcp://`):
		tcpAddr := strings.TrimPrefix(endpoint, `tcp://`)
		ln, err := net.Listen("tcp", tcpAddr)
		return ln, tcpAddr, err

	default:
		// Assume host:port, e.g. 127.0.0.1:2375 or :2375
		ln, err := net.Listen("tcp", endpoint)
		return ln, endpoint, err
	}
}
func main() {
	addrArg := flag.String(
		"addr",
		defaultPipeURI,
		fmt.Sprintf("Named pipe path or URI (e.g. %q)", defaultPipeURI),
	)
	useDesktopLinuxEngineArg := flag.Bool(
		"linux-engine",
		false,
		fmt.Sprintf("Listen to %q", dockerDesktopLinuxEngineURI),
	)
	wslArg := flag.String("wsl", "", "WSL path or executable (default: wslc.exe)")
	versionArg := flag.Bool("version", false, "Print version and exit")
	debugArg := flag.Bool("debug", false, "Log every request and wslc call, plus gin's debug output")
	flag.Parse()

	if *versionArg {
		fmt.Println(version)
		return
	}

	setupLogging(*debugArg)
	if err := run(*addrArg, *useDesktopLinuxEngineArg, *wslArg); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func setupLogging(debug bool) {
	level := slog.LevelInfo
	if debug {
		level = slog.LevelDebug
		gin.SetMode(gin.DebugMode)
		gin.DebugPrintFunc = func(format string, values ...any) {
			slog.Debug(strings.TrimSpace(fmt.Sprintf(format, values...)), "component", "gin")
		}
		gin.DebugPrintRouteFunc = func(method, path, handler string, _ int) {
			slog.Debug("route", "component", "gin", "method", method, "path", path)
		}
	} else {
		gin.SetMode(gin.ReleaseMode)
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))
}

func run(addr string, linuxEngine bool, wslBin string) error {
	server := api.CreateServer(wslBin)
	bin := server.WSL.BinaryOrDefault()
	slog.Info("starting", "version", version, "wslc", bin)
	if resolved, err := exec.LookPath(bin); err != nil {
		slog.Warn("wslc not found; every container call will fail", "wslc", bin, "err", err)
	} else {
		slog.Debug("wslc resolved", "path", resolved)
	}

	endpoints := []string{addr}
	if linuxEngine {
		endpoints = append(endpoints, dockerDesktopLinuxEngineURI)
	}

	var listeners []net.Listener
	defer func() {
		for _, ln := range listeners {
			ln.Close()
		}
	}()
	for _, ep := range endpoints {
		ln, resolved, err := listenEndpoint(ep)
		if err != nil {
			return fmt.Errorf("listen on %s: %w", ep, err)
		}
		listeners = append(listeners, ln)
		slog.Info("listening", "endpoint", resolved)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	errChan := make(chan error, len(listeners))
	for _, ln := range listeners {
		go func() { errChan <- server.Listen(ln) }()
	}

	select {
	case <-ctx.Done():
		slog.Info("shutting down")
		return nil
	case err := <-errChan:
		return err
	}
}
