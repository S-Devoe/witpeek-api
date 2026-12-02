package users

import (
	"time"

	"github.com/witpeek/helpers"
	db "github.com/witpeek/internal/db/sqlc"
)

// MedicalInfoResponse is the response DTO for medical info
type MedicalInfoResponse struct {
	ID                string   `json:"id" example:"01JD3QC7H2M9V4P6X8B1N3R5TS"`
	BloodType         *string  `json:"bloodType,omitempty" example:"O+"`
	Allergies         []string `json:"allergies,omitempty" example:"penicillin"`
	Medications       []string `json:"medications,omitempty" example:"ventolin"`
	MedicalConditions []string `json:"medicalConditions,omitempty" example:"asthma"`
	EmergencyNotes    *string  `json:"emergencyNotes,omitempty" example:"Inhaler in left jacket pocket"`
	OrganDonor        *bool    `json:"organDonor,omitempty" example:"false"`
	ClinicName        *string  `json:"clinicName,omitempty" example:"Lagoon Hospital"`
	ClinicPhone       *string  `json:"clinicPhone,omitempty" example:"+2348031112222"`
	ShareInfo         bool     `json:"shareInfo" example:"true"`
	CreatedAt         *string  `json:"createdAt,omitempty" example:"2026-11-01T09:00:00Z"`
	UpdatedAt         *string  `json:"updatedAt,omitempty" example:"2026-11-20T09:00:00Z"`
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
	ID                  string               `json:"id" example:"01JD3Q9ZK8V7TQ4XG2N6M5R1HB"`
	Name                *string              `json:"name" example:"Ada Obi"`
	PhoneNumber         string               `json:"phoneNumber" example:"8031234567"`
	CountryDialCode     string               `json:"countryDialCode" example:"+234"`
	Country             string               `json:"country" example:"NG"`
	IsAccountVerified   bool                 `json:"isAccountVerified" example:"true"`
	IsSuspended         bool                 `json:"isSuspended" example:"false"`
	ImageUrl            *string              `json:"imageUrl" example:"https://res.cloudinary.com/demo/image/upload/users/01JD3Q9ZK8V7TQ4XG2N6M5R1HB/avatar_1764579600.jpg"`
	FullPhoneNumber     string               `json:"fullPhoneNumber" example:"+2348031234567"`
	Email               *string              `json:"email" example:"ada@example.com"`
	FirstName           *string              `json:"firstName" example:"Ada"`
	LastName            *string              `json:"lastName" example:"Obi"`
	Username            *string              `json:"username" example:"adaobi"`
	ProfileType         db.UserProfileType   `json:"profileType" example:"civilian"`
	LocationEnabled     bool                 `json:"locationEnabled" example:"true"`
	Latitude            float64              `json:"latitude" example:"6.5244"`
	Longitude           float64              `json:"longitude" example:"3.3792"`
	ResponseCount       int32                `json:"responseCount" example:"2"`
	TrustedContactCount int32                `json:"trustedContactCount" example:"3"`
	PostCount           int32                `json:"postCount" example:"12"`
	LikesCount          int32                `json:"likesCount" example:"48"`
	MedicalInfo         *MedicalInfoResponse `json:"medicalInfo,omitempty"`
	// PendingEmail is set when an email change is waiting for the OTP sent to
	// the new address (POST /users/me/email/verify). Email stays unchanged
	// until then.
	PendingEmail *string   `json:"pendingEmail,omitempty" example:"ada.new@example.com"`
	CreatedAt    time.Time `json:"createdAt" example:"2026-11-01T09:00:00Z"`
	UpdatedAt    time.Time `json:"updatedAt" example:"2026-12-01T09:00:00Z"`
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
	BloodType         string    `json:"bloodType" example:"O+" validate:"omitempty,oneof=A+ A- B+ B- AB+ AB- O+ O-"`
	Allergies         *[]string `json:"allergies" example:"penicillin" validate:"omitempty,dive,min=1,max=100"`
	Medications       *[]string `json:"medications" example:"ventolin" validate:"omitempty,dive,min=1,max=100"`
	MedicalConditions *[]string `json:"medicalConditions" example:"asthma" validate:"omitempty,dive,min=1,max=100"`
	EmergencyNotes    *string   `json:"emergencyNotes" example:"Inhaler in left jacket pocket" validate:"omitempty,max=2000"`
	OrganDonor        bool      `json:"organDonor" example:"false"`
	ClinicName        *string   `json:"clinicName" example:"Lagoon Hospital" validate:"omitempty,max=255"`
	ClinicPhone       *string   `json:"clinicPhone" example:"+2348031112222" validate:"omitempty,min=7,max=20"`
	// ShareInfo makes this medical info visible on the user's public profile
	// (GET /users/{id}) and on their incidents, so responders can see it.
	ShareInfo bool `json:"shareInfo" example:"true"`
}

// OtherUserProfileResponse is another user's public profile (GET /users/{id}).
// MedicalInfo is included only when that user has shareInfo enabled.
type OtherUserProfileResponse struct {
	ID                  string               `json:"id" example:"01JD3Q9ZK8V7TQ4XG2N6M5R1HB"`
	Name                *string              `json:"name" example:"Ada Obi"`
	FirstName           *string              `json:"firstName" example:"Ada"`
	LastName            *string              `json:"lastName" example:"Obi"`
	Username            *string              `json:"username" example:"adaobi"`
	ProfileType         db.UserProfileType   `json:"profileType" example:"civilian"`
	ImageUrl            *string              `json:"imageUrl" example:"https://res.cloudinary.com/demo/image/upload/avatar.jpg"`
	ResponseCount       int32                `json:"responseCount" example:"2"`
	TrustedContactCount int32                `json:"trustedContactCount" example:"3"`
	PostCount           int32                `json:"postCount" example:"12"`
	LikesCount          int32                `json:"likesCount" example:"48"`
	CreatedAt           time.Time            `json:"createdAt" example:"2026-11-01T09:00:00Z"`
	UpdatedAt           time.Time            `json:"updatedAt" example:"2026-12-01T09:00:00Z"`
	IsFollowing         bool                 `json:"isFollowing" example:"true"`
	IsTrustedContact    bool                 `json:"isTrustedContact" example:"false"`
	MedicalInfo         *MedicalInfoResponse `json:"medicalInfo,omitempty"`
}

// ToOtherUserProfileResponse maps the profile row; the medical columns are
// only non-NULL when the user shares their medical info.
func ToOtherUserProfileResponse(r db.GetAnotherUserProfileRow) OtherUserProfileResponse {
	resp := OtherUserProfileResponse{
		ID:                  r.ID,
		Name:                helpers.PGTextToStringOrNil(r.Name),
		FirstName:           helpers.PGTextToStringOrNil(r.FirstName),
		LastName:            helpers.PGTextToStringOrNil(r.LastName),
		Username:            helpers.PGTextToStringOrNil(r.Username),
		ProfileType:         r.ProfileType,
		ImageUrl:            helpers.PGTextToStringOrNil(r.ImageUrl),
		ResponseCount:       r.ResponseCount,
		TrustedContactCount: r.TrustedContactCount,
		PostCount:           r.PostCount,
		LikesCount:          r.LikesCount,
		CreatedAt:           r.CreatedAt,
		UpdatedAt:           r.UpdatedAt,
		IsFollowing:         r.IsFollowing,
		IsTrustedContact:    r.IsTrustedContact,
	}
	if r.MedicalInfoID.Valid && r.ShareInfo.Valid && r.ShareInfo.Bool {
		resp.MedicalInfo = ToMedicalInfoResponse(db.MedicalInfo{
			ID:                r.MedicalInfoID.String,
			UserID:            r.ID,
			BloodType:         r.BloodType,
			Allergies:         r.Allergies,
			Medications:       r.Medications,
			MedicalConditions: r.MedicalConditions,
			EmergencyNotes:    r.EmergencyNotes,
			OrganDonor:        r.OrganDonor,
			ClinicName:        r.ClinicName,
			ClinicPhone:       r.ClinicPhone,
			ShareInfo:         r.ShareInfo,
			CreatedAt:         r.MedicalCreatedAt,
			UpdatedAt:         r.MedicalUpdatedAt,
		})
	}
	return resp
}
