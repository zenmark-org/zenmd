package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const cProgram = `
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "bridge.h"

static void say(const char *what, char *s) { printf("%s %s\n", what, s); ZMFree(s); }

static void serve(char *path) {
	int status = 0;
	char *mime = NULL;
	long long length = -1;
	unsigned char *body = ZMServe(path, &status, &mime, &length);
	printf("serve %s %d %s %lld %s", path, status, mime, length, body ? "body" : "null");
	if (strstr(path, "pic")) {
		printf(" ");
		for (long long i = 0; i < length; i++) printf("%02x", body[i]);
	}
	printf("\n");
	ZMFree(body);
	ZMFree(mime);
}

int main(int argc, char **argv) {
	say("call-closed", ZMCall("tree", "{}"));
	say("open", ZMOpen(argv[1], argv[2]));
	say("tree", ZMCall("tree", "{}"));
	say("unknown", ZMCall("save", "{}"));
	say("null", ZMCall(NULL, NULL));
	serve("/_ws/pic.png");
	serve("/_ws/empty.png");
	serve("/nothing");
	ZMFree(NULL);
	return 0;
}
`

// The C interface, as Swift uses it: the archive is built for this machine and linked into a C program.
func TestCArchive(t *testing.T) {
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no cc")
	}
	if out, err := exec.Command("go", "env", "CGO_ENABLED").Output(); err != nil || strings.TrimSpace(string(out)) != "1" {
		t.Skip("no cgo")
	}
	tmp, dir := t.TempDir(), t.TempDir()
	run := func(name string, args ...string) string {
		t.Helper()
		out, err := exec.Command(name, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", name, args, err, out)
		}
		return string(out)
	}
	run("go", "build", "-tags", "appstore", "-buildmode=c-archive", "-o", filepath.Join(tmp, "bridge.a"), ".")
	write(t, tmp, "main.c", cProgram)
	exe := filepath.Join(tmp, "main")
	run(cc, "-Wall", "-I", tmp, "-o", exe, filepath.Join(tmp, "main.c"), filepath.Join(tmp, "bridge.a"), "-lpthread")
	write(t, dir, "README.md", "# A\n")
	write(t, dir, "pic.png", "a\x00b\x00")
	write(t, dir, "empty.png", "")
	cmd := exec.Command(exe, dir, t.TempDir())
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, want := range []string{
		`call-closed {"error":`,
		`open {"name":"` + filepath.Base(dir) + `","home":"README.md"}`,
		`tree [{"title":"A","path":"README.md","kind":"page","children":[]}]`,
		`unknown {"error":"unknown method"}`,
		`null {"error":"unknown method"}`,
		"serve /_ws/pic.png 200 image/png 4 body 61006200\n",
		"serve /_ws/empty.png 200 image/png 0 null\n",
		"serve /nothing 404 text/plain; charset=utf-8 ",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}
