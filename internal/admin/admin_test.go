package admin

import (
	"bytes"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"

	"subsonic-car/internal/device"
)

func TestLocalCommands(t *testing.T) {
	// Darwin limits Unix socket paths to 104 bytes; t.TempDir can exceed that.
	dir, err := os.MkdirTemp("/tmp", "sc-admin-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	s, err := device.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := os.WriteFile(socket(dir), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if stop, err := Start(dir, s); err == nil {
		stop()
		t.Fatal("overwrote non-socket file")
	}
	if err := os.Remove(socket(dir)); err != nil {
		t.Fatal(err)
	}
	stop, err := Start(dir, s)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		stop()
		if _, err := os.Lstat(socket(dir)); !os.IsNotExist(err) {
			t.Error("socket not cleaned up")
		}
	}()
	if info, err := os.Stat(socket(dir)); err != nil || info.Mode()&os.ModeSocket == 0 || info.Mode().Perm() != 0600 {
		t.Fatal("unexpected admin socket permissions", err)
	}
	cli := func(args ...string) string {
		t.Helper()
		var out bytes.Buffer
		if err := Run(dir, args, &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	create := func() (string, string) {
		t.Helper()
		code := regexp.MustCompile(`[0-9]{8}`).FindString(cli("pair"))
		token, err := s.Pair(code, "local")
		if err != nil {
			t.Fatal(err)
		}
		d, err := s.Check(token)
		if err != nil || !strings.Contains(cli("devices"), d.ID) || strings.Contains(cli("devices"), token) {
			t.Fatal("unexpected devices result", err)
		}
		return token, d.ID
	}
	a, id := create()
	b, other := create()
	cli("revoke", id)
	if _, err := s.Check(a); !errors.Is(err, device.ErrSession) || strings.Contains(cli("devices"), id) || !strings.Contains(cli("devices"), other) {
		t.Fatal("single-device revocation failed")
	}
	cli("revoke", "all")
	if _, err := s.Check(b); !errors.Is(err, device.ErrSession) {
		t.Fatal("revoke all failed")
	}
}
