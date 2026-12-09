//go:build !darwin

package updates

// VerifyApp is only available on macOS.
func VerifyApp(dmg, stageDir string, want Identity) (string, error) { return "", ErrNotAvailable }

// RunningIdentity is only available on macOS.
func RunningIdentity(exe string) (Identity, error) { return Identity{}, ErrNotAvailable }
