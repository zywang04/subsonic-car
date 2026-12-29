package config

import (
	"errors"
	"io"
	"os"
	"strings"
	"unicode"

	"subsonic-car/internal/subsonic"
)

// Library is optional so pairing and local diagnostics work before setup.
func Library() (*subsonic.Client, error) {
	base := os.Getenv("SUBSONIC_BASE_URL")
	file := os.Getenv("SUBSONIC_API_KEY_FILE")
	mode := os.Getenv("SUBSONIC_AUTH")
	if mode != "" && mode != "apiKey" {
		return nil, errors.New("only SUBSONIC_AUTH=apiKey is supported")
	}
	if base == "" && file == "" {
		return nil, nil
	}
	if base == "" || file == "" {
		return nil, errors.New("set SUBSONIC_BASE_URL and SUBSONIC_API_KEY_FILE together")
	}
	invalid := errors.New("SUBSONIC_API_KEY_FILE must be a readable, private single-line file")
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return nil, invalid
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, invalid
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 4097))
	key := strings.TrimSuffix(strings.TrimSuffix(string(data), "\n"), "\r")
	if err != nil || len(data) > 4096 || key == "" || strings.IndexFunc(key, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) >= 0 {
		return nil, invalid
	}
	return subsonic.New(base, key)
}
