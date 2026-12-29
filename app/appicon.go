package main

import (
	_ "embed"
	"fmt"

	"github.com/egoist/mygo/ui"
)

// appIconPNG is the application icon, the same file mygo.json gives the
// operating system. It is embedded here so the tab strip does not depend on
// the working directory.
//
//go:embed appicon.png
var appIconPNG []byte

// appIcon is the tab strip's mark, decoded once at startup. 96 pixels is
// enough for the largest display scale it is drawn at.
var appIcon = loadAppIcon()

func loadAppIcon() *ui.Bitmap {
	bitmap, err := ui.DecodeBitmapScaled(appIconPNG, 96)
	if err != nil {
		panic(fmt.Sprintf("app icon: %v", err))
	}
	return bitmap
}
