package static

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed all:dist
var staticFiles embed.FS

// GetFileSystem returns the embedded file system
func GetFileSystem() http.FileSystem {
	// Get the subdirectory
	fsys, err := fs.Sub(staticFiles, "dist")
	if err != nil {
		panic(err)
	}
	return http.FS(fsys)
}
