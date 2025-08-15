package validations_test

import (
	"testing"

	"github.com/witpeek/helpers/validations"
	"github.com/witpeek/helpers/validator"
)

func TestValidatePhoneNumber(t *testing.T) {
	tests := []struct {
		name          string
		phoneNumber   string
		dialCode      string
		expectInvalid bool
	}{
		// Valid US numbers
		{
			name:          "Valid US number",
			phoneNumber:   "4155552671",
			dialCode:      "+1",
			expectInvalid: false,
		},
		{
			name:          "Valid US number with formatting",
			phoneNumber:   "(415) 555-2671",
			dialCode:      "+1",
			expectInvalid: false,
		},

		// Valid Canada numbers (shares +1)
		{
			name:          "Valid Canada number",
			phoneNumber:   "4165551234",
			dialCode:      "+1",
			expectInvalid: false},
		{
			name:          "Valid Canada number formatted",
			phoneNumber:   "(416) 555-1234",
			dialCode:      "+1",
			expectInvalid: false,
		},

		// Valid Nigeria numbers
		{
			name:          "Valid Nigeria number",
			phoneNumber:   "8031234567",
			dialCode:      "+234",
			expectInvalid: false,
		},
		{
			name:          "Valid Nigeria number with leading zero",
			phoneNumber:   "08031234567",
			dialCode:      "+234",
			expectInvalid: false,
		},

		// Invalid numbers
		{
			name:          "Invalid number wrong country",
			phoneNumber:   "8031234567",
			dialCode:      "+1",
			expectInvalid: true,
		},
		{
			name:          "Empty phone number",
			phoneNumber:   "",
			dialCode:      "+1",
			expectInvalid: true,
		},
		{
			name:          "Empty dial code",
			phoneNumber:   "4155552671",
			dialCode:      "",
			expectInvalid: true,
		},
		{
			name:          "Invalid dial code format",
			phoneNumber:   "4155552671",
			dialCode:      "abc",
			expectInvalid: true,
		},
		{
			name:          "Invalid dial code",
			phoneNumber:   "4155552671",
			dialCode:      "+999",
			expectInvalid: true,
		},

		// Valid UK number
		{
			name:          "Valid UK number",
			phoneNumber:   "02079460056",
			dialCode:      "+44",
			expectInvalid: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v := validator.New()
			validations.ValidatePhoneNumber(v, tc.phoneNumber, tc.dialCode)

			if tc.expectInvalid && v.Valid() {
				t.Errorf("expected errors but got none")
			}
			if !tc.expectInvalid && !v.Valid() {
				t.Errorf("expected no errors but got: %v", v.Errors)
			}
		})
	}
}
