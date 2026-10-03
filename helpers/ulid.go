package helpers

import (
	"crypto/rand"
	"time"

	"github.com/oklog/ulid/v2"
)

func GenerateULID() (ulid.ULID, error) {
	// Create a new ULID entropy source
	entropy := ulid.Monotonic(rand.Reader, 0)
	// Generate a new ULID using the current timestamp
	timestamp := time.Now()
	ulid, err := ulid.New(ulid.Timestamp(timestamp), entropy)
	if err != nil {
		return ulid, err
	}
	return ulid, nil
}
