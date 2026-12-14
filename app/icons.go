package app

import (
	"embed"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed icons/*.svg
var appIconFS embed.FS

func lazyAppIcon(name string) func() *ui.SVG {
	return sync.OnceValue(func() *ui.SVG {
		data, err := appIconFS.ReadFile("icons/" + name + ".svg")
		if err != nil {
			panic("app: missing embedded icon " + name + ": " + err.Error())
		}
		return ui.MustParseSVG(data)
	})
}

var (
	iconClipboardPaste = lazyAppIcon("clipboard-paste")
	iconFolder         = lazyAppIcon("folder")
	iconFolderOpen     = lazyAppIcon("folder-open")
	iconGlobe          = lazyAppIcon("globe")
	iconKeyRound       = lazyAppIcon("key-round")
	iconLink           = lazyAppIcon("link")
	iconLogOut         = lazyAppIcon("log-out")
	iconPalette        = lazyAppIcon("palette")
	iconPause          = lazyAppIcon("pause")
	iconQRCode         = lazyAppIcon("qr-code")
	iconRefreshCW      = lazyAppIcon("refresh-cw")
	iconSettings       = lazyAppIcon("settings")
	iconTerminal       = lazyAppIcon("terminal")
	iconUser           = lazyAppIcon("user")
)

func appIconPaste() *ui.SVG      { return iconClipboardPaste() }
func appIconFolder() *ui.SVG     { return iconFolder() }
func appIconFolderOpen() *ui.SVG { return iconFolderOpen() }
func appIconGlobe() *ui.SVG      { return iconGlobe() }
func appIconKey() *ui.SVG        { return iconKeyRound() }
func appIconLink() *ui.SVG       { return iconLink() }
func appIconLogOut() *ui.SVG     { return iconLogOut() }
func appIconPalette() *ui.SVG    { return iconPalette() }
func appIconPause() *ui.SVG      { return iconPause() }
func appIconQRCode() *ui.SVG     { return iconQRCode() }
func appIconRefresh() *ui.SVG    { return iconRefreshCW() }
func appIconSettings() *ui.SVG   { return iconSettings() }
func appIconTerminal() *ui.SVG   { return iconTerminal() }
func appIconUser() *ui.SVG       { return iconUser() }
