package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"subsonic-car/internal/device"
)

const testOrigin = "https://localhost:5173"

func newAuth(t *testing.T) (*device.Store, http.Handler) {
	t.Helper()
	s, err := device.Open(t.TempDir() + "/data")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, NewHandler(nil, s, testOrigin, nil)
}

func call(h http.Handler, method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Origin", testOrigin)
	r.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestBrowserSession(t *testing.T) {
	s, h := newAuth(t)
	code, err := s.Issue()
	if err != nil {
		t.Fatal(err)
	}
	body := `{"code":"` + code + `"}`
	res := call(h, "POST", "/api/pair", body, nil)
	cookies := res.Result().Cookies()
	if res.Code != 204 || res.Body.Len() != 0 || len(cookies) != 1 {
		t.Fatal("expected empty successful pair response with a session cookie", res.Code)
	}
	c := cookies[0]
	if c.Name != cookieName || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Domain != "" || c.MaxAge != 90*86400 {
		t.Fatal("incorrect session cookie attributes")
	}
	if res := call(h, "POST", "/api/pair", body, nil); res.Code != 401 || strings.Contains(res.Body.String(), code) {
		t.Fatal("consumed pairing code not rejected safely")
	}
	for range 2 {
		res := call(h, "GET", "/api/session", "", c)
		if res.Code != 200 || !strings.Contains(res.Body.String(), "deviceId") || strings.Contains(res.Body.String(), c.Value) {
			t.Fatal("session check failed")
		}
		if !strings.Contains(res.Header().Get("Cache-Control"), "no-store") || res.Header().Get("Referrer-Policy") != "no-referrer" || !strings.Contains(res.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
			t.Fatal("missing security headers")
		}
	}
	private := http.NewServeMux()
	for _, path := range []string{"/api/songs", "/media/audio"} {
		private.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })
	}
	guard := auth{store: s, origin: testOrigin}.privateRoutes(private)
	for _, path := range []string{"/api/songs", "/media/audio"} {
		if call(guard, "GET", path, "", nil).Code != 401 || call(guard, "GET", path, "", c).Code != 204 {
			t.Fatal("unexpected private route result", path)
		}
	}
	logout := call(h, "POST", "/api/logout", `{}`, c)
	deleted := logout.Result().Cookies()
	if logout.Code != 204 || len(deleted) != 1 || deleted[0].MaxAge >= 0 || deleted[0].Value != "" {
		t.Fatal("logout did not clear cookie")
	}
	if call(h, "GET", "/api/session", "", c).Code != 401 || call(guard, "GET", "/media/audio", "", c).Code != 401 {
		t.Fatal("logout did not invalidate the server session")
	}
}

func TestWriteBoundaries(t *testing.T) {
	s, h := newAuth(t)
	for _, tc := range []struct {
		origin, ct, body string
		want             int
	}{
		{"", "application/json", "{}", 403},
		{"https://elsewhere.invalid", "application/json", "{}", 403},
		{testOrigin, "text/plain", "{}", 415},
		{testOrigin, "application/json", "{}{}", 400},
		{testOrigin, "application/json", strings.Repeat(" ", 513) + "{}", 400},
		{testOrigin, "application/json", `{"extra":true}`, 400},
		{testOrigin, "application/json", `{"code":"short"}`, 400},
	} {
		r := httptest.NewRequest("POST", "/api/pair", strings.NewReader(tc.body))
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Content-Type", tc.ct)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want || len(w.Result().Cookies()) != 0 {
			t.Errorf("got %d, want %d", w.Code, tc.want)
		}
	}
	for i := range 11 {
		r := httptest.NewRequest("POST", "/api/pair", strings.NewReader(`{"code":"00000000"}`))
		r.Header.Set("Origin", testOrigin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Forwarded-For", string(rune('a'+i)))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if i == 10 && (w.Code != 429 || w.Header().Get("Retry-After") == "") {
			t.Fatal("missing rate limit")
		}
	}
	s.Close()
	if request(h, "GET", "/readyz").Code != 503 || request(h, "GET", "/healthz").Code != 200 {
		t.Fatal("readiness must depend on storage; liveness must not")
	}
}
