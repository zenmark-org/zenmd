package updates

import (
	"context"
	"crypto/ed25519"
	"errors"
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	pub, priv := newKey(t)
	keys := []ed25519.PublicKey{pub}
	m := goodManifest()
	m.MinimumSystem = "14.0"
	data, sig := signed(t, m, priv)
	feed := func(context.Context) ([]byte, []byte, error) { return data, sig, nil }

	r, err := Check(context.Background(), feed, keys, "14.2", "0.9.0", "")
	if err != nil || !r.Newer || r.Manifest.Version != "0.9.1" {
		t.Fatalf("newer: %+v %v", r, err)
	}
	r, err = Check(context.Background(), feed, keys, "14.2", "0.9.1", "")
	if err != nil || r.Newer {
		t.Errorf("same version: %+v %v", r, err)
	}
	// A system that is too old only matters when there is something to install.
	if _, err = Check(context.Background(), feed, keys, "13.0", "0.9.1", ""); err != nil {
		t.Errorf("up to date on an old system: %v", err)
	}
	_, err = Check(context.Background(), feed, keys, "13.0", "0.9.0", "")
	var ce *CheckError
	if !errors.As(err, &ce) || !strings.Contains(ce.Error(), "needs macOS 14") {
		t.Errorf("old system: %v", err)
	}
	// A replay of an older manifest.
	if r, err := Check(context.Background(), feed, keys, "14.2", "0.9.0", "0.9.5"); err != nil || r.Newer {
		t.Errorf("replay: %+v %v", r, err)
	}
	// Failures read the same to the user.
	_, err = Check(context.Background(), func(context.Context) ([]byte, []byte, error) {
		return nil, nil, errors.New("dial tcp 10.0.0.1: refused")
	}, keys, "14.2", "0.9.0", "")
	if !errors.As(err, &ce) || ce.Error() != "The update could not be checked." {
		t.Errorf("network: %v", err)
	}
	_, err = Check(context.Background(), feed, []ed25519.PublicKey{func() ed25519.PublicKey { p, _ := newKey(t); return p }()}, "14.2", "0.9.0", "")
	if !errors.As(err, &ce) || ce.Error() != "The update could not be checked." {
		t.Errorf("bad signature: %v", err)
	}
	if _, err = Check(context.Background(), feed, nil, "14.2", "0.9.0", ""); !errors.Is(err, ErrNoKeys) {
		t.Errorf("no keys: %v", err)
	}
	if ErrNoKeys.Error() != "Updates are not set up in this build." && !strings.Contains(ErrNoKeys.Error(), "updates are not set up in this build") {
		t.Errorf("message: %v", ErrNoKeys)
	}
}
