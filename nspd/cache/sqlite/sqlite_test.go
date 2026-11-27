package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestStorageRoundTrip(t *testing.T) {
	st, err := New(filepath.Join(t.TempDir(), "cache.db"), 0)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	if _, ok, err := st.Get(ctx, "missing"); err != nil || ok {
		t.Fatalf("Get(missing) = (_, %v, %v), want (_, false, nil)", ok, err)
	}
	if err := st.Set(ctx, "k", []byte("v")); err != nil {
		t.Fatalf("Set: %v", err)
	}
	value, ok, err := st.Get(ctx, "k")
	if err != nil || !ok || string(value) != "v" {
		t.Fatalf("Get(k) = (%q, %v, %v)", value, ok, err)
	}
	if err := st.Delete(ctx, "k"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, ok, _ := st.Get(ctx, "k"); ok {
		t.Error("key still present after Delete")
	}
}

func TestStorageExpiry(t *testing.T) {
	st, err := New(filepath.Join(t.TempDir(), "cache.db"), time.Nanosecond)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() { _ = st.Close() }()

	ctx := context.Background()
	if err := st.Set(ctx, "k", []byte("v")); err != nil {
		t.Fatalf("Set: %v", err)
	}
	time.Sleep(time.Millisecond)
	if _, ok, err := st.Get(ctx, "k"); err != nil || ok {
		t.Fatalf("expired Get = (_, %v, %v), want (_, false, nil)", ok, err)
	}
}
