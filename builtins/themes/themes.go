// Package themes holds the built-in site themes of engine/export-theme: each is a folder with a theme.yml (token
// values for light and dark) and at most one small stylesheet. They change only exported websites; the app stays
// black and white.
package themes

import (
	"embed"
	"io/fs"
)

//go:embed default paper docs mono
var files embed.FS

// Names are the built-in themes, default first.
var Names = []string{"default", "paper", "docs", "mono"}

// FS holds <name>/theme.yml and the theme's stylesheets.
func FS() fs.FS { return files }

// Has reports whether name is a built-in theme.
func Has(name string) bool {
	for _, n := range Names {
		if n == name {
			return true
		}
	}
	return false
}
