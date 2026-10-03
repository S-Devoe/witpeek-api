package ws

import (
	"testing"

	"github.com/oklog/ulid/v2"
	"github.com/stretchr/testify/require"
	"github.com/witpeek/helpers"
	mockdb "github.com/witpeek/internal/db/mock"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/deps"
	"go.uber.org/mock/gomock"
)

// recordingHub captures messages sent to users. Methods not overridden panic
// via the nil embedded interface, which flags unexpected calls.
type recordingHub struct {
	HubInterface
	sent []ulid.ULID
}

func (h *recordingHub) SendToUser(userID ulid.ULID, _ Message) { h.sent = append(h.sent, userID) }

func newID(t *testing.T) ulid.ULID {
	t.Helper()
	id, err := helpers.GenerateULID()
	require.NoError(t, err)
	return id
}

func newTestServer(t *testing.T) (*WSServer, *mockdb.MockStore, *recordingHub) {
	ctrl := gomock.NewController(t)
	store := mockdb.NewMockStore(ctrl)
	hub := &recordingHub{}
	return &WSServer{Deps: &deps.Dependencies{Store: store}, Hub: hub}, store, hub
}

func TestSendPersonalMessageRequiresParticipants(t *testing.T) {
	chatID, sender, recipient, stranger := newID(t), newID(t), newID(t), newID(t)

	t.Run("sender not in chat", func(t *testing.T) {
		s, store, _ := newTestServer(t)
		store.EXPECT().GetChatParticipantIDs(gomock.Any(), chatID.String()).
			Return([]string{recipient.String(), stranger.String()}, nil)
		// No CreateMessage expectation: saving would fail the test.

		err := s.SendPersonalMessageWithID(newID(t), chatID, sender, recipient, "hi")
		require.ErrorIs(t, err, errNotChatParticipant)
	})

	t.Run("recipient not in chat", func(t *testing.T) {
		s, store, _ := newTestServer(t)
		store.EXPECT().GetChatParticipantIDs(gomock.Any(), chatID.String()).
			Return([]string{sender.String(), stranger.String()}, nil)

		err := s.SendPersonalFileMessageWithID(newID(t), chatID, sender, recipient, FileAttachment{MimeType: "image/png"}, "")
		require.ErrorIs(t, err, errNotChatParticipant)
	})
}

func TestSendGroupMessageRequiresMembership(t *testing.T) {
	s, store, _ := newTestServer(t)
	chatID, sender := newID(t), newID(t)
	store.EXPECT().GetChatParticipants(gomock.Any(), chatID.String()).
		Return([]db.GetChatParticipantsRow{{UserID: newID(t).String()}}, nil)

	require.ErrorIs(t, s.SendGroupMessage(sender, chatID, "hi"), errNotChatParticipant)
}

func TestNotifyMessageStatusUpdate(t *testing.T) {
	t.Run("malformed chat ID from client does not panic", func(t *testing.T) {
		s, _, hub := newTestServer(t)
		require.NotPanics(t, func() { s.notifyMessageStatusUpdate(newID(t), "not-a-ulid", "read") })
		require.Empty(t, hub.sent)
	})

	t.Run("non-participant cannot broadcast read status", func(t *testing.T) {
		s, store, hub := newTestServer(t)
		chatID := newID(t)
		store.EXPECT().GetChatParticipants(gomock.Any(), chatID.String()).
			Return([]db.GetChatParticipantsRow{{UserID: newID(t).String()}}, nil)

		s.notifyMessageStatusUpdate(newID(t), chatID.String(), "read")
		require.Empty(t, hub.sent)
	})
}

func TestParseFileDataToleratesMissingFields(t *testing.T) {
	require.NotPanics(t, func() {
		file := parseFileData([]byte(`{"fileUrl":"https://x/y.png"}`))
		require.Equal(t, "https://x/y.png", file.FileUrl)
		require.Empty(t, file.MimeType)
	})
	require.Nil(t, parseFileData([]byte(`not json`)))
	require.Equal(t, ulid.ULID{}, parseULID("bad"))
}

func TestScalableHubConnectionAccounting(t *testing.T) {
	hub := NewScalableHub(4, 2, nil, "test")
	defer hub.Stop()

	userID := newID(t)
	client := &Client{UserID: userID, send: make(chan Message, 1)}

	require.True(t, hub.RegisterClient(client))
	require.True(t, hub.IsUserOnline(userID))

	// Removing twice (slow-client drop, then read loop exit) must count once.
	hub.UnregisterClient(client)
	hub.UnregisterClient(client)
	total, users := hub.connectionManager.GetConnectionStats()
	require.Zero(t, total)
	require.Zero(t, users)
	require.False(t, hub.IsUserOnline(userID))
}

func TestScalableHubRejectsOverLimit(t *testing.T) {
	hub := NewScalableHub(4, 2, nil, "test")
	defer hub.Stop()

	userID := newID(t)
	for i := 0; i < DefaultConnectionLimits().MaxConnectionsPerUser; i++ {
		require.True(t, hub.RegisterClient(&Client{UserID: userID, send: make(chan Message, 1)}))
	}
	require.False(t, hub.RegisterClient(&Client{UserID: userID, send: make(chan Message, 1)}))
}

func TestActiveChatIsTrackedPerClient(t *testing.T) {
	hub := NewScalableHub(4, 2, nil, "test")
	defer hub.Stop()

	userID := newID(t)
	client := &Client{UserID: userID, send: make(chan Message, 1)}
	require.True(t, hub.RegisterClient(client))

	chatID := newID(t)
	hub.processMessage(Message{Type: MessageTypeChatFocus, ChatID: chatID}, client)
	require.True(t, hub.IsUserActivelyViewingChat(userID, chatID.String()))

	hub.processMessage(Message{Type: MessageTypeChatBlur}, client)
	require.False(t, hub.IsUserActivelyViewingChat(userID, chatID.String()))
}
