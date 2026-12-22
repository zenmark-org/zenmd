// Command resinfo writes the Windows resources' inputs for `wails3 generate syso`: info.json (the version
// information Explorer shows) and wails.exe.manifest (per-monitor DPI, common controls, no elevation), from
// VERSION and build/config.yml, so the version is never typed twice (packaging/windows, phase 2).
//
// Usage: go run ./build/windows/resinfo -out <dir>
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

type config struct {
	Info struct {
		CompanyName string `yaml:"companyName"`
		ProductName string `yaml:"productName"`
		BundleID    string `yaml:"bundleId"`
		Description string `yaml:"description"`
		Copyright   string `yaml:"copyright"`
		Comments    string `yaml:"comments"`
	} `yaml:"info"`
}

var numeric = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)`)

// fourPart is the Windows form of a SemVer version: major.minor.patch.0 (a pre-release keeps its numbers).
func fourPart(v string) (string, error) {
	m := numeric.FindStringSubmatch(v)
	if m == nil {
		return "", fmt.Errorf("version %q is not major.minor.patch", v)
	}
	return m[1] + "." + m[2] + "." + m[3] + ".0", nil
}

func main() {
	root := flag.String("root", ".", "the repository root")
	out := flag.String("out", "build/windows", "where info.json and wails.exe.manifest go")
	flag.Parse()
	if err := run(*root, *out); err != nil {
		fmt.Fprintln(os.Stderr, "resinfo:", err)
		os.Exit(1)
	}
}

func run(root, out string) error {
	vb, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		return err
	}
	version := strings.TrimSpace(string(vb))
	win, err := fourPart(version)
	if err != nil {
		return err
	}
	cb, err := os.ReadFile(filepath.Join(root, "build", "config.yml"))
	if err != nil {
		return err
	}
	var c config
	if err := yaml.Unmarshal(cb, &c); err != nil {
		return err
	}
	info := map[string]any{
		"fixed": map[string]string{"file_version": win, "product_version": win},
		"info": map[string]any{"0409": map[string]string{
			"FileVersion": version, "ProductVersion": version, "CompanyName": c.Info.CompanyName,
			"FileDescription": c.Info.Description, "LegalCopyright": c.Info.Copyright,
			"ProductName": c.Info.ProductName, "Comments": c.Info.Comments,
		}},
	}
	ib, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "info.json"), append(ib, '\n'), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(out, "wails.exe.manifest"), []byte(manifest(c.Info.BundleID, win)), 0o644)
}

func manifest(id, version string) string {
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly manifestVersion="1.0" xmlns="urn:schemas-microsoft-com:asm.v1" xmlns:asmv3="urn:schemas-microsoft-com:asm.v3">
    <assemblyIdentity type="win32" name="` + id + `" version="` + version + `" processorArchitecture="*"/>
    <dependency>
        <dependentAssembly>
            <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
        </dependentAssembly>
    </dependency>
    <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
        <application>
            <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/> <!-- Windows 10 and 11 -->
        </application>
    </compatibility>
    <asmv3:application>
        <asmv3:windowsSettings>
            <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
            <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">permonitorv2,permonitor</dpiAwareness>
            <longPathAware xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">true</longPathAware>
        </asmv3:windowsSettings>
    </asmv3:application>
    <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
        <security>
            <requestedPrivileges>
                <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
            </requestedPrivileges>
        </security>
    </trustInfo>
</assembly>
`
}
