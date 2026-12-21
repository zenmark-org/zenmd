package catalog

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"
)

func keyPair(t testing.TB) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func sign(priv ed25519.PrivateKey, data []byte) []byte {
	return []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(priv, data)))
}

func TestIndexSignature(t *testing.T) {
	pub1, priv1 := keyPair(t)
	pub2, priv2 := keyPair(t)
	pubOther, _ := keyPair(t)
	index := []byte(`{"schema":1,"source":"x","generated":"2026-11-22T18:00:00Z","packs":[]}`)

	if err := VerifyIndex(index, sign(priv1, index), []ed25519.PublicKey{pub1}); err != nil {
		t.Errorf("good signature: %v", err)
	}
	if err := VerifyIndex(index, append(sign(priv1, index), '\n'), []ed25519.PublicKey{pub1}); err != nil {
		t.Errorf("a trailing newline after the signature: %v", err)
	}
	changed := append([]byte(nil), index...)
	changed[10] ^= 1
	for name, c := range map[string]struct {
		index, sig []byte
		keys       []ed25519.PublicKey
	}{
		"a changed byte":   {changed, sign(priv1, index), []ed25519.PublicKey{pub1}},
		"a wrong key":      {index, sign(priv1, index), []ed25519.PublicKey{pubOther}},
		"a missing sig":    {index, nil, []ed25519.PublicKey{pub1}},
		"an empty sig":     {index, []byte("  \n"), []ed25519.PublicKey{pub1}},
		"a sig not base64": {index, []byte("!!!not base64!!!"), []ed25519.PublicKey{pub1}},
		"a short sig":      {index, []byte(base64.StdEncoding.EncodeToString([]byte("short"))), []ed25519.PublicKey{pub1}},
		"no key at all":    {index, sign(priv1, index), nil},
		"three keys":       {index, sign(priv1, index), []ed25519.PublicKey{pubOther, pub2, pub1}},
		"a bad key length": {index, sign(priv1, index), []ed25519.PublicKey{ed25519.PublicKey("short")}},
	} {
		if err := VerifyIndex(c.index, c.sig, c.keys); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Rotation: the current and the next key are both built in; either one signs.
	if err := VerifyIndex(index, sign(priv2, index), []ed25519.PublicKey{pub1, pub2}); err != nil {
		t.Errorf("second (rotated) key: %v", err)
	}
	if err := VerifyIndex(index, sign(priv1, index), []ed25519.PublicKey{pub1, pub2}); err != nil {
		t.Errorf("first key of two: %v", err)
	}
}

func TestParseKey(t *testing.T) {
	pub, _ := keyPair(t)
	s := "ed25519:" + base64.StdEncoding.EncodeToString(pub)
	got, err := ParseKey(s)
	if err != nil || !got.Equal(pub) {
		t.Fatalf("%v %v", got, err)
	}
	for _, bad := range []string{"", "ed25519:", "rsa:AAAA", "ed25519:!!", "ed25519:" + base64.StdEncoding.EncodeToString([]byte("short"))} {
		if _, err := ParseKey(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestParseIndex(t *testing.T) {
	sha := strings.Repeat("a", 64)
	entry := `{"id":"techdocs","kind":"blueprint","version":"2.4.0","name":"T","requires":{"zen":">=0.7.0","layouts":["docs"],"templates":["how-to"]},"url":"https://e.test/t.tar.gz","sha256":"` + sha + `","size":100}`
	good := `{"schema":1,"source":"s","generated":"2026-11-22T18:00:00Z","packs":[` + entry + `]}`
	idx, err := ParseIndex([]byte(good))
	if err != nil || len(idx.Packs) != 1 || idx.Packs[0].Requires.Zen != ">=0.7.0" || idx.Generated.Year() != 2026 {
		t.Fatalf("%+v %v", idx, err)
	}
	bad := map[string]string{
		"schema 2":         strings.Replace(good, `"schema":1`, `"schema":2`, 1),
		"not json":         `{`,
		"bad id":           strings.Replace(good, `"techdocs"`, `"../x"`, 1),
		"bad kind":         strings.Replace(good, `"blueprint"`, `"plugin"`, 1),
		"bad version":      strings.Replace(good, `"2.4.0"`, `"two"`, 1),
		"bad sha":          strings.Replace(good, sha, "zz", 1),
		"http url":         strings.Replace(good, "https://", "http://", 1),
		"file url":         strings.Replace(good, "https://e.test/t.tar.gz", "file:///etc/passwd", 1),
		"size over limit":  strings.Replace(good, `"size":100`, `"size":9999999`, 1),
		"duplicate":        strings.Replace(good, "["+entry+"]", "["+entry+","+entry+"]", 1),
		"no generated":     strings.Replace(good, `"generated":"2026-11-22T18:00:00Z",`, "", 1),
		"too large":        good + strings.Repeat(" ", MaxIndex),
	}
	for name, s := range bad {
		if _, err := ParseIndex([]byte(s)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestChoose(t *testing.T) {
	env := Env{AppVersion: "0.8.0", Layouts: []string{"docs"}, Plugins: []string{"codeblock"}}
	p := func(id, v, zen string, layouts, plugins []string) Pack {
		return Pack{ID: id, Kind: "blueprint", Version: v, Requires: Requires{Zen: zen, Layouts: layouts, Plugins: plugins}}
	}
	packs := []Pack{
		p("techdocs", "2.3.0", ">=0.7.0", []string{"docs"}, []string{"codeblock"}),
		p("techdocs", "2.4.0", ">=0.9.0", nil, nil),
		p("techdocs", "2.5.0", ">=0.7.0", []string{"docs", "nope"}, nil),
		p("techdocs", "2.2.0", "", nil, nil),
		p("other", "9.0.0", ">=0.1.0", nil, nil),
	}
	c := Choose(env, packs, "techdocs")
	if c.Best == nil || c.Best.Version != "2.3.0" {
		t.Fatalf("best: %+v", c.Best)
	}
	if c.Blocked == nil || c.Blocked.Version != "2.5.0" || !strings.Contains(c.Needs, "layout nope") {
		t.Errorf("blocked: %+v %q", c.Blocked, c.Needs)
	}
	if c.State() != StateAvailable {
		t.Errorf("state %q", c.State())
	}

	// Only a newer one that needs a later zen: state needs, with the reason.
	c = Choose(env, []Pack{p("a", "1.0.0", ">=0.9.0", nil, nil)}, "a")
	if c.Best != nil || c.State() != StateNeeds || c.Needs != "Zenmark 0.9" {
		t.Errorf("needs zen: %+v %q %q", c.Best, c.State(), c.Needs)
	}
	c = Choose(env, []Pack{p("a", "1.0.0", "", nil, []string{"diagram"})}, "a")
	if c.Best != nil || c.State() != StateNeeds || !strings.Contains(c.Needs, "plugin diagram") {
		t.Errorf("needs plugin: %q", c.Needs)
	}
	// Nothing listed for the id.
	if c = Choose(env, packs, "missing"); c.Best != nil || c.Blocked != nil || c.State() != "" {
		t.Errorf("missing: %+v", c)
	}

	// Version order is semver: 10 > 9, and a release beats its pre-release.
	pre := []Pack{p("a", "1.9.0", "", nil, nil), p("a", "1.10.0", "", nil, nil), p("a", "1.10.0-rc1", "", nil, nil)}
	if c = Choose(env, pre, "a"); c.Best.Version != "1.10.0" {
		t.Errorf("order: %s", c.Best.Version)
	}

	// Ranges.
	for _, tc := range []struct {
		app, rng string
		fits     bool
	}{
		{"0.8.0", ">=0.7.0", true},
		{"0.8.0", ">=0.8.0", true},
		{"0.8.0", ">0.8.0", false},
		{"0.8.0", ">=0.7.0 <0.9.0", true},
		{"0.8.0", ">=0.7.0, <0.8.0", false},
		{"0.8.0", "<=0.8.0", true},
		{"0.8.0", "0.8.0", true},
		{"0.8.0", "=0.8.1", false},
		{"0.8.0-rc1", ">=0.8.0", false},
		{"dev", ">=99.0.0", true}, // a development build fits everything
		{"0.8.0", "banana", false},
		{"0.8.0", ">=", false},
	} {
		e := env
		e.AppVersion = tc.app
		c := Choose(e, []Pack{p("a", "1.0.0", tc.rng, nil, nil)}, "a")
		if got := c.Best != nil; got != tc.fits {
			t.Errorf("app %s range %q: fits %v, want %v", tc.app, tc.rng, got, tc.fits)
		}
	}
}
