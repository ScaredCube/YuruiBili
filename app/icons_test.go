package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestAppIconsParse(t *testing.T) {
	icons := map[string]func() *ui.SVG{
		"paste":       appIconPaste,
		"folder":      appIconFolder,
		"folder-open": appIconFolderOpen,
		"globe":       appIconGlobe,
		"key":         appIconKey,
		"link":        appIconLink,
		"log-out":     appIconLogOut,
		"palette":     appIconPalette,
		"pause":       appIconPause,
		"qr-code":     appIconQRCode,
		"refresh":     appIconRefresh,
		"settings":    appIconSettings,
		"terminal":    appIconTerminal,
		"user":        appIconUser,
	}
	for name, fn := range icons {
		if svg := fn(); svg == nil {
			t.Fatalf("icon %q parsed to nil", name)
		}
	}
}
