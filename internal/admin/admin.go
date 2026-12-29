// Package admin exposes device management only through the private data directory.
package admin

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"subsonic-car/internal/device"
)

var deviceID = regexp.MustCompile(`^[0-9a-f]{16}$`)

type reply struct {
	Code    string          `json:"code,omitempty"`
	Devices []device.Device `json:"devices,omitempty"`
	Error   string          `json:"error,omitempty"`
}

func socket(dir string) string { return filepath.Join(dir, "admin.sock") }

// Start must run only after Open holds the exclusive DB lock for this directory.
func Start(dir string, store *device.Store) (func(), error) {
	path := socket(dir)
	info, err := os.Lstat(path)
	if err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return nil, errors.New("admin.sock exists and is not a socket")
		}
		if err := os.Remove(path); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0600); err != nil {
		listener.Close()
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			conn.SetDeadline(time.Now().Add(3 * time.Second))
			var args []string
			if json.NewDecoder(io.LimitReader(conn, 256)).Decode(&args) == nil {
				json.NewEncoder(conn).Encode(handle(store, args))
			}
			conn.Close()
		}
	}()
	return func() { listener.Close(); <-done }, nil
}

func valid(args []string) bool {
	return (len(args) == 1 && (args[0] == "pair" || args[0] == "devices")) ||
		(len(args) == 2 && args[0] == "revoke" && (args[1] == "all" || deviceID.MatchString(args[1])))
}

func handle(store *device.Store, args []string) reply {
	if !valid(args) {
		return reply{Error: "无效的管理命令"}
	}
	var result reply
	var err error
	switch args[0] {
	case "pair":
		result.Code, err = store.Issue()
	case "devices":
		result.Devices, err = store.List()
	case "revoke":
		err = store.Revoke(args[1])
	}
	if err != nil {
		return reply{Error: "管理操作失败，请检查本机数据目录"}
	}
	return result
}

func Run(dir string, args []string, out io.Writer) error {
	if !valid(args) {
		return errors.New("用法：subsonic-car pair | devices | revoke <设备 ID|all>")
	}
	conn, err := net.DialTimeout("unix", socket(dir), time.Second)
	if err != nil {
		return errors.New("无法连接管理接口，请确认后端已启动、DATA_DIR 与运行目录一致")
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(4 * time.Second))
	if err := json.NewEncoder(conn).Encode(args); err != nil {
		return err
	}
	var result reply
	if err := json.NewDecoder(conn).Decode(&result); err != nil {
		return err
	}
	if result.Error != "" {
		return errors.New(result.Error)
	}
	switch args[0] {
	case "pair":
		fmt.Fprintf(out, "一次性配对码：%s（5 分钟有效，请勿分享）\n", result.Code)
	case "devices":
		fmt.Fprintln(out, "设备 ID          配对时间             最近使用（本地时间）")
		for _, d := range result.Devices {
			fmt.Fprintln(out, d.ID, d.Created.Local().Format(time.DateTime), d.LastSeen.Local().Format(time.DateTime))
		}
	case "revoke":
		fmt.Fprintln(out, "已处理撤销请求")
	}
	return nil
}
