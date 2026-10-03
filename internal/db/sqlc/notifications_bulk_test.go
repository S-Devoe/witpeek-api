package db

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
	"github.com/witpeek/helpers"
)

func newTestULID(t *testing.T) string {
	t.Helper()
	id, err := helpers.GenerateULID()
	require.NoError(t, err)
	return id.String()
}

func TestNotificationBulkQueries(t *testing.T) {
	ctx := context.Background()
	user1, user2 := CreateRandomUser(t), CreateRandomUser(t)

	tokens := map[string]string{}
	for _, u := range []User{user1, user2} {
		token := "tok-" + newTestULID(t)
		_, err := testStore.RegisterDeviceToken(ctx, RegisterDeviceTokenParams{
			ID: newTestULID(t), UserID: u.ID, DeviceToken: token, DeviceType: DeviceTypeAndroid,
		})
		require.NoError(t, err)
		tokens[u.ID] = token
	}

	devices, err := testStore.GetActiveDevicesByUserIDs(ctx, []string{user1.ID, user2.ID})
	require.NoError(t, err)
	require.Len(t, devices, 2)

	n1, n2 := newTestULID(t), newTestULID(t)
	err = testStore.CreateNotificationsBulk(ctx, CreateNotificationsBulkParams{
		Ids:              []string{n1, n2},
		UserIds:          []string{user1.ID, user2.ID},
		Title:            "title",
		Body:             "body",
		Data:             []byte(`{"k":"v"}`),
		NotificationType: NotificationTypeChat,
		ReferenceID:      pgtype.Text{String: "ref", Valid: true},
	})
	require.NoError(t, err)

	require.NoError(t, testStore.MarkNotificationsSent(ctx, []string{n1}))

	err = testStore.CreateDeliveryLogsBulk(ctx, CreateDeliveryLogsBulkParams{
		Ids:             []string{newTestULID(t), newTestULID(t)},
		NotificationIds: []string{n1, n2},
		DeviceTokens:    []string{tokens[user1.ID], tokens[user2.ID]},
		FcmMessageIds:   []string{"fcm-1", ""},
		Statuses:        []string{string(NotificationDeliveryStatusSent), string(NotificationDeliveryStatusInvalidToken)},
		ErrorMessages:   []string{"", "unregistered"},
	})
	require.NoError(t, err)

	require.NoError(t, testStore.UpdateDevicesLastUsed(ctx, []string{tokens[user1.ID]}))

	logs1, err := testStore.GetDeliveryLogsByNotification(ctx, n1)
	require.NoError(t, err)
	require.Len(t, logs1, 1)
	require.Equal(t, NotificationDeliveryStatusSent, logs1[0].Status)
	require.Equal(t, "fcm-1", logs1[0].FcmMessageID.String)
	require.False(t, logs1[0].ErrorMessage.Valid, "empty error message must be stored as NULL")

	logs2, err := testStore.GetDeliveryLogsByNotification(ctx, n2)
	require.NoError(t, err)
	require.Len(t, logs2, 1)
	require.Equal(t, NotificationDeliveryStatusInvalidToken, logs2[0].Status)
	require.False(t, logs2[0].FcmMessageID.Valid, "empty FCM id must be stored as NULL")
	require.Equal(t, "unregistered", logs2[0].ErrorMessage.String)

	notifications, err := testStore.GetUserNotifications(ctx, GetUserNotificationsParams{UserID: user1.ID, Limit: 10})
	require.NoError(t, err)
	require.Len(t, notifications, 1)
	require.Equal(t, "ref", notifications[0].ReferenceID.String)
	require.True(t, notifications[0].SentAt.Valid)
}
