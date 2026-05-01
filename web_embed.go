//go:build embed

package main

import (
	"embed"
	"io/fs"
)

// embeddedWebDist contains the React production build.
//
// Release build order:
//  1. cd web && npm install && npm run build
//  2. go build -tags embed -o repoq.exe .
//
//go:embed all:web/dist
var embeddedWebDist embed.FS

var webDistFS = mustSubFS(embeddedWebDist, "web/dist")

// mustSubFS panics on init only for misconfigured builds: embed.FS resolves
// at compile time, so if web/dist is embedded correctly this never panics at
// runtime. A panic here means the embed tag was used without running
// `npm run build` first (web/dist missing from the source tree at compile time).
func mustSubFS(source fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(source, dir)
	if err != nil {
		panic(err)
	}
	return sub
}
