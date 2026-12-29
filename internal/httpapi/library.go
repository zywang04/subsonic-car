package httpapi

import (
	"context"
	"encoding/json"
	"net/http"

	"subsonic-car/internal/subsonic"
)

type Library interface {
	Inspect(context.Context) (subsonic.Report, error)
	Stream(context.Context, subsonic.AudioRequest) (*http.Response, error)
}

func libraryCheck(library Library) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if library == nil {
			fail(w, 409, "library_unconfigured", "尚未配置音乐库，请在服务器设置地址和密钥文件。")
			return
		}
		report, err := library.Inspect(r.Context())
		switch err {
		case nil:
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			json.NewEncoder(w).Encode(report)
		case subsonic.ErrAPIKey:
			fail(w, 409, "library_api_key", "音乐库未声明 API Key 认证，请检查服务端版本。")
		case subsonic.ErrFormPost:
			fail(w, 409, "library_form_post", "音乐库未声明表单提交支持，未发送密钥。")
		case subsonic.ErrAuth:
			fail(w, 409, "library_auth", "音乐库认证失败，请管理员检查音乐库配置。无需重新配对。")
		case subsonic.ErrConflict:
			fail(w, 409, "library_conflict", "音乐库认证方式冲突，请管理员检查音乐库配置。")
		case subsonic.ErrForbidden:
			fail(w, 409, "library_forbidden", "音乐库拒绝访问，请检查账号权限。")
		case subsonic.ErrMissing:
			fail(w, 409, "library_missing", "找不到音乐库接口或资源，请检查地址和路径前缀。")
		case subsonic.ErrLimited:
			fail(w, 429, "library_limited", "音乐库请求过多，请稍后再试。")
		case subsonic.ErrResponse:
			fail(w, 502, "library_response", "音乐库响应异常，请检查地址和服务端版本。")
		default:
			fail(w, 503, "library_unavailable", "暂时无法连接音乐库，请稍后重试。")
		}
	}
}
