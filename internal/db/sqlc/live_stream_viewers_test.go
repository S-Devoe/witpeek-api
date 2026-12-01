package db

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

// Mirrors livestream.registerViewer / unregisterViewer: repeated joins and
// leaves (and the GetStream viewer-left webhook) must each count once.
func TestLiveStreamViewerJoinLeaveIsIdempotent(t *testing.T) {
	ctx := context.Background()
	stream := createRandomLiveStream(t)
	viewer := CreateRandomUserWithName(t)

	viewerCount := func() int32 {
		s, err := testStore.GetLiveStreamByID(ctx, stream.ID)
		require.NoError(t, err)
		return s.ViewerCount
	}

	// First join counts.
	rowID, err := testStore.InsertLiveStreamViewerIfAbsent(ctx, InsertLiveStreamViewerIfAbsentParams{
		ID: newID(t), StreamID: stream.ID, UserID: viewer.ID,
	})
	require.NoError(t, err)
	require.NoError(t, testStore.IncrementLiveStreamViewerCount(ctx, stream.ID))
	require.EqualValues(t, 1, viewerCount())

	// Joining again while watching: no insert, no rejoin -> not counted.
	_, err = testStore.InsertLiveStreamViewerIfAbsent(ctx, InsertLiveStreamViewerIfAbsentParams{
		ID: newID(t), StreamID: stream.ID, UserID: viewer.ID,
	})
	require.ErrorIs(t, err, ErrRecordNotFound)
	_, err = testStore.RejoinLiveStreamViewer(ctx, RejoinLiveStreamViewerParams{StreamID: stream.ID, UserID: viewer.ID})
	require.ErrorIs(t, err, ErrRecordNotFound)

	// Leave via the endpoint (user id), then the webhook (viewer row id):
	// only the first one marks them as left.
	left, err := testStore.MarkLiveStreamViewerLeft(ctx, MarkLiveStreamViewerLeftParams{StreamID: stream.ID, Viewer: viewer.ID})
	require.NoError(t, err)
	require.EqualValues(t, 1, left)
	left, err = testStore.MarkLiveStreamViewerLeft(ctx, MarkLiveStreamViewerLeftParams{StreamID: stream.ID, Viewer: rowID})
	require.NoError(t, err)
	require.EqualValues(t, 0, left)

	// Re-join after leaving is allowed and returns the same row.
	again, err := testStore.RejoinLiveStreamViewer(ctx, RejoinLiveStreamViewerParams{StreamID: stream.ID, UserID: viewer.ID})
	require.NoError(t, err)
	require.Equal(t, rowID, again)
}
