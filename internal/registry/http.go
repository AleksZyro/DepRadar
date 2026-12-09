// Package registry queries public release metadata for explicitly approved names.
package registry

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

var ErrNotFound = errors.New("package not found in the public registry")

const maxResponse = 32 << 20

type client struct {
	http *http.Client
}

func newClient(timeout time.Duration) *client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.MaxIdleConnsPerHost = 8
	return &client{http: &http.Client{
		Transport: transport, Timeout: timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *client) get(ctx context.Context, endpoint, accept string) ([]byte, error) {
	data, _, _, err := c.request(ctx, endpoint, accept)
	return data, err
}

func (c *client) request(ctx context.Context, endpoint, accept string) ([]byte, int, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, 0, "", errors.New("invalid registry endpoint")
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	req.Header.Set("User-Agent", "DepRadar")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, 0, "", errors.New("registry request failed or timed out")
	}
	defer res.Body.Close()
	retryAfter := res.Header.Get("Retry-After")
	switch res.StatusCode {
	case http.StatusNotFound, http.StatusGone:
		return nil, res.StatusCode, "", ErrNotFound
	case http.StatusOK:
		data, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
		if err != nil {
			return nil, 0, "", errors.New("registry response interrupted")
		}
		if len(data) > maxResponse {
			return nil, res.StatusCode, "", errors.New("registry response too large")
		}
		return data, res.StatusCode, "", nil
	default:
		return nil, res.StatusCode, retryAfter, fmt.Errorf("registry returned HTTP %d", res.StatusCode)
	}
}
