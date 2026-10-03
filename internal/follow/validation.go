package follow

import (
	"github.com/gofiber/fiber/v3"
	"github.com/oklog/ulid/v2"
	"github.com/witpeek/helpers/validator"
)

func validateFollowUserIDParam(v *validator.Validator, c fiber.Ctx) {
	followedID := c.Params("id")
	v.Check(followedID != "", "followed user ID must be provided")
	_, err := ulid.Parse(followedID)
	v.Check(err == nil, "invalid id provided, id must be a ULID")
}

func validateGetUserFollowsParams(v *validator.Validator, c fiber.Ctx) {
	userID := c.Params("userID")
	v.Check(userID != "", "user ID must be provided")
	_, err := ulid.Parse(userID)
	v.Check(err == nil, "invalid id provided, id must be a ULID")

	cursor := c.Query("cursor", "")
	if cursor != "" {
		_, err := ulid.Parse(cursor)
		v.Check(err == nil, "invalid cursor provided, cursor must be a ULID")
	}
}
