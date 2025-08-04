# build stage 
FROM golang:1.24-alpine3.22 AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN go build -o app ./cmd/main.go

# 2. Final stage - minimal image
FROM alpine:latest


WORKDIR /app


COPY --from=builder /app/app .
COPY --from=builder /app/Makefile .
COPY --from=builder /app/internal/db/migrations ./internal/db/migrations

# Expose the port your app listens on
EXPOSE 4000
EXPOSE 8080

CMD ["sh", "-c", "./app"]