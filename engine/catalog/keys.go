package catalog

import (
	"crypto/ed25519"
	"strings"

	"github.com/zenmark-org/zenmd/engine/config"
)

// The official source. Its address and its keys are built in: config.yml can turn the source off and nothing else.
const (
	OfficialName = config.OfficialSourceName
	OfficialURL  = "https://github.com/zenmark-org/templates/releases/latest/download/"
)

// officialKeySlots are the public keys of the official catalog, "ed25519:<base64>": the current one, and the next one
// so that the key can be rotated with no app update in between (an index is accepted if either one signed it).
//
// PLACEHOLDERS: no key pair exists yet. The user makes it on their own machine (zenmd catalog keygen, phase 4), keeps the
// private key out of chat and out of git, and commits only the public key here. Until then both slots are empty and the
// official source reports "no key built in yet" instead of accepting a catalog nobody signed.
var officialKeySlots = [2]string{
	"", // current: TODO(phase 4) paste the public key of the templates repository
	"", // next:    TODO(phase 4) the key that takes over at the next rotation
}

// OfficialKeys are the keys built in for the official source: none, one or two.
func OfficialKeys() []ed25519.PublicKey {
	var out []ed25519.PublicKey
	for _, s := range officialKeySlots {
		if strings.TrimSpace(s) == "" {
			continue
		}
		if k, err := ParseKey(s); err == nil {
			out = append(out, k)
		}
	}
	return out
}

// OfficialSource is the source that is always there.
func OfficialSource() Source {
	return Source{Name: OfficialName, URL: OfficialURL, Key: OfficialKeys(), Official: true}
}

// SourcesFromConfig makes the sources to use from the catalog: settings of config.yml: the official source first
// (turned off when config.yml says so; its address and key are always the built-in ones), then the others in the
// order of the file. A source with a bad key, or with neither a key nor unsigned: true, is left out, and the
// problems say why.
func SourcesFromConfig(cs config.CatalogSettings) ([]Source, []string) {
	off := OfficialSource()
	var rest []Source
	var problems []string
	seen := map[string]bool{OfficialName: true}
	for _, c := range cs.Sources {
		if c.Name == OfficialName {
			off.Off = c.Off
			if c.URL != "" || c.Key != "" || c.Unsigned {
				problems = append(problems, "official: its address and key are built in; the ones in config.yml are ignored")
			}
			continue
		}
		if seen[c.Name] {
			problems = append(problems, c.Name+": listed twice; the first one is used")
			continue
		}
		seen[c.Name] = true
		s := Source{Name: c.Name, URL: normalizeURL(c.URL), Off: c.Off}
		switch {
		case !config.ValidSourceName(c.Name):
			problems = append(problems, c.Name+": not a source name (lower case letters, digits and -)")
			continue
		case !strings.HasPrefix(s.URL, "https://"):
			problems = append(problems, c.Name+": its address must start with https://")
			continue
		case c.Key != "":
			k, err := ParseKey(c.Key)
			if err != nil {
				problems = append(problems, c.Name+": "+err.Error())
				continue
			}
			s.Key = []ed25519.PublicKey{k}
		case c.Unsigned:
			s.Unsigned = true
		default:
			problems = append(problems, c.Name+": it has no key and is not marked unsigned: true, so it is not used (add it with --key ed25519:<key>, or --unsigned)")
			continue
		}
		rest = append(rest, s)
	}
	return append([]Source{off}, rest...), problems
}

func normalizeURL(u string) string {
	u = strings.TrimSpace(u)
	if u != "" && !strings.HasSuffix(u, "/") {
		u += "/"
	}
	return u
}
