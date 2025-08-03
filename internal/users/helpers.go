package users

import (
	"context"
	"errors"
	"fmt"

	db "github.com/witpeek/internal/db/sqlc"
	"github.com/witpeek/internal/helpers/constants"
)

const UserNotFoundConst = "not-found"

func GetUserByFullPhoneNumberHelper(store db.Store, fullPhoneNumber string) (db.User, error) {
	goCtx, cancel := context.WithTimeout(context.Background(), constants.DefaultContextTimeout)
	defer cancel()
	user, err := store.GetUserByFullPhoneNumber(goCtx, fullPhoneNumber)
	if err != nil {
		if errors.Is(err, db.ErrRecordNotFound) {
			return db.User{}, fmt.Errorf("%s", UserNotFoundConst)
		}
		return db.User{}, err
	}
	return user, nil
}
