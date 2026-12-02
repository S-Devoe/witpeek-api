package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
	redisx "github.com/witpeek/infra/redis"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/users"
	"go.uber.org/mock/gomock"
)

func TestGetLoggedInUserHandler(t *testing.T) {
	user := RandomVerifiedUser()

	testCases := []struct {
		name          string
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "OK - Get Logged In User Without Medical Info",
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					GetLoggedInUserWithMedicalInfo(gomock.Any(), user.ID).
					Times(1).
					Return(db.GetLoggedInUserWithMedicalInfoRow{
						ID:                user.ID,
						Name:              user.Name,
						PhoneNumber:       user.PhoneNumber,
						CountryDialCode:   user.CountryDialCode,
						Country:           user.Country,
						FullPhoneNumber:   user.FullPhoneNumber,
						IsAccountVerified: user.IsAccountVerified,
						IsSuspended:       user.IsSuspended,
						ImageUrl:          user.ImageUrl,
						Email:             user.Email,
						CreatedAt:         user.CreatedAt,
						UpdatedAt:         user.UpdatedAt,
						LocationEnabled:   user.LocationEnabled,
						PostCount:         5,
						LikesCount:        42,
					}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)

				var body map[string]interface{}
				err := json.NewDecoder(resp.Body).Decode(&body)
				require.NoError(t, err)

				data, ok := body["data"].(map[string]interface{})
				require.True(t, ok, "response should have data field")

				require.Equal(t, float64(5), data["postCount"], "postCount should be 5")
				require.Equal(t, float64(42), data["likesCount"], "likesCount should be 42")
			},
		},
		{
			name: "OK - Get Logged In User With Medical Info",
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					GetLoggedInUserWithMedicalInfo(gomock.Any(), user.ID).
					Times(1).
					Return(db.GetLoggedInUserWithMedicalInfoRow{
						ID:                user.ID,
						Name:              user.Name,
						PhoneNumber:       user.PhoneNumber,
						CountryDialCode:   user.CountryDialCode,
						Country:           user.Country,
						FullPhoneNumber:   user.FullPhoneNumber,
						IsAccountVerified: user.IsAccountVerified,
						IsSuspended:       user.IsSuspended,
						ImageUrl:          user.ImageUrl,
						Email:             user.Email,
						CreatedAt:         user.CreatedAt,
						UpdatedAt:         user.UpdatedAt,
						LocationEnabled:   user.LocationEnabled,
						PostCount:         10,
						LikesCount:        150,
						MedicalInfoID:     pgtype.Text{String: RandomULID(), Valid: true},
						BloodType:         pgtype.Text{String: "O+", Valid: true},
						Allergies:         []string{"peanuts"},
						Medications:       []string{"aspirin"},
						MedicalConditions: []string{"asthma"},
						EmergencyNotes:    pgtype.Text{String: "Call 911", Valid: true},
						OrganDonor:        pgtype.Bool{Bool: true, Valid: true},
						ShareInfo:         pgtype.Bool{Bool: true, Valid: true},
					}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)

				var body map[string]interface{}
				err := json.NewDecoder(resp.Body).Decode(&body)
				require.NoError(t, err)

				data, ok := body["data"].(map[string]interface{})
				require.True(t, ok, "response should have data field")

				medInfo, ok := data["medicalInfo"].(map[string]interface{})
				require.True(t, ok, "response should have medicalInfo field")
				require.Equal(t, "O+", medInfo["bloodType"])
				require.Equal(t, true, medInfo["shareInfo"])
			},
		},
		{
			name: "User Not Found",
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					GetLoggedInUserWithMedicalInfo(gomock.Any(), user.ID).
					Times(1).
					Return(db.GetLoggedInUserWithMedicalInfoRow{}, db.ErrRecordNotFound)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name: "Unauthorized - Missing Token",
			setupAuth: func(ts *TestSuite) string {
				return ""
			},
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
		},
		{
			name: "Unauthorized - Invalid Token",
			setupAuth: func(ts *TestSuite) string {
				return "invalid-token"
			},
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			tc.buildStubs(ts)

			handler := users.NewHandler(ts.GetDeps())
			ts.App.Get("/users/me", ts.AuthMiddlewareForTest(), handler.GetLoggedInUserHandler)

			token := tc.setupAuth(ts)
			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest(http.MethodGet, "/users/me", nil)
			} else {
				resp = ts.MakeAuthenticatedRequest(http.MethodGet, "/users/me", nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

func TestGetOtherUserProfileHandler(t *testing.T) {
	loggedInUser := RandomVerifiedUser()
	otherUser := RandomVerifiedUser()

	testCases := []struct {
		name          string
		userID        string
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name:   "OK - Get Other User Profile",
			userID: otherUser.ID,
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(loggedInUser.ID)
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					GetAnotherUserProfile(gomock.Any(), db.GetAnotherUserProfileParams{
						ID:         otherUser.ID,
						FollowerID: loggedInUser.ID,
					}).
					Times(1).
					Return(db.GetAnotherUserProfileRow{
						ID:               otherUser.ID,
						Name:             otherUser.Name,
						Username:         otherUser.Username,
						ImageUrl:         otherUser.ImageUrl,
						IsFollowing:      false,
						IsTrustedContact: true,
						PostCount:        7,
						LikesCount:       88,
					}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)

				var body map[string]interface{}
				err := json.NewDecoder(resp.Body).Decode(&body)
				require.NoError(t, err)

				data, ok := body["data"].(map[string]interface{})
				require.True(t, ok, "response should have data field")

				require.Equal(t, float64(7), data["postCount"], "postCount should be 7")
				require.Equal(t, float64(88), data["likesCount"], "likesCount should be 88")
			},
		},
		{
			name:   "User Not Found",
			userID: RandomULID(), // Use valid ULID format
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(loggedInUser.ID)
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					GetAnotherUserProfile(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.GetAnotherUserProfileRow{}, db.ErrRecordNotFound)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name:   "Validation Failed - Invalid User ID",
			userID: "invalid-id",
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(loggedInUser.ID)
			},
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name:   "Unauthorized - No Token",
			userID: otherUser.ID,
			setupAuth: func(ts *TestSuite) string {
				return ""
			},
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			// This handler requires Redis for caching
			ts.RequireRedis()

			tc.buildStubs(ts)

			handler := users.NewHandler(ts.GetDeps())
			ts.App.Get("/users/:id", ts.AuthMiddlewareForTest(), handler.GetOtherUserProfileHandler)

			token := tc.setupAuth(ts)
			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest(http.MethodGet, "/users/"+tc.userID, nil)
			} else {
				resp = ts.MakeAuthenticatedRequest(http.MethodGet, "/users/"+tc.userID, nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

func TestToggleUserLocationSharingHandler(t *testing.T) {
	user := RandomVerifiedUser()

	testCases := []struct {
		name          string
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "OK - Toggle Location",
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {
				// First mock: GetUserByIdOrEmailHelper calls GetUserByIdOrEmailorFullPhoneNumber
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{
						ID:          user.ID,
						PhoneNumber: user.PhoneNumber,
					}, nil)
				// Second mock: ToggleUserLocationEnabled
				ts.MockStore.EXPECT().
					ToggleUserLocationEnabled(gomock.Any(), user.ID).
					Times(1).
					Return(nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
		{
			name: "User Not Found",
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{}, db.ErrRecordNotFound)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name: "Unauthorized - No Token",
			setupAuth: func(ts *TestSuite) string {
				return ""
			},
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			tc.buildStubs(ts)

			handler := users.NewHandler(ts.GetDeps())
			ts.App.Patch("/users/location/toggle", ts.AuthMiddlewareForTest(), handler.ToggleUserLocationSharingHandler)

			token := tc.setupAuth(ts)
			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest(http.MethodPatch, "/users/location/toggle", nil)
			} else {
				resp = ts.MakeAuthenticatedRequest(http.MethodPatch, "/users/location/toggle", nil, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

func TestUpdateUserHandler(t *testing.T) {
	user := RandomVerifiedUser()

	testCases := []struct {
		name          string
		body          interface{}
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name: "OK - Update Profile Without Medical Info",
			body: map[string]interface{}{
				"firstName": "Updated",
				"lastName":  "Name",
			},
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{
						ID:          user.ID,
						PhoneNumber: user.PhoneNumber,
					}, nil)

				ts.MockStore.EXPECT().
					UpdateUserProfile(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.UpdateUserProfileRow{
						ID:              user.ID,
						FirstName:       pgtype.Text{String: "Updated", Valid: true},
						LastName:        pgtype.Text{String: "Name", Valid: true},
						PhoneNumber:     user.PhoneNumber,
						CountryDialCode: user.CountryDialCode,
						Country:         user.Country,
						FullPhoneNumber: user.FullPhoneNumber,
						PostCount:       3,
						LikesCount:      20,
						CreatedAt:       user.CreatedAt,
						UpdatedAt:       time.Now(),
					}, nil)

				// No medicals provided, so GetMedicalInfoByUserID is called to fetch existing
				ts.MockStore.EXPECT().
					GetMedicalInfoByUserID(gomock.Any(), user.ID).
					Times(1).
					Return(db.MedicalInfo{}, db.ErrRecordNotFound)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)

				var body map[string]interface{}
				err := json.NewDecoder(resp.Body).Decode(&body)
				require.NoError(t, err)

				data, ok := body["data"].(map[string]interface{})
				require.True(t, ok, "response should have data field")

				require.Equal(t, float64(3), data["postCount"], "postCount should be 3")
				require.Equal(t, float64(20), data["likesCount"], "likesCount should be 20")
			},
		},
		{
			name: "OK - Update Profile With Medical Info",
			body: map[string]interface{}{
				"firstName": "Updated",
				"medicals": map[string]interface{}{
					"bloodType":   "A+",
					"allergies":   []string{"peanuts", "shellfish"},
					"shareInfo":   true,
					"organDonor":  true,
					"clinicName":  "City Clinic",
					"clinicPhone": "1234567890",
				},
			},
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					GetUserByIdOrEmailorFullPhoneNumber(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.GetUserByIdOrEmailorFullPhoneNumberRow{
						ID:          user.ID,
						PhoneNumber: user.PhoneNumber,
					}, nil)

				ts.MockStore.EXPECT().
					UpdateUserProfile(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.UpdateUserProfileRow{
						ID:              user.ID,
						FirstName:       pgtype.Text{String: "Updated", Valid: true},
						PhoneNumber:     user.PhoneNumber,
						CountryDialCode: user.CountryDialCode,
						Country:         user.Country,
						FullPhoneNumber: user.FullPhoneNumber,
						PostCount:       3,
						LikesCount:      20,
						CreatedAt:       user.CreatedAt,
						UpdatedAt:       time.Now(),
					}, nil)

				ts.MockStore.EXPECT().
					UpsertMedicalInfo(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.MedicalInfo{
						ID:          RandomULID(),
						UserID:      user.ID,
						BloodType:   pgtype.Text{String: "A+", Valid: true},
						Allergies:   []string{"peanuts", "shellfish"},
						ShareInfo:   pgtype.Bool{Bool: true, Valid: true},
						OrganDonor:  pgtype.Bool{Bool: true, Valid: true},
						ClinicName:  pgtype.Text{String: "City Clinic", Valid: true},
						ClinicPhone: pgtype.Text{String: "1234567890", Valid: true},
					}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)

				var body map[string]interface{}
				err := json.NewDecoder(resp.Body).Decode(&body)
				require.NoError(t, err)

				data, ok := body["data"].(map[string]interface{})
				require.True(t, ok, "response should have data field")

				medInfo, ok := data["medicalInfo"].(map[string]interface{})
				require.True(t, ok, "response should have medicalInfo field")
				require.Equal(t, "A+", medInfo["bloodType"])
				require.Equal(t, true, medInfo["shareInfo"])
			},
		},
		{
			name: "Validation Failed - Invalid Blood Type",
			body: map[string]interface{}{
				"medicals": map[string]interface{}{
					"bloodType": "X+",
				},
			},
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {
				// Validation fails before any DB calls
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name: "Unauthorized - No Token",
			body: map[string]interface{}{
				"firstName": "Test",
			},
			setupAuth: func(ts *TestSuite) string {
				return ""
			},
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnauthorized, resp.Code)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			tc.buildStubs(ts)

			handler := users.NewHandler(ts.GetDeps())
			ts.App.Patch("/users/me", ts.AuthMiddlewareForTest(), handler.UpdateUserHandler)

			token := tc.setupAuth(ts)
			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest(http.MethodPatch, "/users/me", tc.body)
			} else {
				resp = ts.MakeAuthenticatedRequest(http.MethodPatch, "/users/me", tc.body, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}

func TestGetOtherUserProfileNoMedicalInfoLeak(t *testing.T) {
	loggedInUser := RandomVerifiedUser()
	otherUser := RandomVerifiedUser()

	t.Run("Other user profile response does not contain medical info", func(t *testing.T) {
		ts := NewTestSuite(t)
		defer ts.Cleanup()

		ts.RequireRedis()

		ts.MockStore.EXPECT().
			GetAnotherUserProfile(gomock.Any(), db.GetAnotherUserProfileParams{
				ID:         otherUser.ID,
				FollowerID: loggedInUser.ID,
			}).
			Times(1).
			Return(db.GetAnotherUserProfileRow{
				ID:         otherUser.ID,
				Name:       otherUser.Name,
				Username:   otherUser.Username,
				ImageUrl:   otherUser.ImageUrl,
				PostCount:  15,
				LikesCount: 200,
			}, nil)

		handler := users.NewHandler(ts.GetDeps())
		ts.App.Get("/users/:id", ts.AuthMiddlewareForTest(), handler.GetOtherUserProfileHandler)

		token := ts.CreateToken(loggedInUser.ID)
		resp := ts.MakeAuthenticatedRequest(http.MethodGet, "/users/"+otherUser.ID, nil, token)

		require.Equal(t, http.StatusOK, resp.Code)

		var body map[string]interface{}
		err := json.NewDecoder(resp.Body).Decode(&body)
		require.NoError(t, err)

		data, ok := body["data"].(map[string]interface{})
		require.True(t, ok, "response should have data field")

		// Ensure medicalInfo is NOT present in the response
		_, hasMedicalInfo := data["medicalInfo"]
		require.False(t, hasMedicalInfo, "other user's profile should NOT contain medicalInfo")
	})
}

func TestGetOtherUserProfileMedicalInfoSharing(t *testing.T) {
	type profileBody struct {
		Data struct {
			ID          string `json:"id"`
			MedicalInfo *struct {
				BloodType *string  `json:"bloodType"`
				Allergies []string `json:"allergies"`
				ShareInfo bool     `json:"shareInfo"`
			} `json:"medicalInfo"`
		} `json:"data"`
	}

	run := func(t *testing.T, row db.GetAnotherUserProfileRow) profileBody {
		ts := NewTestSuite(t)
		defer ts.Cleanup()
		viewerID := RandomULID()
		if ts.RedisClient != nil { // don't read a cached profile from another run
			ts.RedisClient.Client.Del(context.Background(), redisx.UserProfileViewerKey(row.ID, viewerID))
		}
		ts.MockStore.EXPECT().GetAnotherUserProfile(gomock.Any(), gomock.Any()).Return(row, nil)

		handler := users.NewHandler(ts.GetDeps())
		ts.App.Get("/users/:id", ts.AuthMiddlewareForTest(), handler.GetOtherUserProfileHandler)
		resp := ts.MakeAuthenticatedRequest(http.MethodGet, "/users/"+row.ID, nil, ts.CreateToken(viewerID))
		require.Equal(t, http.StatusOK, resp.Code)

		var body profileBody
		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &body))
		require.Equal(t, row.ID, body.Data.ID)
		return body
	}

	t.Run("shared medical info is included", func(t *testing.T) {
		body := run(t, db.GetAnotherUserProfileRow{
			ID:            RandomULID(),
			MedicalInfoID: pgtype.Text{String: RandomULID(), Valid: true},
			BloodType:     pgtype.Text{String: "O+", Valid: true},
			Allergies:     []string{"penicillin"},
			ShareInfo:     pgtype.Bool{Bool: true, Valid: true},
		})
		require.NotNil(t, body.Data.MedicalInfo)
		require.Equal(t, "O+", *body.Data.MedicalInfo.BloodType)
		require.Equal(t, []string{"penicillin"}, body.Data.MedicalInfo.Allergies)
		require.True(t, body.Data.MedicalInfo.ShareInfo)
	})

	t.Run("not shared: medicalInfo omitted", func(t *testing.T) {
		body := run(t, db.GetAnotherUserProfileRow{ID: RandomULID()})
		require.Nil(t, body.Data.MedicalInfo)
	})
}
