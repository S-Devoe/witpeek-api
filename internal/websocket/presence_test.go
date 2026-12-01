package ws

import (
	"context"
	"testing"
	"time"

	"github.com/oklog/ulid/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

// Two hubs sharing Redis stand in for two API instances.
func TestPresenceIsVisibleAcrossNodes(t *testing.T) {
	rc := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := rc.Ping(ctx).Err(); err != nil {
		t.Skip("redis not available")
	}
	defer rc.Close()

	nodeA := NewScalableHub(4, 1, rc, "node-a")
	nodeB := NewScalableHub(4, 1, rc, "node-b")
	defer nodeA.Stop()
	defer nodeB.Stop()

	userID := ulid.Make()
	chatID := ulid.Make().String()
	client := NewClient(userID, nodeA, nil)

	require.False(t, nodeB.IsUserOnline(userID))
	require.True(t, nodeA.RegisterClient(client))
	require.True(t, nodeB.IsUserOnline(userID), "connection on node A is visible from node B")

	require.False(t, nodeB.IsUserActivelyViewingChat(userID, chatID))
	client.setActiveChat(chatID)
	nodeA.publishPresence(client)
	require.True(t, nodeB.IsUserActivelyViewingChat(userID, chatID))
	require.False(t, nodeB.IsUserActivelyViewingChat(userID, ulid.Make().String()))

	nodeA.UnregisterClient(client)
	require.False(t, nodeB.IsUserOnline(userID), "gone once the connection closes")
	require.False(t, nodeB.IsUserActivelyViewingChat(userID, chatID))
}

// Entries from a crashed node (no heartbeat) stop counting after their TTL.
func TestPresenceExpiresWithoutHeartbeat(t *testing.T) {
	rc := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := rc.Ping(ctx).Err(); err != nil {
		t.Skip("redis not available")
	}
	defer rc.Close()

	hub := NewScalableHub(4, 1, rc, "node-x")
	defer hub.Stop()
	userID := ulid.Make()
	// Simulate an entry whose expiry score is already in the past.
	require.NoError(t, rc.ZAdd(context.Background(), presenceConnsKey(userID),
		redis.Z{Score: float64(time.Now().Add(-time.Second).Unix()), Member: "stale"}).Err())
	require.False(t, hub.IsUserOnline(userID))
}
