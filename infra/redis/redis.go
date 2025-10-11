package redisx

import (
	"context"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/witpeek/config"
)

const (
	StreamNamePosts   = "stream:posts:metrics"
	ConsumerGroupName = "metrics_consumers"
	ConsumerName      = "metrics_consumer_1"
)

type RedisClient struct {
	Client *redis.Client
}

func NewRedisClient(cfg config.Config) (*RedisClient, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client := redis.NewClient(&redis.Options{
		Addr:         cfg.RedisAddress,
		Password:     cfg.RedisPassword,
		Username:     cfg.RedisUsername,
		DB:           0,
		PoolSize:     1000,
		MinIdleConns: 50,
		ReadTimeout:  2 * time.Second,
		WriteTimeout: 2 * time.Second,
	})

	if err := client.Ping(context.Background()).Err(); err != nil {
		return nil, err
	}

	rc := &RedisClient{Client: client}

	if err := rc.ensureStreamGroup(ctx); err != nil {
		return nil, err
	}

	log.Println("✅ Redis connected and stream group initialized")
	return rc, nil
}

// ensureStreamGroup checks if stream and consumer group exist; if not, creates them.
func (r *RedisClient) ensureStreamGroup(ctx context.Context) error {
	// Try creating the stream group if it doesn't exist
	err := r.Client.XGroupCreateMkStream(ctx, StreamNamePosts, ConsumerGroupName, "$").Err()
	if err != nil && err.Error() != "BUSYGROUP Consumer Group name already exists" {
		return err
	}

	return nil
}

// AddToStream adds a metric event (like/ view delta) to Redis Stream.
func (r *RedisClient) AddToStream(ctx context.Context, metricType, postID, userID string, delta int) error {
	values := map[string]interface{}{
		"metric_type": metricType,
		"post_id":     postID,
		"user_id":     userID,
		"delta":       delta,
		"timestamp":   time.Now().UnixMilli(),
	}

	return r.Client.XAdd(ctx, &redis.XAddArgs{
		Stream: StreamNamePosts,
		Values: values,
	}).Err()
}

// ReadStream reads messages for this consumer from the stream.
func (r *RedisClient) ReadStream(ctx context.Context, count int, block time.Duration) ([]redis.XMessage, error) {
	res, err := r.Client.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    ConsumerGroupName,
		Consumer: ConsumerName,
		Streams:  []string{StreamNamePosts, ">"},
		Count:    int64(count),
		Block:    block,
	}).Result()

	if err != nil && err != redis.Nil {
		return nil, err
	}

	if len(res) > 0 && len(res[0].Messages) > 0 {
		return res[0].Messages, nil
	}

	return []redis.XMessage{}, nil
}

// AckMessage acknowledges successful processing of a message.
func (r *RedisClient) AckMessage(ctx context.Context, messageID string) error {
	return r.Client.XAck(ctx, StreamNamePosts, ConsumerGroupName, messageID).Err()
}

// Close closes the Redis connection.
func (r *RedisClient) Close() error {
	return r.Client.Close()
}
