package workers

import (
	"context"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	mockdb "github.com/witpeek/internal/db/mock"
	"github.com/witpeek/internal/deps"

	jsonlog "github.com/witpeek/helpers/logger"
	"go.uber.org/mock/gomock"
)

func newTestDeps(ctrl *gomock.Controller) (*deps.Dependencies, *mockdb.MockStore) {
	mockStore := mockdb.NewMockStore(ctrl)
	logger := jsonlog.New(io.Discard, jsonlog.LevelOff)
	return &deps.Dependencies{
		Store:  mockStore,
		Logger: logger,
	}, mockStore
}

// ---------- PostCountProcessor Tests ----------

func TestPostCountProcessor_JobType(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	d, _ := newTestDeps(ctrl)
	p := NewPostCountProcessor(d)
	assert.Equal(t, JobTypeUserPostCountIncrement, p.JobType())
}

func TestPostCountProcessor_Increment(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	d, mockStore := newTestDeps(ctrl)
	p := NewPostCountProcessor(d)

	userID := "01ARZ3NDEKTSV4RRFFQ69G5FAV"

	mockStore.EXPECT().
		RecalculateUserPostCount(gomock.Any(), userID).
		Times(1).
		Return(nil)

	job := &Job{
		Type: JobTypeUserPostCountIncrement,
		Payload: map[string]interface{}{
			"user_id": userID,
			"action":  string(JobTypeUserPostCountIncrement),
		},
	}

	err := p.Process(context.Background(), job)
	require.NoError(t, err)
}

func TestPostCountProcessor_Decrement(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	d, mockStore := newTestDeps(ctrl)
	p := NewPostCountProcessor(d)

	userID := "01ARZ3NDEKTSV4RRFFQ69G5FAV"

	mockStore.EXPECT().
		RecalculateUserPostCount(gomock.Any(), userID).
		Times(1).
		Return(nil)

	job := &Job{
		Type: JobTypeUserPostCountIncrement,
		Payload: map[string]interface{}{
			"user_id": userID,
			"action":  string(JobTypeUserPostCountDecrement),
		},
	}

	err := p.Process(context.Background(), job)
	require.NoError(t, err)
}

func TestPostCountProcessor_InvalidPayload_MissingUserID(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	d, _ := newTestDeps(ctrl)
	p := NewPostCountProcessor(d)

	job := &Job{
		Type: JobTypeUserPostCountIncrement,
		Payload: map[string]interface{}{
			"action": string(JobTypeUserPostCountIncrement),
		},
	}

	err := p.Process(context.Background(), job)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid user_id")
}

func TestPostCountProcessor_InvalidPayload_MissingAction(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	d, _ := newTestDeps(ctrl)
	p := NewPostCountProcessor(d)

	job := &Job{
		Type: JobTypeUserPostCountIncrement,
		Payload: map[string]interface{}{
			"user_id": "01ARZ3NDEKTSV4RRFFQ69G5FAV",
		},
	}

	err := p.Process(context.Background(), job)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "invalid action")
}

func TestPostCountProcessor_UnknownAction(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	d, _ := newTestDeps(ctrl)
	p := NewPostCountProcessor(d)

	job := &Job{
		Type: JobTypeUserPostCountIncrement,
		Payload: map[string]interface{}{
			"user_id": "01ARZ3NDEKTSV4RRFFQ69G5FAV",
			"action":  "unknown_action",
		},
	}

	err := p.Process(context.Background(), job)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown post count action")
}

// ---------- LikesCountRecalculationProcessor Tests ----------

func TestLikesCountRecalculationProcessor_JobType(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	d, _ := newTestDeps(ctrl)
	p := NewLikesCountRecalculationProcessor(d)
	assert.Equal(t, JobTypeLikesCountRecalculation, p.JobType())
}

func TestLikesCountRecalculationProcessor_Info(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	d, _ := newTestDeps(ctrl)
	p := NewLikesCountRecalculationProcessor(d)
	info := p.Info()
	assert.Equal(t, CategoryUsers, info.Category)
	assert.Equal(t, 3, info.MaxRetries)
}

func TestLikesCountRecalculationProcessor_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	d, mockStore := newTestDeps(ctrl)
	p := NewLikesCountRecalculationProcessor(d)

	mockStore.EXPECT().
		RecalculateAllUsersLikesCounts(gomock.Any()).
		Times(1).
		Return(nil)

	job := &Job{
		Type:    JobTypeLikesCountRecalculation,
		Payload: map[string]interface{}{},
	}

	err := p.Process(context.Background(), job)
	require.NoError(t, err)
}

func TestLikesCountRecalculationProcessor_DBError(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	d, mockStore := newTestDeps(ctrl)
	p := NewLikesCountRecalculationProcessor(d)

	mockStore.EXPECT().
		RecalculateAllUsersLikesCounts(gomock.Any()).
		Times(1).
		Return(assert.AnError)

	job := &Job{
		Type:    JobTypeLikesCountRecalculation,
		Payload: map[string]interface{}{},
	}

	err := p.Process(context.Background(), job)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "failed to recalculate all users likes counts")
}
