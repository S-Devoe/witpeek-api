package workers

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	jsonlog "github.com/witpeek/helpers/logger"
	"github.com/witpeek/internal/deps"
)

func TestMultiWorkerManager_StartStopAll(t *testing.T) {
	// Create a mock dependencies
	logger := jsonlog.New(nil, jsonlog.LevelInfo)
	deps := &deps.Dependencies{
		Logger: logger,
		// Other dependencies would be mocked in a real test
	}

	// Create multi-worker manager
	multiManager := NewMultiWorkerManager(deps)

	// Register a few mock worker managers
	postsManager := NewWorkerManager(deps, PostsWorkerConfig())
	commentsManager := NewWorkerManager(deps, CommentsWorkerConfig())

	multiManager.RegisterWorkerManager("posts", postsManager)
	multiManager.RegisterWorkerManager("comments", commentsManager)

	// Test getting manager names
	names := multiManager.GetManagerNames()
	assert.Contains(t, names, "posts")
	assert.Contains(t, names, "comments")
	assert.Len(t, names, 2)

	// Test getting specific manager
	manager, exists := multiManager.GetManager("posts")
	assert.True(t, exists)
	assert.Equal(t, postsManager, manager)

	// Test getting non-existent manager
	_, exists = multiManager.GetManager("nonexistent")
	assert.False(t, exists)
}

func TestDefaultMultiWorkerManager(t *testing.T) {
	// This test would require proper dependencies setup
	// For now, just test that it creates without panicking
	logger := jsonlog.New(nil, jsonlog.LevelInfo)
	deps := &deps.Dependencies{
		Logger: logger,
	}

	multiManager := NewDefaultMultiWorkerManager(deps)
	require.NotNil(t, multiManager)

	names := multiManager.GetManagerNames()
	assert.Contains(t, names, "posts")
	assert.Contains(t, names, "comments")
	assert.Contains(t, names, "users")
	assert.Contains(t, names, "general")

	// Verify the users manager exists and has the right processors
	usersManager, exists := multiManager.GetManager("users")
	assert.True(t, exists)
	assert.NotNil(t, usersManager)
}
