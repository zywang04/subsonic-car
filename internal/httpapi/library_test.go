package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"subsonic-car/internal/subsonic"
)

type testLibrary struct {
	inspect func(context.Context) (subsonic.Report, error)
	stream  func(context.Context, subsonic.AudioRequest) (*http.Response, error)
}

func (l testLibrary) Inspect(ctx context.Context) (subsonic.Report, error) { return l.inspect(ctx) }
func (l testLibrary) Stream(ctx context.Context, req subsonic.AudioRequest) (*http.Response, error) {
	return l.stream(ctx, req)
}

func TestLibraryAccess(t *testing.T) {
	const path = "/api/library/check"
	s, unconfigured := newAuth(t)
	var calls int
	var upstreamErr error
	h := NewHandler(nil, s, testOrigin, testLibrary{inspect: func(context.Context) (subsonic.Report, error) {
		calls++
		return subsonic.Report{Songs: []subsonic.Song{{Title: "fixture"}}}, upstreamErr
	}})
	if request(h, "GET", path).Code != 401 || request(unconfigured, "GET", path).Code != 401 || calls != 0 {
		t.Fatal("anonymous request reached library or disclosed configuration")
	}
	code, err := s.Issue()
	if err != nil {
		t.Fatal(err)
	}
	token, err := s.Pair(code, "local")
	if err != nil {
		t.Fatal(err)
	}
	cookie := &http.Cookie{Name: cookieName, Value: token}
	if res := call(unconfigured, "GET", path, "", cookie); res.Code != 409 || !strings.Contains(res.Body.String(), "library_unconfigured") {
		t.Fatal("missing setup guidance")
	}
	res := call(h, "GET", path, "", cookie)
	if res.Code != 200 || !strings.Contains(res.Body.String(), "fixture") || !strings.Contains(res.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("missing or cacheable private response")
	}
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{subsonic.ErrAuth, 409, "library_auth"},
		{subsonic.ErrConflict, 409, "library_conflict"},
		{subsonic.ErrForbidden, 409, "library_forbidden"},
		{subsonic.ErrMissing, 409, "library_missing"},
		{subsonic.ErrAPIKey, 409, "library_api_key"},
		{subsonic.ErrFormPost, 409, "library_form_post"},
		{subsonic.ErrLimited, 429, "library_limited"},
		{subsonic.ErrResponse, 502, "library_response"},
		{errors.New("fixture: private transport error"), 503, "library_unavailable"},
	} {
		upstreamErr = tc.err
		res := call(h, "GET", path, "", cookie)
		var body struct {
			Code, RequestID string
			Retryable       bool
		}
		if res.Code != tc.status || json.Unmarshal(res.Body.Bytes(), &body) != nil || body.Code != tc.code || body.RequestID == "" || body.Retryable != (tc.status != 409) || strings.Contains(res.Body.String(), "fixture") || len(res.Result().Cookies()) != 0 {
			t.Error("unsafe or unexpected gateway response", tc.code)
		}
	}
	if call(h, "GET", "/api/session", "", cookie).Code != 200 || call(h, "POST", "/api/logout", `{}`, cookie).Code != 204 {
		t.Fatal("library failure must not invalidate device")
	}
	before := calls
	if call(h, "GET", path, "", cookie).Code != 401 || calls != before {
		t.Fatal("revoked request reached library")
	}
}
