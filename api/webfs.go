package api

import (
	"io/fs"
	"os"
)

// defaultWebFS is the fallback frontend filesystem used when newHandler is
// constructed without an explicit fs.FS (typically dev / test paths). The
// embedded production FS is injected by main packages via RunWithWebFS, so
// the api package no longer carries a mutable package-level setter.
var defaultWebFS fs.FS = os.DirFS("web/dist")
