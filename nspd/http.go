package nspd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Request performs a single NSPD request and maps the status code to a typed
// error. On a proxy DNS failure it switches to IP resolution once.
func (c *Client) Request(ctx context.Context, method, path string, params url.Values, body any) (*http.Response, error) {
	resp, err := c.do(ctx, method, path, params, body)
	if err != nil && !c.isResolved() && isProxyDNSError(err) {
		c.cfg.logger.Warn("nspd: proxy cannot resolve DNS, switching to IP mode")
		if switchErr := c.switchToIP(); switchErr == nil {
			resp, err = c.do(ctx, method, path, params, body)
		}
	}
	if err != nil {
		return nil, err
	}
	return checkStatus(resp)
}

// SafeRequest retries transient failures according to the client policy.
func (c *Client) SafeRequest(ctx context.Context, method, path string, params url.Values, body any) (*http.Response, error) {
	return c.retry(ctx, func() (*http.Response, error) {
		return c.Request(ctx, method, path, params, body)
	})
}

// retry runs attempt until it succeeds, fails permanently, or runs out of
// retries.
func (c *Client) retry(ctx context.Context, attempt func() (*http.Response, error)) (*http.Response, error) {
	var lastErr error
	for i := 0; ; i++ {
		if i > c.cfg.retries {
			if lastErr == nil {
				lastErr = fmt.Errorf("nspd: too many retries (%d)", i)
			}
			return nil, lastErr
		}
		c.cfg.logger.Debug("nspd: request", "attempt", i)
		resp, err := attempt()
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if !c.retryable(err) {
			return nil, err
		}
		if d := c.retryDelay(err); d > 0 {
			if sleepErr := sleepCtx(ctx, d); sleepErr != nil {
				return nil, sleepErr
			}
		}
	}
}

func (c *Client) do(ctx context.Context, method, path string, params url.Values, body any) (*http.Response, error) {
	c.mu.Lock()
	client := c.http
	base := c.baseURL
	c.mu.Unlock()

	target, err := joinURL(base, path, params)
	if err != nil {
		return nil, err
	}

	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, payload)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	c.setHeaders(req)

	if c.limiter != nil {
		if err := c.limiter.wait(ctx); err != nil {
			return nil, err
		}
	}
	return client.Do(req)
}

func joinURL(base, path string, params url.Values) (string, error) {
	u, err := url.Parse(base + path)
	if err != nil {
		return "", err
	}
	if params != nil {
		u.RawQuery = params.Encode()
	}
	return u.String(), nil
}

func (c *Client) setHeaders(req *http.Request) {
	req.Header.Set("User-Agent", randomUserAgent())
	req.Header.Set("Referer", DefaultURL+"/map?thematic=PKK")
	req.Host = DefaultHost
}

// checkStatus converts a non-2xx response into a typed error.
func checkStatus(resp *http.Response) (*http.Response, error) {
	var kind error
	switch code := resp.StatusCode; {
	case code == http.StatusForbidden:
		kind = ErrBlockedIP
	case code == http.StatusNotFound:
		kind = ErrNotFound
	case code == http.StatusTooManyRequests:
		kind = ErrTooManyRequests
	case code >= 500:
		kind = ErrServer
	case code < 200 || code >= 300:
		kind = ErrResponse
	default:
		return resp, nil
	}
	return nil, newResponseError(kind, resp)
}

func (c *Client) retryable(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var respErr *ResponseError
	if errors.As(err, &respErr) {
		switch {
		case errors.Is(respErr.Kind, ErrServer), errors.Is(respErr.Kind, ErrTooManyRequests):
			return true
		case errors.Is(respErr.Kind, ErrBlockedIP):
			return c.cfg.retryOnBlockedIP
		default:
			return false
		}
	}
	var urlErr *url.Error
	return errors.As(err, &urlErr)
}

func (c *Client) retryDelay(err error) time.Duration {
	var respErr *ResponseError
	if errors.As(err, &respErr) {
		if errors.Is(respErr.Kind, ErrTooManyRequests) {
			if d := retryAfter(respErr.Response); d > 0 {
				return d
			}
			return c.cfg.retryDelay
		}
		return 0
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return c.cfg.retryDelay
	}
	if isProxyDNSError(err) || isProxyError(err) {
		return c.cfg.retryDelay
	}
	return 0
}

func retryAfter(resp *http.Response) time.Duration {
	if resp == nil {
		return 0
	}
	value := resp.Header.Get("Retry-After")
	if value == "" {
		return 0
	}
	if secs, err := strconv.Atoi(value); err == nil {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(value); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

func isProxyDNSError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "Connection not allowed by ruleset") ||
		strings.Contains(msg, "503 Target host denied")
}

func isProxyError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "proxyconnect") ||
		strings.Contains(msg, "proxy error") ||
		strings.Contains(msg, "Proxy Authentication Required")
}

func (c *Client) isResolved() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.dnsResolve
}

func (c *Client) switchToIP() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dnsResolve {
		return nil
	}
	ip, err := resolveIP(DefaultHost)
	if err != nil {
		return err
	}
	c.dnsResolve = true
	c.baseURL = "https://" + ip
	return nil
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

var userAgents = []string{
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:133.0) Gecko/20100101 Firefox/133.0",
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15",
}

func randomUserAgent() string {
	return userAgents[rand.IntN(len(userAgents))]
}
