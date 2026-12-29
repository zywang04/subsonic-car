//go:build !embedui

package web

import "io/fs"

// Assets returns nil in API-only builds. Vite serves the UI during development.
func Assets() (fs.FS, error) {
	return nil, nil
}
