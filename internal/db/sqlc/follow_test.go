package db

import (
	"context"
	"sort"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
	"github.com/witpeek/helpers"
)

func TestFollowUser(t *testing.T) {
	id, err := helpers.GenerateULID()
	require.NoError(t, err)

	user := CreateRandomUserWithName(t)
	followUser := CreateRandomUserWithName(t)

	arg := FollowUserParams{
		FollowerID: user.ID,
		FollowedID: followUser.ID,
		ID:         id.String(),
	}

	_, err = testStore.FollowUser(context.Background(), arg)
	require.NoError(t, err)

}

func TestGetFollowerCountByUserID(t *testing.T) {
	id, err := helpers.GenerateULID()
	require.NoError(t, err)

	user := CreateRandomUserWithName(t)
	followedUser := CreateRandomUserWithName(t)

	arg := FollowUserParams{
		FollowerID: user.ID,
		FollowedID: followedUser.ID,
		ID:         id.String(),
	}

	_, err = testStore.FollowUser(context.Background(), arg)
	require.NoError(t, err)

	count, err := testStore.GetFollowerCountByUserID(context.Background(), followedUser.ID)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
}

func TestGetFollowerIDsByUserID(t *testing.T) {
	followedUser := CreateRandomUserWithName(t)

	expectedFollowerIDs := createFollowers(
		t,
		testStore,
		followedUser.ID,
		10,
	)

	arg := GetFollowerIDsByUserIDParams{
		Limit:      10,
		FollowedID: followedUser.ID,
	}

	rows, err := testStore.GetFollowerIDsByUserID(context.Background(), arg)
	require.NoError(t, err)

	require.Len(t, rows, 10)

	userIDs := make([]string, len(rows))
	for i, row := range rows {
		userIDs[i] = row.UserID
	}

	require.ElementsMatch(t, expectedFollowerIDs, userIDs)
}

func createFollowers(t *testing.T, store Store, followedUserID string, count int) []string {
	t.Helper()

	followerIDs := make([]string, 0, count)
	indices := make([]struct{}, count) // dummy slice just for range

	for range indices {
		user := CreateRandomUserWithName(t)

		ulid, err := helpers.GenerateULID()
		require.NoError(t, err)

		arg := FollowUserParams{
			ID:         ulid.String(),
			FollowerID: user.ID,
			FollowedID: followedUserID,
		}

		_, err = store.FollowUser(context.Background(), arg)
		require.NoError(t, err)

		followerIDs = append(followerIDs, user.ID)
	}

	return followerIDs
}

func TestGetUserFollowersDetailsByUserID(t *testing.T) {

	followedUser := CreateRandomUserWithName(t)

	type followerInfo struct {
		ID   string
		Name string
	}
	expectedFollowers := make([]followerInfo, 0, 10)

	for i := 0; i < 10; i++ {
		user := CreateRandomUserWithName(t) // user.Name is pgtype.Text

		ulid, err := helpers.GenerateULID()
		require.NoError(t, err)

		arg := FollowUserParams{
			ID:         ulid.String(),
			FollowerID: user.ID,
			FollowedID: followedUser.ID,
		}
		_, err = testStore.FollowUser(context.Background(), arg)
		require.NoError(t, err)

		expectedFollowers = append(expectedFollowers, followerInfo{
			ID:   user.ID,
			Name: pgTextToString(user.Name), // convert here
		})
	}

	arg := GetUserFollowersDetailsByUserIDParams{
		Limit:      10,
		FollowedID: followedUser.ID,
	}

	rows, err := testStore.GetUserFollowersDetailsByUserID(context.Background(), arg)
	require.NoError(t, err)
	require.Len(t, rows, 10)

	// Extract UserIDs and Names from returned rows
	userIDs := make([]string, len(rows))
	userNames := make([]string, len(rows))
	for i, row := range rows {
		userIDs[i] = row.UserID
		userNames[i] = pgTextToString(row.Name) // convert here too
	}

	expectedIDs := make([]string, len(expectedFollowers))
	expectedNames := make([]string, len(expectedFollowers))
	for i, f := range expectedFollowers {
		expectedIDs[i] = f.ID
		expectedNames[i] = f.Name
	}

	require.ElementsMatch(t, expectedIDs, userIDs)
	require.ElementsMatch(t, expectedNames, userNames)
}

func pgTextToString(t pgtype.Text) string {
	if t.Valid {
		return t.String
	}
	return ""
}

func TestGetUserFollowingDetailsByUserID(t *testing.T) {
	followerUser := CreateRandomUserWithName(t)
	type followingInfo struct {
		ID   string
		Name string
	}
	expectedFollowing := make([]followingInfo, 0, 10)

	for i := 0; i < 10; i++ {
		user := CreateRandomUserWithName(t)

		ulid, err := helpers.GenerateULID()
		require.NoError(t, err)

		arg := FollowUserParams{
			ID:         ulid.String(),
			FollowerID: followerUser.ID,
			FollowedID: user.ID,
		}
		_, err = testStore.FollowUser(context.Background(), arg)
		require.NoError(t, err)

		expectedFollowing = append(expectedFollowing, followingInfo{
			ID:   user.ID,
			Name: pgTextToString(user.Name),
		})
	}

	arg := GetUserFollowingDetailsByUserIDParams{
		Limit:      10,
		FollowerID: followerUser.ID,
	}

	rows, err := testStore.GetUserFollowingDetailsByUserID(context.Background(), arg)
	require.NoError(t, err)
	require.Len(t, rows, 10)

	userIDs := make([]string, len(rows))
	userNames := make([]string, len(rows))
	for i, row := range rows {
		userIDs[i] = row.UserID
		userNames[i] = pgTextToString(row.Name)
	}

	expectedIDs := make([]string, len(expectedFollowing))
	expectedNames := make([]string, len(expectedFollowing))
	for i, f := range expectedFollowing {
		expectedIDs[i] = f.ID
		expectedNames[i] = f.Name
	}

	require.ElementsMatch(t, expectedIDs, userIDs)
	require.ElementsMatch(t, expectedNames, userNames)
}

func TestGetUserFollowersDetailsByUserIDWithCursorPagination(t *testing.T) {
	// Create the followed user
	followedUser := CreateRandomUserWithName(t)

	// Create 15 followers
	type followerInfo struct {
		ID     string
		Name   string
		Cursor string
	}
	var allFollowers []followerInfo

	for i := 0; i < 15; i++ {
		user := CreateRandomUserWithName(t) // user.Name is pgtype.Text

		ulid, err := helpers.GenerateULID()
		require.NoError(t, err)

		arg := FollowUserParams{
			ID:         ulid.String(),
			FollowerID: user.ID,
			FollowedID: followedUser.ID,
		}
		_, err = testStore.FollowUser(context.Background(), arg)
		require.NoError(t, err)

		allFollowers = append(allFollowers, followerInfo{
			ID:     user.ID,
			Name:   pgTextToString(user.Name),
			Cursor: ulid.String(),
		})
	}

	// Sort allFollowers by Cursor descending because query orders by f.id DESC
	sort.Slice(allFollowers, func(i, j int) bool {
		return allFollowers[i].Cursor > allFollowers[j].Cursor
	})

	// --- Page 1 ---
	limit := 10
	argPage1 := GetUserFollowersDetailsByUserIDParams{
		Limit:      int32(limit),
		FollowedID: followedUser.ID,
		Cursor:     "", // no cursor for first page
	}

	rowsPage1, err := testStore.GetUserFollowersDetailsByUserID(context.Background(), argPage1)
	require.NoError(t, err)
	require.Len(t, rowsPage1, limit)

	// Extract last cursor from first page
	lastCursor := rowsPage1[len(rowsPage1)-1].Cursor // pgtype.Text to string

	// --- Page 2 ---
	argPage2 := GetUserFollowersDetailsByUserIDParams{
		Limit:      int32(limit),
		FollowedID: followedUser.ID,
		Cursor:     lastCursor, // start after last cursor
	}

	rowsPage2, err := testStore.GetUserFollowersDetailsByUserID(context.Background(), argPage2)
	require.NoError(t, err)
	require.Len(t, rowsPage2, len(allFollowers)-limit) // remaining 5

	// --- Verify page 1 and page 2 combined matches all followers ---
	var fetchedIDs []string
	for _, row := range rowsPage1 {
		fetchedIDs = append(fetchedIDs, row.UserID)
	}
	for _, row := range rowsPage2 {
		fetchedIDs = append(fetchedIDs, row.UserID)
	}

	expectedIDs := make([]string, len(allFollowers))
	for i, f := range allFollowers {
		expectedIDs[i] = f.ID
	}

	require.ElementsMatch(t, expectedIDs, fetchedIDs)
}
