package helpers

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"math/big"
	"time"
)

type Token struct {
	UserId    string
	Expiry    time.Time
	Scope     string
	Plaintext string
	Hash      []byte
}

type TokenScope string

const (
	TokenScopeActivation TokenScope = "activation"
	TokenScopeLogin      TokenScope = "login"
	// TokenScopeEmailChange confirms a new email address before it replaces
	// the account's current one.
	TokenScopeEmailChange TokenScope = "email_change"
	DefaultTokenTTL                  = 15 * time.Minute
	DefaultTokenLength               = 4
	// MaxTokenAttempts is how many times a code may be tried before it is
	// invalidated and the user must request a new one.
	MaxTokenAttempts = 5
)

func GenerateToken(userId string, ttl time.Duration, scope TokenScope, tokenLength ...int) (*Token, error) {
	length := 4 // default length
	if len(tokenLength) > 0 && tokenLength[0] > 0 {
		length = tokenLength[0]
	}

	token := &Token{
		UserId: userId,
		Expiry: time.Now().Add(ttl),
		Scope:  string(scope),
	}

	// OTPs must be unpredictable: use crypto/rand, not math/rand.
	upper := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(length)), nil)
	n, err := rand.Int(rand.Reader, upper)
	if err != nil {
		return nil, fmt.Errorf("generate token: %w", err)
	}
	numToken := n.Int64()

	// Format to fixed length with leading zeros (e.g., 0001)
	token.Plaintext = fmt.Sprintf("%0*d", length, numToken)

	hash := sha256.Sum256([]byte(token.Plaintext))
	token.Hash = hash[:]

	return token, nil
}

func CompareToken(plaintext string, storedHash []byte) bool {
	hash := sha256.Sum256([]byte(plaintext))
	// Use subtle.ConstantTimeCompare to prevent timing attacks
	if subtle.ConstantTimeCompare(hash[:], storedHash) == 1 {
		return true
	}
	return false
}
