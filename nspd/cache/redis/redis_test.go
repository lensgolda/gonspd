package redis

import "testing"

func TestNewInvalidURL(t *testing.T) {
	if _, err := New("://invalid", 0); err == nil {
		t.Fatal("expected an error for an invalid URL")
	}
}

func TestNew(t *testing.T) {
	st, err := New("redis://localhost:6379", 0)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer func() { _ = st.Close() }()
}
