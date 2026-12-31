package ios

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// task ios:release (release.sh), with stand-in commands on the PATH: nothing is built, signed or installed.

type release struct {
	out   string
	calls string
	err   error
}

const fakeHash = "0123456789ABCDEF0123456789ABCDEF01234567"

func runRelease(t *testing.T, devices []string, fail string, env ...string) release {
	t.Helper()
	if runtime.GOOS != "darwin" {
		t.Skip("release.sh is for macOS, and reads with plutil")
	}
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		file := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"release.sh", "ExportOptions.plist"} {
		body, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		write("ios/"+name, string(body))
	}
	calls := filepath.Join(dir, "calls")
	write("calls", "")
	write("ios/build.sh", "#!/bin/sh\necho \"build.sh $*\" >>'"+calls+"'\n")
	write("ios/zenmark/app-assembly.yml", "")
	write("ios/zenmark/App/ZenmarkApp.swift", "")
	write("devices", `{"result":{"devices":[`+strings.Join(devices, ",")+`]}}`)
	write("bin/uname", "#!/bin/sh\necho Darwin\n")
	write("bin/xcodebuild", `#!/bin/sh
case "$*" in *-showBuildSettings*) echo '    DEVELOPMENT_TEAM = ABCDE12345'; exit 0 ;; esac
echo "xcodebuild $*" >>'`+calls+`'
echo 'Signing Identity: "Apple Distribution: X (`+fakeHash+`)"'
case "$*" in *`+orNone(fail)+`*) echo "error: stand-in failure (`+fakeHash+`)"; exit 1 ;; esac
while [ $# -gt 0 ]; do
	case "$1" in
	-archivePath) mkdir -p "$2" ;;
	-exportPath) mkdir -p "$2" && : >"$2/Zenmark.ipa" ;;
	esac
	shift
done
`)
	write("bin/xcrun", `#!/bin/sh
case "$1 $2" in
"--sdk iphoneos") exit 0 ;;
"devicectl list") cat '`+dir+`/devices' >"$5" ;;
devicectl\ *) echo "xcrun $*" >>'`+calls+`' ;;
*) echo "xcrun $*" >>'`+calls+`' ;;
esac
`)
	cmd := exec.Command("bash", filepath.Join(dir, "ios", "release.sh"))
	cmd.Env = append([]string{"PATH=" + filepath.Join(dir, "bin") + ":" + os.Getenv("PATH"), "HOME=" + dir}, env...)
	out, err := cmd.CombinedOutput()
	log, _ := os.ReadFile(calls)
	return release{out: string(out), calls: string(log), err: err}
}

func orNone(s string) string {
	if s == "" {
		return "no-such-argument"
	}
	return s
}

func TestReleaseScript(t *testing.T) {
	desk := device("Desk iPad", "U1", "physical", "connected", "enabled")
	off := device("New iPad", "U3", "physical", "connected", "disabled")
	sim := device("A simulator", "U5", "simulated", "connected", "enabled")
	away := device("Away iPad", "U4", "physical", "unavailable", "enabled")

	t.Run("archive, export and install", func(t *testing.T) {
		r := runRelease(t, []string{sim, desk}, "")
		if r.err != nil {
			t.Fatalf("%v\n%s", r.err, r.out)
		}
		lines := strings.Split(strings.TrimSpace(r.calls), "\n")
		want := []struct{ prefix, holds string }{
			{"build.sh zenmark", ""},
			{"xcodebuild archive", "-configuration Release"},
			{"xcodebuild -exportArchive", "ExportOptions.plist"},
			{"xcrun devicectl device install app --device U1", "Zenmark.ipa"},
			{"xcrun devicectl device process launch", "org.zenmark.ios.zenmark"},
		}
		if len(lines) != len(want) {
			t.Fatalf("calls:\n%s", r.calls)
		}
		for i, w := range want {
			if !strings.HasPrefix(lines[i], w.prefix) || !strings.Contains(lines[i], w.holds) {
				t.Errorf("call %d is %q, want %s … %s", i, lines[i], w.prefix, w.holds)
			}
		}
		for _, i := range []int{1, 2} {
			if !strings.Contains(lines[i], "-allowProvisioningUpdates") {
				t.Errorf("%q: no -allowProvisioningUpdates", lines[i])
			}
		}
		if !strings.Contains(lines[1], "/ios/build/zenmark/") || !strings.Contains(lines[1], "generic/platform=iOS") {
			t.Errorf("archive: %q", lines[1])
		}
		if regexp.MustCompile(`[0-9A-F]{40}`).MatchString(r.out) {
			t.Errorf("a certificate's hash is printed:\n%s", r.out)
		}
	})

	t.Run("settings", func(t *testing.T) {
		r := runRelease(t, []string{desk}, "", "TEAM=ZZZZZ99999", "BUNDLE_ID=com.example.read", "DEVICE=U1")
		if r.err != nil || !strings.Contains(r.calls, "DEVELOPMENT_TEAM=ZZZZZ99999") ||
			!strings.Contains(r.calls, "PRODUCT_BUNDLE_IDENTIFIER=com.example.read") {
			t.Errorf("%v\n%s\n%s", r.err, r.calls, r.out)
		}
	})

	t.Run("Developer Mode off installs too", func(t *testing.T) {
		r := runRelease(t, []string{off}, "")
		if r.err != nil || !strings.Contains(r.calls, "install app --device U3") {
			t.Errorf("%v\n%s\n%s", r.err, r.calls, r.out)
		}
	})

	t.Run("nothing to install on", func(t *testing.T) {
		for _, devices := range [][]string{nil, {sim}, {away}} {
			r := runRelease(t, devices, "", "DEVICE=")
			if r.err == nil || !strings.Contains(r.out, "No iPhone or iPad found") || r.calls != "" {
				t.Errorf("%v\n%s\n%s", r.err, r.calls, r.out)
			}
		}
		r := runRelease(t, []string{sim, desk}, "", "DEVICE=A simulator")
		if r.err == nil || r.calls != "" {
			t.Errorf("a simulator: %v\n%s\n%s", r.err, r.calls, r.out)
		}
	})

	t.Run("a failed export installs nothing and prints no hash", func(t *testing.T) {
		r := runRelease(t, []string{desk}, "-exportArchive")
		if r.err == nil || strings.Contains(r.calls, "install app") || strings.Contains(r.out, fakeHash) ||
			!strings.Contains(r.out, "Apple Distribution") {
			t.Errorf("%v\n%s\n%s", r.err, r.calls, r.out)
		}
	})

	t.Run("export options", func(t *testing.T) {
		body, err := os.ReadFile("ExportOptions.plist")
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"<key>method</key>", "<string>release-testing</string>",
			"<key>signingStyle</key>", "<string>automatic</string>"} {
			if !strings.Contains(string(body), want) {
				t.Errorf("ExportOptions.plist has no %s", want)
			}
		}
	})
}

func TestReleaseHowTo(t *testing.T) {
	data, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(data), "\n## Use Zenmark without Developer Mode\n")
	if !ok {
		t.Fatal("README.md has no section \"Use Zenmark without Developer Mode\"")
	}
	section, _, _ = strings.Cut(section, "\n## ")
	// The certificate, the steps and the yearly renewal are in the guide.
	for _, want := range []string{"task ios:release", "Developer Mode", "(../../docs/wiki/IOS-SIGNING.md)"} {
		if !strings.Contains(section, want) {
			t.Errorf("the section does not say %q", want)
		}
	}
}
