# ---- Build stage ----
FROM golang:1.26-alpine3.22 AS builder

# Install build dependencies
RUN apk add --no-cache git

WORKDIR /app

# Copy go.mod and go.sum first for better caching
COPY go.mod go.sum ./

# Download dependencies — cached unless go.mod/go.sum changes
RUN go mod download

# Copy the rest of your source code
COPY . .

# Build the Go binary (use build cache and smaller binary)
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o app ./cmd/main.go

# ---- Final stage ----
FROM alpine:3.22

WORKDIR /app

# Copy the binary and required files
COPY --from=builder /app/app .
COPY --from=builder /app/Makefile .
COPY --from=builder /app/internal/db/migrations ./internal/db/migrations

EXPOSE 4000 8080

CMD ["./app"]


