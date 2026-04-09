package trustedcontacts

import (
	"github.com/witpeek/internal/deps"
)

type Handler struct {
	Deps *deps.Dependencies
}

func NewHandler(deps *deps.Dependencies) *Handler {
	return &Handler{
		Deps: deps,
	}
}
