package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFourPart(t *testing.T) {
	for in, want := range map[string]string{"0.10.0": "0.10.0.0", "1.2.3-beta.1": "1.2.3.0"} {
		if got, err := fourPart(in); err != nil || got != want {
			t.Errorf("fourPart(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := fourPart("dev"); err == nil {
		t.Error("fourPart(dev) is not an error")
	}
}

// The resources carry the repository's version and product name, and the app never asks for elevation.
func TestResourcesFromTheRepository(t *testing.T) {
	out := t.TempDir()
	if err := run("../../..", out); err != nil {
		t.Fatal(err)
	}
	vb, _ := os.ReadFile("../../../VERSION")
	version := strings.TrimSpace(string(vb))
	var info struct {
		Info map[string]map[string]string `json:"info"`
	}
	b, err := os.ReadFile(filepath.Join(out, "info.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &info); err != nil {
		t.Fatal(err)
	}
	if got := info.Info["0409"]["ProductVersion"]; got != version {
		t.Errorf("ProductVersion = %q, want %q", got, version)
	}
	if got := info.Info["0409"]["ProductName"]; got != "Zenmark" {
		t.Errorf("ProductName = %q", got)
	}
	m, _ := os.ReadFile(filepath.Join(out, "wails.exe.manifest"))
	for _, want := range []string{`level="asInvoker"`, `name="org.zenmark.app"`, "permonitorv2", "longPathAware"} {
		if !strings.Contains(string(m), want) {
			t.Errorf("the manifest has no %s", want)
		}
	}
}
