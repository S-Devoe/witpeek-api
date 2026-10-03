package db

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

// The like workers only adjust counters when these report a changed row, so a
// duplicate like/unlike job (double tap, queue redelivery) must report 0.
func TestLikePostReportsRowsAffected(t *testing.T) {
	ctx := context.Background()
	post := createNewPost(t)
	user := CreateRandomUserWithName(t)

	rows, err := testStore.LikePost(ctx, LikePostParams{PostID: post.ID, UserID: user.ID})
	require.NoError(t, err)
	require.EqualValues(t, 1, rows)

	rows, err = testStore.LikePost(ctx, LikePostParams{PostID: post.ID, UserID: user.ID})
	require.NoError(t, err)
	require.EqualValues(t, 0, rows, "duplicate like must not report an insert")

	rows, err = testStore.UnlikePost(ctx, UnlikePostParams{PostID: post.ID, UserID: user.ID})
	require.NoError(t, err)
	require.EqualValues(t, 1, rows)

	rows, err = testStore.UnlikePost(ctx, UnlikePostParams{PostID: post.ID, UserID: user.ID})
	require.NoError(t, err)
	require.EqualValues(t, 0, rows, "duplicate unlike must not report a delete")
}
