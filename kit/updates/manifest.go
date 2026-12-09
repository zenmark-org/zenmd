package updates

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Manifest is update.json: what the newest release is and where its DMG is.
type Manifest struct {
	Version       string `json:"version"`
	Date          string `json:"date"`
	Notes         string `json:"notes"`
	URL           string `json:"url"`
	SHA256        string `json:"sha256"`
	Size          int64  `json:"size"`
	MinimumSystem string `json:"minimumSystem"`
}

// Limits of a manifest.
const (
	MaxNotes = 4 << 10
	MaxSize  = 1 << 30
)

// urlPrefix is where a DMG may be downloaded from; a variable only so tests can point it at httptest.
var urlPrefix = "https://github.com/zenmark-org/zenmd/releases/download/"

// ErrNoKeys is the status of a build with no public key built in: every manifest is rejected.
var ErrNoKeys = errors.New("updates are not set up in this build")

// ErrBadManifest is wrapped by every other reason a manifest is refused.
var ErrBadManifest = errors.New("the manifest is not valid")

var (
	semverRe = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?$`)
	shaRe    = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)
	sysRe    = regexp.MustCompile(`^[0-9]+(\.[0-9]+){0,2}$`)
)

// IsSemver reports whether v is a version of the form 1.2.3 or 1.2.3-rc.1. Only such a version is ever used in a path.
func IsSemver(v string) bool { return semverRe.MatchString(v) }

func bad(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrBadManifest, fmt.Sprintf(format, a...))
}

// ParseManifest checks the signature of data (the base64 text of sig) against
// each built-in key, then the fields. With no keys it is ErrNoKeys.
func ParseManifest(data, sig []byte, keys []ed25519.PublicKey) (Manifest, error) {
	if len(keys) == 0 {
		return Manifest{}, ErrNoKeys
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(sig)))
	if err != nil || len(raw) != ed25519.SignatureSize {
		return Manifest{}, bad("missing or unreadable signature")
	}
	ok := false
	for _, k := range keys {
		if len(k) == ed25519.PublicKeySize && ed25519.Verify(k, data, raw) {
			ok = true
			break
		}
	}
	if !ok {
		return Manifest{}, bad("the signature does not match")
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, bad("not JSON")
	}
	if err := m.validate(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// Validate checks the fields of a manifest: semver version, download address, size, checksum, notes and
// minimum system.
func (m Manifest) Validate() error { return m.validate() }

func (m Manifest) validate() error {
	if !IsSemver(m.Version) {
		return bad("version %q is not semver", m.Version)
	}
	if err := checkURL(m.URL); err != nil {
		return err
	}
	if m.Size <= 0 || m.Size > MaxSize {
		return bad("size %d", m.Size)
	}
	if !shaRe.MatchString(m.SHA256) {
		return bad("sha256")
	}
	if len(m.Notes) > MaxNotes {
		return bad("notes are longer than 4 KB")
	}
	if m.MinimumSystem != "" && !sysRe.MatchString(m.MinimumSystem) {
		return bad("minimumSystem")
	}
	return nil
}

// checkURL accepts only an https URL under urlPrefix, with no .. and nothing but a path.
func checkURL(raw string) error {
	if !strings.HasPrefix(raw, urlPrefix) || strings.ContainsAny(raw, "\\\x00") {
		return bad("the download is not on the release page")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return bad("the download address")
	}
	p := u.EscapedPath()
	if strings.Contains(strings.ToLower(p), "%2e") || strings.Contains(strings.ToLower(p), "%2f") || strings.Contains(p, "//") ||
		path.Clean(u.Path) != u.Path || !strings.HasPrefix(raw, urlPrefix) {
		return bad("the download path")
	}
	for _, seg := range strings.Split(u.Path, "/") {
		if seg == ".." || seg == "." {
			return bad("the download path")
		}
	}
	return nil
}

// ---- built-in keys

// keyList is set at build time: -ldflags "-X github.com/zenmark-org/zenmd/kit/updates.keyList=<key>,<key>".
// Each key is the base64 text of an Ed25519 public key (the lines of build/update-keys.txt joined by commas).
var keyList string

// BuiltInKeys are the public keys this build trusts; none when the list is empty or damaged.
func BuiltInKeys() []ed25519.PublicKey {
	keys, err := ParseKeys(keyList)
	if err != nil {
		return nil
	}
	return keys
}

// ParseKeys reads keys separated by new lines, commas or spaces; a line starting with # is a comment.
func ParseKeys(s string) ([]ed25519.PublicKey, error) {
	var keys []ed25519.PublicKey
	for _, line := range strings.Split(s, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		for _, f := range strings.FieldsFunc(line, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\r' }) {
			raw, err := base64.StdEncoding.DecodeString(f)
			if err != nil || len(raw) != ed25519.PublicKeySize {
				return nil, fmt.Errorf("not an Ed25519 public key: %.12q", f)
			}
			keys = append(keys, ed25519.PublicKey(raw))
		}
	}
	return keys, nil
}

// ---- versions

// CheckSystem is nil when system (the running macOS, "14.2") is at least the manifest's minimumSystem.
// The error reads "needs macOS 14".
func CheckSystem(m Manifest, system string) error {
	if m.MinimumSystem == "" {
		return nil
	}
	if cmpNums(system, m.MinimumSystem) >= 0 {
		return nil
	}
	return fmt.Errorf("needs macOS %s", strings.TrimSuffix(m.MinimumSystem, ".0"))
}

func cmpNums(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3; i++ {
		x, y := 0, 0
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// compare orders two semver strings; anything that is not semver (a dev build, an empty string) is older than every release.
func compare(a, b string) int {
	am, bm := semverRe.FindStringSubmatch(a), semverRe.FindStringSubmatch(b)
	switch {
	case am == nil && bm == nil:
		return 0
	case am == nil:
		return -1
	case bm == nil:
		return 1
	}
	for i := 1; i <= 3; i++ {
		x, _ := strconv.Atoi(am[i])
		y, _ := strconv.Atoi(bm[i])
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	pa, pb := am[4], bm[4]
	switch {
	case pa == pb:
		return 0
	case pa == "": // a release is newer than its pre-release
		return 1
	case pb == "":
		return -1
	}
	return strings.Compare(pa, pb)
}

// Max is the newer of two versions ("" and a version that is not semver lose).
func Max(a, b string) string {
	if compare(a, b) >= 0 && IsSemver(a) {
		return a
	}
	if IsSemver(b) {
		return b
	}
	return a
}

// Newer reports whether the manifest's version is worth offering: above the running one, and not
// below the newest version this app has ever seen (a replayed old manifest).
func Newer(m Manifest, current, seen string) bool {
	if !IsSemver(m.Version) || compare(m.Version, current) <= 0 {
		return false
	}
	return !IsSemver(seen) || compare(m.Version, seen) >= 0
}

// IsReplay reports whether the manifest is newer than the running version but older than one already seen.
func IsReplay(m Manifest, current, seen string) bool {
	return IsSemver(m.Version) && compare(m.Version, current) > 0 && IsSemver(seen) && compare(m.Version, seen) < 0
}
