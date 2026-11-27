package nspd

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func newTestClient(t *testing.T, srv *httptest.Server, opts ...Option) *Client {
	t.Helper()
	base := []Option{
		withBaseURL(srv.URL),
		withRetryDelay(0),
		WithTrustEnv(false),
	}
	c, err := NewClient(append(base, opts...)...)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestStatusMapping(t *testing.T) {
	cases := []struct {
		status int
		want   error
	}{
		{http.StatusForbidden, ErrBlockedIP},
		{http.StatusNotFound, ErrNotFound},
		{http.StatusTooManyRequests, ErrTooManyRequests},
		{http.StatusInternalServerError, ErrServer},
		{http.StatusBadGateway, ErrServer},
		{http.StatusBadRequest, ErrResponse},
	}
	for _, tc := range cases {
		t.Run(http.StatusText(tc.status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
			}))
			defer srv.Close()

			c := newTestClient(t, srv)
			_, err := c.Request(context.Background(), http.MethodGet, "/api", nil, nil)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			var respErr *ResponseError
			if !errors.As(err, &respErr) {
				t.Fatalf("error %T is not *ResponseError", err)
			}
			if respErr.Response.StatusCode != tc.status {
				t.Errorf("status = %d, want %d", respErr.Response.StatusCode, tc.status)
			}
		})
	}
}

func TestSuccessResponse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	resp, err := c.Request(context.Background(), http.MethodGet, "/api", nil, nil)
	if err != nil {
		t.Fatalf("Request: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated {
		t.Errorf("status = %d, want 201", resp.StatusCode)
	}
}

func TestRequestHeaders(t *testing.T) {
	var host, referer, ua string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host = r.Host
		referer = r.Header.Get("Referer")
		ua = r.Header.Get("User-Agent")
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	resp, err := c.Request(context.Background(), http.MethodGet, "/api", nil, nil)
	if err != nil {
		t.Fatalf("Request: %v", err)
	}
	_ = resp.Body.Close()

	if host != DefaultHost {
		t.Errorf("Host = %q, want %q", host, DefaultHost)
	}
	if referer != DefaultURL+"/map?thematic=PKK" {
		t.Errorf("Referer = %q", referer)
	}
	if ua == "" {
		t.Error("User-Agent is empty")
	}
}

func TestInsecureTLS(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := newTestClient(t, srv)
	resp, err := c.Request(context.Background(), http.MethodGet, "/api", nil, nil)
	if err != nil {
		t.Fatalf("Request over self-signed TLS: %v", err)
	}
	_ = resp.Body.Close()
}

func TestSafeRequestRetriesTooManyRequests(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := newTestClient(t, srv, WithRetries(1))
	resp, err := c.SafeRequest(context.Background(), http.MethodGet, "/api", nil, nil)
	if err != nil {
		t.Fatalf("SafeRequest: %v", err)
	}
	_ = resp.Body.Close()
	if calls.Load() != 2 {
		t.Errorf("calls = %d, want 2", calls.Load())
	}
}

func TestSafeRequestRetriesServerError(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	c := newTestClient(t, srv, WithRetries(1))
	_, err := c.SafeRequest(context.Background(), http.MethodGet, "/api", nil, nil)
	if !errors.Is(err, ErrServer) {
		t.Fatalf("error = %v, want ErrServer", err)
	}
	if calls.Load() != 2 {
		t.Errorf("calls = %d, want 2", calls.Load())
	}
}

func TestNotFoundIsNotRetried(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	c := newTestClient(t, srv, WithRetries(5))
	_, err := c.SafeRequest(context.Background(), http.MethodGet, "/api", nil, nil)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
	if calls.Load() != 1 {
		t.Errorf("calls = %d, want 1", calls.Load())
	}
}

func TestBlockedIPNotRetriedByDefault(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	c := newTestClient(t, srv, WithRetries(3))
	_, err := c.SafeRequest(context.Background(), http.MethodGet, "/api", nil, nil)
	if !errors.Is(err, ErrBlockedIP) {
		t.Fatalf("error = %v, want ErrBlockedIP", err)
	}
	if calls.Load() != 1 {
		t.Errorf("calls = %d, want 1", calls.Load())
	}
}

func TestBlockedIPRetriedWhenEnabled(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	c := newTestClient(t, srv, WithRetries(1), WithRetryOnBlockedIP(true))
	resp, err := c.SafeRequest(context.Background(), http.MethodGet, "/api", nil, nil)
	if err != nil {
		t.Fatalf("SafeRequest: %v", err)
	}
	_ = resp.Body.Close()
	if calls.Load() != 2 {
		t.Errorf("calls = %d, want 2", calls.Load())
	}
}

func TestProxyDNSErrorDetection(t *testing.T) {
	if !isProxyDNSError(errors.New("proxy error: Connection not allowed by ruleset")) {
		t.Error("expected ruleset error to be detected")
	}
	if !isProxyDNSError(errors.New("503 Target host denied")) {
		t.Error("expected target host error to be detected")
	}
	if isProxyDNSError(errors.New("some other error")) {
		t.Error("unexpected match")
	}
}

func TestRetryAfterParsing(t *testing.T) {
	resp := &http.Response{Header: http.Header{"Retry-After": []string{"2"}}}
	if got := retryAfter(resp); got.Seconds() != 2 {
		t.Errorf("retryAfter = %v, want 2s", got)
	}
}
