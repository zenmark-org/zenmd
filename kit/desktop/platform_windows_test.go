//go:build windows

package desktop

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"testing"

	"golang.org/x/sys/windows"
)

// The app restricts the DLL search to System32 before anything else (DLL planting, packaging/windows Security).
func TestWindowsDllSearchIsSystem32(t *testing.T) {
	var got uint32
	old := setDefaultDllDirectories
	setDefaultDllDirectories = func(f uint32) error { got = f; return nil }
	defer func() { setDefaultDllDirectories = old }()
	platformStart()
	if got != windows.LOAD_LIBRARY_SEARCH_SYSTEM32 {
		t.Errorf("SetDefaultDllDirectories(%#x), want LOAD_LIBRARY_SEARCH_SYSTEM32", got)
	}
}

func TestWindowsSingleInstance(t *testing.T) {
	o := singleInstance(func(application.SecondInstanceData) {})
	if o == nil || o.UniqueID == "" || o.OnSecondInstanceLaunch == nil {
		t.Errorf("single instance options = %+v", o)
	}
}
