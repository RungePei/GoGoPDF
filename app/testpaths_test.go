package main

import "path/filepath"

// nativePath converts a slash-separated test fixture path into the host
// platform's separator syntax. The fixtures use Windows-shaped paths because
// the application derives menu labels and row keys with filepath.Base and
// filepath.Dir from the stored document paths.
func nativePath(path string) string {
	return filepath.FromSlash(path)
}
