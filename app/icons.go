package main

import (
	"embed"
	"fmt"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The interface's icons are the Lucide outline set (https://lucide.dev,
// ISC License): one 24x24 canvas, a 2-pixel round stroke, the text colour.
// Components refer to them by name through this registry instead of drawing
// their own paths.

//go:embed icons/*.svg
var iconFiles embed.FS

type iconName string

const (
	iconChevronLeft    iconName = "chevron-left"
	iconChevronRight   iconName = "chevron-right"
	iconChevronDown    iconName = "chevron-down"
	iconChevronUp      iconName = "chevron-up"
	iconMinus          iconName = "minus"
	iconPlus           iconName = "plus"
	iconSearch         iconName = "search"
	iconSliders        iconName = "sliders-horizontal"
	iconSettings       iconName = "settings"
	iconListTree       iconName = "list-tree"
	iconFolder         iconName = "folder"
	iconFolderOpen     iconName = "folder-open"
	iconLayoutGrid     iconName = "layout-grid"
	iconFileText       iconName = "file-text"
	iconX              iconName = "x"
	iconPin            iconName = "pin"
	iconPanelLeft      iconName = "panel-left"
	iconPanelTop       iconName = "panel-top"
	iconPanelTopOpen   iconName = "panel-top-open"
	iconPanelTopClose  iconName = "panel-top-close"
	iconPanelRight     iconName = "panel-right"
	iconExpand         iconName = "expand"
	iconMoveHorizontal iconName = "move-horizontal"
	iconSquare         iconName = "square"
	iconColumns2       iconName = "columns-2"
	iconHistory        iconName = "history"
	iconColumns3       iconName = "columns-3"
	iconRotateCw       iconName = "rotate-cw"
	iconTrash2         iconName = "trash-2"
	iconEye            iconName = "eye"
	iconEyeOff         iconName = "eye-off"
	iconKeyRound       iconName = "key-round"
	iconArrowUp        iconName = "arrow-up"
	iconArrowDown      iconName = "arrow-down"
	iconSun            iconName = "sun"
	iconMoon           iconName = "moon"
	iconContrast       iconName = "contrast"
	iconDownload       iconName = "download"
	iconPackageCheck   iconName = "package-check"
	iconMonitor        iconName = "monitor"
	iconRefreshCw      iconName = "refresh-cw"
	iconGlobe          iconName = "globe"
	iconInfo           iconName = "info"
	// Annotations: the rail entry, tools, edit and export actions.
	iconAnnotations  iconName = "message-square-text"
	iconSelect       iconName = "mouse-pointer-2"
	iconHighlight    iconName = "highlighter"
	iconUnderline    iconName = "underline"
	iconStrikeout    iconName = "strikethrough"
	iconTextNote     iconName = "sticky-note"
	iconCircle       iconName = "circle"
	iconLine         iconName = "slash"
	iconArrowUpRight iconName = "move-up-right"
	iconPencil       iconName = "pencil"
	iconUndo         iconName = "undo-2"
	iconRedo         iconName = "redo-2"
	iconFileDown     iconName = "file-down"
	iconFileUp       iconName = "file-up"
)

var iconRegistry = loadIconRegistry()

func loadIconRegistry() map[iconName]*ui.SVG {
	entries, err := iconFiles.ReadDir("icons")
	if err != nil {
		panic(fmt.Sprintf("icons: %v", err))
	}
	icons := make(map[iconName]*ui.SVG, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := iconName(strings.TrimSuffix(entry.Name(), ".svg"))
		data, err := iconFiles.ReadFile("icons/" + entry.Name())
		if err != nil {
			panic(fmt.Sprintf("icon %s: %v", name, err))
		}
		svg, err := ui.ParseSVG(data)
		if err != nil {
			panic(fmt.Sprintf("icon %s: %v", name, err))
		}
		if unsupported := svg.Unsupported(); len(unsupported) > 0 {
			panic(fmt.Sprintf("icon %s uses unsupported SVG: %v", name, unsupported))
		}
		icons[name] = svg
	}
	return icons
}

func icon(name iconName) *ui.SVG {
	svg, ok := iconRegistry[name]
	if !ok {
		panic(fmt.Sprintf("unknown icon %q", name))
	}
	return svg
}

// iconElement shows a registered icon at size. Its color is inherited from
// the element around it, like text; the button around it sets the states.
func iconElement(name iconName, size float32) ui.Element {
	return ui.Icon(icon(name)).Style(s.Width(size), s.Height(size)).AccessHidden(true)
}

// menuIconRegistry makes the menu-item icons of the registered SVGs once, as
// ui.MenuItem.Icon asks for: a template icon takes the colour of the item's
// text, so the menu follows the theme like the icons in the window do.
var menuIconRegistry = sync.OnceValue(loadMenuIcons)

func loadMenuIcons() map[iconName]ui.MenuIcon {
	icons := make(map[iconName]ui.MenuIcon, len(iconRegistry))
	for name, svg := range iconRegistry {
		mi, err := mygo.NewMenuIconSVG(svg, true)
		if err != nil {
			panic(fmt.Sprintf("menu icon %s: %v", name, err))
		}
		icons[name] = mi
	}
	return icons
}

// menuIcon is the menu-item icon of name, or nil for an unknown name: a menu
// with no icon shows its labels alone.
func menuIcon(name iconName) ui.MenuIcon {
	return menuIconRegistry()[name]
}
