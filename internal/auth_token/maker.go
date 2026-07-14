package tokenizer

import "time"

// maker is an interface for managing tokens
type Maker interface {
	CreateToken(userId string, duration time.Duration) (string, *Payload, error)
	VerifyToken(token string) (*Payload, error)
	// VerifyTokenIgnoringExpiry verifies a token's signature but ignores expiry.
	// Only for the refresh-token flow; use VerifyToken to authenticate requests.
	VerifyTokenIgnoringExpiry(token string) (*Payload, error)
}
