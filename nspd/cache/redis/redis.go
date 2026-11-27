// Package redis provides a Redis-backed cache storage for the nspd client.
package redis

import (
	"context"
	"time"

	"github.com/lensgolda/gonspd/nspd"
	"github.com/redis/go-redis/v9"
)

// Storage implements nspd.Storage on top of Redis.
type Storage struct {
	client *redis.Client
	ttl    time.Duration
}

var _ nspd.Storage = (*Storage)(nil)

// New connects to Redis using rawURL (redis://...) and applies ttl to entries.
func New(rawURL string, ttl time.Duration) (*Storage, error) {
	opts, err := redis.ParseURL(rawURL)
	if err != nil {
		return nil, err
	}
	return &Storage{client: redis.NewClient(opts), ttl: ttl}, nil
}

// MustNew is like New but panics on error.
func MustNew(rawURL string, ttl time.Duration) *Storage {
	storage, err := New(rawURL, ttl)
	if err != nil {
		panic(err)
	}
	return storage
}

// Get returns a cached value if it exists.
func (s *Storage) Get(ctx context.Context, key string) ([]byte, bool, error) {
	value, err := s.client.Get(ctx, key).Bytes()
	if err == redis.Nil {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return value, true, nil
}

// Set stores a value with the configured TTL.
func (s *Storage) Set(ctx context.Context, key string, value []byte) error {
	return s.client.Set(ctx, key, value, s.ttl).Err()
}

// Delete removes a value.
func (s *Storage) Delete(ctx context.Context, key string) error {
	return s.client.Del(ctx, key).Err()
}

// Close closes the Redis client.
func (s *Storage) Close() error { return s.client.Close() }
