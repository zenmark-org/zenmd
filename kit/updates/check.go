package updates

import (
	"context"
	"crypto/ed25519"
	"fmt"
)

// FetchFunc fetches update.json and its signature.
type FetchFunc func(ctx context.Context) (data, sig []byte, err error)

// CheckError is a check that failed, with a message that is fine to show: the cause stays out of it.
type CheckError struct {
	Message string
	Cause   error
}

func (e *CheckError) Error() string { return e.Message }
func (e *CheckError) Unwrap() error { return e.Cause }

// MsgNotChecked is what every failed check says.
const MsgNotChecked = "The update could not be checked."

// CheckResult is the outcome of a check. Newer is true when the manifest is an update worth offering; Replay
// when it is newer than the running version but older than one already seen (it is ignored).
type CheckResult struct {
	Manifest Manifest
	Newer    bool
	Replay   bool
}

// Check fetches the manifest, verifies it with the keys and tells whether it is an update for current.
// system is the running macOS version; it only matters when there is something to install.
func Check(ctx context.Context, fetch FetchFunc, keys []ed25519.PublicKey, system, current, seen string) (CheckResult, error) {
	if len(keys) == 0 {
		return CheckResult{}, ErrNoKeys
	}
	data, sig, err := fetch(ctx)
	if err != nil {
		return CheckResult{}, &CheckError{MsgNotChecked, err}
	}
	m, err := ParseManifest(data, sig, keys)
	if err != nil {
		return CheckResult{}, &CheckError{MsgNotChecked, err}
	}
	r := CheckResult{Manifest: m, Newer: Newer(m, current, seen), Replay: IsReplay(m, current, seen)}
	if r.Newer {
		if err := CheckSystem(m, system); err != nil {
			return CheckResult{}, &CheckError{fmt.Sprintf("Zenmark %s %s", m.Version, err.Error()), err}
		}
	}
	return r, nil
}
