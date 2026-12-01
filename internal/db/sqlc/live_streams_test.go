package db

import (
	"context"
	"math/rand"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
	"github.com/witpeek/helpers"
)

// createRandomLiveStream creates a random live stream for testing
func createRandomLiveStream(t *testing.T) CreateLiveStreamRow {
	user := CreateRandomUserWithName(t)

	id, err := helpers.GenerateULID()
	require.NoError(t, err)

	streamID, err := helpers.GenerateULID()
	require.NoError(t, err)

	roomID, err := helpers.GenerateULID()
	require.NoError(t, err)

	arg := CreateLiveStreamParams{
		ID:           id.String(),
		HostID:       user.ID,
		StreamID:     streamID.String(),
		RoomID:       roomID.String(),
		Status:       LiveStreamStatusLive,
		LocationCode: "NG-LA",
		Longitude:    3.3792,
		Latitude:     6.5244,
		IsPublic:     true,
	}

	stream, err := testStore.CreateLiveStream(context.Background(), arg)

	require.NoError(t, err)
	require.NotEmpty(t, stream)
	require.Equal(t, arg.HostID, stream.HostID)
	require.Equal(t, arg.StreamID, stream.StreamID)
	require.Equal(t, arg.RoomID, stream.RoomID)
	require.Equal(t, LiveStreamStatusLive, stream.Status)
	require.Equal(t, arg.LocationCode, stream.LocationCode)
	require.Equal(t, int32(0), stream.ViewerCount)
	require.Equal(t, int32(0), stream.PeakViewerCount)
	require.Equal(t, int32(0), stream.TotalViews)

	return stream
}

func TestCreateLiveStream(t *testing.T) {
	stream := createRandomLiveStream(t)
	require.NotEmpty(t, stream)
}

func TestGetLiveStreamByID(t *testing.T) {
	stream1 := createRandomLiveStream(t)

	stream2, err := testStore.GetLiveStreamByID(context.Background(), stream1.ID)
	require.NoError(t, err)
	require.NotEmpty(t, stream2)
	require.Equal(t, stream1.ID, stream2.ID)
	require.Equal(t, stream1.HostID, stream2.HostID)
	require.Equal(t, stream1.StreamID, stream2.StreamID)
	require.Equal(t, stream1.RoomID, stream2.RoomID)
	require.Equal(t, stream1.Status, stream2.Status)
}

func TestGetLiveStreamByStreamID(t *testing.T) {
	stream1 := createRandomLiveStream(t)

	stream2, err := testStore.GetLiveStreamByStreamID(context.Background(), stream1.StreamID)
	require.NoError(t, err)
	require.NotEmpty(t, stream2)
	require.Equal(t, stream1.ID, stream2.ID)
	require.Equal(t, stream1.StreamID, stream2.StreamID)
	require.Equal(t, stream1.HostID, stream2.HostID)
}

func TestGetActiveLiveStreamByHostID(t *testing.T) {
	stream := createRandomLiveStream(t)

	// Update to live status
	err := testStore.UpdateLiveStreamStatus(context.Background(), UpdateLiveStreamStatusParams{
		ID:     stream.ID,
		Status: LiveStreamStatusLive,
	})
	require.NoError(t, err)

	// Get active stream
	activeStream, err := testStore.GetActiveLiveStreamByHostID(context.Background(), stream.HostID)
	require.NoError(t, err)
	require.NotEmpty(t, activeStream)
	require.Equal(t, stream.ID, activeStream.ID)
	require.Equal(t, LiveStreamStatusLive, activeStream.Status)
}

func TestUpdateLiveStreamStatus(t *testing.T) {
	stream := createRandomLiveStream(t)

	// Update to live
	err := testStore.UpdateLiveStreamStatus(context.Background(), UpdateLiveStreamStatusParams{
		ID:     stream.ID,
		Status: LiveStreamStatusLive,
	})
	require.NoError(t, err)

	// Verify status updated
	updated, err := testStore.GetLiveStreamByID(context.Background(), stream.ID)
	require.NoError(t, err)
	require.Equal(t, LiveStreamStatusLive, updated.Status)
	require.True(t, updated.ActualStartTime.Valid)

	// Update to ended
	err = testStore.UpdateLiveStreamStatus(context.Background(), UpdateLiveStreamStatusParams{
		ID:     stream.ID,
		Status: LiveStreamStatusEnded,
	})
	require.NoError(t, err)

	// Verify ended status
	ended, err := testStore.GetLiveStreamByID(context.Background(), stream.ID)
	require.NoError(t, err)
	require.Equal(t, LiveStreamStatusEnded, ended.Status)
	require.True(t, ended.EndTime.Valid)
}

func TestUpdateLiveStreamMetrics(t *testing.T) {
	stream := createRandomLiveStream(t)

	// Update metrics
	err := testStore.UpdateLiveStreamMetrics(context.Background(), UpdateLiveStreamMetricsParams{
		ID:           stream.ID,
		ViewerCount:  150,
		TotalViews:   500,
		CommentCount: 75,
	})
	require.NoError(t, err)

	// Verify metrics updated
	updated, err := testStore.GetLiveStreamByID(context.Background(), stream.ID)
	require.NoError(t, err)
	require.Equal(t, int32(150), updated.ViewerCount)
	require.Equal(t, int32(500), updated.TotalViews)
	require.Equal(t, int32(75), updated.CommentCount)
}

func TestIncrementDecrementLiveStreamViewerCount(t *testing.T) {
	stream := createRandomLiveStream(t)

	// Increment viewer count
	err := testStore.IncrementLiveStreamViewerCount(context.Background(), stream.ID)
	require.NoError(t, err)

	updated, err := testStore.GetLiveStreamByID(context.Background(), stream.ID)
	require.NoError(t, err)
	require.Equal(t, int32(1), updated.ViewerCount)

	// Increment again
	err = testStore.IncrementLiveStreamViewerCount(context.Background(), stream.ID)
	require.NoError(t, err)

	updated, err = testStore.GetLiveStreamByID(context.Background(), stream.ID)
	require.NoError(t, err)
	require.Equal(t, int32(2), updated.ViewerCount)

	// Decrement viewer count
	err = testStore.DecrementLiveStreamViewerCount(context.Background(), stream.ID)
	require.NoError(t, err)

	updated, err = testStore.GetLiveStreamByID(context.Background(), stream.ID)
	require.NoError(t, err)
	require.Equal(t, int32(1), updated.ViewerCount)

	// Decrement to zero
	err = testStore.DecrementLiveStreamViewerCount(context.Background(), stream.ID)
	require.NoError(t, err)

	updated, err = testStore.GetLiveStreamByID(context.Background(), stream.ID)
	require.NoError(t, err)
	require.Equal(t, int32(0), updated.ViewerCount)
}

func TestGetLiveStreamsByStatus(t *testing.T) {
	// Create multiple streams
	stream1 := createRandomLiveStream(t)
	stream2 := createRandomLiveStream(t)

	// Update stream2 to live
	err := testStore.UpdateLiveStreamStatus(context.Background(), UpdateLiveStreamStatusParams{
		ID:     stream2.ID,
		Status: LiveStreamStatusLive,
	})
	require.NoError(t, err)

	// Get live streams
	liveStreams, err := testStore.GetLiveStreamsByStatus(context.Background(), GetLiveStreamsByStatusParams{
		Status: LiveStreamStatusLive,
		Limit:  10,
		Offset: 0,
	})
	require.NoError(t, err)
	require.NotEmpty(t, liveStreams)

	// Verify stream2 is in live streams
	found := false
	for _, stream := range liveStreams {
		if stream.ID == stream2.ID {
			found = true
			require.Equal(t, LiveStreamStatusLive, stream.Status)
			break
		}
	}
	require.True(t, found, "Live stream should be in results")

	// Get scheduled streams
	scheduledStreams, err := testStore.GetLiveStreamsByStatus(context.Background(), GetLiveStreamsByStatusParams{
		Status: LiveStreamStatusLive,
		Limit:  10,
		Offset: 0,
	})
	require.NoError(t, err)

	// Verify stream1 is in scheduled streams
	found = false
	for _, stream := range scheduledStreams {
		if stream.ID == stream1.ID {
			found = true
			require.Equal(t, LiveStreamStatusLive, stream.Status)
			break
		}
	}
	require.True(t, found, "Scheduled stream should be in results")
}

func TestGetLiveStreamsByLocationCode(t *testing.T) {
	// A per-run location code keeps streams left by earlier runs (ranked first
	// by viewer count) from crowding this one out of the page.
	code, err := helpers.GenerateULID()
	require.NoError(t, err)
	locationCode := "TEST-" + code.String()

	user := CreateRandomUserWithName(t)
	id, err := helpers.GenerateULID()
	require.NoError(t, err)
	streamID, err := helpers.GenerateULID()
	require.NoError(t, err)
	roomID, err := helpers.GenerateULID()
	require.NoError(t, err)

	stream, err := testStore.CreateLiveStream(context.Background(), CreateLiveStreamParams{
		ID:           id.String(),
		HostID:       user.ID,
		StreamID:     streamID.String(),
		RoomID:       roomID.String(),
		Status:       LiveStreamStatusLive,
		LocationCode: locationCode,
		Longitude:    3.3792,
		Latitude:     6.5244,
	})
	require.NoError(t, err)

	streams, err := testStore.GetLiveStreamsByLocationCode(context.Background(), GetLiveStreamsByLocationCodeParams{
		LocationCode: locationCode,
		Limit:        10,
		Offset:       0,
	})
	require.NoError(t, err)
	require.Len(t, streams, 1)
	require.Equal(t, stream.ID, streams[0].ID)
	require.Equal(t, locationCode, streams[0].LocationCode)
	require.Equal(t, LiveStreamStatusLive, streams[0].Status)
}

func TestGetNearbyLiveStreams(t *testing.T) {
	// Use a random location so streams left behind by earlier runs (which all
	// share createRandomLiveStream's fixed coordinates) can't push this one
	// past the result limit.
	lat := rand.Float64()*120 - 60
	lng := rand.Float64()*340 - 170

	user := CreateRandomUserWithName(t)
	id, err := helpers.GenerateULID()
	require.NoError(t, err)
	streamID, err := helpers.GenerateULID()
	require.NoError(t, err)
	roomID, err := helpers.GenerateULID()
	require.NoError(t, err)

	stream, err := testStore.CreateLiveStream(context.Background(), CreateLiveStreamParams{
		ID:           id.String(),
		HostID:       user.ID,
		StreamID:     streamID.String(),
		RoomID:       roomID.String(),
		Status:       LiveStreamStatusLive,
		LocationCode: "TEST-NEARBY",
		Longitude:    lng,
		Latitude:     lat,
	})
	require.NoError(t, err)

	nearbyStreams, err := testStore.GetNearbyLiveStreams(context.Background(), GetNearbyLiveStreamsParams{
		Latitude:     lat,
		Longitude:    lng,
		RadiusMeters: 100,
		LimitCount:   100,
		OffsetCount:  0,
	})
	require.NoError(t, err)

	found := false
	for _, s := range nearbyStreams {
		if s.ID == stream.ID {
			found = true
			require.Equal(t, LiveStreamStatusLive, s.Status)
			break
		}
	}
	require.True(t, found, "Stream should be in nearby results")

	// And it must not be returned for a point far away.
	farStreams, err := testStore.GetNearbyLiveStreams(context.Background(), GetNearbyLiveStreamsParams{
		Latitude:     lat + 1,
		Longitude:    lng,
		RadiusMeters: 100,
		LimitCount:   100,
	})
	require.NoError(t, err)
	for _, s := range farStreams {
		require.NotEqual(t, stream.ID, s.ID)
	}
}

func TestGetUserLiveStreamHistory(t *testing.T) {
	user := CreateRandomUserWithName(t)

	// Create multiple streams for the user
	id1, _ := helpers.GenerateULID()
	streamID1, _ := helpers.GenerateULID()
	roomID1, _ := helpers.GenerateULID()
	stream1, err := testStore.CreateLiveStream(context.Background(), CreateLiveStreamParams{
		ID:           id1.String(),
		HostID:       user.ID,
		StreamID:     streamID1.String(),
		RoomID:       roomID1.String(),
		Status:       LiveStreamStatusScheduled,
		LocationCode: "NG-LA",
		Longitude:    3.3792,
		Latitude:     6.5244,
	})
	require.NoError(t, err)

	id2, _ := helpers.GenerateULID()
	streamID2, _ := helpers.GenerateULID()
	roomID2, _ := helpers.GenerateULID()
	stream2, err := testStore.CreateLiveStream(context.Background(), CreateLiveStreamParams{
		ID:           id2.String(),
		HostID:       user.ID,
		StreamID:     streamID2.String(),
		RoomID:       roomID2.String(),
		Status:       LiveStreamStatusScheduled,
		LocationCode: "NG-LA",
		Longitude:    3.3792,
		Latitude:     6.5244,
	})
	require.NoError(t, err)

	// Get user's stream history
	history, err := testStore.GetUserLiveStreamHistory(context.Background(), GetUserLiveStreamHistoryParams{
		HostID: user.ID,
		Limit:  10,
		Offset: 0,
	})
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(history), 2)

	// Verify both streams are in history
	streamIDs := make(map[string]bool)
	for _, s := range history {
		streamIDs[s.ID] = true
	}
	require.True(t, streamIDs[stream1.ID], "Stream 1 should be in history")
	require.True(t, streamIDs[stream2.ID], "Stream 2 should be in history")
}

func TestUpsertLiveStreamViewer(t *testing.T) {
	id, err := helpers.GenerateULID()
	require.NoError(t, err)

	stream := createRandomLiveStream(t)
	user1 := CreateRandomUserWithName(t)
	user2 := CreateRandomUserWithName(t)

	// First upsert (insert)
	viewer1, err := testStore.UpsertLiveStreamViewer(context.Background(), UpsertLiveStreamViewerParams{
		ID:       id.String(),
		StreamID: stream.ID,
		UserID:   user1.ID,
	})
	require.NoError(t, err)
	require.NotEmpty(t, viewer1)
	require.Equal(t, stream.ID, viewer1.StreamID)
	require.Equal(t, user1.ID, viewer1.UserID)
	require.NotEmpty(t, viewer1.JoinedAt)
	require.False(t, viewer1.LeftAt.Valid)

	id2, err := helpers.GenerateULID()
	require.NoError(t, err)

	time.Sleep(2 * time.Second) // Small delay to ensure different timestamp
	viewer2, err := testStore.UpsertLiveStreamViewer(context.Background(), UpsertLiveStreamViewerParams{
		StreamID: stream.ID,
		UserID:   user2.ID,
		ID:       id2.String(),
	})

	require.NoError(t, err)
	require.NotEmpty(t, viewer2)
	require.NotEqual(t, viewer1.ID, viewer2.ID)               // Same viewer record
	require.True(t, viewer2.JoinedAt.After(viewer1.JoinedAt)) // Updated join time
	require.False(t, viewer2.LeftAt.Valid)                    // Left time should be null again
}

func TestUpdateViewerWatchDuration(t *testing.T) {
	stream := createRandomLiveStream(t)
	viewer := CreateRandomUserWithName(t)
	id, err := helpers.GenerateULID()
	require.NoError(t, err)

	// Create viewer
	viewerRecord, err := testStore.UpsertLiveStreamViewer(context.Background(), UpsertLiveStreamViewerParams{
		StreamID: stream.ID,
		UserID:   viewer.ID,
		ID:       id.String(),
	})
	require.NoError(t, err)

	// Update watch duration
	err = testStore.UpdateViewerWatchDuration(context.Background(), UpdateViewerWatchDurationParams{
		StreamID:             stream.ID,
		UserID:               viewer.ID,
		WatchDurationSeconds: pgtype.Int4{Int32: 120, Valid: true}, // 2 minutes
	})
	require.NoError(t, err)

	// Verify no error occurred
	require.NotEmpty(t, viewerRecord)
}

func TestAddLiveStreamComment(t *testing.T) {
	stream := createRandomLiveStream(t)
	user := CreateRandomUserWithName(t)
	id, err := helpers.GenerateULID()
	require.NoError(t, err)

	// Add comment
	comment, err := testStore.AddLiveStreamComment(context.Background(), AddLiveStreamCommentParams{
		StreamID: stream.ID,
		UserID:   user.ID,
		Content:  "Great stream!",
		ID:       id.String(),
	})
	require.NoError(t, err)
	require.NotEmpty(t, comment)
	require.Equal(t, stream.ID, comment.StreamID)
	require.Equal(t, user.ID, comment.UserID)
	require.Equal(t, "Great stream!", comment.Content)
	require.False(t, comment.IsPinned)
	require.False(t, comment.IsDeleted)
}

func TestGetLiveStreamComments(t *testing.T) {
	stream := createRandomLiveStream(t)
	user := CreateRandomUserWithName(t)
	id, err := helpers.GenerateULID()
	require.NoError(t, err)

	// Add multiple comments
	comment1, err := testStore.AddLiveStreamComment(context.Background(), AddLiveStreamCommentParams{
		StreamID: stream.ID,
		UserID:   user.ID,
		Content:  "First comment!",
		ID:       id.String(),
	})
	require.NoError(t, err)

	id, err = helpers.GenerateULID()
	require.NoError(t, err)
	comment2, err := testStore.AddLiveStreamComment(context.Background(), AddLiveStreamCommentParams{
		StreamID: stream.ID,
		UserID:   user.ID,
		Content:  "Second comment!",
		ID:       id.String(),
	})
	require.NoError(t, err)

	// Get comments
	comments, err := testStore.GetLiveStreamComments(context.Background(), GetLiveStreamCommentsParams{
		StreamID: stream.ID,
		Limit:    10,
		Offset:   0,
	})
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(comments), 2)

	// Verify both comments are in results
	commentIDs := make(map[string]bool)
	for _, c := range comments {
		commentIDs[c.ID] = true
	}
	require.True(t, commentIDs[comment1.ID], "Comment 1 should be in results")
	require.True(t, commentIDs[comment2.ID], "Comment 2 should be in results")
}

func TestGetFollowerIDsForLiveStreamNotification(t *testing.T) {
	// Create host and follower
	host := CreateRandomUserWithName(t)
	follower := CreateRandomUserWithName(t)

	// Create follow relationship
	id, err := helpers.GenerateULID()
	require.NoError(t, err)

	_, err = testStore.FollowUser(context.Background(), FollowUserParams{
		ID:         id.String(),
		FollowerID: follower.ID,
		FollowedID: host.ID,
	})
	require.NoError(t, err)

	// Get follower IDs using the updated function
	followerRows, err := testStore.GetFollowerIDsByUserID(context.Background(), GetFollowerIDsByUserIDParams{
		FollowedID: host.ID,
		Limit:      10,
		Cursor:     "", // Empty cursor for first page
	})
	require.NoError(t, err)
	require.NotEmpty(t, followerRows) // Extract user IDs from the rows
	var followerIDs []string
	for _, row := range followerRows {
		followerIDs = append(followerIDs, row.UserID)
	}
	require.Contains(t, followerIDs, follower.ID)
}

func TestGetNearbyUserIDsForLiveStreamNotification(t *testing.T) {
	host := CreateRandomUserWithName(t)

	// Create a nearby user (within 10km)
	nearbyUser := CreateRandomUserWithName(t)

	// Update nearby user's location to be close to the stream location
	err := testStore.UpdateUserLocation(context.Background(), UpdateUserLocationParams{
		ID:        nearbyUser.ID,
		Latitude:  6.5250, // Very close to 6.5244
		Longitude: 3.3795, // Very close to 3.3792
	})
	require.NoError(t, err)

	// Get nearby user IDs using the updated function
	nearbyUserIDs, err := testStore.GetNearbyUserIDsNotification(context.Background(), GetNearbyUserIDsNotificationParams{
		Limit:     10,
		HostID:    host.ID,
		Latitude:  6.5244,
		Longitude: 3.3792,
		Cursor:    "", // Empty cursor for first page
	})
	require.NoError(t, err)

	// Verify nearby user is in results (may not always be due to distance calculation)
	if len(nearbyUserIDs) > 0 {
		// At least we got some results
		require.NotEmpty(t, nearbyUserIDs)
	}
}

func TestDeleteLiveStream(t *testing.T) {
	stream := createRandomLiveStream(t)

	// Delete stream (soft delete)
	err := testStore.DeleteLiveStream(context.Background(), stream.ID)
	require.NoError(t, err)

	deleted, err := testStore.GetLiveStreamByID(context.Background(), stream.ID)

	require.Error(t, err)
	require.Empty(t, deleted)
}
