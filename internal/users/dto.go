package users

import (
	"time"

	"github.com/witpeek/helpers"
	db "github.com/witpeek/internal/db/sqlc"
)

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
	Latitude          float64            `json:"latitude"`
	Longitude         float64            `json:"longitude"`
	CreatedAt         time.Time          `json:"createdAt"`
	UpdatedAt         time.Time          `json:"updatedAt"`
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
		FirstName:         helpers.PGTextToStringOrNil(u.FirstName),
		LastName:          helpers.PGTextToStringOrNil(u.LastName),
		ProfileType:       u.ProfileType,
		Username:          helpers.PGTextToStringOrNil(u.Username),
		CreatedAt:         u.CreatedAt,
		UpdatedAt:         u.UpdatedAt,
		LocationEnabled:   u.LocationEnabled,
		Latitude:          u.Latitude,
		Longitude:         u.Longitude,
	}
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
