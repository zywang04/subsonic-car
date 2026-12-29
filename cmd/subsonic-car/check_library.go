package main

import (
	"context"
	"errors"
	"fmt"
	"io"

	"subsonic-car/internal/config"
	"subsonic-car/internal/subsonic"
)

// Run independently of the listener, device database and admin socket.
func checkLibrary(out io.Writer) error {
	client, err := config.Library()
	if err != nil {
		return err
	}
	if client == nil {
		return errors.New("未配置音乐库，请先在仓库根目录执行 source .local/env")
	}
	report, err := client.Inspect(context.Background())
	return printLibraryCheck(out, report, err)
}

// Only print fixed labels, booleans and counts. Never print the report or raw errors.
func printLibraryCheck(out io.Writer, report subsonic.Report, err error) error {
	switch err {
	case nil:
	case subsonic.ErrAuth:
		return errors.New("认证失败，请检查 API Key 是否有效，未自动重试")
	case subsonic.ErrConflict:
		return errors.New("音乐库认证方式冲突，请检查上游设置")
	case subsonic.ErrAPIKey:
		return errors.New("未声明 API Key 认证扩展，请检查 Navidrome 版本")
	case subsonic.ErrFormPost:
		return errors.New("未声明 formPost 扩展，未发送密钥")
	case subsonic.ErrForbidden:
		return errors.New("音乐库拒绝访问，请检查账号权限")
	case subsonic.ErrMissing, subsonic.ErrResponse:
		return errors.New("音乐库接口或响应异常，请检查服务地址、路径前缀和版本")
	case subsonic.ErrLimited:
		return errors.New("音乐库限制请求频率，请稍后再试")
	default:
		return errors.New("音乐库暂不可达，请检查网络、HTTPS 证书和服务状态")
	}
	declared := func(value bool) string {
		if value {
			return "已声明"
		}
		return "未声明"
	}
	caps := report.Capabilities
	fmt.Fprintln(out, "音乐库连接及 API Key 认证通过（只读）")
	fmt.Fprintf(out, "transcodeOffset：%s；transcoding：%s\n", declared(caps.TranscodeOffset), declared(caps.Transcoding))
	fmt.Fprintf(out, "本批可用测试曲目：%d/3（仅元数据，未播放）\n", len(report.Songs))
	if len(report.Songs) < 3 {
		return errors.New("本批样本不足三首，请检查曲库内容和访问权限")
	}
	return nil
}
