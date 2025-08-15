# Environment Variables for GitHub Actions

## Required Environment Variables for Tests

When setting up GitHub Actions, you'll need to configure these environment variables in your repository secrets or environment variables:

### Database Configuration

```yaml
env:
  DB_USER: ${{ secrets.DB_USER }} # Database username
  DB_PASSWORD: ${{ secrets.DB_PASSWORD }} # Database password
  DB_HOST: ${{ secrets.DB_HOST }} # Database host (e.g., localhost or postgres service)
  DB_PORT: ${{ secrets.DB_PORT }} # Database port (default: 5432)
  DB_NAME: ${{ secrets.DB_NAME }} # Database name (e.g., witpeek_test)
  DB_SSL_MODE: ${{ secrets.DB_SSL_MODE }} # SSL mode (disable, require, etc.)
```

### Application Configuration

```yaml
env:
  APP_PORT: "4001" # Test app port
  ACCESS_TOKEN_SECRET: ${{ secrets.ACCESS_TOKEN_SECRET }} # JWT secret (32+ chars)
```

### Twilio Configuration (for OTP tests when enabled)

```yaml
env:
  TWILIO_ACCOUNT_SID: ${{ secrets.TWILIO_ACCOUNT_SID }}
  TWILIO_AUTH_TOKEN: ${{ secrets.TWILIO_AUTH_TOKEN }}
  TWILIO_PHONE_NUMBER: ${{ secrets.TWILIO_PHONE_NUMBER }}
```

### Cloudinary Configuration

```yaml
env:
  CLOUDINARY_CLOUD_NAME: ${{ secrets.CLOUDINARY_CLOUD_NAME }}
  CLOUDINARY_API_KEY: ${{ secrets.CLOUDINARY_API_KEY }}
  CLOUDINARY_API_SECRET: ${{ secrets.CLOUDINARY_API_SECRET }}
```

## Example GitHub Actions Workflow

```yaml
name: Tests

on:
  push:
    branches: [main, dev]
  pull_request:
    branches: [main]

jobs:
  test:
    runs-on: ubuntu-latest

    services:
      postgres:
        image: postgres:15
        env:
          POSTGRES_USER: test_user
          POSTGRES_PASSWORD: test_password
          POSTGRES_DB: witpeek_test
        options: >-
          --health-cmd pg_isready
          --health-interval 10s
          --health-timeout 5s
          --health-retries 5
        ports:
          - 5432:5432

    steps:
      - uses: actions/checkout@v4

      - name: Set up Go
        uses: actions/setup-go@v4
        with:
          go-version: "1.24"

      - name: Install dependencies
        run: go mod download

      - name: Run migrations
        run: |
          # Add your migration commands here
          # e.g., migrate -path ./internal/db/migrations -database ${{ env.DB_SOURCE }} up
        env:
          DB_USER: test_user
          DB_PASSWORD: test_password
          DB_HOST: localhost
          DB_PORT: 5432
          DB_NAME: witpeek_test
          DB_SSL_MODE: disable

      - name: Run tests
        run: go test -v ./tests
        env:
          DB_USER: test_user
          DB_PASSWORD: test_password
          DB_HOST: localhost
          DB_PORT: 5432
          DB_NAME: witpeek_test
          DB_SSL_MODE: disable
          APP_PORT: "4001"
          ACCESS_TOKEN_SECRET: ${{ secrets.ACCESS_TOKEN_SECRET }}
          TWILIO_ACCOUNT_SID: ${{ secrets.TWILIO_ACCOUNT_SID }}
          TWILIO_AUTH_TOKEN: ${{ secrets.TWILIO_AUTH_TOKEN }}
          TWILIO_PHONE_NUMBER: ${{ secrets.TWILIO_PHONE_NUMBER }}
          CLOUDINARY_CLOUD_NAME: ${{ secrets.CLOUDINARY_CLOUD_NAME }}
          CLOUDINARY_API_KEY: ${{ secrets.CLOUDINARY_API_KEY }}
          CLOUDINARY_API_SECRET: ${{ secrets.CLOUDINARY_API_SECRET }}
```

## Local Development

For local development, you can create a `.env` file or export these variables:

```bash
export DB_USER=deevoe
export DB_PASSWORD=deevoe1234
export DB_HOST=localhost
export DB_PORT=5432
export DB_NAME=witpeek
export DB_SSL_MODE=disable
export ACCESS_TOKEN_SECRET=your_secret_key_32_chars_long_12345
# ... other variables
```

The test configuration will automatically fall back to the hardcoded values if environment variables are not set, making it work seamlessly in both local development and CI environments.
