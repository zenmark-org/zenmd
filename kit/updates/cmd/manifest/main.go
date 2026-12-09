// Command manifest writes update.json for a release: the version, the DMG's URL on the release page, its size
// and SHA-256, the release notes (the first paragraph of the CHANGELOG section, or its first 4 KB) and the
// minimum macOS. The release workflow runs it, then signs the file with kit/updates/cmd/sign.
//
//	go run ./kit/updates/cmd/manifest -version 0.9.1 -dmg bin/Zenmark-0.9.1.dmg -notes bin/release-notes.md -min-system 13.0 -o update.json
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zenmark-org/zenmd/kit/updates"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("manifest", flag.ContinueOnError)
	fs.SetOutput(stderr)
	version := fs.String("version", "", "the release's version, 0.9.1")
	dmg := fs.String("dmg", "", "the notarised DMG")
	notes := fs.String("notes", "", "the release notes file (the CHANGELOG section)")
	minSys := fs.String("min-system", "", "the oldest macOS, from LSMinimumSystemVersion")
	date := fs.String("date", "", "the release date (default: today, UTC)")
	out := fs.String("o", "", "write here (default: standard output)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	fail := func(err error) int { fmt.Fprintf(stderr, "manifest: %v\n", err); return 1 }
	if *version == "" || *dmg == "" {
		fmt.Fprintln(stderr, "usage: manifest -version <v> -dmg <file> [-notes <file>] [-min-system 13.0] [-date YYYY-MM-DD] [-o update.json]")
		return 2
	}
	f, err := os.Open(*dmg)
	if err != nil {
		return fail(err)
	}
	defer f.Close()
	h := sha256.New()
	size, err := io.Copy(h, f)
	if err != nil {
		return fail(err)
	}
	var text string
	if *notes != "" {
		b, err := os.ReadFile(*notes)
		if err != nil {
			return fail(err)
		}
		text = notesFrom(string(b))
	}
	if *date == "" {
		*date = time.Now().UTC().Format("2006-01-02")
	}
	m := updates.Manifest{
		Version: *version, Date: *date, Notes: text, SHA256: hex.EncodeToString(h.Sum(nil)), Size: size, MinimumSystem: *minSys,
		URL: "https://github.com/zenmark-org/zenmd/releases/download/v" + *version + "/" + filepath.Base(*dmg),
	}
	if err := m.Validate(); err != nil {
		return fail(err)
	}
	b, err := json.Marshal(m)
	if err != nil {
		return fail(err)
	}
	if *out == "" {
		fmt.Fprintln(stdout, string(b))
		return 0
	}
	if err := os.WriteFile(*out, append(b, '\n'), 0o644); err != nil {
		return fail(err)
	}
	return 0
}

// notesFrom is the first paragraph of the section, or, when that is only headings, its first 4 KB (never
// more than 4 KB, and never cut inside a character).
func notesFrom(section string) string {
	section = strings.TrimSpace(section)
	first := section
	if i := strings.Index(section, "\n\n"); i >= 0 {
		first = strings.TrimSpace(section[:i])
	}
	text := first
	if first == "" || strings.HasPrefix(first, "#") && !strings.Contains(first, "\n") {
		text = section
	}
	if len(text) > updates.MaxNotes {
		text = text[:updates.MaxNotes]
		for len(text) > 0 && !utf8.ValidString(text) {
			text = text[:len(text)-1]
		}
	}
	return strings.TrimSpace(text)
}
