package nspd

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"sync"
	"time"
)

const (
	// DefaultHost is the NSPD portal host.
	DefaultHost = "nspd.gov.ru"
	// DefaultURL is the NSPD portal base URL.
	DefaultURL = "https://nspd.gov.ru"

	defaultRetries = 10
)

// config holds resolved client settings.
type config struct {
	timeout          time.Duration
	retries          int
	retryOnBlockedIP bool
	proxy            string
	dnsResolve       bool
	trustEnv         bool
	cacheDir         string
	cacheTTL         time.Duration
	storage          Storage
	rateInterval     time.Duration
	logger           *slog.Logger
	baseURL          string
	retryDelay       time.Duration
}

func defaultConfig() config {
	return config{
		retries:    defaultRetries,
		trustEnv:   true,
		logger:     slog.New(slog.DiscardHandler),
		baseURL:    DefaultURL,
		retryDelay: time.Second,
	}
}

// Option customizes a Client.
type Option func(*config)

// WithTimeout sets the per-request timeout. Zero means no timeout.
func WithTimeout(d time.Duration) Option { return func(c *config) { c.timeout = d } }

// WithRetries sets how many retries are attempted by SafeRequest.
func WithRetries(n int) Option { return func(c *config) { c.retries = n } }

// WithRetryOnBlockedIP keeps retrying 403 responses (useful with rotating proxies).
func WithRetryOnBlockedIP(v bool) Option { return func(c *config) { c.retryOnBlockedIP = v } }

// WithProxy sets an explicit proxy URL.
func WithProxy(rawURL string) Option { return func(c *config) { c.proxy = rawURL } }

// WithDNSResolve makes the client use the resolved IP instead of the host name.
func WithDNSResolve(v bool) Option { return func(c *config) { c.dnsResolve = v } }

// WithTrustEnv toggles reading GONSPD_* environment variables.
func WithTrustEnv(v bool) Option { return func(c *config) { c.trustEnv = v } }

// WithCache sets a custom cache storage.
func WithCache(s Storage) Option { return func(c *config) { c.storage = s } }

// WithCacheDir stores cached responses in a directory.
func WithCacheDir(dir string) Option { return func(c *config) { c.cacheDir = dir } }

// WithCacheTTL limits the lifetime of cached entries created by WithCacheDir.
func WithCacheTTL(d time.Duration) Option { return func(c *config) { c.cacheTTL = d } }

// WithRateLimit caps requests to perSecond. Values <= 0 disable the limiter.
func WithRateLimit(perSecond float64) Option {
	return func(c *config) {
		if perSecond > 0 {
			c.rateInterval = time.Duration(float64(time.Second) / perSecond)
		}
	}
}

// WithLogger sets the structured logger. Nil falls back to a discard logger.
func WithLogger(l *slog.Logger) Option {
	return func(c *config) {
		if l != nil {
			c.logger = l
		}
	}
}

// withBaseURL overrides the portal URL; used by tests.
func withBaseURL(u string) Option { return func(c *config) { c.baseURL = u } }

// withRetryDelay overrides the delay between retries; used by tests.
func withRetryDelay(d time.Duration) Option { return func(c *config) { c.retryDelay = d } }

// Client is a concurrency-safe NSPD API client.
type Client struct {
	mu         sync.Mutex
	http       *http.Client
	baseURL    string
	dnsResolve bool

	cfg     config
	limiter *intervalLimiter
}

// NewClient builds a Client, applying options and then GONSPD_* environment
// variables (when trust_env is enabled).
func NewClient(opts ...Option) (*Client, error) {
	cfg := defaultConfig()
	for _, opt := range opts {
		opt(&cfg)
	}
	if cfg.trustEnv {
		applyEnv(&cfg)
	}

	if cfg.storage != nil && cfg.cacheDir != "" {
		return nil, fmt.Errorf("nspd: only one cache storage may be configured")
	}
	if cfg.storage == nil && cfg.cacheDir != "" {
		st, err := NewFileStorage(cfg.cacheDir, cfg.cacheTTL)
		if err != nil {
			return nil, err
		}
		cfg.storage = st
	}

	c := &Client{cfg: cfg, baseURL: cfg.baseURL, dnsResolve: cfg.dnsResolve}
	if cfg.rateInterval > 0 {
		c.limiter = &intervalLimiter{interval: cfg.rateInterval}
	}
	if cfg.dnsResolve {
		ip, err := resolveIP(DefaultHost)
		if err != nil {
			return nil, err
		}
		c.baseURL = "https://" + ip
	}
	c.http = c.newHTTPClient()
	return c, nil
}

// Close releases idle connections.
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.http != nil {
		c.http.CloseIdleConnections()
	}
	return nil
}

func (c *Client) newHTTPClient() *http.Client {
	tr := &http.Transport{
		Proxy: c.proxyFunc(),
		// NSPD serves a chain with a self-signed certificate, so verification
		// cannot succeed against the system roots.
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec
	}
	var rt http.RoundTripper = tr
	if c.cfg.storage != nil {
		rt = &cachedTransport{base: tr, storage: c.cfg.storage}
	}
	return &http.Client{Transport: rt, Timeout: c.cfg.timeout}
}

func (c *Client) proxyFunc() func(*http.Request) (*url.URL, error) {
	if c.cfg.proxy != "" {
		u, err := url.Parse(c.cfg.proxy)
		if err == nil {
			return http.ProxyURL(u)
		}
	}
	if c.cfg.trustEnv {
		return http.ProxyFromEnvironment
	}
	return nil
}

var cadastralNumberPattern = regexp.MustCompile(`\d+:\d+:\d+:\d+`)

// CadastralNumbers extracts cadastral numbers from a string.
func CadastralNumbers(input string) []string {
	return cadastralNumberPattern.FindAllString(input, -1)
}

// resolveIP returns the first address of host.
func resolveIP(host string) (string, error) {
	ips, err := net.LookupHost(host)
	if err != nil {
		return "", fmt.Errorf("nspd: cannot resolve %s: %w", host, err)
	}
	if len(ips) == 0 {
		return "", fmt.Errorf("nspd: cannot resolve %s: no addresses", host)
	}
	return ips[0], nil
}

// applyEnv overrides configuration with GONSPD_* variables.
func applyEnv(cfg *config) {
	if v, ok := os.LookupEnv("GONSPD_TIMEOUT"); ok {
		if d, ok := parseSecondsOrDuration(v); ok {
			cfg.timeout = d
		}
	}
	if v, ok := os.LookupEnv("GONSPD_RETRIES"); ok {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.retries = n
		}
	}
	if v, ok := os.LookupEnv("GONSPD_RETRY_ON_BLOCKED_IP"); ok {
		cfg.retryOnBlockedIP = parseBool(v)
	}
	if v, ok := os.LookupEnv("GONSPD_PROXY"); ok {
		cfg.proxy = v
	}
	if v, ok := os.LookupEnv("GONSPD_DNS_RESOLVE"); ok {
		cfg.dnsResolve = parseBool(v)
	}
	if v, ok := os.LookupEnv("GONSPD_CACHE_DIR"); ok {
		cfg.cacheDir = v
	}
	if v, ok := os.LookupEnv("GONSPD_CACHE_TTL"); ok {
		if d, ok := parseSecondsOrDuration(v); ok {
			cfg.cacheTTL = d
		}
	}
	if v, ok := os.LookupEnv("GONSPD_RATE_LIMIT"); ok {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			cfg.rateInterval = time.Duration(float64(time.Second) / f)
		}
	}
}

func parseBool(v string) bool {
	return v == "1" || v == "true" || v == "TRUE" || v == "True"
}

// parseSecondsOrDuration accepts a plain number of seconds or a Go duration.
func parseSecondsOrDuration(v string) (time.Duration, bool) {
	if secs, err := strconv.ParseFloat(v, 64); err == nil {
		return time.Duration(secs * float64(time.Second)), true
	}
	if d, err := time.ParseDuration(v); err == nil {
		return d, true
	}
	return 0, false
}

// intervalLimiter spaces requests at least interval apart.
type intervalLimiter struct {
	mu       sync.Mutex
	interval time.Duration
	next     time.Time
}

func (l *intervalLimiter) wait(ctx context.Context) error {
	l.mu.Lock()
	now := time.Now()
	if l.next.After(now) {
		d := l.next.Sub(now)
		l.next = l.next.Add(l.interval)
		l.mu.Unlock()
		return sleepCtx(ctx, d)
	}
	l.next = now.Add(l.interval)
	l.mu.Unlock()
	return nil
}
