package httpapi

import (
	"io/fs"
	"net/http"

	"subsonic-car/internal/device"
)

// NewHandler is called after local configuration and assets are initialized.
// A nil filesystem means Vite is responsible for the UI.
func NewHandler(assets fs.FS, store *device.Store, origin string, library Library) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", probe("ok"))
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if !store.Ready() {
			unavailable(w)
			return
		}
		probe("ready")(w, r)
	})
	a := auth{store: store, origin: origin}
	mux.HandleFunc("POST /api/pair", a.pair)
	libraryID := "unconfigured"
	if scoped, ok := library.(interface{ LibraryID() string }); ok {
		libraryID = scoped.LibraryID()
	}
	mux.HandleFunc("GET /api/session", a.authenticated(session(libraryID)))
	mux.HandleFunc("POST /api/logout", a.authenticated(a.logout))
	// All current and future catalog/media handlers go on this private mux.
	private := http.NewServeMux()
	private.HandleFunc("GET /api/library/check", libraryCheck(library))
	private.HandleFunc("GET /media/audio", audioStream(library))
	protected := a.privateRoutes(private)
	for _, path := range []string{"/api", "/api/", "/media", "/media/"} {
		mux.Handle(path, protected)
	}

	if assets != nil {
		files := http.FileServerFS(assets)
		// Only match the site root and Vite assets. Never serve index.html
		// as a fallback for missing API, media or static paths.
		mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-cache")
			files.ServeHTTP(w, r)
		})
		mux.HandleFunc("GET /assets/{file}", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			files.ServeHTTP(w, r)
		})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		h.Set("X-Frame-Options", "DENY")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "private, no-store")
		mux.ServeHTTP(w, r)
	})
}

func (a auth) privateRoutes(private *http.ServeMux) http.Handler {
	guarded := a.authenticated(func(w http.ResponseWriter, r *http.Request, _ device.Device) {
		private.ServeHTTP(w, r)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := private.Handler(r); pattern == "" {
			http.NotFound(w, r)
			return
		}
		guarded(w, r)
	})
}

func probe(status string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(`{"status":"` + status + `"}`))
	}
}
