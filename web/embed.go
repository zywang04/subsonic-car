//go:build embedui

package web

import (
	"embed"
	"io/fs"
)

//go:embed dist/index.html dist/assets
var dist embed.FS

func Assets() (fs.FS, error) {
	return fs.Sub(dist, "dist")
}
