// Command preview runs the embedded player in a disposable local HTTPS session.
package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"subsonic-car/internal/config"
	"subsonic-car/internal/device"
	"subsonic-car/internal/httpapi"
	"subsonic-car/web"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	library, err := config.Library()
	if err != nil || library == nil {
		return errors.New("请先在仓库根目录执行 source .local/env，并用 make check-library 检查配置。")
	}
	return preview(ctx, library, "web/preview.mjs")
}

// Generate a fresh key for each preview. Neither the private key nor the
// certificate is installed on disk or shared with the browser process.
func certificate() (tls.Certificate, string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	now := time.Now()
	leaf := &x509.Certificate{
		SerialNumber: big.NewInt(now.UnixNano()),
		NotBefore:    now.Add(-time.Minute), NotAfter: now.Add(24 * time.Hour),
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, leaf, leaf, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	pin := sha256.Sum256(parsed.RawSubjectPublicKeyInfo)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, base64.StdEncoding.EncodeToString(pin[:]), nil
}

func preview(ctx context.Context, library httpapi.Library, script string) error {
	assets, err := web.Assets()
	if err != nil || assets == nil {
		return errors.New("请从项目根目录使用 make preview 构建预览。")
	}
	cert, pin, err := certificate()
	if err != nil {
		return errors.New("无法生成临时 HTTPS 证书。")
	}
	dir, err := os.MkdirTemp("", "sc-preview-")
	if err != nil {
		return errors.New("无法创建临时目录。")
	}
	defer os.RemoveAll(dir)
	store, err := device.Open(dir)
	if err != nil {
		return errors.New("无法打开临时设备存储。")
	}
	defer store.Close()
	code, err := store.Issue()
	if err != nil {
		return errors.New("无法生成临时配对码。")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return errors.New("无法监听本机回环地址。")
	}
	defer listener.Close()
	origin := "https://" + listener.Addr().String()
	server := &http.Server{
		Handler:           httpapi.NewHandler(assets, store, origin, library),
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12},
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 90 * time.Second,
		ErrorLog: log.New(io.Discard, "", 0),
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- server.ServeTLS(listener, "", ""); cancel() }()
	// Use a private pipe, not argv, environment, logs or a URL, for the code.
	payload, _ := json.Marshal(map[string]string{"origin": origin, "pin": pin, "code": code})
	cmd := exec.CommandContext(ctx, "node", script)
	cmd.Stdin = bytes.NewReader(payload)
	cmd.Stdout = os.Stdout
	// Don't pass upstream configuration, Playwright debug flags or Node hooks.
	cmd.Env = []string{}
	for _, name := range []string{"PATH", "HOME", "TMPDIR", "LANG", "SC_DEMO", "PW_CHANNEL", "PLAYWRIGHT_BROWSERS_PATH", "DISPLAY", "WAYLAND_DISPLAY", "XDG_RUNTIME_DIR", "XAUTHORITY"} {
		if value, ok := os.LookupEnv(name); ok {
			cmd.Env = append(cmd.Env, name+"="+value)
		}
	}
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 8 * time.Second
	browserErr := cmd.Run()
	server.Close()
	if err := <-done; !errors.Is(err, http.ErrServerClosed) {
		return errors.New("预览服务意外停止。")
	}
	if browserErr != nil && !errors.Is(browserErr, context.Canceled) {
		return errors.New("未能完成预览，请检查 Node、浏览器和前端依赖后重试。")
	}
	return nil
}
