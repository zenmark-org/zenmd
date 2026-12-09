package updates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// ErrBusy is returned when a download is already running.
var ErrBusy = errors.New("a download is already running")

var downloading sync.Mutex

// DMGName is the file name of a version's disk image in the cache.
func DMGName(version string) string { return "Zenmark-" + version + ".dmg" }

// Download fetches the DMG of m into cacheDir/<version>/ and checks its size and SHA-256 against the manifest.
// A file that is already there and matches is not fetched again. A mismatch, a cancelled context and a cut
// connection all leave nothing behind. Only one download runs at a time. On success the folders of other
// versions are removed.
func Download(ctx context.Context, c *http.Client, m Manifest, cacheDir string, progress func(done, total int64)) (dmg string, err error) {
	if !IsSemver(m.Version) {
		return "", bad("version %q is not semver", m.Version)
	}
	if err := checkURL(m.URL); err != nil {
		return "", err
	}
	if m.Size <= 0 || m.Size > MaxSize || !shaRe.MatchString(m.SHA256) {
		return "", bad("size or checksum")
	}
	if !downloading.TryLock() {
		return "", ErrBusy
	}
	defer downloading.Unlock()

	dir := filepath.Join(cacheDir, m.Version)
	dmg = filepath.Join(dir, DMGName(m.Version))
	if matches(dmg, m) == nil {
		pruneOld(cacheDir, m.Version)
		if progress != nil {
			progress(m.Size, m.Size)
		}
		return dmg, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	part := dmg + ".part"
	defer func() {
		if err != nil {
			os.Remove(part)
			os.Remove(dmg)
			os.Remove(dir) // only when empty
		}
	}()

	req, err := newRequest(ctx, m.URL)
	if err != nil {
		return "", err
	}
	resp, err := limitedClient(c).Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download: %s", resp.Status)
	}
	f, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	var done int64
	buf := make([]byte, 64<<10)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			done += int64(n)
			if done > m.Size {
				f.Close()
				return "", errors.New("the download is larger than the manifest says")
			}
			h.Write(buf[:n])
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				return "", werr
			}
			if progress != nil {
				progress(done, m.Size)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			return "", rerr
		}
		if cerr := ctx.Err(); cerr != nil {
			f.Close()
			return "", cerr
		}
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	if done != m.Size {
		return "", errors.New("the download is shorter than the manifest says")
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), m.SHA256) {
		return "", errors.New("the download does not match its checksum")
	}
	if err := os.Rename(part, dmg); err != nil {
		return "", err
	}
	pruneOld(cacheDir, m.Version)
	return dmg, nil
}

// matches is nil when the file has the manifest's size and SHA-256.
func matches(path string, m Manifest) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || info.Size() != m.Size {
		return errors.New("size differs")
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), m.SHA256) {
		return errors.New("checksum differs")
	}
	return nil
}

// pruneOld removes the folders of other versions from the cache (only folders named like a version).
func pruneOld(cacheDir, keep string) {
	ents, err := os.ReadDir(cacheDir)
	if err != nil {
		return
	}
	for _, e := range ents {
		if e.IsDir() && e.Name() != keep && IsSemver(e.Name()) {
			os.RemoveAll(filepath.Join(cacheDir, e.Name()))
		}
	}
}
