package specs

import "strings"

// norm gives a path or glob the one form the checks compare: "/" separators,
// no leading "/" or "./", no trailing "/".
func norm(p string) string {
	p = strings.TrimSpace(strings.ReplaceAll(p, `\`, "/"))
	for {
		switch {
		case strings.HasPrefix(p, "./"):
			p = p[2:]
		case strings.HasPrefix(p, "/"):
			p = p[1:]
		default:
			return strings.TrimRight(p, "/")
		}
	}
}

// literal is the part of an entry before its first glob character.
func literal(p string) string {
	if i := strings.IndexAny(p, "*?[{"); i >= 0 {
		p = p[:i]
	}
	return strings.TrimRight(p, "/")
}

// Overlap reports whether two owns entries (paths or globs) can name the same
// file. Entries are compared by their literal parts, with no glob expansion:
// they overlap when the literal parts are the same path, or one is a folder
// prefix of the other. Comparison is case-sensitive.
func Overlap(a, b string) bool {
	la, lb := literal(norm(a)), literal(norm(b))
	if la == lb {
		return true
	}
	return folderPrefix(la, lb) || folderPrefix(lb, la)
}

// folderPrefix reports whether p is a whole-folder prefix of q.
func folderPrefix(p, q string) bool {
	return p == "" || strings.HasPrefix(q, p+"/")
}
