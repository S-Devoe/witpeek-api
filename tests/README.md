# API Tests

This directory contains comprehensive test suites for all API endpoints in the Witpeek API.

## Test Structure

### Test Files

1. **`main_test.go`** - Test setup and helper functions
2. **`auth_test.go`** - Authentication endpoints tests
3. **`users_test.go`** - User management endpoints tests
4. **`follow_test.go`** - Follow/unfollow functionality tests
5. **`upload_test.go`** - File upload endpoint tests
6. **`integration_test.go`** - End-to-end integration tests

### Test Coverage

#### Authentication Endpoints (`/api/v1/auth/`)

- `POST /auth/register-user` - User registration
- `POST /auth/resend-activation-token` - Resend activation token
- `POST /auth/verify` - Phone number verification
- `POST /auth/request-login-otp` - Request login OTP
- `POST /auth/verify-login-otp` - Verify login OTP

#### User Management Endpoints (`/api/v1/users/`)

- `GET /users/me` - Get logged-in user profile
- `PATCH /users/me` - Update user profile
- `PATCH /users/location` - Update user location
- `PATCH /users/location/toggle` - Toggle location sharing
- `GET /users/nearby` - Get nearby users
- `GET /users/:id` - Get other user profile

#### Follow System Endpoints (`/api/v1/follow/`)

- `POST /follow/:id` - Follow a user
- `DELETE /follow/remove/:id` - Unfollow a user

#### Upload Endpoints (`/api/v1/upload/`)

- `POST /upload/` - Upload file

#### Integration Tests

- Complete user registration and verification flow
- Authentication middleware testing
- CORS headers validation
- API documentation accessibility
- 404 error handling
- Content type validation
- Concurrent request handling
- Rate limiting (if implemented)

## Prerequisites

1. **Database Setup**: Ensure you have a test PostgreSQL database running

   ```bash
   # Update the database connection string in main_test.go
   const testDBSource = "postgresql://username:password@localhost:5432/witpeek_test?sslmode=disable"
   ```

2. **Environment Variables**: Set up test environment variables or ensure the config can load test values

3. **Dependencies**: Install Go dependencies
   ```bash
   go mod tidy
   ```

## Running Tests

### Run All Tests

```bash
cd /path/to/witpeek-api
go test ./tests/... -v
```

### Run Specific Test Files

```bash
# Auth tests only
go test ./tests/ -run TestAuth -v

# User tests only
go test ./tests/ -run TestUser -v

# Follow tests only
go test ./tests/ -run TestFollow -v

# Upload tests only
go test ./tests/ -run TestUpload -v

# Integration tests only
go test ./tests/ -run TestIntegration -v
```

### Run Specific Tests

```bash
# Run a specific test function
go test ./tests/ -run TestRegisterUser -v

# Run tests matching a pattern
go test ./tests/ -run "TestUser.*" -v
```

### Run Tests with Coverage

```bash
go test ./tests/... -cover -v
```

### Run Tests with Race Detection

```bash
go test ./tests/... -race -v
```

## Test Configuration

### Database Configuration

The tests use a separate test database to avoid interfering with development data. Make sure to:

1. Create a test database: `witpeek_test`
2. Run migrations on the test database
3. Update the connection string in `main_test.go`

### Test Data Cleanup

The test framework includes helper functions to create and manage test data. Each test should be independent and not rely on data from other tests.

### Mocking External Services

The tests use mock configurations for external services:

- **Twilio**: Uses test credentials (SMS won't actually be sent)
- **Cloudinary**: Uses mock client for file uploads
- **JWT**: Uses test secret key

## Test Patterns

### Test Structure

Each test follows the pattern:

1. **Arrange**: Set up test data and dependencies
2. **Act**: Execute the API call
3. **Assert**: Verify the response

### Common Test Patterns

```go
// Table-driven tests for multiple scenarios
tests := []struct {
    name       string
    body       interface{}
    statusCode int
    checkBody  bool
}{
    // test cases...
}

for _, tt := range tests {
    t.Run(tt.name, func(t *testing.T) {
        // test implementation
    })
}
```

### Helper Functions

- `createTestUser(t)` - Creates a test user
- `createVerifiedTestUser(t)` - Creates a verified test user
- `createTestToken(t, userID, duration)` - Creates a JWT token
- `makeRequest(t, method, path, body)` - Makes HTTP request
- `makeAuthenticatedRequest(t, method, path, body, userID)` - Makes authenticated HTTP request

## Test Best Practices

1. **Isolation**: Each test is independent and doesn't affect others
2. **Descriptive Names**: Test names clearly describe what is being tested
3. **Error Testing**: Both success and failure scenarios are tested
4. **Edge Cases**: Boundary conditions and edge cases are covered
5. **Security**: Authentication and authorization are thoroughly tested
6. **Performance**: Concurrent request handling is tested

## Debugging Tests

### Enable Debug Logging

```bash
go test ./tests/... -v -args -debug
```

### Run Single Test for Debugging

```bash
go test ./tests/ -run TestSpecificFunction -v
```

### Use Debugger

You can use any Go debugger (like Delve) to step through test execution:

```bash
dlv test ./tests/
```

## Continuous Integration

These tests are designed to run in CI/CD pipelines. Ensure your CI environment has:

1. PostgreSQL database
2. Required environment variables
3. Go runtime
4. Network access for external service mocking

## Troubleshooting

### Common Issues

1. **Database Connection Failed**

   - Check if PostgreSQL is running
   - Verify connection string
   - Ensure test database exists

2. **Tests Hanging**

   - Check for unclosed HTTP connections
   - Verify test timeouts
   - Look for deadlocks in database operations

3. **Flaky Tests**

   - Check for race conditions
   - Verify test data cleanup
   - Look for timing-dependent assertions

4. **Import Errors**
   - Run `go mod tidy`
   - Check Go version compatibility
   - Verify module path

### Getting Help

If you encounter issues with the tests:

1. Check the test output for specific error messages
2. Verify your local development environment setup
3. Ensure all dependencies are properly installed
4. Check the main application logs for additional context

## Contributing

When adding new endpoints or modifying existing ones:

1. Add corresponding tests to the appropriate test file
2. Follow the existing test patterns and naming conventions
3. Ensure all edge cases are covered
4. Update this README if new test patterns are introduced
5. Run the full test suite before submitting changes

## Test Metrics

The test suite aims for:

- **95%+ code coverage** for all handlers
- **100% endpoint coverage** for all public APIs
- **Response time < 100ms** for most endpoints in tests
- **Zero flaky tests** in CI/CD pipeline
