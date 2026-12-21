package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"warp-transport/internal/engine"
	"warp-transport/internal/logutil"
	"warp-transport/internal/server"
	"warp-transport/internal/store"
	"warp-transport/internal/webui"
)

var version = "dev"

func parseMode(args []string) (string, error) {
	if len(args) == 0 {
		return "run", nil
	}
	if len(args) == 1 && (args[0] == "run" || args[0] == "version") {
		return args[0], nil
	}
	return "", fmt.Errorf("usage: warp-transportd [run|version]")
}

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	mode, err := parseMode(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if mode == "version" {
		fmt.Println("warp-transportd " + version)
		return
	}
	settings := store.LoadSettings()
	port := settings.PanelPort
	if port <= 0 || port > 65535 {
		log.Fatalf("некорректный PANEL_PORT: %d", port)
	}
	if rot, err := logutil.New(store.LogPath, settings.LogMaxBytes, settings.LogKeep); err == nil {
		defer rot.Close()
		logutil.SetDefault(rot)
		log.SetOutput(io.MultiWriter(rot, os.Stderr))
	} else {
		log.SetOutput(os.Stderr)
	}
	if avail, err := logutil.New(store.AvailabilityLogPath, settings.AvailabilityMaxBytes, settings.AvailabilityKeep); err == nil {
		defer avail.Close()
		logutil.SetAvailability(avail)
	} else {
		log.Printf("availability log: %v", err)
	}
	// Bind the control port before touching kernel interfaces: a second copy
	// must fail here without tearing down the running instance.
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		log.Printf("http: %v", err)
		os.Exit(1)
	}
	defer ln.Close()
	d, err := engine.New(version)
	if err != nil {
		log.Fatalf("init: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	engineDone := make(chan struct{})
	go func() {
		d.Run(ctx)
		close(engineDone)
	}()
	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", port),
		Handler:           server.New(d, webui.Handler()),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	log.Printf("warp-transportd %s listening on :%d", version, port)
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("http: %v", err)
		stop()
	}
	<-engineDone
}
