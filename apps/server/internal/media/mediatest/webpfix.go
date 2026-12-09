package mediatest

import (
	"embed"
	"fmt"
)

//go:embed testdata/*.webp
var webps embed.FS

// WebP returns a real lossy WebP file made by libvips from Scene (a: scene 0 at 600x400, a2: scene 0 at 300x200
// and lower quality, b: scene 1, c: scene 2), the kind of file the thumbnailer writes.
func WebP(name string) []byte {
	b, err := webps.ReadFile("testdata/" + name + ".webp")
	if err != nil {
		panic(fmt.Sprintf("mediatest: no WebP fixture %q", name))
	}
	return b
}
