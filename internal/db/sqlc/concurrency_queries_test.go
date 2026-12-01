package db

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
)

func TestUndeliveredMessagesPagingAndMarkByIDs(t *testing.T) {
	ctx := context.Background()
	sender := CreateRandomUserWithName(t)
	receiver := CreateRandomUserWithName(t)

	chat, err := testStore.CreateChat(ctx, CreateChatParams{
		ID: newID(t), Type: "group", Name: pgtype.Text{String: "g", Valid: true},
	})
	require.NoError(t, err)
	for _, id := range []string{sender.ID, receiver.ID} {
		_, err = testStore.AddChatParticipant(ctx, AddChatParticipantParams{ChatID: chat.ID, UserID: id, Role: "member"})
		require.NoError(t, err)
	}
	var ids []string
	for range 5 {
		m, err := testStore.CreateMessage(ctx, CreateMessageParams{
			ID: newID(t), ChatID: chat.ID, SenderID: sender.ID,
			Content: pgtype.Text{String: "hi", Valid: true}, MessageType: MTypeText,
		})
		require.NoError(t, err)
		ids = append(ids, m.ID)
		time.Sleep(2 * time.Millisecond) // distinct ULID ordering
	}

	page, err := testStore.GetUndeliveredMessagesPage(ctx, GetUndeliveredMessagesPageParams{UserID: receiver.ID, PageSize: 2})
	require.NoError(t, err)
	require.Len(t, page, 2)
	require.Equal(t, ids[0], page[0].ID)

	// Mark only what was "sent"; the rest stays undelivered.
	require.NoError(t, testStore.MarkMessagesDeliveredByIDs(ctx, MarkMessagesDeliveredByIDsParams{
		MessageIds: []string{page[0].ID, page[1].ID}, UserID: receiver.ID,
	}))
	rest, err := testStore.GetUndeliveredMessagesPage(ctx, GetUndeliveredMessagesPageParams{UserID: receiver.ID, PageSize: 10})
	require.NoError(t, err)
	require.Len(t, rest, 3)

	// A late "delivered" write never downgrades a "read".
	_, err = testStore.MarkSpecificMessageAsRead(ctx, MarkSpecificMessageAsReadParams{MessageID: ids[0], UserID: receiver.ID})
	require.NoError(t, err)
	require.NoError(t, testStore.MarkMessagesDeliveredByIDs(ctx, MarkMessagesDeliveredByIDsParams{
		MessageIds: []string{ids[0]}, UserID: receiver.ID,
	}))
	st, err := testStore.GetUserMessageStatus(ctx, GetUserMessageStatusParams{MessageID: ids[0], UserID: receiver.ID})
	require.NoError(t, err)
	require.Equal(t, MessageStateRead, st)
}

func TestConcurrentLikeUnlikeAreSerialized(t *testing.T) {
	ctx := context.Background()
	author := CreateRandomUserWithName(t)
	liker := CreateRandomUserWithName(t)
	postID := createPostFor(t, author.ID)

	// The advisory lock must make the second transaction wait for the first.
	store := testStore.(*SQLStore)
	locked := make(chan struct{})
	release := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = store.ExecTx(ctx, func(q *Queries) error {
			require.NoError(t, q.LockPostLike(ctx, LockPostLikeParams{PostID: postID, UserID: liker.ID}))
			close(locked)
			<-release
			return nil
		})
	}()
	<-locked

	acquired := make(chan struct{})
	go func() {
		_ = store.ExecTx(ctx, func(q *Queries) error {
			require.NoError(t, q.LockPostLike(ctx, LockPostLikeParams{PostID: postID, UserID: liker.ID}))
			close(acquired)
			return nil
		})
	}()
	select {
	case <-acquired:
		t.Fatal("second transaction got the lock while the first held it")
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	wg.Wait()
	select {
	case <-acquired:
	case <-time.After(5 * time.Second):
		t.Fatal("second transaction never acquired the lock")
	}

	// Batch count update.
	require.NoError(t, testStore.AddPostLikeCount(ctx, AddPostLikeCountParams{ID: postID, Delta: 3}))
	require.NoError(t, testStore.AddPostLikeCount(ctx, AddPostLikeCountParams{ID: postID, Delta: -5}))
	p, err := testStore.GetPostByID(ctx, GetPostByIDParams{ID: postID})
	require.NoError(t, err)
	require.EqualValues(t, 0, p.LikesCount, "never negative")
}

func TestCreateCommentIfAbsentIsIdempotent(t *testing.T) {
	ctx := context.Background()
	author := CreateRandomUserWithName(t)
	postID := createPostFor(t, author.ID)
	arg := CreateCommentIfAbsentParams{ID: newID(t), PostID: postID, AuthorID: author.ID, Content: "x"}

	n, err := testStore.CreateCommentIfAbsent(ctx, arg)
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	n, err = testStore.CreateCommentIfAbsent(ctx, arg)
	require.NoError(t, err)
	require.EqualValues(t, 0, n, "redelivered job is a no-op")
}

func TestIncidentResponderStatusGuard(t *testing.T) {
	ctx := context.Background()
	author := CreateRandomUserWithName(t)
	responder := CreateRandomUserWithName(t)
	incident, err := testStore.CreateIncidentResponseSettings(ctx, CreateIncidentResponseSettingsParams{
		ID: newID(t), SourceType: IncidentSourceTypePost, SourceID: newID(t), AuthorID: author.ID,
	})
	require.NoError(t, err)
	r, err := testStore.CreateIncidentResponder(ctx, CreateIncidentResponderParams{
		ID: newID(t), IncidentID: incident.ID, ResponderID: responder.ID,
	})
	require.NoError(t, err)

	_, err = testStore.CancelResponderByUser(ctx, CancelResponderByUserParams{ID: r.ID, ResponderID: responder.ID})
	require.NoError(t, err)
	_, err = testStore.CompleteResponderByUser(ctx, CompleteResponderByUserParams{ID: r.ID, ResponderID: responder.ID})
	require.ErrorIs(t, err, ErrRecordNotFound, "a cancelled response can't be completed")
}

func TestDeactivateDeviceTokens(t *testing.T) {
	ctx := context.Background()
	user := CreateRandomUserWithName(t)
	token := "tok-" + newID(t)
	_, err := testStore.RegisterDeviceToken(ctx, RegisterDeviceTokenParams{
		ID: newID(t), UserID: user.ID, DeviceToken: token, DeviceType: DeviceTypeIos,
		DeviceID: pgtype.Text{String: newID(t), Valid: true},
	})
	require.NoError(t, err)

	owners, err := testStore.DeactivateDeviceTokens(ctx, []string{token, "unknown"})
	require.NoError(t, err)
	require.Equal(t, []string{user.ID}, owners)
	owners, err = testStore.DeactivateDeviceTokens(ctx, []string{token})
	require.NoError(t, err)
	require.Empty(t, owners)
}

func TestFollowAndPersonalChatUniqueness(t *testing.T) {
	ctx := context.Background()
	a := CreateRandomUserWithName(t)
	b := CreateRandomUserWithName(t)

	n, err := testStore.FollowUser(ctx, FollowUserParams{ID: newID(t), FollowerID: a.ID, FollowedID: b.ID})
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	n, err = testStore.FollowUser(ctx, FollowUserParams{ID: newID(t), FollowerID: a.ID, FollowedID: b.ID})
	require.NoError(t, err)
	require.EqualValues(t, 0, n, "double follow is ignored")

	key := a.ID + ":" + b.ID
	if a.ID > b.ID {
		key = b.ID + ":" + a.ID
	}
	id, err := testStore.InsertPersonalChatIfAbsent(ctx, InsertPersonalChatIfAbsentParams{ID: newID(t), PersonalKey: key})
	require.NoError(t, err)
	_, err = testStore.InsertPersonalChatIfAbsent(ctx, InsertPersonalChatIfAbsentParams{ID: newID(t), PersonalKey: key})
	require.ErrorIs(t, err, ErrRecordNotFound, "second insert for the same pair is a no-op")
	got, err := testStore.GetPersonalChatIDByKey(ctx, key)
	require.NoError(t, err)
	require.Equal(t, id, got)
}
