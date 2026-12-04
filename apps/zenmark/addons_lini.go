//go:build addon_lini

package app

// The Lini figures add-on is linked only in builds made with ADDONS=lini
// (build tag addon_lini; kit/addons).
import _ "github.com/zenmark-org/zenmd/addons/lini"
