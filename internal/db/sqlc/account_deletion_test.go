package db

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
	"github.com/witpeek/helpers"
)

func newID(t *testing.T) string {
	t.Helper()
	id, err := helpers.GenerateULID()
	require.NoError(t, err)
	return id.String()
}

// createUserWithDetails creates a user with an email and username so the
// re-registration path (partial unique indexes) can be exercised.
func createUserWithDetails(t *testing.T) User {
	t.Helper()
	ctx := context.Background()
	user := CreateRandomUserWithoutName(t)
	suffix := user.ID[len(user.ID)-10:]
	_, err := testStore.UpdateUserProfile(ctx, UpdateUserProfileParams{
		ID:       user.ID,
		Email:    pgtype.Text{String: "del_" + suffix + "@example.com", Valid: true},
		Username: pgtype.Text{String: "del_" + suffix, Valid: true},
	})
	require.NoError(t, err)
	full, err := testStore.GetUserByID(ctx, user.ID)
	require.NoError(t, err)
	return full
}

func createPostFor(t *testing.T, authorID string) string {
	t.Helper()
	post, err := testStore.CreatePost(context.Background(), CreatePostParams{
		ID:           newID(t),
		AuthorID:     authorID,
		Content:      pgtype.Text{String: "hello", Valid: true},
		Longitude:    3.37,
		Latitude:     6.52,
		LocationCode: "NG-LA",
		CountryCode:  "NG",
		StateCode:    "NG-LA",
	})
	require.NoError(t, err)
	return post.ID
}

func createCommentFor(t *testing.T, postID, authorID string) {
	t.Helper()
	ctx := context.Background()
	_, err := testStore.CreateComment(ctx, CreateCommentParams{
		ID: newID(t), PostID: postID, AuthorID: authorID, Content: "nice",
	})
	require.NoError(t, err)
	require.NoError(t, testStore.IncrementPostCommentCount(ctx, postID))
}

func setDeletedAt(t *testing.T, userID string, at time.Time) {
	t.Helper()
	_, err := testStore.(*SQLStore).connPool.Exec(context.Background(),
		`UPDATE users SET deleted_at = $2 WHERE id = $1`, userID, at)
	require.NoError(t, err)
}

func TestSoftDeleteUserTx(t *testing.T) {
	ctx := context.Background()
	user := createUserWithDetails(t)
	friend := createUserWithDetails(t)

	// Relationships in both directions.
	_, err := testStore.FollowUser(ctx, FollowUserParams{ID: newID(t), FollowerID: user.ID, FollowedID: friend.ID})
	require.NoError(t, err)
	_, err = testStore.FollowUser(ctx, FollowUserParams{ID: newID(t), FollowerID: friend.ID, FollowedID: user.ID})
	require.NoError(t, err)
	_, err = testStore.AddTrustedContact(ctx, AddTrustedContactParams{ID: newID(t), UserID: friend.ID, ContactID: user.ID})
	require.NoError(t, err)
	require.NoError(t, testStore.IncrementUserTrustedContactCount(ctx, friend.ID))

	// Content: own post, and a comment on the friend's post.
	ownPost := createPostFor(t, user.ID)
	friendPost := createPostFor(t, friend.ID)
	createCommentFor(t, friendPost, user.ID)
	createCommentFor(t, friendPost, friend.ID)

	result, err := testStore.SoftDeleteUserTx(ctx, user.ID)
	require.NoError(t, err)
	require.Contains(t, result.DeletedPostIDs, ownPost)

	// The account can no longer be looked up by id, email or phone.
	_, err = testStore.GetUserByIdOrEmailorFullPhoneNumber(ctx, GetUserByIdOrEmailorFullPhoneNumberParams{ID: user.ID})
	require.ErrorIs(t, err, ErrRecordNotFound)
	_, err = testStore.GetUserByEmail(ctx, user.Email)
	require.ErrorIs(t, err, ErrRecordNotFound)
	_, err = testStore.GetUserByIdOrEmailorFullPhoneNumber(ctx, GetUserByIdOrEmailorFullPhoneNumberParams{FullPhoneNumber: user.FullPhoneNumber})
	require.ErrorIs(t, err, ErrRecordNotFound)

	// Relationships are gone and the friend's counters are corrected.
	followers, err := testStore.GetFollowerCountByUserID(ctx, friend.ID)
	require.NoError(t, err)
	require.Zero(t, followers)
	friendRow, err := testStore.GetUserByID(ctx, friend.ID)
	require.NoError(t, err)
	require.Zero(t, friendRow.TrustedContactCount)

	// Content is hidden and comment counts exclude the deleted user's comment.
	_, err = testStore.GetPostByID(ctx, GetPostByIDParams{ID: ownPost})
	require.ErrorIs(t, err, ErrRecordNotFound)
	fp, err := testStore.GetPostByID(ctx, GetPostByIDParams{ID: friendPost})
	require.NoError(t, err)
	require.EqualValues(t, 1, fp.CommentsCount)

	// The username is free again.
	taken, err := testStore.UserNameTaken(ctx, user.Username)
	require.NoError(t, err)
	require.False(t, taken)

	// Deleting twice reports not found.
	_, err = testStore.SoftDeleteUserTx(ctx, user.ID)
	require.ErrorIs(t, err, ErrRecordNotFound)

	// The same phone number, email and username can register again.
	again, err := testStore.CreateUserPartial(ctx, CreateUserPartialParams{
		ID:              newID(t),
		PhoneNumber:     user.PhoneNumber,
		CountryDialCode: user.CountryDialCode,
		Country:         user.Country,
		Email:           user.Email,
	})
	require.NoError(t, err)
	_, err = testStore.UpdateUserProfile(ctx, UpdateUserProfileParams{ID: again.ID, Username: user.Username})
	require.NoError(t, err)

	// ...but uniqueness still holds between live accounts.
	_, err = testStore.CreateUserPartial(ctx, CreateUserPartialParams{
		ID:              newID(t),
		PhoneNumber:     user.PhoneNumber,
		CountryDialCode: user.CountryDialCode,
		Country:         user.Country,
	})
	require.Equal(t, UniqueViolation, ErrorCode(err))

	found, err := testStore.GetUserByEmail(ctx, user.Email)
	require.NoError(t, err)
	require.Equal(t, again.ID, found.ID)
}

func TestHardDeleteUserTx(t *testing.T) {
	ctx := context.Background()
	user := createUserWithDetails(t)
	other := createUserWithDetails(t)

	// The user liked and commented on another user's post, and chatted with them.
	otherPost := createPostFor(t, other.ID)
	_, err := testStore.LikePost(ctx, LikePostParams{PostID: otherPost, UserID: user.ID})
	require.NoError(t, err)
	_, err = testStore.LikePost(ctx, LikePostParams{PostID: otherPost, UserID: other.ID})
	require.NoError(t, err)
	require.NoError(t, testStore.IncrementPostLikeCount(ctx, otherPost))
	require.NoError(t, testStore.IncrementPostLikeCount(ctx, otherPost))
	createCommentFor(t, otherPost, user.ID)

	chat, err := testStore.CreateChat(ctx, CreateChatParams{
		ID: newID(t), Type: "group", Name: pgtype.Text{String: "g", Valid: true},
		CreatedBy: pgtype.Text{String: user.ID, Valid: true},
	})
	require.NoError(t, err)
	for _, id := range []string{user.ID, other.ID} {
		_, err = testStore.AddChatParticipant(ctx, AddChatParticipantParams{ChatID: chat.ID, UserID: id, Role: "member"})
		require.NoError(t, err)
	}
	_, err = testStore.CreateMessage(ctx, CreateMessageParams{
		ID: newID(t), ChatID: chat.ID, SenderID: user.ID,
		Content: pgtype.Text{String: "hi", Valid: true}, MessageType: MTypeText,
	})
	require.NoError(t, err)

	// An active account is never hard-deleted.
	res, err := testStore.HardDeleteUserTx(ctx, user.ID)
	require.NoError(t, err)
	require.False(t, res.Deleted)

	_, err = testStore.SoftDeleteUserTx(ctx, user.ID)
	require.NoError(t, err)

	// Not yet due: the retention query skips it.
	due, err := testStore.GetUsersDueForHardDelete(ctx, GetUsersDueForHardDeleteParams{
		Limit: 1000, DeletedBefore: time.Now().Add(-2 * 365 * 24 * time.Hour),
	})
	require.NoError(t, err)
	require.NotContains(t, due, user.ID)

	setDeletedAt(t, user.ID, time.Now().Add(-3*365*24*time.Hour))
	due, err = testStore.GetUsersDueForHardDelete(ctx, GetUsersDueForHardDeleteParams{
		Limit: 1000, DeletedBefore: time.Now().Add(-2 * 365 * 24 * time.Hour),
	})
	require.NoError(t, err)
	require.Contains(t, due, user.ID)

	res, err = testStore.HardDeleteUserTx(ctx, user.ID)
	require.NoError(t, err)
	require.True(t, res.Deleted)
	require.Equal(t, []string{otherPost}, res.LikedPostIDs)

	_, err = testStore.GetUserByID(ctx, user.ID)
	require.ErrorIs(t, err, ErrRecordNotFound)

	// The other user's data is intact and counters no longer include the user.
	p, err := testStore.GetPostByID(ctx, GetPostByIDParams{ID: otherPost})
	require.NoError(t, err)
	require.EqualValues(t, 1, p.LikesCount)
	require.EqualValues(t, 0, p.CommentsCount)

	got, err := testStore.GetChatByID(ctx, chat.ID)
	require.NoError(t, err)
	require.False(t, got.CreatedBy.Valid, "chats.created_by is set to NULL")
	inChat, err := testStore.IsUserInChat(ctx, IsUserInChatParams{ChatID: chat.ID, UserID: other.ID})
	require.NoError(t, err)
	require.True(t, inChat)
}

func TestPrivateLiveStreamVisibility(t *testing.T) {
	ctx := context.Background()
	host := CreateRandomUserWithName(t)
	trusted := CreateRandomUserWithName(t)
	stranger := CreateRandomUserWithName(t)

	_, err := testStore.AddTrustedContact(ctx, AddTrustedContactParams{ID: newID(t), UserID: host.ID, ContactID: trusted.ID})
	require.NoError(t, err)

	streamID := newID(t)
	_, err = testStore.CreateLiveStream(ctx, CreateLiveStreamParams{
		ID: streamID, HostID: host.ID, StreamID: streamID, RoomID: "room_" + streamID,
		Status: LiveStreamStatusLive, LocationCode: "NG-LA", Longitude: 3.37, Latitude: 6.52,
		IsPublic: false,
	})
	require.NoError(t, err)
	public := createRandomLiveStream(t)

	streamIDs := func(rows []GetActiveLiveUsersRow) []string {
		ids := make([]string, len(rows))
		for i, r := range rows {
			ids[i] = r.ID
		}
		return ids
	}

	// The shared (cached) list only has public alerts.
	all, err := testStore.GetActiveLiveUsers(ctx, GetActiveLiveUsersParams{Limit: 10000})
	require.NoError(t, err)
	require.NotContains(t, streamIDs(all), streamID)
	require.Contains(t, streamIDs(all), public.ID)

	privateIDs := func(viewer string) []string {
		rows, err := testStore.GetPrivateLiveUsersForViewer(ctx, viewer)
		require.NoError(t, err)
		ids := make([]string, len(rows))
		for i, r := range rows {
			ids[i] = r.ID
		}
		return ids
	}
	require.Contains(t, privateIDs(host.ID), streamID, "host sees own private alert")
	require.Contains(t, privateIDs(trusted.ID), streamID, "trusted contact sees private alert")
	require.NotContains(t, privateIDs(stranger.ID), streamID, "others don't")

	trusting, err := testStore.GetHostsTrustingViewer(ctx, GetHostsTrustingViewerParams{
		ViewerID: trusted.ID, HostIds: []string{host.ID, stranger.ID},
	})
	require.NoError(t, err)
	require.Equal(t, []string{host.ID}, trusting)

	stream, err := testStore.GetLiveStreamByID(ctx, streamID)
	require.NoError(t, err)
	require.False(t, stream.IsPublic)
}

func TestGetAnotherUserProfileMedicalInfoOnlyWhenShared(t *testing.T) {
	ctx := context.Background()
	viewer := CreateRandomUserWithName(t)
	owner := CreateRandomUserWithName(t)

	upsert := func(share bool) {
		_, err := testStore.UpsertMedicalInfo(ctx, UpsertMedicalInfoParams{
			ID: newID(t), UserID: owner.ID,
			BloodType: pgtype.Text{String: "AB-", Valid: true},
			Allergies: []string{"nuts"}, Medications: []string{}, MedicalConditions: []string{},
			ShareInfo: pgtype.Bool{Bool: share, Valid: true},
		})
		require.NoError(t, err)
	}
	get := func() GetAnotherUserProfileRow {
		row, err := testStore.GetAnotherUserProfile(ctx, GetAnotherUserProfileParams{FollowerID: viewer.ID, ID: owner.ID})
		require.NoError(t, err)
		return row
	}

	// No medical info at all.
	require.False(t, get().MedicalInfoID.Valid)

	// Not shared: nothing leaks.
	upsert(false)
	row := get()
	require.False(t, row.MedicalInfoID.Valid)
	require.False(t, row.BloodType.Valid)
	require.Nil(t, row.Allergies)

	// Shared: everything is returned.
	upsert(true)
	row = get()
	require.True(t, row.MedicalInfoID.Valid)
	require.Equal(t, "AB-", row.BloodType.String)
	require.Equal(t, []string{"nuts"}, row.Allergies)
	require.True(t, row.ShareInfo.Bool)
}
