// Command gen writes what makeappx packs for Zenmark's MSIX (specs/packaging/windows, phase 3), from VERSION and
// build/config.yml so nothing is typed twice:
//
//	gen manifest -arch x64|arm64 -publisher "CN=..." -out <layout dir>   AppxManifest.xml and Assets\*.png
//	gen appinstaller -publisher "CN=..." -out <file>                      Zenmark.appinstaller
//
// The publisher must be the signing certificate's subject, exactly; Windows refuses the package otherwise.
package main

import (
	_ "embed"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	"gopkg.in/yaml.v3"
)

//go:embed AppxManifest.xml.tmpl
var manifestTmpl string

//go:embed Zenmark.appinstaller.tmpl
var appInstallerTmpl string

// Release addresses: the App Installer file of the latest release, and the bundle of one version.
const (
	repo     = "https://github.com/zenmark-org/zenmd"
	selfURL  = repo + "/releases/latest/download/Zenmark.appinstaller"
	identity = "org.zenmark.app"
)

func bundleURL(version string) string {
	return fmt.Sprintf("%s/releases/download/v%s/Zenmark-%s.msixbundle", repo, version, version)
}

// logos are the package's images: name, size in pixels.
var logos = []struct {
	name string
	size int
}{{"Square44x44Logo.png", 44}, {"Square150x150Logo.png", 150}, {"StoreLogo.png", 50}}

type values struct {
	Identity, Publisher, PublisherName, Version, Arch, Product, Description, Self, Bundle string
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: gen manifest|appinstaller [flags]")
		os.Exit(2)
	}
	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	root := fs.String("root", ".", "the repository root")
	arch := fs.String("arch", "x64", "x64 or arm64 (manifest)")
	publisher := fs.String("publisher", os.Getenv("WINDOWS_PUBLISHER"), "the signing certificate's subject")
	out := fs.String("out", "", "the layout folder (manifest) or the file (appinstaller)")
	_ = fs.Parse(os.Args[2:])
	var err error
	switch os.Args[1] {
	case "manifest":
		err = writeManifest(*root, *arch, *publisher, *out)
	case "appinstaller":
		err = writeAppInstaller(*root, *publisher, *out)
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}

var numeric = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)

// load reads the version (a release version: major.minor.patch, which MSIX needs as four numbers) and the names.
func load(root, publisher string) (values, string, error) {
	if publisher == "" {
		return values{}, "", errors.New("no publisher: give -publisher or WINDOWS_PUBLISHER (the certificate's subject)")
	}
	if !strings.HasPrefix(publisher, "CN=") {
		return values{}, "", fmt.Errorf("publisher %q is not a certificate subject (CN=...)", publisher)
	}
	vb, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		return values{}, "", err
	}
	version := strings.TrimSpace(string(vb))
	if !numeric.MatchString(version) {
		return values{}, "", fmt.Errorf("version %q: an MSIX needs a release version, major.minor.patch", version)
	}
	cb, err := os.ReadFile(filepath.Join(root, "build", "config.yml"))
	if err != nil {
		return values{}, "", err
	}
	var c struct {
		Info struct {
			ProductName string `yaml:"productName"`
			Description string `yaml:"description"`
			Copyright   string `yaml:"copyright"`
		} `yaml:"info"`
	}
	if err := yaml.Unmarshal(cb, &c); err != nil {
		return values{}, "", err
	}
	v := values{
		Identity: identity, Publisher: publisher, PublisherName: publisherName(publisher), Version: version + ".0",
		Product: c.Info.ProductName, Description: c.Info.Description, Self: selfURL, Bundle: bundleURL(version),
	}
	return v, version, nil
}

// publisherName is the certificate's organisation (O=) or common name (CN=), shown as the publisher.
func publisherName(subject string) string {
	name := ""
	for _, part := range strings.Split(subject, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		if k == "O" {
			return strings.Trim(v, `"`)
		}
		if k == "CN" && name == "" {
			name = strings.Trim(v, `"`)
		}
	}
	return name
}

// render fills a template with every value XML-escaped.
func render(tmpl string, v values) (string, error) {
	esc := func(s string) string {
		var b strings.Builder
		_ = xml.EscapeText(&b, []byte(s))
		return strings.ReplaceAll(b.String(), `"`, "&quot;")
	}
	e := values{esc(v.Identity), esc(v.Publisher), esc(v.PublisherName), esc(v.Version), esc(v.Arch), esc(v.Product), esc(v.Description), esc(v.Self), esc(v.Bundle)}
	t, err := template.New("t").Option("missingkey=error").Parse(tmpl)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if err := t.Execute(&b, e); err != nil {
		return "", err
	}
	return b.String(), nil
}

func writeManifest(root, arch, publisher, out string) error {
	if arch != "x64" && arch != "arm64" {
		return fmt.Errorf("arch %q: x64 or arm64", arch)
	}
	if out == "" {
		return errors.New("no -out folder")
	}
	v, _, err := load(root, publisher)
	if err != nil {
		return err
	}
	v.Arch = arch
	m, err := render(manifestTmpl, v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(out, "Assets"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "AppxManifest.xml"), []byte(m), 0o644); err != nil {
		return err
	}
	return writeLogos(filepath.Join(root, "build", "appicon.png"), filepath.Join(out, "Assets"))
}

func writeAppInstaller(root, publisher, out string) error {
	if out == "" {
		return errors.New("no -out file")
	}
	v, _, err := load(root, publisher)
	if err != nil {
		return err
	}
	a, err := render(appInstallerTmpl, v)
	if err != nil {
		return err
	}
	return os.WriteFile(out, []byte(a), 0o644)
}

// writeLogos scales the app icon down to each logo (an area average, enough for a downscale).
func writeLogos(icon, dir string) error {
	f, err := os.Open(icon)
	if err != nil {
		return err
	}
	defer f.Close()
	src, err := png.Decode(f)
	if err != nil {
		return err
	}
	for _, l := range logos {
		out, err := os.Create(filepath.Join(dir, l.name))
		if err != nil {
			return err
		}
		err = png.Encode(out, scale(src, l.size))
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func scale(src image.Image, size int) *image.NRGBA {
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		y0, y1 := b.Min.Y+y*b.Dy()/size, b.Min.Y+(y+1)*b.Dy()/size
		for x := 0; x < size; x++ {
			x0, x1 := b.Min.X+x*b.Dx()/size, b.Min.X+(x+1)*b.Dx()/size
			var r, g, bl, a, n uint64
			for sy := y0; sy < max(y1, y0+1); sy++ {
				for sx := x0; sx < max(x1, x0+1); sx++ {
					c := color.NRGBA64Model.Convert(src.At(sx, sy)).(color.NRGBA64)
					// premultiply so transparent pixels do not darken the edge
					r += uint64(c.R) * uint64(c.A)
					g += uint64(c.G) * uint64(c.A)
					bl += uint64(c.B) * uint64(c.A)
					a += uint64(c.A)
					n++
				}
			}
			if a == 0 {
				continue
			}
			dst.SetNRGBA(x, y, color.NRGBA{uint8(r / a >> 8), uint8(g / a >> 8), uint8(bl / a >> 8), uint8(a / n >> 8)})
		}
	}
	return dst
}
