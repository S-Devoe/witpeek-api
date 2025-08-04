package helpers

import (
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"math"
	"math/rand"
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
	DefaultTokenTTL                 = 15 * time.Minute
	DefaultTokenLength              = 4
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

	maxNum := int(math.Pow10(length)) - 1
	numToken := rand.Intn(maxNum + 1)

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
