package tests

import (
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
	db "github.com/witpeek/internal/db/sqlc"
	trustedcontacts "github.com/witpeek/internal/trusted_contacts"
	"go.uber.org/mock/gomock"
)

func TestAddTrustedContactHandler(t *testing.T) {
	testCases := []struct {
		name          string
		contactID     string
		setupAuth     func(ts *TestSuite) (string, string)
		buildStubs    func(ts *TestSuite, userID, contactID string)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name:      "OK - Add Trusted Contact",
			contactID: RandomULID(),
			setupAuth: func(ts *TestSuite) (string, string) {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID), user.ID
			},
			buildStubs: func(ts *TestSuite, userID, contactID string) {
				// GetUserByIdOrEmailorFullPhoneNumber is called to verify contact exists
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{
						ID: contactID,
					}, nil)

				ts.MockStore.EXPECT().
					GetTrustedContactCount(gomock.Any(), userID).
					Return(int64(5), nil)

				ts.MockStore.EXPECT().
					AddTrustedContact(gomock.Any(), gomock.Any()).
					Return(db.TrustedContact{
						ID:        RandomULID(),
						UserID:    userID,
						ContactID: contactID,
						CreatedAt: time.Now(),
					}, nil)

				ts.MockStore.EXPECT().
					RecalculateTrustedContactCounts(gomock.Any(), []string{userID}).
					Return(nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusCreated, resp.Code)
			},
		},
		{
			// Re-adding an existing contact hits ON CONFLICT DO NOTHING (no row
			// returned); it must succeed without touching the count.
			name:      "OK - Add Existing Contact Is Idempotent",
			contactID: RandomULID(),
			setupAuth: func(ts *TestSuite) (string, string) {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID), user.ID
			},
			buildStubs: func(ts *TestSuite, userID, contactID string) {
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{ID: contactID}, nil)
				ts.MockStore.EXPECT().
					GetTrustedContactCount(gomock.Any(), userID).
					Return(int64(1), nil)
				ts.MockStore.EXPECT().
					AddTrustedContact(gomock.Any(), gomock.Any()).
					Return(db.TrustedContact{}, db.ErrRecordNotFound)
				ts.MockStore.EXPECT().
					RecalculateTrustedContactCounts(gomock.Any(), gomock.Any()).
					Times(0)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusCreated, resp.Code)
			},
		},
		{
			name:      "Bad Request - Add Self",
			contactID: "self-id",
			setupAuth: func(ts *TestSuite) (string, string) {
				user := RandomVerifiedUser()
				user.ID = "self-id"
				return ts.CreateToken(user.ID), user.ID
			},
			buildStubs: func(ts *TestSuite, userID, contactID string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusBadRequest, resp.Code)
			},
		},
		{
			name:      "Not Found - Contact User Doesn't Exist",
			contactID: RandomULID(),
			setupAuth: func(ts *TestSuite) (string, string) {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID), user.ID
			},
			buildStubs: func(ts *TestSuite, userID, contactID string) {
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{}, db.ErrRecordNotFound)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name:      "Bad Request - Max Contacts Reached",
			contactID: RandomULID(),
			setupAuth: func(ts *TestSuite) (string, string) {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID), user.ID
			},
			buildStubs: func(ts *TestSuite, userID, contactID string) {
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{
						ID: contactID,
					}, nil)

				ts.MockStore.EXPECT().
					GetTrustedContactCount(gomock.Any(), userID).
					Return(int64(2000), nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusBadRequest, resp.Code)
			},
		},
		{
			name:      "Unauthorized - No Token",
			contactID: RandomULID(),
			setupAuth: func(ts *TestSuite) (string, string) {
				return "", ""
			},
			buildStubs: func(ts *TestSuite, userID, contactID string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			token, userID := tc.setupAuth(ts)
			tc.buildStubs(ts, userID, tc.contactID)

			handler := trustedcontacts.NewHandler(ts.GetDeps())
			ts.App.Post("/trusted-contacts/:id", ts.AuthMiddlewareForTest(), handler.AddTrustedContactHandler)

			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest("POST", "/trusted-contacts/"+tc.contactID, nil)
			} else {
				resp = ts.MakeAuthenticatedRequest("POST", "/trusted-contacts/"+tc.contactID, nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

func TestRemoveTrustedContactHandler(t *testing.T) {
	testCases := []struct {
		name          string
		contactID     string
		setupAuth     func(ts *TestSuite) (string, string)
		buildStubs    func(ts *TestSuite, userID, contactID string)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name:      "OK - Remove Trusted Contact",
			contactID: RandomULID(),
			setupAuth: func(ts *TestSuite) (string, string) {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID), user.ID
			},
			buildStubs: func(ts *TestSuite, userID, contactID string) {
				ts.MockStore.EXPECT().
					RemoveTrustedContact(gomock.Any(), db.RemoveTrustedContactParams{
						UserID:    userID,
						ContactID: contactID,
					}).
					Return(int64(1), nil)

				ts.MockStore.EXPECT().
					RecalculateTrustedContactCounts(gomock.Any(), []string{userID}).
					Return(nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
		{
			name:      "OK - Remove Non-Contact Leaves Count Alone",
			contactID: RandomULID(),
			setupAuth: func(ts *TestSuite) (string, string) {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID), user.ID
			},
			buildStubs: func(ts *TestSuite, userID, contactID string) {
				ts.MockStore.EXPECT().
					RemoveTrustedContact(gomock.Any(), gomock.Any()).
					Return(int64(0), nil)
				ts.MockStore.EXPECT().
					RecalculateTrustedContactCounts(gomock.Any(), gomock.Any()).
					Times(0)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
		{
			name:      "Unauthorized - No Token",
			contactID: RandomULID(),
			setupAuth: func(ts *TestSuite) (string, string) {
				return "", ""
			},
			buildStubs: func(ts *TestSuite, userID, contactID string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			token, userID := tc.setupAuth(ts)
			tc.buildStubs(ts, userID, tc.contactID)

			handler := trustedcontacts.NewHandler(ts.GetDeps())
			ts.App.Delete("/trusted-contacts/:id", ts.AuthMiddlewareForTest(), handler.RemoveTrustedContactHandler)

			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest("DELETE", "/trusted-contacts/"+tc.contactID, nil)
			} else {
				resp = ts.MakeAuthenticatedRequest("DELETE", "/trusted-contacts/"+tc.contactID, nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

func TestGetTrustedContactsHandler(t *testing.T) {
	testCases := []struct {
		name          string
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite, userID string)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "OK - Get Trusted Contacts",
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite, userID string) {
				ts.MockStore.EXPECT().
					GetTrustedContacts(gomock.Any(), gomock.Any()).
					Return([]db.GetTrustedContactsRow{
						{
							ID:                 RandomULID(),
							ContactID:          RandomULID(),
							ContactName:        pgtype.Text{String: "John", Valid: true},
							ContactUsername:    pgtype.Text{String: "john", Valid: true},
							ContactImageUrl:    pgtype.Text{Valid: false},
							ContactProfileType: db.UserProfileTypeCivilian,
							CreatedAt:          time.Now(),
						},
					}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
		{
			name: "OK - Empty List",
			setupAuth: func(ts *TestSuite) string {
				user := RandomVerifiedUser()
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite, userID string) {
				ts.MockStore.EXPECT().
					GetTrustedContacts(gomock.Any(), gomock.Any()).
					Return([]db.GetTrustedContactsRow{}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
		{
			name: "Unauthorized - No Token",
			setupAuth: func(ts *TestSuite) string {
				return ""
			},
			buildStubs: func(ts *TestSuite, userID string) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			token := tc.setupAuth(ts)
			tc.buildStubs(ts, "")

			handler := trustedcontacts.NewHandler(ts.GetDeps())
			ts.App.Get("/trusted-contacts", ts.AuthMiddlewareForTest(), handler.GetTrustedContactsHandler)

			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest("GET", "/trusted-contacts", nil)
			} else {
				resp = ts.MakeAuthenticatedRequest("GET", "/trusted-contacts", nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}
