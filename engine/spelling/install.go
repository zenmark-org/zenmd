package spelling

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Version is the zenmd version the download names itself with.
var Version = "dev"

const (
	maxArchive  = 4 << 20
	maxUnpacked = 64 << 20
	maxLicense  = 256 << 10
)

// offer is a language Zenmark offers: one .tgz at a fixed address with a fixed checksum, holding the three files.
type offer struct {
	Language
	url, sha256 string
}

// offered and client are variables for the tests alone: no setting or folder can change them.
var offered = []offer{{
	Language: Language{ID: "ro", Name: "Romanian", Version: "3.3.10", Source: "Rospell", License: "MPL 1.1"},
	url:      "https://registry.npmjs.org/dictionary-ro/-/dictionary-ro-3.0.0.tgz",
	sha256:   "8ba62190dd452deecb25357873d4c69d17731a6bd17adfe8577023c2029047e0",
}}

var client = &http.Client{
	Timeout: 2 * time.Minute, // no cookie jar
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) > 5 || req.URL.Scheme != "https" {
			return errors.New("redirect refused")
		}
		req.Header.Del("Referer")
		return nil
	},
}

// Offered is the languages Zenmark offers to install.
func Offered() []Language {
	out := make([]Language, len(offered))
	for i, o := range offered {
		out[i] = o.Language
	}
	return out
}

// Install downloads an offered language, checks and prepares it, tries it and keeps it. It is the only thing here that
// uses the network. A failure or a stop leaves what was there before.
func (s Store) Install(ctx context.Context, id string, try Try) (Language, error) {
	for _, o := range offered {
		if o.ID != id {
			continue
		}
		body, err := download(ctx, o)
		if err != nil {
			return Language{}, err
		}
		aff, dic, license, err := unpack(body)
		if err != nil {
			return Language{}, fmt.Errorf("the download of %s cannot be read: %w", o.Name, err)
		}
		if aff, dic, err = prepare(id, aff, dic); err != nil {
			return Language{}, fmt.Errorf("%s: %w", o.Name, err)
		}
		l := o.Language
		l.Installed = true
		files := map[string][]byte{id + ".dic": dic, id + ".aff": aff, id + ".license.txt": license,
			id + ".yml": meta(l, o.sha256)}
		if err := s.keep(ctx, l, files, try); err != nil {
			return Language{}, err
		}
		return l, nil
	}
	return Language{}, fmt.Errorf("Zenmark offers no %q to install; add your own files with zenmd spelling add", id)
}

// download fetches the archive and checks its checksum. The request says only which program asks.
func download(ctx context.Context, o offer) ([]byte, error) {
	failed := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		return fmt.Errorf("Could not download %s. Check your connection.", o.Name)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, o.url, nil)
	if err != nil {
		return nil, failed()
	}
	req.Header.Set("User-Agent", "zenmd/"+Version)
	res, err := client.Do(req)
	if err != nil {
		return nil, failed()
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Could not download %s: the server answered %d.", o.Name, res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxArchive+1))
	if err != nil {
		return nil, failed()
	}
	if len(body) > maxArchive || sum(body) != o.sha256 {
		return nil, fmt.Errorf("the download of %s is not the expected file; nothing was installed", o.Name)
	}
	return body, nil
}

// unpack reads the three files of the archive into memory. Nothing else is read, and no name of the archive becomes a
// path.
func unpack(body []byte) (aff, dic, license []byte, err error) {
	z, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return nil, nil, nil, err
	}
	want := map[string]struct {
		dst *[]byte
		max int64
	}{
		"package/index.aff": {&aff, maxAff},
		"package/index.dic": {&dic, maxWords},
		"package/license":   {&license, maxLicense},
	}
	r := tar.NewReader(io.LimitReader(z, maxUnpacked))
	for len(want) > 0 {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			return nil, nil, nil, errors.New("a file is missing from it")
		}
		if err != nil {
			return nil, nil, nil, err
		}
		w, ok := want[h.Name]
		if !ok || h.Typeflag != tar.TypeReg {
			continue
		}
		if h.Size > w.max {
			return nil, nil, nil, fmt.Errorf("%s is too large", h.Name)
		}
		if *w.dst, err = io.ReadAll(r); err != nil {
			return nil, nil, nil, err
		}
		delete(want, h.Name)
	}
	return aff, dic, license, nil
}
