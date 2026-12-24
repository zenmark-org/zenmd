package build_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// make setup (build/setup.sh), with stand-in commands on the PATH: nothing is
// downloaded or installed.

// setupPath makes a folder with only the given commands: a name with an empty
// body is a link to the real command, any other a script with that body.
func setupPath(t *testing.T, cmds map[string]string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("make setup is for macOS and Linux")
	}
	dir := t.TempDir()
	for _, name := range []string{"sh", "dirname", "awk", "find"} {
		cmds[name] = ""
	}
	for name, body := range cmds {
		file := filepath.Join(dir, name)
		if body == "" {
			real, err := exec.LookPath(name)
			if err != nil {
				t.Skipf("%s is not installed", name)
			}
			if err := os.Symlink(real, file); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.WriteFile(file, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func runSetup(t *testing.T, path string) (string, error) {
	t.Helper()
	cmd := exec.Command(filepath.Join(path, "sh"), "setup.sh")
	cmd.Env = []string{"PATH=" + path, "HOME=" + t.TempDir(), "SHELL=/bin/zsh"}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestSetupListsEverythingMissing(t *testing.T) {
	path := setupPath(t, map[string]string{"uname": "echo Darwin", "xcode-select": "exit 2"})
	out, err := runSetup(t, path)
	if err == nil {
		t.Fatalf("setup passed with nothing installed:\n%s", out)
	}
	for _, want := range []string{"xcode-select --install", "brew install go", "brew install node"} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not name %q:\n%s", want, out)
		}
	}
}

func TestSetupRefusesOldNode(t *testing.T) {
	path := setupPath(t, map[string]string{
		"uname": "echo Darwin", "xcode-select": "exit 0", "npm": "exit 0",
		"go":   `[ "$1" = install ] && echo INSTALLED; exit 0`,
		"node": `[ "$1" = --version ] && echo v20.1.0 && exit 0; exit 1`,
	})
	out, err := runSetup(t, path)
	if err == nil || !strings.Contains(out, "this is v20.1.0") || strings.Contains(out, "INSTALLED") {
		t.Fatalf("err %v, output:\n%s", err, out)
	}
}

// The stand-in go keeps installed tools as marks, so the second run must install nothing.
func TestSetupInstallsOnceAndPrintsThePath(t *testing.T) {
	gopath := t.TempDir()
	const goScript = `gopath='GOPATH_DIR'
case "$1 $2" in
  "list -m") [ $# = 2 ] || echo v3.9.9 ;;
  "env GOBIN") ;;
  "env GOPATH") echo "$gopath" ;;
  "install "*) echo "INSTALL $2"; n="${2##*/}"; n="${n%@*}"
    [ -d "$gopath/bin" ] || /bin/mkdir -p "$gopath/bin"
    echo "#!/bin/sh" > "$gopath/bin/$n"; /bin/chmod +x "$gopath/bin/$n" ;;
  "version -m") case "$3" in
    */wails3) echo "	mod	github.com/wailsapp/wails/v3	v3.9.9	h1:x" ;;
    */task) echo "	mod	github.com/go-task/task/v3	v3.1.0	h1:x" ;;
    esac ;;
esac`
	path := setupPath(t, map[string]string{
		"uname": "echo Darwin", "xcode-select": "exit 0", "node": "exit 0",
		"npm": "echo NPM $1",
		"go":  strings.ReplaceAll(goScript, "GOPATH_DIR", gopath),
	})
	out, err := runSetup(t, path)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{
		"INSTALL github.com/wailsapp/wails/v3/cmd/wails3@v3.9.9",
		"INSTALL github.com/go-task/task/v3/cmd/task@latest",
		`echo 'export PATH="` + gopath + `/bin:$PATH"' >> ~/.zshrc`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("first run does not print %q:\n%s", want, out)
		}
	}
	out, err = runSetup(t, path)
	if err != nil || strings.Contains(out, "INSTALL ") {
		t.Errorf("second run: %v\n%s", err, out)
	}
}
