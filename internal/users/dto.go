package users

import (
	"time"

	"github.com/witpeek/helpers"
	db "github.com/witpeek/internal/db/sqlc"
)

// MedicalInfoResponse is the response DTO for medical info
type MedicalInfoResponse struct {
	ID                string   `json:"id"`
	BloodType         *string  `json:"bloodType,omitempty"`
	Allergies         []string `json:"allergies,omitempty"`
	Medications       []string `json:"medications,omitempty"`
	MedicalConditions []string `json:"medicalConditions,omitempty"`
	EmergencyNotes    *string  `json:"emergencyNotes,omitempty"`
	OrganDonor        *bool    `json:"organDonor,omitempty"`
	ClinicName        *string  `json:"clinicName,omitempty"`
	ClinicPhone       *string  `json:"clinicPhone,omitempty"`
	ShareInfo         bool     `json:"shareInfo"`
	CreatedAt         *string  `json:"createdAt,omitempty"`
	UpdatedAt         *string  `json:"updatedAt,omitempty"`
}

// ToMedicalInfoResponse converts a db.MedicalInfo to a MedicalInfoResponse
func ToMedicalInfoResponse(m db.MedicalInfo) *MedicalInfoResponse {
	resp := &MedicalInfoResponse{
		ID:                m.ID,
		Allergies:         m.Allergies,
		Medications:       m.Medications,
		MedicalConditions: m.MedicalConditions,
	}

	if m.BloodType.Valid {
		resp.BloodType = &m.BloodType.String
	}
	if m.EmergencyNotes.Valid {
		resp.EmergencyNotes = &m.EmergencyNotes.String
	}
	if m.OrganDonor.Valid {
		resp.OrganDonor = &m.OrganDonor.Bool
	}
	if m.ClinicName.Valid {
		resp.ClinicName = &m.ClinicName.String
	}
	if m.ClinicPhone.Valid {
		resp.ClinicPhone = &m.ClinicPhone.String
	}
	if m.ShareInfo.Valid {
		resp.ShareInfo = m.ShareInfo.Bool
	}
	if m.CreatedAt.Valid {
		t := m.CreatedAt.Time.Format("2006-01-02T15:04:05Z07:00")
		resp.CreatedAt = &t
	}
	if m.UpdatedAt.Valid {
		t := m.UpdatedAt.Time.Format("2006-01-02T15:04:05Z07:00")
		resp.UpdatedAt = &t
	}

	return resp
}

// Struct shown to the user themselves
type UserResponse struct {
	ID                string             `json:"id"`
	Name              *string            `json:"name"`
	PhoneNumber       string             `json:"phoneNumber"`
	CountryDialCode   string             `json:"countryDialCode"`
	Country           string             `json:"country"`
	IsAccountVerified bool               `json:"isAccountVerified"`
	IsSuspended       bool               `json:"isSuspended"`
	ImageUrl          *string            `json:"imageUrl"`
	FullPhoneNumber   string             `json:"fullPhoneNumber"`
	Email             *string            `json:"email"`
	FirstName         *string            `json:"firstName"`
	LastName          *string            `json:"lastName"`
	Username          *string            `json:"username"`
	ProfileType       db.UserProfileType `json:"profileType"`
	LocationEnabled   bool               `json:"locationEnabled"`
	CreatedAt         time.Time          `json:"createdAt"`
	UpdatedAt         time.Time          `json:"updatedAt"`
}

type UserResponseWithLocation struct {
	ID                  string               `json:"id"`
	Name                *string              `json:"name"`
	PhoneNumber         string               `json:"phoneNumber"`
	CountryDialCode     string               `json:"countryDialCode"`
	Country             string               `json:"country"`
	IsAccountVerified   bool                 `json:"isAccountVerified"`
	IsSuspended         bool                 `json:"isSuspended"`
	ImageUrl            *string              `json:"imageUrl"`
	FullPhoneNumber     string               `json:"fullPhoneNumber"`
	Email               *string              `json:"email"`
	FirstName           *string              `json:"firstName"`
	LastName            *string              `json:"lastName"`
	Username            *string              `json:"username"`
	ProfileType         db.UserProfileType   `json:"profileType"`
	LocationEnabled     bool                 `json:"locationEnabled"`
	Latitude            float64              `json:"latitude"`
	Longitude           float64              `json:"longitude"`
	ResponseCount       int32                `json:"responseCount"`
	TrustedContactCount int32                `json:"trustedContactCount"`
	PostCount           int32                `json:"postCount"`
	LikesCount          int32                `json:"likesCount"`
	MedicalInfo         *MedicalInfoResponse `json:"medicalInfo,omitempty"`
	// PendingEmail is set when an email change is waiting for the OTP sent to
	// the new address (POST /users/me/email/verify). Email stays unchanged
	// until then.
	PendingEmail *string   `json:"pendingEmail,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// Struct shown to other users — phone number info is removed
type PublicUserResponse struct {
	ID          string              `json:"id"`
	Name        *string             `json:"name"`
	Country     string              `json:"country"`
	IsSuspended bool                `json:"isSuspended"`
	ImageUrl    *string             `json:"imageUrl"`
	FirstName   *string             `json:"firstName"`
	LastName    *string             `json:"lastName"`
	Username    *string             `json:"username"`
	ProfileType *db.UserProfileType `json:"profileType"`
	CreatedAt   time.Time           `json:"createdAt"`
	UpdatedAt   time.Time           `json:"updatedAt"`
}

func ToUserResponse(u db.User) UserResponse {
	return UserResponse{
		ID:                u.ID,
		Name:              helpers.PGTextToStringOrNil(u.Name),
		PhoneNumber:       u.PhoneNumber,
		CountryDialCode:   u.CountryDialCode,
		Country:           u.Country,
		IsAccountVerified: u.IsAccountVerified,
		IsSuspended:       u.IsSuspended,
		ImageUrl:          helpers.PGTextToStringOrNil(u.ImageUrl),
		FullPhoneNumber:   u.FullPhoneNumber,
		Email:             helpers.PGTextToStringOrNil(u.Email),
		LocationEnabled:   u.LocationEnabled,
		FirstName:         helpers.PGTextToStringOrNil(u.FirstName),
		LastName:          helpers.PGTextToStringOrNil(u.LastName),
		Username:          helpers.PGTextToStringOrNil(u.Username),
		ProfileType:       u.ProfileType,
		CreatedAt:         u.CreatedAt,
		UpdatedAt:         u.UpdatedAt,
	}
}

func ToPublicUserResponse(u db.User) PublicUserResponse {
	return PublicUserResponse{
		ID:          u.ID,
		Name:        helpers.PGTextToStringOrNil(u.Name),
		Country:     u.Country,
		IsSuspended: u.IsSuspended,
		ImageUrl:    helpers.PGTextToStringOrNil(u.ImageUrl),
		Username:    helpers.PGTextToStringOrNil(u.Username),
		FirstName:   helpers.PGTextToStringOrNil(u.FirstName),
		LastName:    helpers.PGTextToStringOrNil(u.LastName),
		ProfileType: &u.ProfileType,
		CreatedAt:   u.CreatedAt,
		UpdatedAt:   u.UpdatedAt,
	}
}

func ToLoggedInUserResponse(u db.GetUserByIdOrEmailorFullPhoneNumberRow) UserResponseWithLocation {
	return UserResponseWithLocation{
		ID:                  u.ID,
		Name:                helpers.PGTextToStringOrNil(u.Name),
		PhoneNumber:         u.PhoneNumber,
		CountryDialCode:     u.CountryDialCode,
		Country:             u.Country,
		IsAccountVerified:   u.IsAccountVerified,
		IsSuspended:         u.IsSuspended,
		ImageUrl:            helpers.PGTextToStringOrNil(u.ImageUrl),
		FullPhoneNumber:     u.FullPhoneNumber,
		Email:               helpers.PGTextToStringOrNil(u.Email),
		FirstName:           helpers.PGTextToStringOrNil(u.FirstName),
		LastName:            helpers.PGTextToStringOrNil(u.LastName),
		ProfileType:         u.ProfileType,
		Username:            helpers.PGTextToStringOrNil(u.Username),
		CreatedAt:           u.CreatedAt,
		UpdatedAt:           u.UpdatedAt,
		LocationEnabled:     u.LocationEnabled,
		Latitude:            u.Latitude,
		Longitude:           u.Longitude,
		ResponseCount:       u.ResponseCount,
		TrustedContactCount: u.TrustedContactCount,
		PostCount:           u.PostCount,
		LikesCount:          u.LikesCount,
	}
}

// ToLoggedInUserWithMedicalResponse converts a GetLoggedInUserWithMedicalInfoRow to UserResponseWithLocation
func ToLoggedInUserWithMedicalResponse(u db.GetLoggedInUserWithMedicalInfoRow) UserResponseWithLocation {
	resp := UserResponseWithLocation{
		ID:                  u.ID,
		Name:                helpers.PGTextToStringOrNil(u.Name),
		PhoneNumber:         u.PhoneNumber,
		CountryDialCode:     u.CountryDialCode,
		Country:             u.Country,
		IsAccountVerified:   u.IsAccountVerified,
		IsSuspended:         u.IsSuspended,
		ImageUrl:            helpers.PGTextToStringOrNil(u.ImageUrl),
		FullPhoneNumber:     u.FullPhoneNumber,
		Email:               helpers.PGTextToStringOrNil(u.Email),
		FirstName:           helpers.PGTextToStringOrNil(u.FirstName),
		LastName:            helpers.PGTextToStringOrNil(u.LastName),
		ProfileType:         u.ProfileType,
		Username:            helpers.PGTextToStringOrNil(u.Username),
		CreatedAt:           u.CreatedAt,
		UpdatedAt:           u.UpdatedAt,
		LocationEnabled:     u.LocationEnabled,
		Latitude:            u.Latitude,
		Longitude:           u.Longitude,
		ResponseCount:       u.ResponseCount,
		TrustedContactCount: u.TrustedContactCount,
		PostCount:           u.PostCount,
		LikesCount:          u.LikesCount,
	}

	// Include medical info if it exists (MedicalInfoID will be valid when LEFT JOIN finds a row)
	if u.MedicalInfoID.Valid {
		resp.MedicalInfo = &MedicalInfoResponse{
			ID:                u.MedicalInfoID.String,
			Allergies:         u.Allergies,
			Medications:       u.Medications,
			MedicalConditions: u.MedicalConditions,
		}
		if u.BloodType.Valid {
			resp.MedicalInfo.BloodType = &u.BloodType.String
		}
		if u.EmergencyNotes.Valid {
			resp.MedicalInfo.EmergencyNotes = &u.EmergencyNotes.String
		}
		if u.OrganDonor.Valid {
			resp.MedicalInfo.OrganDonor = &u.OrganDonor.Bool
		}
		if u.ClinicName.Valid {
			resp.MedicalInfo.ClinicName = &u.ClinicName.String
		}
		if u.ClinicPhone.Valid {
			resp.MedicalInfo.ClinicPhone = &u.ClinicPhone.String
		}
		if u.ShareInfo.Valid {
			resp.MedicalInfo.ShareInfo = u.ShareInfo.Bool
		}
		if u.MedicalCreatedAt.Valid {
			t := u.MedicalCreatedAt.Time.Format("2006-01-02T15:04:05Z07:00")
			resp.MedicalInfo.CreatedAt = &t
		}
		if u.MedicalUpdatedAt.Valid {
			t := u.MedicalUpdatedAt.Time.Format("2006-01-02T15:04:05Z07:00")
			resp.MedicalInfo.UpdatedAt = &t
		}
	}

	return resp
}

func ToUserResponseList(users []db.User) []UserResponse {
	responses := make([]UserResponse, 0, len(users))
	for _, u := range users {
		responses = append(responses, ToUserResponse(u))
	}
	return responses
}

func ToPublicUserResponseList(users []db.User) []PublicUserResponse {
	responses := make([]PublicUserResponse, 0, len(users))
	for _, u := range users {
		responses = append(responses, ToPublicUserResponse(u))
	}
	return responses
}

// NearbyUserResponse is the response for nearby users with live status
type NearbyUserResponse struct {
	ID          string             `json:"id"`
	FirstName   *string            `json:"firstName"`
	LastName    *string            `json:"lastName"`
	Username    *string            `json:"username"`
	Name        *string            `json:"name"`
	ProfileType db.UserProfileType `json:"profileType"`
	ImageUrl    *string            `json:"imageUrl"`
	Country     string             `json:"country"`
	IsFollowing bool               `json:"isFollowing"`
	IsLive      bool               `json:"isLive"`
	StreamID    *string            `json:"streamId,omitempty"`
	Latitude    float64            `json:"latitude,omitempty"`
	Longitude   float64            `json:"longitude,omitempty"`
}

// ToNearbyUserResponse converts a GetNearbyUsersRow to NearbyUserResponse
func ToNearbyUserResponse(u db.GetNearbyUsersRow, isLive bool, streamID string) NearbyUserResponse {
	var streamIDPtr *string
	if isLive && streamID != "" {
		streamIDPtr = &streamID
	}

	return NearbyUserResponse{
		ID:          u.ID,
		FirstName:   helpers.PGTextToStringOrNil(u.FirstName),
		LastName:    helpers.PGTextToStringOrNil(u.LastName),
		Username:    helpers.PGTextToStringOrNil(u.Username),
		Name:        helpers.PGTextToStringOrNil(u.Name),
		ProfileType: u.ProfileType,
		ImageUrl:    helpers.PGTextToStringOrNil(u.ImageUrl),
		Country:     u.Country,
		IsFollowing: u.IsFollowing,
		IsLive:      isLive,
		StreamID:    streamIDPtr,
		Latitude:    u.Latitude,
		Longitude:   u.Longitude,
	}
}

// SearchUserResponse is a single result of the user-search endpoint.
type SearchUserResponse struct {
	ID          string             `json:"id"`
	Name        *string            `json:"name"`
	FirstName   *string            `json:"firstName"`
	LastName    *string            `json:"lastName"`
	Username    *string            `json:"username"`
	ProfileType db.UserProfileType `json:"profileType"`
	ImageUrl    *string            `json:"imageUrl"`
	Country     string             `json:"country"`
	IsFollowing bool               `json:"isFollowing"`
	IsLive      bool               `json:"isLive"`
	StreamID    *string            `json:"streamId,omitempty"`
}

// ToSearchUserResponse converts a SearchUsersRow (+ live status) to the DTO.
func ToSearchUserResponse(u db.SearchUsersRow, isLive bool, streamID string) SearchUserResponse {
	var streamIDPtr *string
	if isLive && streamID != "" {
		streamIDPtr = &streamID
	}

	return SearchUserResponse{
		ID:          u.ID,
		Name:        helpers.PGTextToStringOrNil(u.Name),
		FirstName:   helpers.PGTextToStringOrNil(u.FirstName),
		LastName:    helpers.PGTextToStringOrNil(u.LastName),
		Username:    helpers.PGTextToStringOrNil(u.Username),
		ProfileType: u.ProfileType,
		ImageUrl:    helpers.PGTextToStringOrNil(u.ImageUrl),
		Country:     u.Country,
		IsFollowing: u.IsFollowing,
		IsLive:      isLive,
		StreamID:    streamIDPtr,
	}
}

type UpsertMedicalInfoRequest struct {
	BloodType         string    `json:"bloodType" validate:"omitempty,oneof=A+ A- B+ B- AB+ AB- O+ O-"`
	Allergies         *[]string `json:"allergies" validate:"omitempty,dive,min=1,max=100"`
	Medications       *[]string `json:"medications" validate:"omitempty,dive,min=1,max=100"`
	MedicalConditions *[]string `json:"medicalConditions" validate:"omitempty,dive,min=1,max=100"`
	EmergencyNotes    *string   `json:"emergencyNotes" validate:"omitempty,max=2000"`
	OrganDonor        bool      `json:"organDonor"`
	ClinicName        *string   `json:"clinicName" validate:"omitempty,max=255"`
	ClinicPhone       *string   `json:"clinicPhone" validate:"omitempty,min=7,max=20"`
	ShareInfo         bool      `json:"shareInfo"`
}
