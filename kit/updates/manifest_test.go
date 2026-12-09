package updates

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

const goodURL = "https://github.com/zenmark-org/zenmd/releases/download/v0.9.1/Zenmark-0.9.1.dmg"

func goodManifest() Manifest {
	return Manifest{Version: "0.9.1", Date: "2026-12-20", Notes: "Fixes.", URL: goodURL,
		SHA256: strings.Repeat("ab", 32), Size: 123456, MinimumSystem: "13.0"}
}

func newKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

// signed returns the manifest's JSON and its base64 signature.
func signed(t *testing.T, m Manifest, priv ed25519.PrivateKey) (data, sig []byte) {
	t.Helper()
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return data, []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, data)))
}

func TestParseManifest(t *testing.T) {
	pub, priv := newKey(t)
	pub2, priv2 := newKey(t)
	other, _ := newKey(t)

	data, sig := signed(t, goodManifest(), priv)
	m, err := ParseManifest(data, sig, []ed25519.PublicKey{pub})
	if err != nil || m.Version != "0.9.1" || m.Size != 123456 {
		t.Fatalf("good manifest: %+v, %v", m, err)
	}
	// A rotated key: the second of several built-in keys.
	data2, sig2 := signed(t, goodManifest(), priv2)
	if _, err := ParseManifest(data2, sig2, []ed25519.PublicKey{pub, pub2}); err != nil {
		t.Errorf("second key: %v", err)
	}
	// Surrounding whitespace in the .sig file is fine.
	if _, err := ParseManifest(data, append(sig, '\n'), []ed25519.PublicKey{pub}); err != nil {
		t.Errorf("sig newline: %v", err)
	}

	bad := map[string]func() ([]byte, []byte, []ed25519.PublicKey){
		"no keys built in":   func() ([]byte, []byte, []ed25519.PublicKey) { return data, sig, nil },
		"wrong key":          func() ([]byte, []byte, []ed25519.PublicKey) { return data, sig, []ed25519.PublicKey{other} },
		"missing signature":  func() ([]byte, []byte, []ed25519.PublicKey) { return data, nil, []ed25519.PublicKey{pub} },
		"garbage signature":  func() ([]byte, []byte, []ed25519.PublicKey) { return data, []byte("!!!"), []ed25519.PublicKey{pub} },
		"changed byte":       func() ([]byte, []byte, []ed25519.PublicKey) { return []byte(strings.Replace(string(data), "0.9.1", "0.9.2", 1)), sig, []ed25519.PublicKey{pub} },
		"manifest and signature of different releases": func() ([]byte, []byte, []ed25519.PublicKey) {
			m := goodManifest()
			m.Version = "0.9.0"
			m.URL = strings.ReplaceAll(goodURL, "0.9.1", "0.9.0")
			d, _ := signed(t, m, priv)
			return d, sig, []ed25519.PublicKey{pub}
		},
	}
	for name, f := range bad {
		d, s, k := f()
		if _, err := ParseManifest(d, s, k); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}

	// Signed but with a bad field: each is rejected.
	fields := map[string]func(*Manifest){
		"not semver":        func(m *Manifest) { m.Version = "latest" },
		"semver with slash": func(m *Manifest) { m.Version = "1.0.0/../x" },
		"two parts":         func(m *Manifest) { m.Version = "1.2" },
		"url elsewhere":     func(m *Manifest) { m.URL = "https://example.com/Zenmark.dmg" },
		"url http":          func(m *Manifest) { m.URL = strings.Replace(goodURL, "https", "http", 1) },
		"url dotdot":        func(m *Manifest) { m.URL = "https://github.com/zenmark-org/zenmd/releases/download/../../x.dmg" },
		"url encoded dotdot": func(m *Manifest) { m.URL = "https://github.com/zenmark-org/zenmd/releases/download/%2e%2e/x.dmg" },
		"url other repo":    func(m *Manifest) { m.URL = "https://github.com/zenmark-org/zenmd-evil/releases/download/v1/x.dmg" },
		"url userinfo":      func(m *Manifest) { m.URL = "https://github.com/zenmark-org/zenmd/releases/download/@evil.com/x.dmg" },
		"size over 1 GB":    func(m *Manifest) { m.Size = 1<<30 + 1 },
		"size zero":         func(m *Manifest) { m.Size = 0 },
		"sha not hex":       func(m *Manifest) { m.SHA256 = "xyz" },
		"notes over 4 KB":   func(m *Manifest) { m.Notes = strings.Repeat("a", 4097) },
		"bad system":        func(m *Manifest) { m.MinimumSystem = "new" },
	}
	for name, f := range fields {
		m := goodManifest()
		f(&m)
		d, s := signed(t, m, priv)
		if _, err := ParseManifest(d, s, []ed25519.PublicKey{pub}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Exactly 1 GB is allowed.
	m1 := goodManifest()
	m1.Size = 1 << 30
	d, s := signed(t, m1, priv)
	if _, err := ParseManifest(d, s, []ed25519.PublicKey{pub}); err != nil {
		t.Errorf("1 GB: %v", err)
	}
}

func TestNotSetUp(t *testing.T) {
	_, priv := newKey(t)
	data, sig := signed(t, goodManifest(), priv)
	_, err := ParseManifest(data, sig, nil)
	if err == nil || err != ErrNoKeys || !strings.Contains(err.Error(), "updates are not set up in this build") {
		t.Errorf("no keys: %v", err)
	}
}

func TestBuiltInKeys(t *testing.T) {
	a, _ := newKey(t)
	b, _ := newKey(t)
	ea, eb := base64.StdEncoding.EncodeToString(a), base64.StdEncoding.EncodeToString(b)
	keys, err := ParseKeys("# the keys\n" + ea + "\n\n" + eb + " \n")
	if err != nil || len(keys) != 2 || !keys[0].Equal(a) || !keys[1].Equal(b) {
		t.Fatalf("lines: %v %v", keys, err)
	}
	keys, err = ParseKeys(ea + "," + eb)
	if err != nil || len(keys) != 2 {
		t.Fatalf("commas (ldflags): %v %v", keys, err)
	}
	if _, err := ParseKeys("not base64 key"); err == nil {
		t.Error("bad key accepted")
	}
	if keys, err := ParseKeys(""); err != nil || len(keys) != 0 {
		t.Errorf("empty: %v %v", keys, err)
	}
	old := keyList
	t.Cleanup(func() { keyList = old })
	keyList = ea
	if got := BuiltInKeys(); len(got) != 1 || !got[0].Equal(a) {
		t.Errorf("BuiltInKeys: %v", got)
	}
	keyList = "garbage"
	if got := BuiltInKeys(); len(got) != 0 {
		t.Errorf("a bad built-in list must give no keys, got %v", got)
	}
}

func TestSystemVersion(t *testing.T) {
	m := goodManifest()
	m.MinimumSystem = "14.0"
	if err := CheckSystem(m, "13.6.1"); err == nil || err.Error() != "needs macOS 14" {
		t.Errorf("older system: %v", err)
	}
	if err := CheckSystem(m, "14.0"); err != nil {
		t.Errorf("equal: %v", err)
	}
	if err := CheckSystem(m, "15.2"); err != nil {
		t.Errorf("newer: %v", err)
	}
	m.MinimumSystem = "14.4"
	if err := CheckSystem(m, "14.1"); err == nil || err.Error() != "needs macOS 14.4" {
		t.Errorf("minor: %v", err)
	}
	m.MinimumSystem = ""
	if err := CheckSystem(m, "10.0"); err != nil {
		t.Errorf("no minimum: %v", err)
	}
}

func TestNewer(t *testing.T) {
	cases := []struct {
		latest, current, seen string
		want                  bool
	}{
		{"0.9.1", "0.9.0", "", true},
		{"0.9.0", "0.9.0", "", false},   // the same: up to date
		{"0.8.9", "0.9.0", "", false},   // a downgrade
		{"0.10.0", "0.9.0", "", true},   // numeric, not text, order
		{"1.0.0", "1.0.0-rc.1", "", true},
		{"1.0.0-rc.1", "1.0.0", "", false},
		{"0.9.1", "0.9.0", "0.9.2", false}, // below the newest ever seen: a replay
		{"0.9.2", "0.9.0", "0.9.2", true},  // the one seen is fine
		{"0.9.3", "0.9.0", "0.9.2", true},
		{"0.9.1", "0.9.0", "garbage", true}, // a damaged state does not block
		{"0.9.1", "dev", "", true},          // a dev build counts as older than any release
	}
	for _, c := range cases {
		m := goodManifest()
		m.Version = c.latest
		if got := Newer(m, c.current, c.seen); got != c.want {
			t.Errorf("Newer(%s, current %s, seen %s) = %v, want %v", c.latest, c.current, c.seen, got, c.want)
		}
	}
	if got := Max("0.9.2", "0.10.0"); got != "0.10.0" {
		t.Errorf("Max: %s", got)
	}
	if got := Max("", "0.9.0"); got != "0.9.0" {
		t.Errorf("Max empty: %s", got)
	}
}
