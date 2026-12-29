// Package subsonic implements the read-only Navidrome adapter for M0.
package subsonic

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Only these stable categories may cross the gateway, never a URL, response
// body or transport error (which may contain server or credential details).
var (
	ErrUnavailable = errors.New("library unavailable")
	ErrResponse    = errors.New("invalid library response")
	ErrAuth        = errors.New("invalid library credentials")
	ErrConflict    = errors.New("library authentication conflict")
	ErrForbidden   = errors.New("library permission denied")
	ErrMissing     = errors.New("library resource missing")
	ErrLimited     = errors.New("library rate limit")
	ErrAPIKey      = errors.New("API key authentication not advertised")
	ErrFormPost    = errors.New("form POST not advertised")
)

type Client struct {
	base    string
	key     string
	http    *http.Client
	samples sampleSet
}

func New(base, key string) (*Client, error) {
	u, err := url.Parse(base)
	invalid := errors.New("expected HTTPS SUBSONIC_BASE_URL with optional path prefix, without /rest, credentials, query or fragment")
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(base, "?#") ||
		strings.HasSuffix(u.Host, ":") || strings.ContainsAny(u.Path, "\\\x00") || strings.Contains(strings.ToLower(u.EscapedPath()), "%2f") {
		return nil, invalid
	}
	if p := u.Port(); p != "" {
		n, err := strconv.ParseUint(p, 10, 16)
		if err != nil || n == 0 {
			return nil, invalid
		}
	}
	u.Path = strings.TrimSuffix(u.Path, "/")
	if u.Path != "" && (path.Clean(u.Path) != u.Path || strings.EqualFold(path.Base(u.Path), "rest")) {
		return nil, invalid
	}
	u.RawPath = ""
	if key == "" {
		return nil, ErrAuth
	}
	return &Client{base: u.String() + "/rest/", key: key, http: &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

type Capabilities struct {
	APIKey          bool `json:"apiKeyAuthentication"`
	FormPost        bool `json:"formPost"`
	TranscodeOffset bool `json:"transcodeOffset"`
	Transcoding     bool `json:"transcoding"`
}

type Report struct {
	Capabilities Capabilities `json:"capabilities"`
	Songs        []Song       `json:"songs"`
}

type response struct {
	Status string `json:"status"`
	Error  *struct {
		Code int `json:"code"`
	} `json:"error"`
	Extensions []struct {
		Name     string `json:"name"`
		Versions []int  `json:"versions"`
	} `json:"openSubsonicExtensions"`
	Random *struct {
		Songs []track `json:"song"`
	} `json:"randomSongs"`
}

// Inspect is user-initiated. Bound the whole sequence, not just each request.
func (c *Client) Inspect(ctx context.Context) (Report, error) {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	var result Report
	ext, err := c.call(ctx, "getOpenSubsonicExtensions", url.Values{})
	if err != nil {
		return result, err
	}
	caps := &result.Capabilities
	for _, e := range ext.Extensions {
		if !slices.Contains(e.Versions, 1) {
			continue
		}
		switch e.Name {
		case "apiKeyAuthentication":
			caps.APIKey = true
		case "formPost":
			caps.FormPost = true
		case "transcodeOffset":
			caps.TranscodeOffset = true
		case "transcoding":
			caps.Transcoding = true
		}
	}
	if !caps.APIKey {
		return result, ErrAPIKey
	}
	if !caps.FormPost {
		return result, ErrFormPost
	}
	if _, err := c.call(ctx, "ping", url.Values{}); err != nil {
		return result, err
	}
	r, err := c.call(ctx, "getRandomSongs", url.Values{"size": {"50"}})
	if err != nil {
		return result, err
	}
	if r.Random == nil {
		return result, ErrResponse
	}
	result.Songs = selectSongs(r.Random.Songs)
	c.samples.remember(result)
	for i, song := range result.Songs {
		result.Songs[i].Marker = c.marker(routing(song, result.Capabilities))
	}
	return result, nil
}

func (c *Client) request(ctx context.Context, method string, params url.Values) (*http.Request, error) {
	params.Set("v", "1.16.1")
	params.Set("c", "subsonic-car")
	params.Set("f", "json")
	endpoint := c.base + method + ".view"
	var req *http.Request
	var err error
	if method == "getOpenSubsonicExtensions" {
		req, err = http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+params.Encode(), nil)
	} else {
		params.Set("apiKey", c.key)
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(params.Encode()))
	}
	if err != nil {
		return nil, ErrUnavailable
	}
	if req.Method == http.MethodPost {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return req, nil
}

func (c *Client) call(ctx context.Context, method string, params url.Values) (response, error) {
	var empty response
	req, err := c.request(ctx, method, params)
	if err != nil {
		return empty, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return empty, ErrUnavailable
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return empty, ErrAuth
	case http.StatusForbidden:
		return empty, ErrForbidden
	case http.StatusNotFound:
		return empty, ErrMissing
	case http.StatusTooManyRequests:
		return empty, ErrLimited
	default:
		if res.StatusCode >= 500 {
			return empty, ErrUnavailable
		}
		return empty, ErrResponse
	}
	const maxBytes = 1 << 20
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	var envelope struct {
		Data response `json:"subsonic-response"`
	}
	if err != nil || len(body) > maxBytes || json.Unmarshal(body, &envelope) != nil {
		return empty, ErrResponse
	}
	r := envelope.Data
	if r.Error != nil {
		switch r.Error.Code {
		case 40, 44:
			return empty, ErrAuth
		case 43:
			return empty, ErrConflict
		case 50:
			return empty, ErrForbidden
		case 70:
			return empty, ErrMissing
		}
		return empty, ErrResponse
	}
	if r.Status != "ok" {
		return empty, ErrResponse
	}
	return r, nil
}
