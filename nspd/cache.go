package nspd

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Storage persists cached HTTP responses. Implementations must be safe for
// concurrent use.
type Storage interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, value []byte) error
	Delete(ctx context.Context, key string) error
}

// NewMemoryStorage returns an in-memory Storage without expiry.
func NewMemoryStorage() Storage {
	return &memoryStorage{entries: make(map[string][]byte)}
}

type memoryStorage struct {
	mu      sync.RWMutex
	entries map[string][]byte
}

func (s *memoryStorage) Get(_ context.Context, key string) ([]byte, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	value, ok := s.entries[key]
	return value, ok, nil
}

func (s *memoryStorage) Set(_ context.Context, key string, value []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries[key] = value
	return nil
}

func (s *memoryStorage) Delete(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.entries, key)
	return nil
}

// NewFileStorage stores cached responses as files in dir. ttl <= 0 means no
// expiry.
func NewFileStorage(dir string, ttl time.Duration) (Storage, error) {
	if dir == "" {
		return nil, errors.New("nspd: cache directory is empty")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("nspd: create cache directory: %w", err)
	}
	return &fileStorage{dir: dir, ttl: ttl}, nil
}

type fileStorage struct {
	dir string
	ttl time.Duration
}

type fileEntry struct {
	Expires int64  `json:"expires"` // unix nanoseconds; 0 means no expiry
	Data    []byte `json:"data"`
}

func (s *fileStorage) path(key string) string {
	sum := sha256.Sum256([]byte(key))
	return filepath.Join(s.dir, hex.EncodeToString(sum[:])+".json")
}

func (s *fileStorage) Get(_ context.Context, key string) ([]byte, bool, error) {
	path := s.path(key)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var entry fileEntry
	if err := json.Unmarshal(raw, &entry); err != nil {
		_ = os.Remove(path)
		return nil, false, err
	}
	if entry.Expires > 0 && time.Now().UnixNano() > entry.Expires {
		_ = os.Remove(path)
		return nil, false, nil
	}
	return entry.Data, true, nil
}

func (s *fileStorage) Set(_ context.Context, key string, value []byte) error {
	entry := fileEntry{Data: value}
	if s.ttl > 0 {
		entry.Expires = time.Now().Add(s.ttl).UnixNano()
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(s.dir, "*.tmp")
	if err != nil {
		return err
	}
	_, writeErr := tmp.Write(raw)
	closeErr := tmp.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(tmp.Name())
		if writeErr != nil {
			return writeErr
		}
		return closeErr
	}
	return os.Rename(tmp.Name(), s.path(key))
}

func (s *fileStorage) Delete(_ context.Context, key string) error {
	err := os.Remove(s.path(key))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// cachedTransport caches HTTP responses keyed by method, URL and body.
type cachedTransport struct {
	base    http.RoundTripper
	storage Storage
}

var cacheableStatus = map[int]bool{
	http.StatusOK:                true,
	http.StatusNoContent:         true,
	http.StatusNotFound:          true,
	http.StatusMovedPermanently:  true,
	http.StatusPermanentRedirect: true,
}

type cachedResponse struct {
	Status int         `json:"status"`
	Header http.Header `json:"header"`
	Body   []byte      `json:"body"`
}

func (t *cachedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	key, err := cacheKey(req)
	if err != nil {
		return t.base.RoundTrip(req)
	}
	if raw, ok, err := t.storage.Get(req.Context(), key); err == nil && ok {
		var cached cachedResponse
		if json.Unmarshal(raw, &cached) == nil {
			cached.Header.Set("X-NSPD-Cache", "HIT")
			return &http.Response{
				Status:        fmt.Sprintf("%d %s", cached.Status, http.StatusText(cached.Status)),
				StatusCode:    cached.Status,
				Header:        cached.Header,
				Body:          io.NopCloser(bytes.NewReader(cached.Body)),
				ContentLength: int64(len(cached.Body)),
				Request:       req,
			}, nil
		}
	}

	resp, err := t.base.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	raw, readErr := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	if readErr != nil {
		return resp, readErr
	}
	resp.Header.Set("X-NSPD-Cache", "MISS")
	if cacheableStatus[resp.StatusCode] {
		cached := cachedResponse{Status: resp.StatusCode, Header: resp.Header.Clone(), Body: raw}
		if encoded, err := json.Marshal(cached); err == nil {
			_ = t.storage.Set(req.Context(), key, encoded)
		}
	}
	return resp, nil
}

// cacheKey reads and restores the request body, then hashes method, URL and body.
func cacheKey(req *http.Request) (string, error) {
	var body []byte
	if req.Body != nil {
		raw, err := io.ReadAll(req.Body)
		if err != nil {
			return "", err
		}
		_ = req.Body.Close()
		req.Body = io.NopCloser(bytes.NewReader(raw))
		body = raw
	}
	hash := sha256.New()
	_, _ = hash.Write([]byte(req.Method))
	_, _ = hash.Write([]byte{0})
	_, _ = hash.Write([]byte(req.URL.String()))
	_, _ = hash.Write([]byte{0})
	_, _ = hash.Write(body)
	return "nspd-" + hex.EncodeToString(hash.Sum(nil)), nil
}
