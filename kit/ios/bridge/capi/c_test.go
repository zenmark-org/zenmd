package capi

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The program declares the functions itself: the archive's own header lists only the main package's exports.
const cProgram = `
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

char *ZMInfo(void);
char *ZMOpen(char *dir, char *dataDir);
char *ZMCall(long long session, char *method, char *json);
void *ZMServe(long long session, char *path, int *status, char **mime, long long *length);
void ZMClose(long long session);
void ZMFree(void *p);

static void say(const char *what, char *s) { printf("%s %s\n", what, s); ZMFree(s); }

static void serve(const char *what, long long session, char *path) {
	int status = 0;
	char *mime = NULL;
	long long length = -1;
	unsigned char *body = ZMServe(session, path, &status, &mime, &length);
	printf("%s %d %s %lld %s", what, status, mime, length, body ? "body" : "null");
	if (path && strstr(path, "pic")) {
		printf(" ");
		for (long long i = 0; i < length; i++) printf("%02x", body[i]);
	}
	printf("\n");
	ZMFree(body);
	ZMFree(mime);
}

int main(int argc, char **argv) {
	say("info", ZMInfo());
	say("call-none", ZMCall(1, "tree", "{}"));
	say("open1", ZMOpen(argv[1], argv[3]));
	say("open2", ZMOpen(argv[2], argv[3]));
	say("tree1", ZMCall(1, "tree", "{}"));
	say("tree2", ZMCall(2, "tree", "{}"));
	say("unknown", ZMCall(1, "save", "{}"));
	say("null", ZMCall(1, NULL, NULL));
	say("open-null", ZMOpen(NULL, NULL));
	serve("pic1", 1, "/_ws/pic.png");
	serve("pic2", 2, "/_ws/pic.png");
	serve("empty", 1, "/_ws/empty.png");
	serve("nothing", 1, "/nothing");
	serve("null-path", 1, NULL);
	ZMClose(1);
	ZMClose(1);
	ZMClose(99);
	say("call-closed", ZMCall(1, "tree", "{}"));
	serve("serve-closed", 1, "/_ws/pic.png");
	say("tree2-after", ZMCall(2, "tree", "{}"));
	say("open3", ZMOpen(argv[1], argv[3]));
	ZMClose(2);
	ZMClose(3);
	ZMFree(NULL);
	return 0;
}
`

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The C interface, as Swift uses it: an app's archive is built for this machine and linked into a C program.
func TestCArchive(t *testing.T) {
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no cc")
	}
	if out, err := exec.Command("go", "env", "CGO_ENABLED").Output(); err != nil || strings.TrimSpace(string(out)) != "1" {
		t.Skip("no cgo")
	}
	tmp, one, two := t.TempDir(), t.TempDir(), t.TempDir()
	run := func(name string, args ...string) string {
		t.Helper()
		out, err := exec.Command(name, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
		return string(out)
	}
	run("go", "build", "-tags", "appstore", "-buildmode=c-archive", "-o", filepath.Join(tmp, "engine.a"),
		"github.com/zenmark-org/zenmd/apps/ios/cookbook")
	write(t, tmp, "main.c", cProgram)
	exe := filepath.Join(tmp, "main")
	args := []string{"-Wall", "-o", exe, filepath.Join(tmp, "main.c"), filepath.Join(tmp, "engine.a"), "-lpthread"}
	if runtime.GOOS == "darwin" {
		// Go's crypto/x509 and net use these on Apple systems; the Xcode project links them for the apps.
		args = append(args, "-framework", "CoreFoundation", "-framework", "Security")
	}
	run(cc, args...)
	write(t, one, "README.md", "# A\n")
	write(t, one, "pic.png", "a\x00b\x00")
	write(t, one, "empty.png", "")
	write(t, two, "README.md", "# B\n")
	cmd := exec.Command(exe, one, two, t.TempDir())
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	const closed = `{"error":"no folder is open"}`
	for _, want := range []string{
		`info {"app":"cookbook","features":["reader","nav","find","listen","capture","trial"],`,
		"call-none " + closed + "\n",
		`open1 {"session":1,"name":"` + filepath.Base(one) + `","home":"README.md"}`,
		`open2 {"session":2,"name":"` + filepath.Base(two) + `","home":"README.md"}`,
		`tree1 [{"title":"A","path":"README.md","kind":"page","children":[]}]`,
		`tree2 [{"title":"B","path":"README.md","kind":"page","children":[]}]`,
		`unknown {"error":"unknown method"}`,
		`null {"error":"unknown method"}`,
		`open-null {"error":`,
		"pic1 200 image/png 4 body 61006200\n",
		"pic2 404 ",
		"empty 200 image/png 0 null\n",
		"nothing 404 text/plain; charset=utf-8 ",
		"null-path 404 ",
		"call-closed " + closed + "\n",
		"serve-closed 404 ",
		`tree2-after [{"title":"B"`,
		`open3 {"session":3,`,
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}
