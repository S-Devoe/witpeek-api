package workers

import (
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	jsonlog "github.com/witpeek/helpers/logger"
	"github.com/witpeek/internal/deps"
)

func TestNewLikesCountScheduler(t *testing.T) {
	logger := jsonlog.New(io.Discard, jsonlog.LevelOff)
	d := &deps.Dependencies{
		Logger: logger,
	}

	scheduler := NewLikesCountScheduler(d)
	require.NotNil(t, scheduler)
	assert.NotNil(t, scheduler.stopChan)
	assert.Nil(t, scheduler.rabbitMQClient, "RabbitMQ client should be nil when not provided")
}

func TestLikesCountScheduler_StartStop(t *testing.T) {
	logger := jsonlog.New(io.Discard, jsonlog.LevelOff)
	d := &deps.Dependencies{
		Logger: logger,
	}

	scheduler := NewLikesCountScheduler(d)

	// Start should not panic even without RabbitMQ
	scheduler.Start()
	require.NotNil(t, scheduler.ticker)

	// Stop should not panic
	scheduler.Stop()
}

func TestLikesCountScheduler_ScheduleWithoutRabbitMQ(t *testing.T) {
	logger := jsonlog.New(io.Discard, jsonlog.LevelOff)
	d := &deps.Dependencies{
		Logger: logger,
	}

	scheduler := NewLikesCountScheduler(d)

	// scheduleRecalculation should not panic when RabbitMQ is nil
	// It should log an error and return gracefully
	scheduler.scheduleRecalculation()
}
