package httpapi

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"subsonic-car/internal/subsonic"
)

var byteRange = regexp.MustCompile(`^bytes=(?:[0-9]{1,18}-[0-9]{0,18}|-[0-9]{1,18})$`)

func audioRequest(r *http.Request) (subsonic.AudioRequest, bool) {
	var in subsonic.AudioRequest
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q["id"]) != 1 || len(q["start"]) > 1 || len(q["marker"]) > 1 || len(q) != 1+len(q["start"])+len(q["marker"]) {
		return in, false
	}
	in.Marker = q.Get("marker")
	if q.Has("marker") && (in.Marker == "" || len(in.Marker) > 64) {
		return in, false
	}
	in.ID = q.Get("id")
	if strings.TrimSpace(in.ID) == "" || len(in.ID) > 512 || strings.IndexFunc(in.ID, unicode.IsControl) >= 0 {
		return in, false
	}
	if q.Has("start") {
		n, err := strconv.ParseUint(q.Get("start"), 10, 31)
		if err != nil {
			return in, false
		}
		in.Start = int(n)
	}
	in.Range, in.IfRange = r.Header.Get("Range"), r.Header.Get("If-Range")
	if len(r.Header.Values("Range")) > 1 || len(r.Header.Values("If-Range")) > 1 || len(in.IfRange) > 256 || (in.Range != "" && !byteRange.MatchString(in.Range)) {
		return in, false
	}
	return in, true
}

func audioFailure(w http.ResponseWriter, err error) {
	status, code, message := 502, "audio_stream", "音频响应不符合省流要求，请检查转码配置"
	switch err {
	case subsonic.ErrSample:
		status, code, message = 409, "audio_sample", "请重新选曲或从头播放"
	case subsonic.ErrFLAC:
		status, code, message = 409, "audio_flac", "请求 MP3 却返回 FLAC，已阻止原档播放，请检查播放器转码设置"
	case subsonic.ErrOgg:
		status, code, message = 409, "audio_ogg", "请求 MP3 却返回 Ogg，已停止传输，请检查播放器转码设置"
	case subsonic.ErrAuth, subsonic.ErrForbidden:
		status, code, message = 409, "audio_access", "音乐库拒绝音频请求，请检查密钥及播放权限"
	case subsonic.ErrMissing:
		status, code, message = 404, "audio_missing", "音乐库找不到音频资源"
	case subsonic.ErrLimited:
		status, code, message = 429, "audio_limited", "音乐库限流，请稍后再试"
	case subsonic.ErrUnavailable:
		status, code, message = 503, "audio_unavailable", "暂时无法连接音频服务"
	}
	// Media elements cannot read an error body. Expose just the fixed code to
	// the local preview observer without a second request for the same track.
	w.Header().Set("X-SC-Audio-Error", code)
	fail(w, status, code, message)
}

func audioStream(library Library) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		in, ok := audioRequest(r)
		if !ok {
			fail(w, 400, "audio_request", "音频请求无效")
			return
		}
		if library == nil {
			fail(w, 409, "library_unconfigured", "尚未配置音乐库")
			return
		}
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		const idle = 20 * time.Second
		watch := time.AfterFunc(idle, cancel)
		defer watch.Stop()
		res, err := library.Stream(ctx, in)
		if err != nil {
			audioFailure(w, err)
			return
		}
		defer res.Body.Close()
		if cr := res.Header.Get("Content-Range"); cr != "" {
			w.Header().Set("Content-Range", cr)
		}
		if res.StatusCode == 416 {
			w.WriteHeader(416)
			return
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		for _, name := range []string{"Accept-Ranges", "ETag", "Last-Modified", "X-Content-Duration"} {
			if v := res.Header.Get(name); v != "" {
				w.Header().Set(name, v)
			}
		}
		if res.ContentLength >= 0 {
			w.Header().Set("Content-Length", strconv.FormatInt(res.ContentLength, 10))
		}
		w.WriteHeader(res.StatusCode)
		if r.Method == http.MethodHead {
			return
		}
		controller := http.NewResponseController(w)
		// Flush the first bytes promptly, and bound stalls, not song duration.
		buf := make([]byte, 32<<10)
		first := true
		for {
			watch.Reset(idle)
			n, readErr := res.Body.Read(buf)
			watch.Stop()
			if n > 0 {
				_ = controller.SetWriteDeadline(time.Now().Add(idle))
				if _, err := w.Write(buf[:n]); err != nil {
					return
				}
				if first {
					_ = controller.Flush()
					first = false
				}
			}
			if readErr == io.EOF {
				return
			}
			if readErr != nil {
				// Never turn a broken chunked stream into a clean track ending.
				panic(http.ErrAbortHandler)
			}
		}
	}
}
