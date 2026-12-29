//go:build embedui

package main

import (
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"subsonic-car/internal/device"
	"subsonic-car/internal/httpapi"
	"subsonic-car/web"
)

// Exercise the actual files compiled into the program, without opening a port.
func TestEmbeddedPage(t *testing.T) {
	assets, err := web.Assets()
	if err != nil {
		t.Fatal(err)
	}
	store, err := device.Open(t.TempDir() + "/data")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	h := httpapi.NewHandler(assets, store, "https://localhost:5173", nil)
	get := func(path string) *httptest.ResponseRecorder {
		t.Helper()
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest("GET", path, nil))
		if rr.Code != 200 || rr.Body.Len() == 0 {
			t.Fatalf("GET %s: status %d, size %d", path, rr.Code, rr.Body.Len())
		}
		return rr
	}
	page := get("/")
	if !strings.HasPrefix(page.Header().Get("Content-Type"), "text/html") {
		t.Fatal("expected HTML at /")
	}
	paths := regexp.MustCompile(`(?:src|href)="(/assets/[^"?]+)"`).FindAllStringSubmatch(page.Body.String(), -1)
	if len(paths) == 0 {
		t.Fatal("no Vite assets linked from index.html")
	}
	for _, match := range paths {
		asset := get(match[1])
		if strings.Contains(asset.Header().Get("Content-Type"), "text/html") {
			t.Errorf("unexpected HTML for %s", match[1])
		}
	}
}
