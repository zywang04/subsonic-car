package config

import (
	"errors"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// LocalTLS is optional for the embedded UI. TLS may instead terminate at a reverse proxy.
func LocalTLS() (cert, key string, err error) {
	cert, key = os.Getenv("TLS_CERT_FILE"), os.Getenv("TLS_KEY_FILE")
	if cert == "" && key == "" {
		return "", "", nil
	}
	if cert == "" || key == "" {
		return "", "", errors.New("set TLS_CERT_FILE and TLS_KEY_FILE together")
	}
	info, err := os.Stat(key)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return "", "", errors.New("TLS_KEY_FILE must be a private file (0600 or 0400)")
	}
	return cert, key, nil
}

func DataDir() string {
	if dir := os.Getenv("DATA_DIR"); dir != "" {
		return dir
	}
	return ".local/data"
}

func PublicOrigin() (string, error) {
	origin := os.Getenv("PUBLIC_ORIGIN")
	if origin == "" {
		return "https://localhost:5173", nil
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || origin != "https://"+u.Host || strings.HasSuffix(u.Host, ":") {
		return "", errors.New("PUBLIC_ORIGIN must be an HTTPS origin without path or credentials")
	}
	if port := u.Port(); port != "" {
		if _, err := ListenAddr(port); err != nil {
			return "", errors.New("invalid PUBLIC_ORIGIN port")
		}
	}
	return origin, nil
}

// ListenAddr binds only to loopback. An empty API_PORT selects the dev default.
func ListenAddr(port string) (string, error) {
	if port == "" {
		port = "8080"
	}
	n, err := strconv.ParseUint(port, 10, 16)
	if err != nil || n == 0 || strconv.FormatUint(n, 10) != port {
		return "", errors.New("API_PORT must be an integer from 1 to 65535")
	}
	return net.JoinHostPort("127.0.0.1", port), nil
}
