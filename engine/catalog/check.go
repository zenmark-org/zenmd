package catalog

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"
)

// CheckError is a source that could not be checked. UsedCache says its cached catalog (found on Cached) is used instead.
type CheckError struct {
	Source    string
	Err       error
	UsedCache bool
	Cached    time.Time
}

// Error names the source, why it failed, and whether the cache is used instead.
func (e *CheckError) Error() string {
	s := e.Source + ": " + e.Err.Error()
	if e.UsedCache {
		s += fmt.Sprintf("; using the cached catalog from %s", e.Cached.Local().Format("2006-01-02"))
	}
	return s
}

// Unwrap returns the reason.
func (e *CheckError) Unwrap() error { return e.Err }

// usable says whether a source may be asked at all: it needs an https address, and a key or the user's confirmation
// that it is unsigned. The official source needs its built-in key; with none yet it is never used.
func usable(s Source) error {
	switch {
	case !strings.HasPrefix(s.URL, "https://"):
		return errors.New("its address is not https; only https is used")
	case len(s.Key) == 0 && s.Official:
		return errors.New("the official catalog has no key built in yet, so it cannot be checked")
	case len(s.Key) == 0 && !s.Unsigned:
		return errors.New("it has no key and was not confirmed as unsigned, so it is not used")
	}
	return nil
}

// Due says whether a scheduled check should run: mode is catalog.check (daily, weekly, never), last is the time of the
// last accepted check (zero if none). never is never due; so is anything checked less than a day or a week ago.
func Due(mode string, last, now time.Time) bool {
	var every time.Duration
	switch mode {
	case "never":
		return false
	case "daily":
		every = 24 * time.Hour
	default:
		every = 7 * 24 * time.Hour
	}
	return last.IsZero() || last.After(now) || now.Sub(last) >= every
}

// Check fetches each source's index.json and, for a signed source, index.json.sig, and nothing else; checks the
// signature; refuses a catalog older than the last one accepted; and caches what it accepts. A source that is off is
// skipped. A source that fails is reported in the errors (each a *CheckError) and its cached catalog, if it has one that
// still checks out, is used in its place.
func Check(ctx context.Context, env Env, sources []Source) (map[string]*Index, []error) {
	out := map[string]*Index{}
	var errs []error
	for _, s := range sources {
		if s.Off {
			continue
		}
		if err := usable(s); err != nil {
			errs = append(errs, &CheckError{Source: s.Name, Err: err})
			continue
		}
		idx, err := checkOne(ctx, env, s)
		if err == nil {
			out[s.Name] = idx
			continue
		}
		ce := &CheckError{Source: s.Name, Err: err}
		if cached, when, cerr := loadCache(env, s); cerr == nil {
			out[s.Name], ce.UsedCache, ce.Cached = cached, true, when
		}
		errs = append(errs, ce)
	}
	return out, errs
}

func checkOne(ctx context.Context, env Env, s Source) (*Index, error) {
	base := normalizeURL(s.URL)
	data, _, err := fetchLimited(ctx, env, base+indexFile, MaxIndex)
	if err != nil {
		return nil, err
	}
	var sig []byte
	if len(s.Key) > 0 {
		if sig, _, err = fetchLimited(ctx, env, base+sigFile, maxSig); err != nil {
			return nil, fmt.Errorf("the signature: %w", err)
		}
		if err := VerifyIndex(data, sig, s.Key); err != nil {
			return nil, err
		}
	}
	idx, err := ParseIndex(data)
	if err != nil {
		return nil, err
	}
	if last := readState(env, s.Name).Generated; idx.Generated.Before(last) {
		return nil, fmt.Errorf("the catalog is older (generated %s) than the last one accepted (%s); it is refused",
			idx.Generated.Format(time.RFC3339), last.Format(time.RFC3339))
	}
	if err := saveCache(env, s.Name, data, sig, idx.Generated); err != nil {
		return nil, fmt.Errorf("the catalog cannot be cached: %w", err)
	}
	idx.Unsigned = len(s.Key) == 0
	return idx, nil
}

// LoadCached returns the cached catalogs with no network call. A source with no cache is simply not in the map.
func LoadCached(env Env, sources []Source) (map[string]*Index, []error) {
	out := map[string]*Index{}
	var errs []error
	for _, s := range sources {
		if s.Off {
			continue
		}
		if err := usable(s); err != nil {
			errs = append(errs, &CheckError{Source: s.Name, Err: err})
			continue
		}
		idx, _, err := loadCache(env, s)
		switch {
		case err == nil:
			out[s.Name] = idx
		case errors.Is(err, fs.ErrNotExist):
			// never checked: nothing to show
		default:
			errs = append(errs, &CheckError{Source: s.Name, Err: err})
		}
	}
	return out, errs
}
