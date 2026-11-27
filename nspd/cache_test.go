package nspd

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestMemoryStorageHitAndMiss(t *testing.T) {
	testCacheHitAndMiss(t, NewMemoryStorage())
}

func TestFileStorageHitAndMiss(t *testing.T) {
	st, err := NewFileStorage(t.TempDir(), 0)
	if err != nil {
		t.Fatalf("NewFileStorage: %v", err)
	}
	testCacheHitAndMiss(t, st)
}

func testCacheHitAndMiss(t *testing.T, storage Storage) {
	t.Helper()
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	c := newTestClient(t, srv, WithCache(storage))

	body1, cache1 := getBody(t, c)
	body2, cache2 := getBody(t, c)

	if calls.Load() != 1 {
		t.Errorf("server calls = %d, want 1", calls.Load())
	}
	if cache1 != "MISS" {
		t.Errorf("first cache header = %q, want MISS", cache1)
	}
	if cache2 != "HIT" {
		t.Errorf("second cache header = %q, want HIT", cache2)
	}
	if string(body1) != string(body2) {
		t.Errorf("bodies differ: %q vs %q", body1, body2)
	}
}

func getBody(t *testing.T, c *Client) ([]byte, string) {
	t.Helper()
	resp, err := c.Request(context.Background(), http.MethodGet, "/api", nil, nil)
	if err != nil {
		t.Fatalf("Request: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	return body, resp.Header.Get("X-NSPD-Cache")
}

func TestNotFoundIsCached(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	c := newTestClient(t, srv, WithCache(NewMemoryStorage()), WithRetries(0))

	for i := 0; i < 2; i++ {
		_, err := c.SafeRequest(context.Background(), http.MethodGet, "/api", nil, nil)
		if !errors.Is(err, ErrNotFound) {
			t.Fatalf("attempt %d: error = %v, want ErrNotFound", i, err)
		}
	}
	if calls.Load() != 1 {
		t.Errorf("server calls = %d, want 1 (404 must be cached)", calls.Load())
	}
}

func TestFileStorageExpiry(t *testing.T) {
	st, err := NewFileStorage(t.TempDir(), -1)
	if err != nil {
		t.Fatalf("NewFileStorage: %v", err)
	}
	ctx := context.Background()
	if err := st.Set(ctx, "k", []byte("v")); err != nil {
		t.Fatalf("Set: %v", err)
	}
	value, ok, err := st.Get(ctx, "k")
	if err != nil || !ok || string(value) != "v" {
		t.Fatalf("Get = (%q, %v, %v), want (\"v\", true, nil)", value, ok, err)
	}
	if err := st.Delete(ctx, "k"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, ok, _ := st.Get(ctx, "k"); ok {
		t.Error("key still present after Delete")
	}
}
