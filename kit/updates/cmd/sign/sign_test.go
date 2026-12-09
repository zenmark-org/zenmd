package main

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readKey(t *testing.T, dir, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSignRoundTrip(t *testing.T) {
	dir := t.TempDir()
	var out, errb bytes.Buffer
	keys := filepath.Join(dir, "keys")
	if code := run([]string{"-keygen", keys}, nil, &out, &errb); code != 0 {
		t.Fatalf("keygen %d: %s", code, errb.String())
	}
	privFile := filepath.Join(keys, "update-key.private")
	if info, err := os.Stat(privFile); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("private key file: %v %v", info, err)
	}
	pubText := strings.TrimSpace(string(readKey(t, keys, "update-key.public")))
	pubBytes, err := base64.StdEncoding.DecodeString(pubText)
	if err != nil || len(pubBytes) != ed25519.PublicKeySize {
		t.Fatalf("public key: %q %v", pubText, err)
	}
	if strings.Contains(out.String(), strings.TrimSpace(string(readKey(t, keys, "update-key.private")))) {
		t.Error("keygen printed the private key")
	}

	manifest := filepath.Join(dir, "update.json")
	os.WriteFile(manifest, []byte(`{"version":"0.9.1"}`), 0o644)
	errb.Reset()
	if code := run([]string{"-key-file", privFile, manifest}, nil, &out, &errb); code != 0 {
		t.Fatalf("sign %d: %s", code, errb.String())
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(readKey(t, dir, "update.json.sig"))))
	if err != nil {
		t.Fatal(err)
	}
	if !ed25519.Verify(ed25519.PublicKey(pubBytes), []byte(`{"version":"0.9.1"}`), sig) {
		t.Error("the signature does not verify")
	}
	// The key from the environment gives the same signature (Ed25519 is deterministic).
	privText := strings.TrimSpace(string(readKey(t, keys, "update-key.private")))
	os.Remove(filepath.Join(dir, "update.json.sig"))
	if code := run([]string{manifest}, func(k string) string {
		if k == "ZEN_UPDATE_KEY" {
			return privText
		}
		return ""
	}, &out, &errb); code != 0 {
		t.Fatalf("sign from env %d: %s", code, errb.String())
	}
	sig2, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(string(readKey(t, dir, "update.json.sig"))))
	if !bytes.Equal(sig, sig2) {
		t.Error("file and environment keys gave different signatures")
	}
}

func TestNoKeyFlag(t *testing.T) {
	dir := t.TempDir()
	manifest := filepath.Join(dir, "update.json")
	os.WriteFile(manifest, []byte("{}"), 0o644)
	var out, errb bytes.Buffer
	// A key given as a flag value is refused: there is no such flag.
	for _, args := range [][]string{
		{"-key", "AAAA", manifest},
		{"--key=AAAA", manifest},
		{"-private-key", "AAAA", manifest},
		{"-key-file=" + "AAAA\n", manifest},
	} {
		errb.Reset()
		if code := run(args, func(string) string { return "" }, &out, &errb); code == 0 {
			t.Errorf("%v: accepted", args)
		}
	}
	// Without a file or the environment it fails, and writes nothing.
	errb.Reset()
	if code := run([]string{manifest}, func(string) string { return "" }, &out, &errb); code == 0 {
		t.Error("signed without a key")
	}
	if _, err := os.Stat(manifest + ".sig"); err == nil {
		t.Error("wrote a signature without a key")
	}
	// A key in the environment of the wrong length is refused.
	if code := run([]string{manifest}, func(string) string { return "c2hvcnQ=" }, &out, &errb); code == 0 {
		t.Error("a short key was accepted")
	}
	// A key file that others can read is refused.
	bad := filepath.Join(dir, "loose")
	os.WriteFile(bad, []byte(base64.StdEncoding.EncodeToString(make([]byte, ed25519.PrivateKeySize))), 0o644)
	if code := run([]string{"-key-file", bad, manifest}, nil, &out, &errb); code == 0 {
		t.Error("a world-readable key file was accepted")
	}
}
