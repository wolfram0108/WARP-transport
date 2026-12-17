package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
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

func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	settings := store.LoadSettings()
	if rot, err := logutil.New(store.LogPath, settings.LogMaxBytes, settings.LogKeep); err == nil {
		defer rot.Close()
		logutil.SetDefault(rot)
		log.SetOutput(io.MultiWriter(rot, os.Stderr))
	} else {
		log.SetOutput(os.Stderr)
	}
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Println("warp-transportd " + version)
		return
	}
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
		Addr:              fmt.Sprintf(":%d", engine.DefaultPort),
		Handler:           server.New(d, webui.Handler()),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	log.Printf("warp-transportd %s listening on :%d", version, engine.DefaultPort)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Printf("http: %v", err)
		stop()
	}
	<-engineDone
}
