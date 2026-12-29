package subsonic

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestStreamModes(t *testing.T) {
	frame := append([]byte{0xff, 0xfb, 0x94, 0}, make([]byte, 380)...)
	ended := make(chan struct{})
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/prefix/rest/stream.view" || r.URL.RawQuery != "" ||
			r.PostFormValue("apiKey") != "fixture" || r.PostFormValue("format") != "mp3" || r.PostFormValue("maxBitRate") != "128" ||
			r.PostFormValue("id") != "a+b&c" || r.PostFormValue("timeOffset") != "90" || r.PostForm.Has("offset") || r.PostForm.Has("estimateContentLength") {
			t.Error("unexpected upstream request")
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		switch r.Header.Get("Range") {
		case "bytes=0-":
			w.Header().Set("Accept-Ranges", "none")
			w.Write(frame)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			close(ended)
		case "bytes=100-":
			if r.Header.Get("If-Range") != `"fixture"` {
				t.Error("lost If-Range")
			}
			w.Header().Set("Content-Range", "bytes 100-383/384")
			w.WriteHeader(206)
			w.Write(frame[100:])
		case "bytes=400-":
			w.Header().Set("Content-Range", "bytes */384")
			w.WriteHeader(416)
		default:
			t.Error("unexpected upstream access")
		}
	}))
	defer up.Close()
	c, err := New(up.URL+"/prefix", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	c.http.Transport = up.Client().Transport
	c.samples.remember(Report{Songs: []Song{{ID: "unsupported", Duration: 200, Suffix: "flac"}}})
	c.samples.remember(Report{Capabilities: Capabilities{TranscodeOffset: true}, Songs: []Song{{ID: "a+b&c", Duration: 200, Suffix: "flac"}, {ID: "direct", Duration: 150, Suffix: "mp3"}}})
	for _, r := range []AudioRequest{{ID: "unknown"}, {ID: "unsupported", Start: 5}, {ID: "direct", Start: 60}, {ID: "a+b&c", Start: 200}, {ID: "a+b&c", Start: -1}} {
		if _, err := c.Stream(context.Background(), r); err != ErrSample {
			t.Fatal("unexpected sample or offset")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	in := AudioRequest{ID: "a+b&c", Start: 90, Range: "bytes=0-"}
	res, err := c.Stream(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(frame))
	if _, err := io.ReadFull(res.Body, got); err != nil || !bytes.Equal(got, frame) || res.StatusCode != 200 || res.ContentLength != -1 {
		t.Fatal("cold stream buffered or damaged")
	}
	cancel()
	res.Body.Close()
	select {
	case <-ended:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream was not cancelled")
	}
	in.Range, in.IfRange = "bytes=100-", `"fixture"`
	res, err = c.Stream(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil || res.StatusCode != 206 || !bytes.Equal(body, frame[100:]) {
		t.Fatal("cached stream range mismatch")
	}
	in.Range = "bytes=400-"
	res, err = c.Stream(context.Background(), in)
	if err != nil || res.StatusCode != 416 {
		t.Fatal("expected 416")
	}
	res.Body.Close()
}

func TestChunkedAudioBudget(t *testing.T) {
	data := append([]byte{0xff, 0xfb, 0x94, 0}, make([]byte, 90000)...)
	res := &http.Response{StatusCode: 200, ContentLength: -1, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(data))}
	res.Header.Set("Content-Type", "audio/mpeg")
	if !validAudio(res, "", 1) {
		t.Fatal("unexpected prefix rejection")
	}
	if n, err := io.Copy(io.Discard, res.Body); n != 16000+65536 || err != ErrResponse {
		t.Fatal("oversized chunked stream not interrupted")
	}
}

func TestStreamRejectsFLACFallback(t *testing.T) {
	up := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.PostFormValue("format") != "mp3" || r.PostFormValue("maxBitRate") != "128" || r.Header.Get("Range") != "bytes=0-" {
			t.Error("expected MP3 request with initial browser range")
		}
		w.Header().Set("Content-Type", "audio/flac")
		w.Header().Set("Content-Range", "bytes 0-3/4")
		w.WriteHeader(206)
		io.WriteString(w, "fLaC")
	}))
	defer up.Close()
	c, err := New(up.URL, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	c.http.Transport = up.Client().Transport
	c.samples.remember(Report{Songs: []Song{{ID: "sample", Duration: 200, Suffix: "flac"}}})
	res, err := c.Stream(context.Background(), AudioRequest{ID: "sample", Range: "bytes=0-"})
	if res != nil || err != ErrFLAC {
		t.Fatal("expected blocked FLAC fallback")
	}
}

func TestRejectUnsafeAudio(t *testing.T) {
	for _, tc := range []struct {
		status         int
		mime, body, cr string
		size           int64
	}{
		{200, "audio/flac", "fLaC", "", 4}, {200, "audio/ogg", "OggS", "", 4}, {200, "text/html", "oops", "", 4},
		{200, "audio/mpeg", "<xml>", "", -1}, {200, "audio/mpeg", "{\"err\":1}", "", -1},
		{200, "audio/mpeg", "\xff\xfb\xe4\x00", "", -1}, {200, "audio/mpeg", "ID3\x03", "", 3200000},
		{200, "audio/mpeg", "", "", 0}, {302, "audio/mpeg", "ID3\x03", "", 4},
		{206, "audio/mpeg", "ID3\x03", "bytes 1-4/5", 4}, {206, "audio/mpeg", "ID3\x03", "bytes 0-3/2", 4},
		{416, "text/plain", "", "private", 0},
	} {
		res := &http.Response{StatusCode: tc.status, ContentLength: tc.size, Header: make(http.Header), Body: io.NopCloser(bytes.NewBufferString(tc.body))}
		res.Header.Set("Content-Type", tc.mime)
		res.Header.Set("Content-Range", tc.cr)
		if validAudio(res, "bytes=0-", 90) {
			t.Error("accepted invalid stream", tc.status, tc.mime)
		}
	}
}
