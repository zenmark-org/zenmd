package ios

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// task ios:iphone and the others (run.sh), with stand-in commands on the PATH: nothing is built, signed or
// installed. The stand-in build.sh fails, so each run ends after the choice of what to run on.

const simulators = `== Devices ==
-- iOS 18.6 --
    iPhone 99 Pro (00000000-0000-0000-0000-000000000001) (Shutdown)
-- iOS 26.4 --
    iPhone 17 Pro (00000000-0000-0000-0000-000000000002) (Shutdown)
    iPhone 17 Pro Max (00000000-0000-0000-0000-000000000003) (Shutdown)
    iPad Pro 11-inch (M4) (00000000-0000-0000-0000-000000000004) (Shutdown)
-- iOS 27.3 --
    iPhone 18 Pro (00000000-0000-0000-0000-000000000005) (Booted)
    iPhone 18 Pro Max (00000000-0000-0000-0000-000000000006) (Shutdown)
    iPhone Air (00000000-0000-0000-0000-000000000007) (Shutdown)
    iPad (A16) (00000000-0000-0000-0000-000000000008) (Shutdown)
    iPad Pro 11-inch (M5) (00000000-0000-0000-0000-000000000009) (Shutdown)
-- watchOS 27.0 --
    iPhone 99 Pro (00000000-0000-0000-0000-000000000010) (Shutdown)
`

// device is one entry of devicectl's list.
func device(name, udid, reality, tunnel, mode string) string {
	return `{"hardwareProperties":{"udid":"` + udid + `","reality":"` + reality + `","deviceType":"iPad"},` +
		`"connectionProperties":{"pairingState":"paired","tunnelState":"` + tunnel + `"},` +
		`"deviceProperties":{"name":"` + name + `","developerModeStatus":"` + mode + `"}}`
}

func runScript(t *testing.T, kind, sims string, devices []string, env ...string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("run.sh is for macOS")
	}
	dir := t.TempDir()
	script, err := os.ReadFile("run.sh")
	if err != nil {
		t.Fatal(err)
	}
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
	write("ios/run.sh", string(script))
	write("ios/build.sh", "#!/bin/sh\nexit 1\n")
	write("ios/zenmark/app-assembly.yml", "")
	write("ios/zenmark/App/ZenmarkApp.swift", "")
	write("simulators", sims)
	write("devices", `{"result":{"devices":[`+strings.Join(devices, ",")+`]}}`)
	write("bin/uname", "#!/bin/sh\necho Darwin\n")
	write("bin/xcodebuild", "#!/bin/sh\necho '    DEVELOPMENT_TEAM = ABCDE12345'\n")
	write("bin/xcrun", `#!/bin/sh
case "$1" in
simctl) cat "`+dir+`/simulators" ;;
devicectl) cat "`+dir+`/devices" >"$5" ;;
esac
`)
	cmd := exec.Command("bash", filepath.Join(dir, "ios", "run.sh"), kind)
	cmd.Env = append([]string{"PATH=" + filepath.Join(dir, "bin") + ":" + os.Getenv("PATH"), "HOME=" + dir}, env...)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("passed without an engine:\n%s", out)
	}
	return string(out)
}

func TestRunChoosesSimulator(t *testing.T) {
	old := simulators[:strings.Index(simulators, "-- iOS 27.3")]
	for _, c := range []struct{ name, kind, sims, sim, want string }{
		{"newest iPhone Pro", "iphone", simulators, "", "Building Zenmark for iPhone 18 Pro\n"},
		{"newest Pro Max", "iphone-max", simulators, "", "Building Zenmark for iPhone 18 Pro Max\n"},
		{"newest iPad Pro", "ipad", simulators, "", "Building Zenmark for iPad Pro 11-inch (M5)\n"},
		{"an older Xcode", "iphone", old, "", "Building Zenmark for iPhone 17 Pro\n"},
		{"by name", "iphone", simulators, "iPhone Air", "Building Zenmark for iPhone Air\n"},
		{"no such name", "iphone", simulators, "iPhone 3G", "No simulator named 'iPhone 3G'"},
		{"none installed", "ipad", "== Devices ==\n", "", "No simulator for this"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if out := runScript(t, c.kind, c.sims, nil, "SIM="+c.sim); !strings.Contains(out, c.want) {
				t.Errorf("want %q, got:\n%s", c.want, out)
			}
		})
	}
}

func TestRunChoosesDevice(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("needs plutil")
	}
	desk := device("Desk iPad", "U1", "physical", "connected", "enabled")
	sofa := device("Sofa iPad", "U2", "physical", "disconnected", "enabled")
	off := device("New iPad", "U3", "physical", "connected", "disabled")
	away := device("Away iPad", "U4", "physical", "unavailable", "enabled")
	sim := device("A simulator", "U5", "simulated", "connected", "enabled")
	for _, c := range []struct {
		name    string
		devices []string
		device  string
		want    string
	}{
		{"the only one", []string{sim, away, desk}, "", "Building Zenmark for Desk iPad\n"},
		{"several", []string{desk, sofa}, "", "Choose one with DEVICE="},
		{"by name", []string{desk, sofa}, "Sofa iPad", "Building Zenmark for Sofa iPad\n"},
		{"by UDID", []string{desk, sofa}, "U1", "Building Zenmark for Desk iPad\n"},
		{"none", []string{sim, away}, "", "No iPhone or iPad found"},
		{"Developer Mode off", []string{off}, "", "Developer Mode is off on New iPad"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if out := runScript(t, "device", "", c.devices, "DEVICE="+c.device); !strings.Contains(out, c.want) {
				t.Errorf("want %q, got:\n%s", c.want, out)
			}
		})
	}
}
