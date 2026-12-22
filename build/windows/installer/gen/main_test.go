package main

import (
	"encoding/xml"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const root = "../../../.."
const pub = `CN=Zenmark Studios, O="Zenmark Studios", C=RO`

func version(t *testing.T) string {
	b, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(b))
}

// The package: identity, the certificate's publisher, the four-part version, the arch, Open with for .md and
// .markdown, zenmd.exe as an App Execution Alias, Windows 10 2004 (19041) and later, and the logos.
func TestManifest(t *testing.T) {
	for _, arch := range []string{"x64", "arm64"} {
		out := t.TempDir()
		if err := writeManifest(root, arch, pub, out); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(out, "AppxManifest.xml"))
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Identity struct {
				Name, Publisher, Version, ProcessorArchitecture string `xml:",attr"`
			}
			Dependencies struct {
				TargetDeviceFamily struct{ MinVersion string `xml:",attr"` }
			}
		}
		if err := xml.Unmarshal(b, &m); err != nil {
			t.Fatalf("%s: not XML: %v", arch, err)
		}
		if m.Identity.Name != identity || m.Identity.Publisher != pub || m.Identity.Version != version(t)+".0" || m.Identity.ProcessorArchitecture != arch {
			t.Errorf("%s: identity %+v", arch, m.Identity)
		}
		if m.Dependencies.TargetDeviceFamily.MinVersion != "10.0.19041.0" {
			t.Errorf("%s: min version %q", arch, m.Dependencies.TargetDeviceFamily.MinVersion)
		}
		s := string(b)
		for _, want := range []string{"<uap:FileType>.md</uap:FileType>", "<uap:FileType>.markdown</uap:FileType>",
			`Alias="zenmd.exe"`, `desktop4:SupportsMultipleInstances="true"`, `Executable="Zenmark.exe"`, `rescap:Capability Name="runFullTrust"`, "<PublisherDisplayName>Zenmark Studios</PublisherDisplayName>"} {
			if !strings.Contains(s, want) {
				t.Errorf("%s: the manifest has no %s", arch, want)
			}
		}
		for _, l := range logos {
			f, err := os.Open(filepath.Join(out, "Assets", l.name))
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(f)
			f.Close()
			if err != nil || img.Bounds().Dx() != l.size || img.Bounds().Dy() != l.size {
				t.Errorf("%s: %v %v", l.name, err, img.Bounds())
			}
		}
	}
}

// The App Installer file points at itself in the latest release and at this version's bundle.
func TestAppInstaller(t *testing.T) {
	out := filepath.Join(t.TempDir(), "Zenmark.appinstaller")
	if err := writeAppInstaller(root, pub, out); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(out)
	var a struct {
		Version, Uri string `xml:",attr"`
		MainBundle  struct {
			Name, Publisher, Version, Uri string `xml:",attr"`
		}
		UpdateSettings struct {
			OnLaunch *struct {
				HoursBetweenUpdateChecks string `xml:",attr"`
			}
			AutomaticBackgroundTask *struct{}
		}
	}
	if err := xml.Unmarshal(b, &a); err != nil {
		t.Fatal(err)
	}
	v := version(t)
	if a.Uri != selfURL || a.Version != v+".0" {
		t.Errorf("appinstaller %q %q", a.Uri, a.Version)
	}
	if a.MainBundle.Uri != "https://github.com/zenmark-org/zenmd/releases/download/v"+v+"/Zenmark-"+v+".msixbundle" ||
		a.MainBundle.Publisher != pub || a.MainBundle.Name != identity {
		t.Errorf("bundle %+v", a.MainBundle)
	}
	if a.UpdateSettings.OnLaunch == nil || a.UpdateSettings.AutomaticBackgroundTask == nil {
		t.Error("no update checks at launch and in the background")
	}
}

func TestRefusals(t *testing.T) {
	dir := t.TempDir()
	if err := writeManifest(root, "x64", "", dir); err == nil {
		t.Error("no publisher is not an error")
	}
	if err := writeManifest(root, "x64", "Zenmark", dir); err == nil {
		t.Error("a publisher that is no subject is not an error")
	}
	if err := writeManifest(root, "x86", pub, dir); err == nil {
		t.Error("x86 is not an error")
	}
	// Values are escaped: a subject with & and quotes stays one attribute.
	out := t.TempDir()
	if err := writeManifest(root, "x64", `CN=A & "B"`, out); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(out, "AppxManifest.xml"))
	var m struct {
		Identity struct{ Publisher string `xml:",attr"` }
	}
	if err := xml.Unmarshal(b, &m); err != nil || m.Identity.Publisher != `CN=A & "B"` {
		t.Errorf("publisher %q, %v", m.Identity.Publisher, err)
	}
}

func TestPublisherName(t *testing.T) {
	for in, want := range map[string]string{pub: "Zenmark Studios", "CN=Ada": "Ada", `CN=X, O="Y Ltd"`: "Y Ltd"} {
		if got := publisherName(in); got != want {
			t.Errorf("publisherName(%q) = %q, want %q", in, got, want)
		}
	}
}
