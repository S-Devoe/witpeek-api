package tests

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/require"
	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/incidents"
	"go.uber.org/mock/gomock"
)

func TestGetIncidentBySourceHandler(t *testing.T) {
	authorID := RandomULID()
	sourceID := RandomULID()
	incidentID := RandomULID()

	testCases := []struct {
		name          string
		sourceType    string
		sourceID      string
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name:       "OK - Incident Exists With Medical Info Shared",
			sourceType: "post",
			sourceID:   sourceID,
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					IncidentExists(gomock.Any(), db.IncidentExistsParams{
						SourceType: db.IncidentSourceTypePost,
						SourceID:   sourceID,
					}).
					Times(1).
					Return(true, nil)

				ts.MockStore.EXPECT().
					GetIncidentBySourceWithResponderCount(gomock.Any(), db.GetIncidentBySourceWithResponderCountParams{
						SourceType: db.IncidentSourceTypePost,
						SourceID:   sourceID,
					}).
					Times(1).
					Return(db.GetIncidentBySourceWithResponderCountRow{
						ID:                   incidentID,
						SourceType:           db.IncidentSourceTypePost,
						SourceID:             sourceID,
						AuthorID:             authorID,
						IsResponseActive:     true,
						ResponderCount:       5,
						ActiveResponderCount: 3,
						CreatedAt:            time.Now(),
						UpdatedAt:            time.Now(),
					}, nil)

				// Author has medical info with share_info = true
				ts.MockStore.EXPECT().
					GetMedicalInfoByUserID(gomock.Any(), authorID).
					Times(1).
					Return(db.MedicalInfo{
						ID:         RandomULID(),
						UserID:     authorID,
						BloodType:  pgtype.Text{String: "O+", Valid: true},
						Allergies:  []string{"penicillin"},
						ShareInfo:  pgtype.Bool{Bool: true, Valid: true},
						OrganDonor: pgtype.Bool{Bool: false, Valid: true},
					}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)

				var body map[string]interface{}
				err := json.NewDecoder(resp.Body).Decode(&body)
				require.NoError(t, err)

				data, ok := body["data"].(map[string]interface{})
				require.True(t, ok, "response should have data field")

				require.Equal(t, true, data["incidentExists"])
				require.Equal(t, true, data["isResponseActive"])

				medInfo, ok := data["medicalInfo"].(map[string]interface{})
				require.True(t, ok, "response should have medicalInfo when share_info is true")
				require.Equal(t, "O+", medInfo["bloodType"])
			},
		},
		{
			name:       "OK - Incident Exists But Medical Info Not Shared",
			sourceType: "post",
			sourceID:   sourceID,
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					IncidentExists(gomock.Any(), db.IncidentExistsParams{
						SourceType: db.IncidentSourceTypePost,
						SourceID:   sourceID,
					}).
					Times(1).
					Return(true, nil)

				ts.MockStore.EXPECT().
					GetIncidentBySourceWithResponderCount(gomock.Any(), db.GetIncidentBySourceWithResponderCountParams{
						SourceType: db.IncidentSourceTypePost,
						SourceID:   sourceID,
					}).
					Times(1).
					Return(db.GetIncidentBySourceWithResponderCountRow{
						ID:                   incidentID,
						SourceType:           db.IncidentSourceTypePost,
						SourceID:             sourceID,
						AuthorID:             authorID,
						IsResponseActive:     true,
						ResponderCount:       2,
						ActiveResponderCount: 1,
						CreatedAt:            time.Now(),
						UpdatedAt:            time.Now(),
					}, nil)

				// Author has medical info with share_info = false
				ts.MockStore.EXPECT().
					GetMedicalInfoByUserID(gomock.Any(), authorID).
					Times(1).
					Return(db.MedicalInfo{
						ID:        RandomULID(),
						UserID:    authorID,
						BloodType: pgtype.Text{String: "A-", Valid: true},
						ShareInfo: pgtype.Bool{Bool: false, Valid: true},
					}, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)

				var body map[string]interface{}
				err := json.NewDecoder(resp.Body).Decode(&body)
				require.NoError(t, err)

				data, ok := body["data"].(map[string]interface{})
				require.True(t, ok, "response should have data field")

				require.Equal(t, true, data["incidentExists"])

				// medicalInfo should NOT be present since share_info is false
				_, hasMedicalInfo := data["medicalInfo"]
				require.False(t, hasMedicalInfo, "medical info should NOT be shown when share_info is false")
			},
		},
		{
			name:       "OK - Incident Exists But No Medical Info",
			sourceType: "post",
			sourceID:   sourceID,
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					IncidentExists(gomock.Any(), db.IncidentExistsParams{
						SourceType: db.IncidentSourceTypePost,
						SourceID:   sourceID,
					}).
					Times(1).
					Return(true, nil)

				ts.MockStore.EXPECT().
					GetIncidentBySourceWithResponderCount(gomock.Any(), db.GetIncidentBySourceWithResponderCountParams{
						SourceType: db.IncidentSourceTypePost,
						SourceID:   sourceID,
					}).
					Times(1).
					Return(db.GetIncidentBySourceWithResponderCountRow{
						ID:                   incidentID,
						SourceType:           db.IncidentSourceTypePost,
						SourceID:             sourceID,
						AuthorID:             authorID,
						IsResponseActive:     true,
						ResponderCount:       0,
						ActiveResponderCount: 0,
						CreatedAt:            time.Now(),
						UpdatedAt:            time.Now(),
					}, nil)

				// Author has no medical info
				ts.MockStore.EXPECT().
					GetMedicalInfoByUserID(gomock.Any(), authorID).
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

				_, hasMedicalInfo := data["medicalInfo"]
				require.False(t, hasMedicalInfo, "medical info should NOT be shown when no medical info exists")
			},
		},
		{
			name:       "OK - Incident Does Not Exist",
			sourceType: "post",
			sourceID:   sourceID,
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					IncidentExists(gomock.Any(), db.IncidentExistsParams{
						SourceType: db.IncidentSourceTypePost,
						SourceID:   sourceID,
					}).
					Times(1).
					Return(false, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)

				var body map[string]interface{}
				err := json.NewDecoder(resp.Body).Decode(&body)
				require.NoError(t, err)

				data, ok := body["data"].(map[string]interface{})
				require.True(t, ok, "response should have data field")

				require.Equal(t, false, data["incidentExists"])
				require.Equal(t, false, data["isResponseActive"])
			},
		},
		{
			name:       "Validation Failed - Invalid Source Type",
			sourceType: "invalid",
			sourceID:   sourceID,
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusUnprocessableEntity, resp.Code)
			},
		},
		{
			name:       "Validation Failed - Missing Source ID",
			sourceType: "post",
			sourceID:   "",
			buildStubs: func(ts *TestSuite) {},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				// Empty sourceId will cause a 404 since the route won't match
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name:       "OK - Livestream Source Type",
			sourceType: "livestream",
			sourceID:   sourceID,
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					IncidentExists(gomock.Any(), db.IncidentExistsParams{
						SourceType: db.IncidentSourceTypeLivestream,
						SourceID:   sourceID,
					}).
					Times(1).
					Return(false, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusOK, resp.Code)
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ts := NewTestSuite(t)
			defer ts.Cleanup()

			tc.buildStubs(ts)

			handler := incidents.NewHandler(ts.GetDeps())
			ts.App.Get("/incidents/:sourceType/:sourceId", handler.GetIncidentBySourceHandler)

			url := "/incidents/" + tc.sourceType + "/" + tc.sourceID
			resp := ts.MakeRequest(http.MethodGet, url, nil)
			tc.checkResponse(t, resp)
		})
	}
}

func TestRespondToIncidentHandler(t *testing.T) {
	user := RandomVerifiedUser()
	incidentID := RandomULID()

	testCases := []struct {
		name          string
		incidentID    string
		body          interface{}
		setupAuth     func(ts *TestSuite) string
		buildStubs    func(ts *TestSuite)
		checkResponse func(t *testing.T, resp *TestResponse)
	}{
		{
			name:       "OK - Respond to Incident",
			incidentID: incidentID,
			body: map[string]interface{}{
				"message": "I'm on my way",
			},
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					GetIncidentResponseSettingsById(gomock.Any(), incidentID).
					Times(1).
					Return(db.IncidentResponseSetting{
						ID:               incidentID,
						IsResponseActive: true,
					}, nil)

				ts.MockStore.EXPECT().
					HasUserRespondedToIncident(gomock.Any(), db.HasUserRespondedToIncidentParams{
						IncidentID:  incidentID,
						ResponderID: user.ID,
					}).
					Times(1).
					Return(false, nil)

				ts.MockStore.EXPECT().
					CreateIncidentResponder(gomock.Any(), gomock.Any()).
					Times(1).
					Return(db.IncidentResponder{
						ID:          RandomULID(),
						IncidentID:  incidentID,
						ResponderID: user.ID,
						Status:      "active",
						RespondedAt: time.Now(),
					}, nil)

				ts.MockStore.EXPECT().
					IncrementUserResponseCount(gomock.Any(), user.ID).
					Times(1).
					Return(nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusCreated, resp.Code)
			},
		},
		{
			name:       "Incident Not Found",
			incidentID: incidentID,
			body: map[string]interface{}{
				"message": "I'm on my way",
			},
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					GetIncidentResponseSettingsById(gomock.Any(), incidentID).
					Times(1).
					Return(db.IncidentResponseSetting{}, db.ErrRecordNotFound)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusNotFound, resp.Code)
			},
		},
		{
			name:       "Already Responded",
			incidentID: incidentID,
			body:       map[string]interface{}{},
			setupAuth: func(ts *TestSuite) string {
				return ts.CreateToken(user.ID)
			},
			buildStubs: func(ts *TestSuite) {
				ts.MockStore.EXPECT().
					GetIncidentResponseSettingsById(gomock.Any(), incidentID).
					Times(1).
					Return(db.IncidentResponseSetting{
						ID:               incidentID,
						IsResponseActive: true,
					}, nil)

				ts.MockStore.EXPECT().
					HasUserRespondedToIncident(gomock.Any(), db.HasUserRespondedToIncidentParams{
						IncidentID:  incidentID,
						ResponderID: user.ID,
					}).
					Times(1).
					Return(true, nil)
			},
			checkResponse: func(t *testing.T, resp *TestResponse) {
				require.Equal(t, http.StatusBadRequest, resp.Code)
			},
		},
		{
			name:       "Unauthorized - No Token",
			incidentID: incidentID,
			body:       map[string]interface{}{},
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

			handler := incidents.NewHandler(ts.GetDeps())
			ts.App.Post("/incidents/:incidentId/respond", ts.AuthMiddlewareForTest(), handler.RespondToIncidentHandler)

			token := tc.setupAuth(ts)
			url := "/incidents/" + tc.incidentID + "/respond"
			var resp *TestResponse
			if token == "" {
				resp = ts.MakeRequest(http.MethodPost, url, tc.body)
			} else {
				resp = ts.MakeAuthenticatedRequest(http.MethodPost, url, tc.body, token)
			}
			tc.checkResponse(t, resp)
		})
	}
}
