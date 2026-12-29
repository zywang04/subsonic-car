package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"subsonic-car/internal/admin"
	"subsonic-car/internal/config"
	"subsonic-car/internal/device"
	"subsonic-car/internal/httpapi"
	"subsonic-car/web"
)

func main() {
	if err := run(); err != nil {
		slog.Error("subsonic-car", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) == 2 && os.Args[1] == "check-library" {
		return checkLibrary(os.Stdout)
	}
	if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
		return healthcheck(os.Getenv("API_PORT"))
	}
	dir := config.DataDir()
	if len(os.Args) > 1 {
		return admin.Run(dir, os.Args[1:], os.Stdout)
	}
	origin, err := config.PublicOrigin()
	if err != nil {
		return err
	}
	addr, err := serverAddr(os.Getenv("API_PORT"))
	if err != nil {
		return err
	}
	cert, key, err := config.LocalTLS()
	if err != nil {
		return err
	}
	library, err := config.Library()
	if err != nil {
		return err
	}
	var backend httpapi.Library
	if library != nil {
		backend = library
	}
	assets, err := web.Assets()
	if err != nil {
		return err
	}
	store, err := device.Open(dir)
	if err != nil {
		return err
	}
	defer store.Close()
	stopAdmin, err := admin.Start(dir, store)
	if err != nil {
		return err
	}
	defer stopAdmin()
	server := &http.Server{
		Addr:              addr,
		Handler:           httpapi.NewHandler(assets, store, origin, backend),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	result := make(chan error, 1)
	go func() {
		slog.Info("starting server", "addr", addr, "embedded_ui", assets != nil, "tls", cert != "")
		if cert != "" {
			result <- server.ListenAndServeTLS(cert, key)
			return
		}
		result <- server.ListenAndServe()
	}()
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		stop()
		deadline, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(deadline); err != nil {
			return err
		}
		if err := <-result; !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
