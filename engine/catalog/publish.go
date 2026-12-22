package catalog

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/zenmark-org/zenmd/internal/atomicfile"
)

// PackFolder is for publishers: it checks the folder dir with every rule an
// install applies, and writes <out>/<id>-<version>.tar.gz. The archive is
// always the same bytes for the same files. The returned entry has the id,
// kind, version, name, description, what the manifest requires, and the
// archive's size and SHA-256; the publisher adds the url (and requires.zen).
func PackFolder(dir, out string) (Pack, error) {
	p, err := PrepareFolder(Env{}, dir)
	if err != nil {
		return Pack{}, err
	}
	defer p.Close()
	var buf bytes.Buffer
	gz, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	tw := tar.NewWriter(gz)
	epoch := time.Unix(0, 0).UTC()
	for _, f := range p.Files {
		data, err := fs.ReadFile(p.fsys, f)
		if err != nil {
			return Pack{}, err
		}
		h := &tar.Header{Name: p.ID + "/" + f, Mode: 0o644, Size: int64(len(data)), Typeflag: tar.TypeReg, ModTime: epoch, Format: tar.FormatPAX}
		if err := tw.WriteHeader(h); err != nil {
			return Pack{}, err
		}
		if _, err := tw.Write(data); err != nil {
			return Pack{}, err
		}
	}
	if err := tw.Close(); err != nil {
		return Pack{}, err
	}
	if err := gz.Close(); err != nil {
		return Pack{}, err
	}
	data := buf.Bytes()
	sum := sha256.Sum256(data)
	pack := Pack{
		ID: p.ID, Kind: p.Kind, Version: p.Version, Name: p.Name, Description: p.Description,
		Requires: p.Requires, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data)),
	}
	// What was packed must install: run it through the same checks.
	back, err := PrepareArchive(Env{}, data, &pack)
	if err != nil {
		return Pack{}, fmt.Errorf("the archive would not pass the install checks: %w", err)
	}
	back.Close()
	if err := os.MkdirAll(out, 0o755); err != nil {
		return Pack{}, err
	}
	if err := atomicfile.Write(filepath.Join(out, ArchiveName(pack)), data); err != nil {
		return Pack{}, err
	}
	return pack, nil
}

// ArchiveName is the file name of a pack's archive: <id>-<version>.tar.gz.
func ArchiveName(p Pack) string { return p.ID + "-" + p.Version + ".tar.gz" }

// BuildIndex makes index.json from the entries and, with a key, its
// signature (base64, for index.json.sig). Every entry must be valid and have
// an https url. Without a key the signature is nil: an unsigned catalog.
func BuildIndex(entries []Pack, source string, key ed25519.PrivateKey) (index, sig []byte, err error) {
	if key != nil && len(key) != ed25519.PrivateKeySize {
		return nil, nil, errors.New("the signing key is not an Ed25519 private key")
	}
	packs := append([]Pack(nil), entries...)
	sort.SliceStable(packs, func(i, j int) bool {
		if packs[i].ID != packs[j].ID {
			return packs[i].ID < packs[j].ID
		}
		return compareVersions(packs[i].Version, packs[j].Version) > 0
	})
	idx := Index{Schema: 1, Source: source, Generated: time.Now().UTC().Truncate(time.Second), Packs: packs}
	if idx.Packs == nil {
		idx.Packs = []Pack{}
	}
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	data = append(data, '\n')
	if _, err := ParseIndex(data); err != nil { // the same checks a reader applies
		return nil, nil, err
	}
	if key == nil {
		return data, nil, nil
	}
	return data, []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(key, data))), nil
}
