//go:build !darwin

package updates

// Install is only available on macOS.
func Install(pid int, staged, target string) error { return ErrNotAvailable }

// InstallQuiet is only available on macOS.
func InstallQuiet(pid int, staged, target string) error { return ErrNotAvailable }
