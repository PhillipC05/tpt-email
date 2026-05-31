package api

import (
	"embed"
	"io/fs"
)

//go:embed static
var staticFiles embed.FS

var embeddedUI, _ = fs.Sub(staticFiles, "static")
