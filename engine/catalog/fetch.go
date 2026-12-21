package catalog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const (
	maxRedirects = 5
	maxSig       = 4096
	fetchTimeout = 30 * time.Second
)

// client is the HTTP client of one call. Whatever client the Env holds is copied, and then:
//   - it has no cookie jar;
//   - it follows at most 5 redirects, and only to https addresses.
func client(env Env) *http.Client {
	var c http.Client
	if env.Client != nil {
		c = *env.Client
	} else {
		c = http.Client{Timeout: fetchTimeout}
	}
	c.Jar = nil
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" {
			return errors.New("a redirect to an address that is not https was refused")
		}
		if len(via) > maxRedirects {
			return fmt.Errorf("more than %d redirects", maxRedirects)
		}
		return nil
	}
	return &c
}

// fetchLimited gets an https address and reads at most max bytes (it reads one more to know the body is too long, and
// stops there). n is the number of bytes read. The request carries nothing but the User-Agent zen/<version>.
func fetchLimited(ctx context.Context, env Env, address string, max int64) (data []byte, n int64, err error) {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, 0, fmt.Errorf("%s is not an https address; only https is used", address)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", "zen/"+env.AppVersion)
	resp, err := client(env).Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("%s answered %s", u.Host, resp.Status)
	}
	if resp.ContentLength > max {
		return nil, 0, fmt.Errorf("the answer is %d bytes, more than the %d it may be", resp.ContentLength, max)
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, max+1))
	n = int64(len(data))
	if err != nil {
		return nil, n, err
	}
	if n > max {
		return nil, n, fmt.Errorf("the answer is longer than the %d bytes it may be", max)
	}
	return data, n, nil
}

// download gets an archive. It stops at the size the signed index declares, plus one byte.
func download(ctx context.Context, env Env, address string, declared int64) ([]byte, error) {
	data, _, err := fetchLimited(ctx, env, address, declared)
	return data, err
}
