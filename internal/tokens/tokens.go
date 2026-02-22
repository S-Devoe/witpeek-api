package tokens

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/witpeek/helpers"
	"github.com/witpeek/helpers/constants"
	db "github.com/witpeek/internal/db/sqlc"
)

func createNewToken(dbStore db.Store, userId string, ttl time.Duration, scope helpers.TokenScope, tokenLength int) (*helpers.Token, error) {
	token, err := helpers.GenerateToken(userId, ttl, scope, tokenLength)
	if err != nil {
		return nil, err
	}
	tokenId, err := helpers.GenerateULID()
	if err != nil {
		return nil, err
	}

	arg := db.CreateTokenParams{
		ID:             tokenId.String(),
		Scope:          token.Scope,
		ExpirationDate: token.Expiry,
		Hash:           token.Hash,
		UserID:         token.UserId,
	}
	ctx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()

	_, err = dbStore.CreateToken(ctx, arg)
	if err != nil {
		return nil, err
	}
	return token, nil
}

func ResendToken(dbStore db.Store, userId string, ttl time.Duration, scope helpers.TokenScope, tokenLength int) (*helpers.Token, error) {

	ctx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()
	latestToken, err := dbStore.GetLatestTokenByUserID(ctx, db.GetLatestTokenByUserIDParams{
		Scope:  string(scope),
		UserID: userId,
	})

	if err != nil && !errors.Is(err, db.ErrRecordNotFound) {
		return nil, fmt.Errorf("failed to retrieve latest token: %w", err)
	}

	if err == nil {
		waitingTime := 1*time.Minute
		elapsed := time.Since(latestToken.CreatedAt)
		if elapsed < waitingTime{
			remaining := waitingTime - elapsed
			waitTime := int(remaining.Minutes()) + 1
			return nil, fmt.Errorf("please wait %d minute(s) before requesting a new OTP", waitTime)
		}

		if err := dbStore.DeleteTokenByUserId(ctx, userId); err != nil {
			return nil, fmt.Errorf("failed to delete old token: %w", err)
		}
	}

	token, err := createNewToken(dbStore, userId, ttl, scope, tokenLength)
	if err != nil {
		return nil, err
	}
	return token, nil
}

func IsTokenValid(dbStore db.Store, userID string, scope helpers.TokenScope, otpPlaintext string, deleteAfterUse ...bool) (bool, error) {

	ctx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()
	token, err := dbStore.GetLatestTokenByUserID(ctx, db.GetLatestTokenByUserIDParams{
		Scope:  string(scope),
		UserID: userID,
	})

	if err != nil {
		return false, err
	}
	// Check if token is expired
	if token.ExpirationDate.Before(time.Now()) {
		return false, fmt.Errorf("token expired")
	}

	if helpers.CompareToken(otpPlaintext, token.Hash) == false {
		return false, fmt.Errorf("invalid token provided")
	}

	// Default to true if no argument passed
	shouldDelete := true
	if len(deleteAfterUse) > 0 {
		shouldDelete = deleteAfterUse[0]
	}

	if shouldDelete {
		go func() {

			bgCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()

			if err := dbStore.DeleteTokenByUserId(bgCtx, userID); err != nil {
				log.Printf("failed to delete token for user %s: %v", userID, err)
			}
		}()
	}

	return true, nil

}
