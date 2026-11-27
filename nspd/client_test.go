package nspd

import (
	"testing"
	"time"
)

func TestEnvOverridesConfig(t *testing.T) {
	t.Setenv("GONSPD_RETRIES", "3")
	t.Setenv("GONSPD_TIMEOUT", "5")
	t.Setenv("GONSPD_CACHE_TTL", "1m")
	t.Setenv("GONSPD_RETRY_ON_BLOCKED_IP", "true")

	c, err := NewClient(WithTrustEnv(true))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if c.cfg.retries != 3 {
		t.Errorf("retries = %d, want 3", c.cfg.retries)
	}
	if c.cfg.timeout != 5*time.Second {
		t.Errorf("timeout = %v, want 5s", c.cfg.timeout)
	}
	if c.cfg.cacheTTL != time.Minute {
		t.Errorf("cacheTTL = %v, want 1m", c.cfg.cacheTTL)
	}
	if !c.cfg.retryOnBlockedIP {
		t.Error("retryOnBlockedIP = false, want true")
	}
}

func TestEnvIgnoredWhenTrustEnvDisabled(t *testing.T) {
	t.Setenv("GONSPD_RETRIES", "3")

	c, err := NewClient(WithTrustEnv(false))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if c.cfg.retries != defaultRetries {
		t.Errorf("retries = %d, want %d", c.cfg.retries, defaultRetries)
	}
}

func TestMultipleCacheStoragesRejected(t *testing.T) {
	_, err := NewClient(
		WithCache(NewMemoryStorage()),
		WithCacheDir(t.TempDir()),
	)
	if err == nil {
		t.Fatal("expected error when two cache storages are configured")
	}
}

func TestParseSecondsOrDuration(t *testing.T) {
	cases := []struct {
		in   string
		want time.Duration
		ok   bool
	}{
		{"30", 30 * time.Second, true},
		{"1.5", 1500 * time.Millisecond, true},
		{"1m", time.Minute, true},
		{"bad", 0, false},
	}
	for _, tc := range cases {
		got, ok := parseSecondsOrDuration(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("parseSecondsOrDuration(%q) = (%v, %v), want (%v, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestCadastralNumbers(t *testing.T) {
	got := CadastralNumbers("77:04:0004018:3371; 77:04:0004018:3372")
	want := []string{"77:04:0004018:3371", "77:04:0004018:3372"}
	if len(got) != len(want) {
		t.Fatalf("CadastralNumbers = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("CadastralNumbers[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}
