package httpapi

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"subsonic-car/internal/device"
)

func TestRoutes(t *testing.T) {
	ui := fstest.MapFS{
		"index.html":    {Data: []byte("<!doctype html><title>Test</title>")},
		"assets/app.js": {Data: []byte("console.log('test')")},
	}
	for mode, assets := range map[string]fs.FS{"dev": nil, "embedded": ui} {
		t.Run(mode, func(t *testing.T) {
			store, err := device.Open(t.TempDir() + "/data")
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			h := NewHandler(assets, store, "https://localhost:5173", nil)
			for path, status := range map[string]string{"/healthz": "ok", "/readyz": "ready"} {
				rr := request(h, "GET", path)
				if rr.Code != 200 || rr.Body.String() != `{"status":"`+status+`"}` ||
					!strings.HasPrefix(rr.Header().Get("Content-Type"), "application/json") || rr.Header().Get("Cache-Control") != "no-store" {
					t.Errorf("GET %s = %d %s, %v", path, rr.Code, rr.Body, rr.Header())
				}
				if got := request(h, "POST", path).Code; got != 405 {
					t.Errorf("POST %s = %d, want 405", path, got)
				}
			}
			if request(h, "GET", "/media/audio?id=1").Code != 401 {
				t.Fatal("audio endpoint must require a device session")
			}
			for _, path := range []string{"/api", "/api/missing", "/media/missing", "/assets/", "/assets/missing.js", "/other"} {
				rr := request(h, "GET", path)
				if rr.Code != 404 || strings.Contains(rr.Header().Get("Content-Type"), "text/html") {
					t.Errorf("GET %s should be a non-HTML 404, got %d %s", path, rr.Code, rr.Body)
				}
			}
			for _, path := range []string{"/", "/assets/app.js"} {
				rr := request(h, "GET", path)
				if assets == nil {
					if rr.Code != 404 {
						t.Errorf("API-only GET %s = %d, want 404", path, rr.Code)
					}
					continue
				}
				name := strings.TrimPrefix(path, "/")
				if name == "" {
					name = "index.html"
				}
				if rr.Code != 200 || rr.Body.String() != string(ui[name].Data) {
					t.Errorf("GET %s = %d %s", path, rr.Code, rr.Body)
				}
			}
		})
	}
}

func request(h http.Handler, method, path string) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(method, path, nil))
	return rr
}
