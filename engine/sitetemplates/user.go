package sitetemplates

import (
	"os/user"
	"runtime"
	"strings"
	"unicode"
)

// noName is what {{user}} is when the computer has no full name to give.
const noName = "the team"

// maxName is the most characters of a name {{user}} gives.
const maxName = 100

// LookupName gives the full name of the account on this computer, as the
// system has it. It is a variable so tests never depend on the machine.
var LookupName = func() (string, error) {
	u, err := user.Current()
	if err != nil {
		return "", err
	}
	return u.Name, nil
}

// goos is the system the name comes from; tests replace it.
var goos = runtime.GOOS

// UserName is the full name of the account on this computer, the value of
// {{user}} in an ask's default: trimmed, without control characters, line
// breaks or {{ }}; on Linux only the part before the first comma (the
// GECOS field also holds a room and phone numbers), and at most 100
// characters. It is "the team" when there is no name or the lookup fails.
// Never the login name, an email, git's config, and no program is started.
func UserName() string {
	name, err := LookupName()
	if err != nil {
		return noName
	}
	if goos == "linux" {
		name, _, _ = strings.Cut(name, ",")
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	// A name is a value, never a placeholder: it must not be expanded again.
	name = strings.NewReplacer("{{", "", "}}", "").Replace(name)
	name = strings.TrimSpace(name)
	if r := []rune(name); len(r) > maxName {
		name = strings.TrimSpace(string(r[:maxName]))
	}
	if name == "" {
		return noName
	}
	return name
}

// FillUser replaces {{user}} in s, an ask's default, with UserName. Other
// placeholders stay for whoever resolves them (the form's {{folder}}).
func FillUser(s string) string {
	if !strings.Contains(s, "{{user}}") {
		return s
	}
	return strings.ReplaceAll(s, "{{user}}", UserName())
}
