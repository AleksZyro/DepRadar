package registry

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

const maxRetryWait = 5 * time.Second

type cooldowns struct {
	sync.Mutex
	until map[string]time.Time
}

func (c *client) get(ctx context.Context, endpoint, accept string) ([]byte, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("invalid registry endpoint")
	}
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if err := c.waitForHost(ctx, u.Host); err != nil {
			return nil, err
		}
		data, status, header, err := c.request(ctx, endpoint, accept)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err == nil || !temporary(status) {
			return data, err
		}
		last = err
		delay := time.Duration(1<<attempt) * 200 * time.Millisecond
		if after := retryAfter(header, time.Now()); after > delay {
			delay = after
		}
		if status == http.StatusTooManyRequests || header != "" {
			c.limit.Lock()
			if until := time.Now().Add(delay); until.After(c.limit.until[u.Host]) {
				c.limit.until[u.Host] = until
			}
			c.limit.Unlock()
		} else if attempt < 2 {
			if err := wait(ctx, delay); err != nil {
				return nil, err
			}
		}
	}
	return nil, last
}

func temporary(status int) bool {
	switch status {
	case 0, 408, 429, 500, 502, 503, 504:
		return true
	default:
		return false
	}
}

func (c *client) waitForHost(ctx context.Context, host string) error {
	for {
		c.limit.Lock()
		delay := time.Until(c.limit.until[host])
		c.limit.Unlock()
		if delay <= 0 {
			return ctx.Err()
		}
		if delay > maxRetryWait {
			return fmt.Errorf("registry retry window exceeds wait limit")
		}
		if err := wait(ctx, delay); err != nil {
			return err
		}
	}
}

func retryAfter(raw string, now time.Time) time.Duration {
	if seconds, err := strconv.ParseUint(raw, 10, 64); err == nil {
		const maxSeconds = uint64((1<<63 - 1) / int64(time.Second))
		return time.Duration(min(seconds, maxSeconds)) * time.Second
	}
	if date, err := http.ParseTime(raw); err == nil {
		return date.Sub(now)
	}
	return 0
}

func wait(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
