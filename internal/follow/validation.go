package follow

import (
	"github.com/gofiber/fiber/v2"
	"github.com/oklog/ulid"
	"github.com/witpeek/internal/helpers/validator"
)

func validateFollowUserIDParam(v *validator.Validator, c *fiber.Ctx) {
	followedID := c.Params("id")
	v.Check(followedID != "", "followed user ID must be provided")
	_, err := ulid.Parse(followedID)
	v.Check(err == nil, "invalid id provided, id must be a ULID")
}
