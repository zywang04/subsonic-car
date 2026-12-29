package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"subsonic-car/internal/config"
)

func serverAddr(port string) (string, error) {
	addr, err := config.ListenAddr(port)
	if err != nil || !containerBuild {
		return addr, err
	}
	_, port, err = net.SplitHostPort(addr)
	return net.JoinHostPort("0.0.0.0", port), err
}

// The scratch image has no shell or curl. Probe only the local HTTP listener,
// never a proxy, redirect, external library or a user-supplied URL.
func healthcheck(port string) error {
	addr, err := config.ListenAddr(port)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", "http://"+addr+"/readyz", nil)
	if err != nil {
		return err
	}
	transport := &http.Transport{DisableKeepAlives: true}
	res, err := transport.RoundTrip(req)
	if err != nil {
		return errors.New("local readiness probe failed")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New("local service not ready")
	}
	return nil
}
