package config

import (
	"os"
	"testing"
)

func TestPublicOrigin(t *testing.T) {
	for _, origin := range []string{"https://localhost:5173", "https://music.example.org", "https://[::1]:9443"} {
		t.Setenv("PUBLIC_ORIGIN", origin)
		if got, err := PublicOrigin(); err != nil || got != origin {
			t.Fatal("unexpected origin", err)
		}
	}
	for _, origin := range []string{"http://localhost", "https://user@host", "https://host/", "https://host:0", "https://host:65536", "https://host?q", "https://host#frag"} {
		t.Setenv("PUBLIC_ORIGIN", origin)
		if _, err := PublicOrigin(); err == nil {
			t.Error("invalid origin accepted", origin)
		}
	}
}

func TestLocalTLS(t *testing.T) {
	t.Setenv("TLS_CERT_FILE", "cert.pem")
	t.Setenv("TLS_KEY_FILE", "")
	if _, _, err := LocalTLS(); err == nil {
		t.Fatal("partial config accepted")
	}
	key := t.TempDir() + "/key.pem"
	if err := os.WriteFile(key, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TLS_KEY_FILE", key)
	if _, _, err := LocalTLS(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(key, 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LocalTLS(); err == nil {
		t.Fatal("public key file permissions accepted")
	}
}

func TestListenAddr(t *testing.T) {
	for port, want := range map[string]string{"": "127.0.0.1:8080", "65535": "127.0.0.1:65535"} {
		if got, err := ListenAddr(port); err != nil || got != want {
			t.Errorf("ListenAddr(%q) = %q, %v; want %q", port, got, err, want)
		}
	}
	for _, port := range []string{"0", "0001", "65536", "abc", "0.0.0.0:8080"} {
		if _, err := ListenAddr(port); err == nil {
			t.Errorf("expected invalid port %q to be rejected", port)
		}
	}
}
