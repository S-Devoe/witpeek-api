package redisx

import (
	"context"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/witpeek/config"
)

const (
	// Stream names for different entities
	StreamNamePosts         = "stream:posts:events"
	StreamNameComments      = "stream:post_comments:events"
	StreamNameUsers         = "stream:users:events"
	StreamNameGeneral       = "stream:general:events"
	StreamNameNotifications = "stream:notifications:events"

	// Consumer group names
	ConsumerGroupPosts         = "posts_consumers"
	ConsumerGroupComments      = "comments_consumers"
	ConsumerGroupUsers         = "users_consumers"
	ConsumerGroupGeneral       = "general_consumers"
	ConsumerGroupNotifications = "notifications_consumers"

	// Consumer names
	ConsumerNamePosts         = "posts_consumer_1"
	ConsumerNameComments      = "comments_consumer_1"
	ConsumerNameUsers         = "users_consumer_1"
	ConsumerNameGeneral       = "general_consumer_1"
	ConsumerNameNotifications = "notifications_consumer_1"
)

type RedisClient struct {
	Client *redis.Client
}

func NewRedisClient(cfg config.Config) (*RedisClient, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddress,
		Password: cfg.RedisPassword,
		Username: cfg.RedisUsername,
		DB:       0,
		// the following options are commented out because redis free version is being used in staging and it is limited
		// PoolSize:     1000,
		// MinIdleConns: 5,
		// ReadTimeout:  2 * time.Second,
		// WriteTimeout: 2 * time.Second,
		DialTimeout:  5 * time.Second,
		ReadTimeout:  3 * time.Second,
		WriteTimeout: 3 * time.Second,
		PoolSize:     10,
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
	// Create all stream groups for different entities
	streamConfigs := map[string]string{
		StreamNamePosts:         ConsumerGroupPosts,
		StreamNameComments:      ConsumerGroupComments,
		StreamNameUsers:         ConsumerGroupUsers,
		StreamNameGeneral:       ConsumerGroupGeneral,
		StreamNameNotifications: ConsumerGroupNotifications,
	}

	for streamName, consumerGroup := range streamConfigs {
		err := r.Client.XGroupCreateMkStream(ctx, streamName, consumerGroup, "$").Err()
		if err != nil && err.Error() != "BUSYGROUP Consumer Group name already exists" {
			return err
		}
	}

	return nil
}

// AddToStream adds an event to the specified Redis Stream.
func (r *RedisClient) AddToStream(ctx context.Context, streamName, eventType, entityID, userID string, data map[string]interface{}) error {
	values := map[string]interface{}{
		"type":      eventType,
		"entity_id": entityID,
		"user_id":   userID,
		"timestamp": time.Now().UnixMilli(),
	}

	// Merge additional data
	for k, v := range data {
		values[k] = v
	}

	return r.Client.XAdd(ctx, &redis.XAddArgs{
		Stream: streamName,
		Values: values,
	}).Err()
}

// ReadStream reads messages for this consumer from the specified stream.
func (r *RedisClient) ReadStream(ctx context.Context, streamName, consumerGroup, consumerName string, count int, block time.Duration) ([]redis.XMessage, error) {
	res, err := r.Client.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group:    consumerGroup,
		Consumer: consumerName,
		Streams:  []string{streamName, ">"},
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
func (r *RedisClient) AckMessage(ctx context.Context, streamName, consumerGroup, messageID string) error {
	return r.Client.XAck(ctx, streamName, consumerGroup, messageID).Err()
}

// Close closes the Redis connection.
func (r *RedisClient) Close() error {
	return r.Client.Close()
}
