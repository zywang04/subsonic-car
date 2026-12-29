package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"subsonic-car/internal/subsonic"
)

func TestAudioFailureCodes(t *testing.T) {
	for err, code := range map[error]string{
		subsonic.ErrFLAC: "audio_flac", subsonic.ErrOgg: "audio_ogg", subsonic.ErrAuth: "audio_access",
		subsonic.ErrForbidden: "audio_access", subsonic.ErrLimited: "audio_limited", subsonic.ErrMissing: "audio_missing",
		subsonic.ErrUnavailable: "audio_unavailable", subsonic.ErrSample: "audio_sample", subsonic.ErrResponse: "audio_stream",
	} {
		w := httptest.NewRecorder()
		audioFailure(w, err)
		if w.Header().Get("X-SC-Audio-Error") != code || !strings.Contains(w.Body.String(), code) || w.Code == 401 {
			t.Error("unexpected audio error classification", code)
		}
	}
}

func TestAudioGateway(t *testing.T) {
	s, _ := newAuth(t)
	code, err := s.Issue()
	if err != nil {
		t.Fatal(err)
	}
	token, err := s.Pair(code, "local")
	if err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: cookieName, Value: token}
	calls := 0
	h := NewHandler(nil, s, testOrigin, testLibrary{stream: func(ctx context.Context, in subsonic.AudioRequest) (*http.Response, error) {
		calls++
		header := make(http.Header)
		header.Set("Set-Cookie", "private")
		header.Set("Content-Disposition", "private")
		header.Set("Accept-Ranges", "bytes")
		header.Set("ETag", `"audio"`)
		switch in.Range {
		case "bytes=12-15":
			if in.ID != "a&b" || in.Start != 60 || in.IfRange != `"audio"` {
				t.Error("request changed")
			}
			header.Set("Content-Range", "bytes 12-15/16")
			return &http.Response{Header: header, StatusCode: 206, Body: io.NopCloser(strings.NewReader("data")), ContentLength: 4}, nil
		case "bytes=60-":
			header.Set("Content-Range", "bytes */16")
			return &http.Response{Header: header, StatusCode: 416, Body: io.NopCloser(strings.NewReader("private"))}, nil
		default:
			return nil, subsonic.ErrResponse
		}
	}})
	const path = "/media/audio?id=a%26b&start=60"
	if request(h, "GET", path).Code != 401 {
		t.Fatal("device auth missing")
	}
	for _, query := range []string{"id=", "id=a&id=b", "id=a&format=raw", "id=a&start=-1", "id=a&start=3.4", "id=a&start=1&start=2", "id=a&url=other"} {
		if call(h, "GET", "/media/audio?"+query, "", cookie).Code != 400 {
			t.Error("accepted invalid query")
		}
	}
	get := func(span string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		req.AddCookie(cookie)
		req.Header.Set("Range", span)
		req.Header.Set("If-Range", `"audio"`)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	if get("bytes=1-2,4-5").Code != 400 || calls != 0 {
		t.Fatal("unexpected upstream request")
	}
	w := get("bytes=12-15")
	if w.Code != 206 || w.Body.String() != "data" || w.Header().Get("ETag") != `"audio"` || w.Header().Get("Content-Range") != "bytes 12-15/16" || w.Header().Get("Content-Length") != "4" || w.Header().Get("Set-Cookie") != "" || w.Header().Get("Content-Disposition") != "" || !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("unsafe partial content")
	}
	if w := get("bytes=60-"); w.Code != 416 || w.Header().Get("Content-Range") != "bytes */16" || w.Body.Len() != 0 {
		t.Fatal("unsafe 416")
	}
	if get("").Code != 502 {
		t.Fatal("expected sanitized failure")
	}
	if call(h, "POST", "/api/logout", `{}`, cookie).Code != 204 || get("").Code != 401 || calls != 3 {
		t.Fatal("revocation ignored")
	}
}
