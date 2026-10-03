package users

import (
	"fmt"
	"strings"

	"github.com/gofiber/fiber/v3"
	"github.com/oklog/ulid/v2"
	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
	db "github.com/witpeek/internal/db/sqlc"
)

func ValidateEmail(v *validator.Validator, email string) {
	v.Check(email != "", "please enter a valid email")
	v.Check(validator.Matches(email, validator.EmailRegex), "please enter a valid email address")

}

type CreateUserRequest struct {
	PhoneNumber     string `json:"phoneNumber"`
	CountryDialCode string `json:"countryDialCode"`
	Country         string `json:"country"`
	Email           string `json:"email"`
}

func validateCreateUserRequest(v *validator.Validator, user *CreateUserRequest) {
	v.Check(user.Country != "", "country must be provided")
	v.Check(user.PhoneNumber != "", "phone number must be provided")
	v.Check(user.CountryDialCode != "", "country dial code must be provided")
	validations.ValidatePhoneNumber(v, user.PhoneNumber, user.CountryDialCode)
	validations.ValidateEmail(v, user.Email)
}

type UpdateUserRequest struct {
	FirstName   *string                   `json:"firstName" example:"John"`
	LastName    *string                   `json:"lastName" example:"Doe"`
	Username    *string                   `json:"username" example:"johndoe123"`
	ProfileType *db.UserProfileType       `json:"profileType" example:"civilian or responder"`
	ImageUrl    *string                   `json:"imageUrl" example:"https://example.com/image.jpg"`
	Email       *string                   `json:"email" example:"john.doe@example.com"`
	Medicals    *UpsertMedicalInfoRequest `json:"medicals,omitempty"`
}

func validateUpdateUserRequest(v *validator.Validator, user *UpdateUserRequest) {

	if user.FirstName != nil {
		v.Check(*user.FirstName != "", "first name must not be empty")
		v.Check(len(*user.FirstName) <= 50, "first name must not exceed 50 characters")
	}
	if user.LastName != nil {
		v.Check(*user.LastName != "", "last name must not be empty")
		v.Check(len(*user.LastName) <= 50, "last name must not exceed 50 characters")
	}
	if user.Username != nil {
		v.Check(*user.Username != "", "username must not be empty")
		v.Check(len(*user.Username) <= 30, "username must not exceed 30 characters")
		v.Check(validator.UsernameRX.MatchString(*user.Username), "username can only contain letters, numbers, and underscores")
	}
	if user.ImageUrl != nil {
		v.Check(*user.ImageUrl != "", "image URL must not be empty")
		v.Check(validations.IsValidURL(*user.ImageUrl), "image URL is not valid, e.g https://www.example.com")
	}
	if user.Email != nil {
		ValidateEmail(v, *user.Email)
	}
	if user.ProfileType != nil {
		validProfileTypes := map[db.UserProfileType]bool{
			db.UserProfileTypeCivilian:  true,
			db.UserProfileTypeResponder: true,
		}
		if _, ok := validProfileTypes[*user.ProfileType]; !ok {
			v.Check(false, "profileType must be one of 'civilian' or 'responder'")
		}

	}

	if user.Medicals != nil {
		validateUpsertMedicalInfoRequest(v, user.Medicals)
	}
}

func validateUpsertMedicalInfoRequest(v *validator.Validator, medicals *UpsertMedicalInfoRequest) {

	validBloodTypes := map[string]bool{
		"A+": true, "A-": true,
		"B+": true, "B-": true,
		"AB+": true, "AB-": true,
		"O+": true, "O-": true,
	}
	if medicals.BloodType != "" {
		if _, ok := validBloodTypes[medicals.BloodType]; !ok {
			v.Check(false, "bloodType must be one of 'A+', 'A-', 'B+', 'B-', 'AB+', 'AB-', 'O+', or 'O-'")
		}
	}

	if medicals.Allergies != nil {
		for i, allergy := range *medicals.Allergies {
			if allergy == "" {
				v.Check(false, fmt.Sprintf("allergy at index %d must not be empty", i))
			}
			if len(allergy) > 100 {
				v.Check(false, fmt.Sprintf("allergy at index %d must not exceed 100 characters", i))
			}
		}
	}

	if medicals.Medications != nil {
		for i, medication := range *medicals.Medications {
			if medication == "" {
				v.Check(false, fmt.Sprintf("medication at index %d must not be empty", i))
			}
			if len(medication) > 100 {
				v.Check(false, fmt.Sprintf("medication at index %d must not exceed 100 characters", i))
			}
		}
	}

	if medicals.MedicalConditions != nil {
		for i, condition := range *medicals.MedicalConditions {
			if condition == "" {
				v.Check(false, fmt.Sprintf("medical condition at index %d must not be empty", i))
			}
			if len(condition) > 100 {
				v.Check(false, fmt.Sprintf("medical condition at index %d must not exceed 100 characters", i))
			}
		}
	}

	if medicals.EmergencyNotes != nil {
		v.Check(len(*medicals.EmergencyNotes) <= 2000, "emergency notes must not exceed 2000 characters")
	}

	if medicals.ClinicName != nil {
		v.Check(*medicals.ClinicName != "", "clinic name must not be empty if provided")
		v.Check(len(*medicals.ClinicName) <= 255, "clinic name must not exceed 255 characters")
	}

	if medicals.ClinicPhone != nil {
		v.Check(*medicals.ClinicPhone != "", "clinic phone must not be empty if provided")
		v.Check(len(*medicals.ClinicPhone) >= 7, "clinic phone must be at least 7 characters")
		v.Check(len(*medicals.ClinicPhone) <= 20, "clinic phone must not exceed 20 characters")
	}

}

type UpdateUserLocationRequest struct {
	Latitude  float64 `json:"latitude" example:"37.7749"`
	Longitude float64 `json:"longitude" example:"-122.4194"`
}

type UpdateUserLocationResponse struct {
	Message string `json:"message" example:"User location updated successfully"`
}

func validateUpdateUserLocationRequest(v *validator.Validator, user *UpdateUserLocationRequest) {
	v.Check(user.Latitude >= -90 && user.Latitude <= 90, "latitude must be between -90 and 90")
	v.Check(user.Longitude >= -180 && user.Longitude <= 180, "longitude must be between -180 and 180")
}

type GetNearbyUsersQuery struct {
	Latitude  float64 `query:"latitude"`
	Longitude float64 `query:"longitude"`
	Limit     int32   `query:"limit"`
	Page      int32   `query:"page"`
}

func validateGetUsersByLocationQuery(v *validator.Validator, query *GetNearbyUsersQuery) {
	v.Check(query.Latitude >= -90 && query.Latitude <= 90, "latitude must be between -90 and 90")
	v.Check(query.Longitude >= -180 && query.Longitude <= 180, "longitude must be between -180 and 180")
	v.Check(query.Limit > 0, "limit must be a positive integer")
	v.Check(query.Page > 0, "page must be a positive integer")
	if query.Limit > 100 {
		v.Check(false, "limit cannot exceed 100")
	}
	if query.Page > 100 {
		v.Check(false, "page cannot exceed 100")
	}

}

type SearchUsersQuery struct {
	Query string `query:"q"`
	Limit int32  `query:"limit"`
	Page  int32  `query:"page"`
}

func validateSearchUsersQuery(v *validator.Validator, query *SearchUsersQuery) {
	q := strings.TrimSpace(query.Query)
	v.Check(q != "", "q (search term) must be provided")
	v.Check(len(q) <= 50, "q must not exceed 50 characters")
	// Limit and page are optional; the pagination helper applies defaults.
	// Only reject explicit out-of-range values.
	if query.Limit < 0 {
		v.Check(false, "limit must be a positive integer")
	}
	if query.Limit > 100 {
		v.Check(false, "limit cannot exceed 100")
	}
	if query.Page < 0 {
		v.Check(false, "page must be a positive integer")
	}
}

func validateUserIDParam(v *validator.Validator, c fiber.Ctx) {
	id := c.Params("id")
	v.Check(id != "", "id must be provided")
	_, err := ulid.Parse(id)
	v.Check(err == nil, "invalid id provided, id must be a ULID")
}
