// Package web exposes the built SvelteKit frontend embedded in the binary.
package web

import (
	"embed"
	"io/fs"
)

//go:embed all:build
var build embed.FS

// FS returns the built frontend rooted at the build directory.
// It only contains .gitkeep when the frontend has not been built.
func FS() fs.FS {
	sub, err := fs.Sub(build, "build")
	if err != nil {
		panic(err) // "build" is a compile-time constant embedded above
	}
	return sub
}
