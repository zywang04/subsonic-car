package subsonic

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const extensions = `{"subsonic-response":{"status":"ok","openSubsonicExtensions":[
  {"name":"apiKeyAuthentication","versions":[1]}, {"name":"formPost","versions":[1]},
  {"name":"transcodeOffset","versions":[1,2]}, {"name":"transcoding","versions":[2]}]}}`
const ok = `{"subsonic-response":{"status":"ok"}}`
const empty = `{"subsonic-response":{"status":"ok","randomSongs":{}}}`

func fixture(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)
	client, err := New(srv.URL+"/music/library/", "fixture+&=")
	if err != nil {
		t.Fatal(err)
	}
	client.http.Transport = srv.Client().Transport
	return client
}

func TestBaseURL(t *testing.T) {
	for _, base := range []string{"http://host", "https://", "https://user@host", "https://host/music/rest/", "https://host?key", "https://host/#", "https://host:65536", "https://host/a/%2e%2e/b", "https://host/a%2fb"} {
		if _, err := New(base, "fixture"); err == nil {
			t.Error("accepted invalid library URL", base)
		}
	}
}

func TestInspect(t *testing.T) {
	client := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil || r.Form.Get("v") != "1.16.1" || r.Form.Get("c") != "subsonic-car" || r.Form.Get("f") != "json" {
			t.Error("missing Subsonic parameters")
		}
		if r.Form.Has("u") || r.Form.Has("p") || r.Form.Has("s") || r.Form.Has("t") || r.URL.Query().Has("apiKey") {
			t.Error("unexpected credentials")
		}
		if r.URL.Path == "/music/library/rest/getOpenSubsonicExtensions.view" {
			if r.Method != "GET" || r.Form.Has("apiKey") {
				t.Error("expected anonymous discovery")
			}
			io.WriteString(w, extensions)
			return
		}
		if r.Method != "POST" || r.PostForm.Get("apiKey") != "fixture+&=" || r.URL.RawQuery != "" {
			t.Error("expected form authentication")
		}
		switch r.URL.Path {
		case "/music/library/rest/ping.view":
			io.WriteString(w, ok)
		case "/music/library/rest/getRandomSongs.view":
			if r.PostForm.Get("size") != "50" {
				t.Error("unexpected sample size")
			}
			io.WriteString(w, `{"subsonic-response":{"status":"ok","randomSongs":{"song":[
				{"id":"extra","title":"Extra","duration":99,"suffix":"mp3"},
				{"id":"b","title":"B","duration":50,"suffix":"flac"},
				{"id":"a:/+","title":"A","duration":181,"suffix":"FLAC","path":"private"},
				{"id":"a:/+","title":"A","duration":181,"suffix":"flac"},
				{"id":"c","title":"C","duration":89,"suffix":"ogg"}
			]}}}`)
		default:
			t.Error("unexpected endpoint")
		}
	})
	report, err := client.Inspect(context.Background())
	if err != nil || !report.Capabilities.TranscodeOffset || report.Capabilities.Transcoding || len(report.Songs) != 3 {
		t.Fatal("invalid inspection result", err)
	}
	for i, id := range []string{"a:/+", "b", "c"} {
		if report.Songs[i].ID != id {
			t.Fatal("unexpected sample order")
		}
	}
	b, _ := json.Marshal(report)
	if strings.Contains(string(b), "private") || strings.Contains(string(b), "fixture") {
		t.Fatal("private fields in projection")
	}
}

func TestResponses(t *testing.T) {
	for _, tc := range []struct {
		name   string
		step   int32
		status int
		body   string
		want   error
	}{
		{"no API key", 1, 200, ok, ErrAPIKey},
		{"no form POST", 1, 200, strings.Replace(extensions, "formPost", "other", 1), ErrFormPost},
		{"redirect", 2, 307, "", ErrResponse},
		{"unauthorized", 2, 401, "private", ErrAuth},
		{"forbidden", 2, 403, "private", ErrForbidden},
		{"busy", 2, 429, "", ErrLimited},
		{"down", 2, 503, "", ErrUnavailable},
		{"html", 2, 200, "<html>private</html>", ErrResponse},
		{"oversized", 2, 200, ok + strings.Repeat(" ", 1<<20), ErrResponse},
		{"bad credentials", 2, 200, failed(40), ErrAuth},
		{"conflict", 2, 200, failed(43), ErrConflict},
		{"invalid API key", 2, 200, failed(44), ErrAuth},
		{"no access", 3, 200, failed(50), ErrForbidden},
		{"missing", 3, 200, failed(70), ErrMissing},
		{"missing result", 3, 200, ok, ErrResponse},
		{"empty", 3, 200, empty, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				if n == tc.step {
					w.Header().Set("Location", "/redirect")
					w.WriteHeader(tc.status)
					io.WriteString(w, tc.body)
				} else if n == 1 {
					io.WriteString(w, extensions)
				} else {
					io.WriteString(w, ok)
				}
			})
			report, err := c.Inspect(context.Background())
			if err != tc.want || calls.Load() != tc.step || (err == nil && (report.Songs == nil || len(report.Songs) != 0)) {
				t.Fatal("unexpected error, retry or empty result", err, calls.Load())
			}
		})
	}
}

func failed(code int) string {
	return fmt.Sprintf(`{"subsonic-response":{"status":"failed","error":{"code":%d,"message":"private"}}}`, code)
}

func TestPartialSamples(t *testing.T) {
	songs := selectSongs([]track{
		{Song: Song{ID: "v", Title: "Video", Duration: 5}, Video: true},
		{Song: Song{ID: "d", Title: "Directory", Duration: 5}, Directory: true},
		{Song: Song{ID: "a", Title: "A", Duration: 0}},
		{Song: Song{ID: "b", Title: "B", Duration: 10}},
		{Song: Song{ID: "b", Title: "B", Duration: 10}},
	})
	if len(songs) != 1 || songs[0].ID != "b" {
		t.Fatal("invalid or duplicated samples")
	}
}
