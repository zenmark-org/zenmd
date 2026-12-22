//go:build windows

package scriptplugins

import "os"

// extraHelperEnv is what the helper needs besides PATH, HOME, TMPDIR and LANG
// on Windows: SystemRoot (the Go runtime and Windows sockets want it) and the
// profile and temp folders.
func extraHelperEnv() []string {
	var env []string
	for _, k := range []string{"SystemRoot", "SystemDrive", "windir", "TEMP", "TMP", "USERPROFILE", "APPDATA", "LOCALAPPDATA"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return env
}
