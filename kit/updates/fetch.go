package updates

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// The limits of the feed (spec app/updates, 5).
const (
	// MaxFeedBytes is the most update.json or its signature may be.
	MaxFeedBytes = 64 << 10
	maxRedirects = 3
)

// FeedBase is where update.json and update.json.sig are.
const FeedBase = "https://github.com/zenmark-org/zenmd/releases/latest/download/"

// FetchTimeout is how long a request of the feed may take.
var FetchTimeout = 15 * time.Second

// UserAgent is the only header the app sends of its own: "Zenmark/<version>". The app sets it at start.
var UserAgent = "Zenmark/dev"

// redirectHostOK says which hosts a redirect may go to; a variable so tests can allow their own server.
var redirectHostOK = defaultRedirectHostOK

func defaultRedirectHostOK(host string) bool {
	host = strings.ToLower(host)
	return host == "github.com" || (strings.HasSuffix(host, ".githubusercontent.com") && len(host) > len(".githubusercontent.com"))
}

// limitedClient is a copy of c that follows at most 3 redirects, all over https to an allowed host.
func limitedClient(c *http.Client) *http.Client {
	if c == nil {
		c = &http.Client{}
	}
	cc := *c
	cc.Jar = nil
	cc.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > maxRedirects {
			return errors.New("too many redirects")
		}
		if req.URL.Scheme != "https" || !redirectHostOK(req.URL.Hostname()) {
			return fmt.Errorf("redirect to %s is not allowed", req.URL.Hostname())
		}
		return nil
	}
	return &cc
}

func newRequest(ctx context.Context, rawURL string) (*http.Request, error) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" {
		return nil, errors.New("updates use https only")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", UserAgent)
	return req, nil
}

// Fetch gets base+"update.json" and base+"update.json.sig". HTTPS only, at most 3 redirects to github.com or
// *.githubusercontent.com, 15 seconds in all, 64 KB each, and no header but the User-Agent.
func Fetch(ctx context.Context, c *http.Client, base string) (data, sig []byte, err error) {
	if !strings.HasSuffix(base, "/") {
		base += "/"
	}
	ctx, cancel := context.WithTimeout(ctx, FetchTimeout)
	defer cancel()
	cl := limitedClient(c)
	get := func(name string) ([]byte, error) {
		req, err := newRequest(ctx, base+name)
		if err != nil {
			return nil, err
		}
		resp, err := cl.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s: %s", name, resp.Status)
		}
		b, err := io.ReadAll(io.LimitReader(resp.Body, MaxFeedBytes+1))
		if err != nil {
			return nil, err
		}
		if len(b) > MaxFeedBytes {
			return nil, fmt.Errorf("%s is larger than 64 KB", name)
		}
		return b, nil
	}
	if data, err = get("update.json"); err != nil {
		return nil, nil, err
	}
	if sig, err = get("update.json.sig"); err != nil {
		return nil, nil, err
	}
	return data, sig, nil
}
