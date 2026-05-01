//go:build !embed

package main

import (
	"io/fs"
	"os"
)

var webDistFS fs.FS = os.DirFS("web/dist")
