//go:build embedui

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"subsonic-car/internal/admin"
	"subsonic-car/internal/config"
	"subsonic-car/internal/device"
	"subsonic-car/internal/httpapi"
	"subsonic-car/web"
)

// Run via make check after building both the CLI and embedded page. All storage,
// the Unix socket and the TLS listener belong to this test, never the dev server.
func TestBrowserPairing(t *testing.T) {
	if os.Getenv("SC_BROWSER_TEST") != "1" {
		t.Skip("run make check for HTTPS browser integration")
	}
	dir, err := os.MkdirTemp("/tmp", "sc-browser-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	store, err := device.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	stop, err := admin.Start(dir, store)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	assets, err := web.Assets()
	if err != nil {
		t.Fatal(err)
	}
	inspect := browserLibrary(t, dir)
	server := httptest.NewUnstartedServer(nil)
	server.Config.Handler = httpapi.NewHandler(assets, store, "https://"+server.Listener.Addr().String(), inspect)
	server.StartTLS()
	defer server.Close()
	pin := sha256.Sum256(server.Certificate().RawSubjectPublicKeyInfo)
	timeout := 60 * time.Second
	if os.Getenv("SC_DEMO") == "1" {
		timeout = 2 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "tests/pairing.mjs", server.URL, base64.StdEncoding.EncodeToString(pin[:]))
	cmd.Dir = filepath.Join("..", "..", "web")
	cmd.Env = append(os.Environ(), "DATA_DIR="+dir)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}

// Exercise the real config reader and client. Script successive user actions:
// three samples, revoked upstream key, empty batch, then samples after re-pairing.
func browserLibrary(t *testing.T, dir string) httpapi.Library {
	t.Helper()
	var checks, atNinety atomic.Int32
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/music/rest/getOpenSubsonicExtensions.view" {
			checks.Add(1)
			io.WriteString(w, `{"subsonic-response":{"status":"ok","openSubsonicExtensions":[
				{"name":"apiKeyAuthentication","versions":[1]}, {"name":"formPost","versions":[1]},
				{"name":"transcodeOffset","versions":[1]}]}}`)
			return
		}
		if r.PostFormValue("apiKey") != "synthetic-fixture" || r.URL.RawQuery != "" {
			t.Error("library configuration did not reach form body")
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/music/rest/ping.view":
			if checks.Load() == 2 {
				io.WriteString(w, `{"subsonic-response":{"status":"failed","error":{"code":44,"message":"private-upstream-message"}}}`)
				return
			}
			io.WriteString(w, `{"subsonic-response":{"status":"ok"}}`)
		case "/music/rest/stream.view":
			if r.PostFormValue("format") != "mp3" || r.PostFormValue("maxBitRate") != "128" || r.PostForm.Has("offset") {
				t.Error("unexpected output settings")
			}
			duration := map[string]int{"a": 205, "b": 85, "c": 50, "short1": 3, "short2": 3, "short3": 3, "direct": 120}[r.PostFormValue("id")]
			start := 0
			if r.PostForm.Has("timeOffset") {
				var err error
				start, err = strconv.Atoi(r.PostFormValue("timeOffset"))
				if err != nil || start <= 0 || start >= duration {
					t.Error("bad offset")
					w.WriteHeader(400)
					return
				}
			}
			if duration == 0 {
				t.Error("unselected song")
				w.WriteHeader(404)
				return
			}
			// Each zeroed MPEG-1 Layer III frame is 24 ms of digital silence
			// at 48 kHz / 128 kbps. No recording, files, or external encoder.
			frame := make([]byte, 384)
			copy(frame, []byte{0xff, 0xfb, 0x94, 0})
			data := bytes.Repeat(frame, (duration-start)*1000/24)
			w.Header().Set("Content-Type", "audio/mpeg")
			if duration == 120 || (start == 90 && atNinety.Add(1) > 1) {
				http.ServeContent(w, r, "fixture.mp3", time.Time{}, bytes.NewReader(data))
				return
			}
			w.Header().Set("Accept-Ranges", "none")
			w.(http.Flusher).Flush()
			w.Write(data)
		case "/music/rest/getRandomSongs.view":
			if checks.Load() == 4 {
				io.WriteString(w, `{"subsonic-response":{"status":"ok","randomSongs":{"song":[
					{"id":"short1","title":"短样本一","duration":3,"suffix":"flac"},
					{"id":"short2","title":"短样本二","duration":3,"suffix":"flac"},
					{"id":"short3","title":"短样本三","duration":3,"suffix":"ogg"}]}}}`)
				return
			}
			if checks.Load() == 5 {
				io.WriteString(w, `{"subsonic-response":{"status":"ok","randomSongs":{"song":[
					{"id":"direct","title":"可定位样本","duration":120,"suffix":"mp3"}]}}}`)
				return
			}
			if checks.Load() == 3 {
				io.WriteString(w, `{"subsonic-response":{"status":"ok","randomSongs":{}}}`)
				return
			}
			io.WriteString(w, `{"subsonic-response":{"status":"ok","randomSongs":{"song":[
				{"id":"a","title":"合成样本甲","duration":205,"suffix":"flac"},
				{"id":"b","title":"LongSyntheticTitleWithoutAnySpacesForSmallScreens","duration":85,"suffix":"flac"},
				{"id":"c","title":"合成样本丙","duration":50,"suffix":"ogg"}]}}}`)
		default:
			t.Error("unexpected upstream route")
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(upstream.Close)
	// Non-parallel test: use only this fixture's trust roots in this Go process.
	previous := http.DefaultTransport
	http.DefaultTransport = upstream.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = previous })
	file := filepath.Join(dir, "key")
	if err := os.WriteFile(file, []byte("synthetic-fixture\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SUBSONIC_BASE_URL", upstream.URL+"/music")
	t.Setenv("SUBSONIC_AUTH", "apiKey")
	t.Setenv("SUBSONIC_API_KEY_FILE", file)
	client, err := config.Library()
	if err != nil {
		t.Fatal(err)
	}
	return client
}
