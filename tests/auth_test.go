package tests

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/witpeek/internal/users"
)

func generateValidNigerianPhoneNumber() string {

	prefix := "803"
	// Fixed part of subscriber number (first 3 digits after prefix)
	subscriberPrefix := fmt.Sprintf("%03d", rand.Intn(1000)) // Keep this part stable or randomize if needed

	// Random last 4 digits
	lastFour := fmt.Sprintf("%04d", rand.Intn(10000))

	// Combine all parts
	return fmt.Sprintf("%s%s%s", prefix, subscriberPrefix, lastFour)
}

func TestRegisterUser(t *testing.T) {
	// Generate unique phone number for this test
	uniquePhone := generateValidNigerianPhoneNumber()
	fmt.Printf("Generated phone number: %s\n", uniquePhone)

	tests := []struct {
		name       string
		body       interface{}
		statusCode int
		checkBody  bool
	}{
		{
			name: "Valid registration",
			body: users.CreateUserRequest{
				PhoneNumber:     uniquePhone,
				CountryDialCode: "+234",
				Country:         "Nigeria",
			},
			statusCode: 201,
			checkBody:  true,
		},
		{
			name: "Missing phone number",
			body: users.CreateUserRequest{
				CountryDialCode: "+1",
				Country:         "US",
			},
			statusCode: 422, // API returns 422 for validation errors
			checkBody:  false,
		},
		{
			name: "Missing country dial code",
			body: users.CreateUserRequest{
				PhoneNumber: "5551234567",
				Country:     "US",
			},
			statusCode: 422, // API returns 422 for validation errors
			checkBody:  false,
		},
		{
			name: "Missing country",
			body: users.CreateUserRequest{
				PhoneNumber:     "5551234567",
				CountryDialCode: "+1",
			},
			statusCode: 422, // API returns 422 for validation errors
			checkBody:  false,
		},
		{
			name: "Invalid phone number",
			body: users.CreateUserRequest{
				PhoneNumber:     "invalid",
				CountryDialCode: "+1",
				Country:         "US",
			},
			statusCode: 422, // API returns 422 for validation errors
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jsonBody, err := json.Marshal(tt.body)
			require.NoError(t, err)

			req, err := http.NewRequest("POST", "/api/v1/auth/register-user", bytes.NewBuffer(jsonBody))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)

			// Debug: Print response body for debugging
			if tt.name == "Valid registration" {
				bodyBytes, _ := io.ReadAll(resp.Body)
				fmt.Printf("Response Status: %d, Body: %s\n", resp.StatusCode, string(bodyBytes))
				resp.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
			}

			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				type WrappedResponse struct {
					Message    string             `json:"message"`
					StatusCode int                `json:"statusCode"`
					Success    bool               `json:"success"`
					Data       users.UserResponse `json:"data"`
				}
				var response WrappedResponse
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				require.NotEmpty(t, response.Data.ID)
				require.Equal(t, uniquePhone, response.Data.PhoneNumber)
				require.Equal(t, "+234", response.Data.CountryDialCode)
				require.Equal(t, "Nigeria", response.Data.Country)
				require.False(t, response.Data.IsPhoneNumberVerified)
			}
		})
	}
}

/*
func TestRequestLoginOtp(t *testing.T) {
	// First create and verify a user
	user := createTestUser(t)
	_, err := testDeps.Store.VerifyUserByPhoneNumber(context.Background(), user.FullPhoneNumber)
	require.NoError(t, err)

	tests := []struct {
		name       string
		body       interface{}
		statusCode int
	}{
		{
			name: "Valid OTP request",
			body: auth.LoginOtpRequest{
				PhoneNumber:     user.PhoneNumber,
				CountryDialCode: user.CountryDialCode,
			},
			statusCode: 200,
		},
		{
			name: "Missing phone number",
			body: auth.LoginOtpRequest{
				CountryDialCode: "+1",
			},
			statusCode: 422,
		},
		{
			name: "Missing country dial code",
			body: auth.LoginOtpRequest{
				PhoneNumber: user.PhoneNumber,
			},
			statusCode: 422,
		},
		{
			name: "Invalid phone number",
			body: auth.LoginOtpRequest{
				PhoneNumber:     "invalid",
				CountryDialCode: "+1",
			},
			statusCode: 422,
		},
		{
			name: "Unregistered phone number",
			body: auth.LoginOtpRequest{
				PhoneNumber:     "9876543210",
				CountryDialCode: "+1",
			},
			statusCode: 404,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jsonBody, err := json.Marshal(tt.body)
			require.NoError(t, err)

			req, err := http.NewRequest("POST", "/api/v1/auth/request-login-otp", bytes.NewBuffer(jsonBody))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)

			require.Equal(t, tt.statusCode, resp.StatusCode)
		})
	}
}
*/

/*
func TestVerifyOtp(t *testing.T) {
	// First create a user and request OTP
	user := createTestUser(t)
	_, err := testDeps.Store.VerifyUserByPhoneNumber(context.Background(), user.FullPhoneNumber)
	require.NoError(t, err)

	// Request OTP
	loginReq := auth.LoginOtpRequest{
		PhoneNumber:     user.PhoneNumber,
		CountryDialCode: user.CountryDialCode,
	}
	jsonBody, err := json.Marshal(loginReq)
	require.NoError(t, err)

	req, err := http.NewRequest("POST", "/api/v1/auth/request-login-otp", bytes.NewBuffer(jsonBody))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")

	resp, err := testDeps.App.Test(req, -1)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	tests := []struct {
		name       string
		body       interface{}
		statusCode int
		checkBody  bool
	}{
		{
			name: "Valid OTP verification",
			body: auth.VerifyLoginOtpRequest{
				PhoneNumber:     user.PhoneNumber,
				CountryDialCode: user.CountryDialCode,
				Otp:             "123456", // Mock OTP
			},
			statusCode: 200,
			checkBody:  true,
		},
		{
			name: "Invalid OTP",
			body: auth.VerifyLoginOtpRequest{
				PhoneNumber:     user.PhoneNumber,
				CountryDialCode: user.CountryDialCode,
				Otp:             "invalid",
			},
			statusCode: 401,
			checkBody:  false,
		},
		{
			name: "Missing OTP",
			body: auth.VerifyLoginOtpRequest{
				PhoneNumber:     user.PhoneNumber,
				CountryDialCode: user.CountryDialCode,
			},
			statusCode: 422,
			checkBody:  false,
		},
		{
			name: "Missing phone number",
			body: auth.VerifyLoginOtpRequest{
				CountryDialCode: user.CountryDialCode,
				Otp:             "123456",
			},
			statusCode: 422,
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jsonBody, err := json.Marshal(tt.body)
			require.NoError(t, err)

			req, err := http.NewRequest("POST", "/api/v1/auth/verify-otp", bytes.NewBuffer(jsonBody))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)

			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				var response auth.LoginResponse
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				require.NotEmpty(t, response.AccessToken)
				require.NotEmpty(t, response.RefreshToken)
				require.NotEmpty(t, response.User.ID)
			}
		})
	}
}
*/

/*
func TestVerifyPhoneNumber(t *testing.T) {
	// First create a user
	user := createTestUser(t)

	tests := []struct {
		name       string
		body       interface{}
		statusCode int
		checkBody  bool
	}{
		{
			name: "Valid verification",
			body: auth.VerifyUserByPhoneNumberRequest{
				PhoneNumber:     user.PhoneNumber,
				CountryDialCode: user.CountryDialCode,
				Otp:             "1234", // Mock OTP for verification
			},
			statusCode: 200,
			checkBody:  true,
		},
		{
			name: "Invalid OTP",
			body: auth.VerifyUserByPhoneNumberRequest{
				PhoneNumber:     user.PhoneNumber,
				CountryDialCode: user.CountryDialCode,
				Otp:             "invalid",
			},
			statusCode: 401,
			checkBody:  false,
		},
		{
			name: "Missing OTP",
			body: auth.VerifyUserByPhoneNumberRequest{
				PhoneNumber:     user.PhoneNumber,
				CountryDialCode: user.CountryDialCode,
			},
			statusCode: 422,
			checkBody:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jsonBody, err := json.Marshal(tt.body)
			require.NoError(t, err)

			req, err := http.NewRequest("POST", "/api/v1/auth/verify", bytes.NewBuffer(jsonBody))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)

			require.Equal(t, tt.statusCode, resp.StatusCode)

			if tt.checkBody {
				var response users.UserResponse
				err = json.NewDecoder(resp.Body).Decode(&response)
				require.NoError(t, err)
				require.NotEmpty(t, response.ID)
				require.True(t, response.IsPhoneNumberVerified)
			}
		})
	}
}

func TestResendToken(t *testing.T) {
	// First create a user
	user := createTestUser(t)

	tests := []struct {
		name       string
		body       interface{}
		statusCode int
	}{
		{
			name: "Valid resend request",
			body: auth.ResendActivationTokenRequest{
				PhoneNumber:     user.PhoneNumber,
				CountryDialCode: user.CountryDialCode,
			},
			statusCode: 200,
		},
		{
			name: "Missing phone number",
			body: auth.ResendActivationTokenRequest{
				CountryDialCode: user.CountryDialCode,
			},
			statusCode: 422,
		},
		{
			name: "Missing country dial code",
			body: auth.ResendActivationTokenRequest{
				PhoneNumber: user.PhoneNumber,
			},
			statusCode: 422,
		},
		{
			name: "Unregistered phone number",
			body: auth.ResendActivationTokenRequest{
				PhoneNumber:     "9876543210",
				CountryDialCode: "+1",
			},
			statusCode: 404,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jsonBody, err := json.Marshal(tt.body)
			require.NoError(t, err)

			req, err := http.NewRequest("POST", "/api/v1/auth/resend-token", bytes.NewBuffer(jsonBody))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")

			resp, err := testDeps.App.Test(req, -1)
			require.NoError(t, err)

			require.Equal(t, tt.statusCode, resp.StatusCode)
		})
	}
}
*/
