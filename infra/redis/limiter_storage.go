package redisx

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

// LimiterStorage adapts the shared Redis client to fiber.Storage so rate-limit
// counters are shared by every API instance. Keys are namespaced by prefix.
type LimiterStorage struct {
	client *redis.Client
	prefix string
}

func NewLimiterStorage(client *redis.Client, prefix string) *LimiterStorage {
	return &LimiterStorage{client: client, prefix: prefix}
}

func (s *LimiterStorage) GetWithContext(ctx context.Context, key string) ([]byte, error) {
	val, err := s.client.Get(ctx, s.prefix+key).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	return val, err
}

func (s *LimiterStorage) Get(key string) ([]byte, error) {
	return s.GetWithContext(context.Background(), key)
}

func (s *LimiterStorage) SetWithContext(ctx context.Context, key string, val []byte, exp time.Duration) error {
	if key == "" || len(val) == 0 {
		return nil
	}
	return s.client.Set(ctx, s.prefix+key, val, exp).Err()
}

func (s *LimiterStorage) Set(key string, val []byte, exp time.Duration) error {
	return s.SetWithContext(context.Background(), key, val, exp)
}

func (s *LimiterStorage) DeleteWithContext(ctx context.Context, key string) error {
	return s.client.Del(ctx, s.prefix+key).Err()
}

func (s *LimiterStorage) Delete(key string) error {
	return s.DeleteWithContext(context.Background(), key)
}

func (s *LimiterStorage) ResetWithContext(ctx context.Context) error {
	InvalidatePatternKeys(ctx, s.client, s.prefix+"*")
	return nil
}

func (s *LimiterStorage) Reset() error { return s.ResetWithContext(context.Background()) }

// Close is a no-op: the client is shared and closed by the server.
func (s *LimiterStorage) Close() error { return nil }
