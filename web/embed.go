// Package web holds the built React app. Run "npm run build" in this folder
// after changing anything in src.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var files embed.FS

// Files returns the built app.
func Files() fs.FS {
	sub, err := fs.Sub(files, "dist")
	if err != nil {
		panic(err) // only possible if the embed path above is wrong
	}
	return sub
}
