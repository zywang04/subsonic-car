package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"regexp"
	"time"

	"subsonic-car/internal/device"
)

const cookieName = "__Host-sc_session"

var codeFormat = regexp.MustCompile(`^[0-9]{8}$`)

type auth struct {
	store  *device.Store
	origin string
}

func fail(w http.ResponseWriter, status int, code, message string) {
	var id [12]byte
	_, _ = rand.Read(id[:])
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{
		"code": code, "message": message, "requestId": hex.EncodeToString(id[:]),
		"retryable": status == 429 || status >= 500,
	})
}

func unavailable(w http.ResponseWriter) {
	fail(w, 503, "unavailable", "授权服务暂时不可用")
}

func setSession(w http.ResponseWriter, token string) {
	age := int(device.MaxTTL / time.Second)
	if token == "" {
		age = -1
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieName, Value: token, Path: "/", MaxAge: age,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode,
	})
}

func (a auth) allowWrite(w http.ResponseWriter, r *http.Request) bool {
	if len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != a.origin {
		fail(w, 403, "origin", "请从配置的 HTTPS 站点访问")
		return false
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		fail(w, 415, "content_type", "需要 JSON 请求")
		return false
	}
	return true
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	body := http.MaxBytesReader(w, r.Body, 512)
	defer body.Close()
	dec := json.NewDecoder(body)
	dec.DisallowUnknownFields()
	if dec.Decode(dst) != nil || dec.Decode(new(any)) != io.EOF {
		fail(w, 400, "invalid_request", "请求内容无效")
		return false
	}
	return true
}

func (a auth) pair(w http.ResponseWriter, r *http.Request) {
	if !a.allowWrite(w, r) {
		return
	}
	var input struct {
		Code string `json:"code"`
	}
	if !readJSON(w, r, &input) {
		return
	}
	if !codeFormat.MatchString(input.Code) {
		fail(w, 400, "invalid_code", "请输入 8 位数字")
		return
	}
	// Never trust arbitrary forwarded client IP headers. Behind a reverse proxy
	// the peer budget is shared unless a trusted proxy policy is configured.
	peer, _, _ := net.SplitHostPort(r.RemoteAddr)
	token, err := a.store.Pair(input.Code, peer)
	switch {
	case errors.Is(err, device.ErrPair):
		fail(w, 401, "invalid_code", "配对码错误或已失效")
	case errors.Is(err, device.ErrLimited):
		w.Header().Set("Retry-After", "60")
		fail(w, 429, "limited", "请求过多，请稍后再试")
	case err != nil:
		unavailable(w)
	default:
		setSession(w, token)
		w.WriteHeader(204)
	}
}

func (a auth) authenticated(next func(http.ResponseWriter, *http.Request, device.Device)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !a.allowWrite(w, r) {
			return
		}
		c, err := r.Cookie(cookieName)
		if err != nil {
			fail(w, 401, "unpaired", "请配对设备")
			return
		}
		d, err := a.store.Check(c.Value)
		if errors.Is(err, device.ErrSession) {
			setSession(w, "")
			fail(w, 401, "expired", "授权已失效，请重新配对")
			return
		}
		if err != nil {
			unavailable(w)
			return
		}
		next(w, r, d)
	}
}

func (a auth) logout(w http.ResponseWriter, r *http.Request, d device.Device) {
	if !readJSON(w, r, &struct{}{}) {
		return
	}
	if err := a.store.Revoke(d.ID); err != nil {
		unavailable(w)
		return
	}
	setSession(w, "")
	w.WriteHeader(204)
}

func session(libraryID string) func(http.ResponseWriter, *http.Request, device.Device) {
	return func(w http.ResponseWriter, _ *http.Request, d device.Device) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(map[string]string{"deviceId": d.ID, "libraryId": libraryID})
	}
}
