package config

import (
	"os"
	"strings"
	"testing"
)

func TestLibrary(t *testing.T) {
	for _, k := range []string{"SUBSONIC_AUTH", "SUBSONIC_BASE_URL", "SUBSONIC_API_KEY_FILE"} {
		t.Setenv(k, "")
	}
	if c, err := Library(); err != nil || c != nil {
		t.Fatal("library should be optional")
	}
	invalid := func() {
		t.Helper()
		if c, err := Library(); c != nil || err == nil || strings.Contains(err.Error(), "fixture") {
			t.Fatal("unexpected configuration success or unsanitized error")
		}
	}
	t.Setenv("SUBSONIC_BASE_URL", "https://fixture.invalid/music/")
	invalid()
	file := t.TempDir() + "/fixture"
	t.Setenv("SUBSONIC_API_KEY_FILE", file)
	invalid()
	for _, text := range []string{"", "fixture\nfixture", strings.Repeat("a", 4097), "fixture token"} {
		if err := os.WriteFile(file, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		invalid()
	}
	if err := os.WriteFile(file, []byte("fixture\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if c, err := Library(); err != nil || c == nil {
		t.Fatal("expected a configured client")
	}
	t.Setenv("SUBSONIC_AUTH", "token")
	invalid()
	t.Setenv("SUBSONIC_AUTH", "apiKey")
	if err := os.Chmod(file, 0644); err != nil {
		t.Fatal(err)
	}
	invalid()
}
