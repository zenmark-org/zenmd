// Package releases turns a Keep a Changelog file into release pages: one page
// per version and one for the unreleased changes. It is pure: it reads and
// returns bytes and writes nothing. `zenmd release import` does the file work.
package releases

import (
	"crypto/sha256"
	"encoding/hex"
)

// Generator is the value of the generated: frontmatter key of the pages this
// package makes, and the name inside the index markers.
const Generator = "zenmd release import"

// Release is one section of the changelog.
type Release struct {
	Version string // "1.2.3", or "Unreleased"
	Date    string // "2026-11-25"; "" for Unreleased
	Intro   string // markdown before the first ### heading
	Body    string // markdown from the first ### heading on, with ### lifted to ##
	Line    int    // line of the ## heading in the changelog
}

// Changelog is what Parse found.
type Changelog struct {
	Unreleased *Release
	Releases   []Release // in file order
}

// Warning is a problem with a line of the changelog; the section is skipped.
type Warning struct {
	Line    int
	Message string
}

func hash(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
