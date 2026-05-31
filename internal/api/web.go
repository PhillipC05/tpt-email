package api

import (
	"io/fs"
	"os"
)

// webFS returns the filesystem for serving the web UI.
// Falls back to the embedded FS if the local web/static directory doesn't exist.
func webFS() fs.FS {
	// Allow local overrides during development.
	if _, err := os.Stat("web/static"); err == nil {
		return os.DirFS("web/static")
	}
	return embeddedUI
}
