// Package catalog is the signed catalog of blueprints and page templates:
// the index of packs, its Ed25519 signature, the choice of the version that
// fits this build, the safe unpacking of a pack's archive, and installing it
// through engine/sitetemplates. It needs only the standard library.
// Phase 1 works on local archives and folders; the network comes later.
package catalog

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Limits of a pack and of an index.
const (
	MaxPacked   = 5 << 20 // the archive
	MaxUnpacked = 5 << 20 // all files together
	MaxFile     = 1 << 20 // one file
	MaxEntries  = 500     // entries of the archive, folders too
	MaxIndex    = 1 << 20 // index.json
)

// Source is where a catalog lives.
type Source struct {
	Name, URL string
	Key       []ed25519.PublicKey // nil: no key, so the source is used only when Unsigned is set
	Unsigned  bool                // the user confirmed a source without a key
	Off       bool
	Official  bool
}

// Requires is what a pack needs from the build.
type Requires struct {
	Zen       string   `json:"zen"` // SemVer range, ">=0.7.0"
	Layouts   []string `json:"layouts,omitempty"`
	Plugins   []string `json:"plugins,omitempty"`
	Templates []string `json:"templates,omitempty"`
}

// Pack is one entry of the index: one version of one blueprint or page template.
type Pack struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"` // "blueprint" or "page"
	Version     string   `json:"version"`
	Name        string   `json:"name,omitempty"`
	Description string   `json:"description,omitempty"`
	Requires    Requires `json:"requires"`
	URL         string   `json:"url"`
	SHA256      string   `json:"sha256"`
	Size        int64    `json:"size"`
	Changes     string   `json:"changes,omitempty"`
}

// Index is index.json.
type Index struct {
	Schema    int       `json:"schema"`
	Source    string    `json:"source"`
	Generated time.Time `json:"generated"`
	Packs     []Pack    `json:"packs"`

	// Unsigned is set by Check and LoadCached for a catalog of a source with no key; it is not part of the file.
	Unsigned bool `json:"-"`
}

// State of a template as the lists show it.
type State string

const (
	// StateUpToDate: installed, and nothing newer fits.
	StateUpToDate State = "up-to-date"
	// StateUpdate: a newer fitting version exists.
	StateUpdate State = "update"
	// StateEdited: you changed the copy, so it is never replaced.
	StateEdited State = "edited"
	// StateAvailable: listed, not installed.
	StateAvailable State = "available"
	// StateNeeds: only newer versions exist, and they need more than this build has.
	StateNeeds State = "needs"
	// StateDeleted: you deleted it, so an update does not bring it back.
	StateDeleted State = "deleted"
)

// Item is one line of a list.
type Item struct {
	ID, Kind, Installed, Newest, Source, Needs string
	State                                      State
	Unsigned                                   bool
	Pack                                       *Pack

	deps    []Pack   // the page templates a blueprint names, chosen from the same source
	missing []string // the ones the source does not list (or none of whose versions fits)
}

// Env is what the catalog works with. CacheDir holds one folder per source
// (<CacheDir>/<source>/); Client is what the requests go through (tests pass an
// httptest client; nil is a plain client); Now is the clock (nil is time.Now).
type Env struct {
	TemplatesDir, CacheDir, AppVersion string
	Layouts, Plugins                   []string
	TempDir                            string // where checked packs are unpacked first; "" is the system's
	Client                             *http.Client
	Now                                func() time.Time
}

func (e Env) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

var (
	idRE      = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	semverRE  = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?(\+[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)
	sha256RE  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	validKind = map[string]bool{"blueprint": true, "page": true}
)

// validPack checks one entry's own fields (not its requires, which Choose reads).
func validPack(p Pack) error {
	switch {
	case !idRE.MatchString(p.ID):
		return fmt.Errorf("%q is not a template id", p.ID)
	case !validKind[p.Kind]:
		return fmt.Errorf("%s: kind %q is not blueprint or page", p.ID, p.Kind)
	case !semverRE.MatchString(p.Version):
		return fmt.Errorf("%s: %q is not a version such as 1.0.0", p.ID, p.Version)
	case !sha256RE.MatchString(strings.ToLower(p.SHA256)):
		return fmt.Errorf("%s %s: sha256 must be 64 hex digits", p.ID, p.Version)
	case p.Size <= 0 || p.Size > MaxPacked:
		return fmt.Errorf("%s %s: size %d must be between 1 byte and 5 MB", p.ID, p.Version, p.Size)
	}
	u, err := url.Parse(p.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("%s %s: url must be an https address", p.ID, p.Version)
	}
	return nil
}

// ParseIndex reads index.json and checks every entry. It does not check a
// signature (VerifyIndex does that, on the same bytes).
func ParseIndex(data []byte) (*Index, error) {
	if len(data) > MaxIndex {
		return nil, errors.New("index.json is larger than 1 MB")
	}
	var idx Index
	if err := json.NewDecoder(bytes.NewReader(data)).Decode(&idx); err != nil {
		return nil, fmt.Errorf("index.json: %v", err)
	}
	if idx.Schema != 1 {
		return nil, fmt.Errorf("index.json: schema %d is not known (this zen reads schema 1)", idx.Schema)
	}
	if idx.Generated.IsZero() {
		return nil, errors.New("index.json: generated is missing")
	}
	seen := map[string]bool{}
	for _, p := range idx.Packs {
		if err := validPack(p); err != nil {
			return nil, fmt.Errorf("index.json: %v", err)
		}
		k := p.ID + "@" + p.Version
		if seen[k] {
			return nil, fmt.Errorf("index.json: %s %s is listed twice", p.ID, p.Version)
		}
		seen[k] = true
	}
	return &idx, nil
}

// ParseKey reads a public key written "ed25519:<base64>".
func ParseKey(s string) (ed25519.PublicKey, error) {
	b64, ok := strings.CutPrefix(strings.TrimSpace(s), "ed25519:")
	if !ok {
		return nil, errors.New(`a key is written "ed25519:<base64>"`)
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, errors.New("the key is not a base64 Ed25519 public key (32 bytes)")
	}
	return ed25519.PublicKey(raw), nil
}

// VerifyIndex checks the signature of index (base64, as in index.json.sig)
// against up to two keys: the current one and the next, so a key can be
// rotated. Any one of them is enough.
func VerifyIndex(index, sig []byte, keys []ed25519.PublicKey) error {
	if len(keys) == 0 {
		return errors.New("no key to check the catalog with")
	}
	if len(keys) > 2 {
		return errors.New("at most two keys can be used for one source")
	}
	raw, err := base64.StdEncoding.DecodeString(string(bytes.TrimSpace(sig)))
	if err != nil || len(raw) != ed25519.SignatureSize {
		return errors.New("the catalog's signature is missing or unreadable")
	}
	for _, k := range keys {
		if len(k) == ed25519.PublicKeySize && ed25519.Verify(k, index, raw) {
			return nil
		}
	}
	return errors.New("the catalog's signature does not match its key")
}

// Choice is what Choose found for one id.
type Choice struct {
	Best    *Pack  // the newest version that fits this build, nil if none
	Blocked *Pack  // a newer version than Best that does not fit, nil if none
	Needs   string // why Blocked does not fit: "Zenmark 0.9", "layout x"
}

// State is available when a version fits, needs when only newer ones exist
// that do not, and "" when the id is not listed.
func (c Choice) State() State {
	switch {
	case c.Best != nil:
		return StateAvailable
	case c.Blocked != nil:
		return StateNeeds
	}
	return ""
}

// Choose picks, among the packs with this id, the newest version whose
// requires.zen matches this build and whose layouts and plugins are all in it.
// A newer version that does not fit is never chosen; it comes back as Blocked
// with the reason.
func Choose(env Env, packs []Pack, id string) Choice {
	var list []Pack
	for _, p := range packs {
		if p.ID == id {
			list = append(list, p)
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return compareVersions(list[i].Version, list[j].Version) > 0 })
	var c Choice
	for i := range list {
		why := fits(env, list[i].Requires)
		if why == "" {
			c.Best = &list[i]
			break
		}
		if c.Blocked == nil {
			c.Blocked, c.Needs = &list[i], why
		}
	}
	return c
}

// fits says "" when a pack's requires are met, or what is missing.
func fits(env Env, r Requires) string {
	var missing []string
	if strings.TrimSpace(r.Zen) != "" {
		cs, err := parseRange(r.Zen)
		switch {
		case err != nil:
			missing = append(missing, "a Zenmark version range it cannot read ("+r.Zen+")")
		case semverRE.MatchString(env.AppVersion) && !cs.match(env.AppVersion):
			missing = append(missing, cs.needs())
		}
	}
	have := func(list []string, x string) bool {
		for _, y := range list {
			if y == x {
				return true
			}
		}
		return false
	}
	for _, l := range r.Layouts {
		if !have(env.Layouts, l) {
			missing = append(missing, "layout "+l)
		}
	}
	for _, p := range r.Plugins {
		if !have(env.Plugins, p) {
			missing = append(missing, "plugin "+p)
		}
	}
	return strings.Join(missing, ", ")
}

type comparator struct{ op, version string }
type verRange struct {
	src string
	cs  []comparator
}

// parseRange reads a range of comparators joined by spaces or commas:
// ">=0.7.0", ">=0.7.0 <1.0.0", "0.8.0" (exactly). A version may be X.Y.
func parseRange(s string) (verRange, error) {
	r := verRange{src: strings.TrimSpace(s)}
	for _, tok := range strings.FieldsFunc(s, func(c rune) bool { return c == ' ' || c == ',' || c == '\t' }) {
		op := ""
		for _, o := range []string{">=", "<=", ">", "<", "="} {
			if strings.HasPrefix(tok, o) {
				op, tok = o, tok[len(o):]
				break
			}
		}
		if strings.Count(tok, ".") == 1 {
			tok += ".0"
		}
		if !semverRE.MatchString(tok) {
			return r, fmt.Errorf("%q is not a version range", s)
		}
		if op == "" {
			op = "="
		}
		r.cs = append(r.cs, comparator{op, tok})
	}
	if len(r.cs) == 0 {
		return r, fmt.Errorf("%q is not a version range", s)
	}
	return r, nil
}

func (r verRange) match(v string) bool {
	for _, c := range r.cs {
		d := compareVersions(v, c.version)
		ok := false
		switch c.op {
		case ">=":
			ok = d >= 0
		case ">":
			ok = d > 0
		case "<=":
			ok = d <= 0
		case "<":
			ok = d < 0
		case "=":
			ok = d == 0
		}
		if !ok {
			return false
		}
	}
	return true
}

// needs words an unmet range: ">=0.9.0" is "Zenmark 0.9".
func (r verRange) needs() string {
	if len(r.cs) == 1 && r.cs[0].op == ">=" {
		return "Zenmark " + strings.TrimSuffix(r.cs[0].version, ".0")
	}
	return "Zenmark " + r.src
}

// compareVersions orders two semver versions as semver.org does (build
// metadata is ignored): -1, 0 or 1. A string that is not a version sorts as text.
func compareVersions(a, b string) int {
	ma, mb := semverRE.FindStringSubmatch(a), semverRE.FindStringSubmatch(b)
	if ma == nil || mb == nil {
		return strings.Compare(a, b)
	}
	for i := 1; i <= 3; i++ {
		x, _ := strconv.Atoi(ma[i])
		y, _ := strconv.Atoi(mb[i])
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	pa, pb := strings.TrimPrefix(ma[4], "-"), strings.TrimPrefix(mb[4], "-")
	switch {
	case pa == pb:
		return 0
	case pa == "":
		return 1
	case pb == "":
		return -1
	}
	ia, ib := strings.Split(pa, "."), strings.Split(pb, ".")
	for i := 0; i < len(ia) && i < len(ib); i++ {
		x, y := ia[i], ib[i]
		if x == y {
			continue
		}
		nx, ex := strconv.Atoi(x)
		ny, ey := strconv.Atoi(y)
		switch {
		case ex == nil && ey == nil:
			if nx < ny {
				return -1
			}
			return 1
		case ex == nil:
			return -1
		case ey == nil:
			return 1
		}
		return strings.Compare(x, y)
	}
	switch {
	case len(ia) < len(ib):
		return -1
	case len(ia) > len(ib):
		return 1
	}
	return 0
}
