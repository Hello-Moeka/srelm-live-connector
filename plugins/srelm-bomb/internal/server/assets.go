package server

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var embeddedFiles embed.FS

func EmbeddedFS() (fs.FS, error) {
	return fs.Sub(embeddedFiles, "dist")
}
