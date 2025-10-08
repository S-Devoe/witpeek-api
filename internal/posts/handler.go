package posts

import "github.com/witpeek/internal/deps"

type PostHandler struct {
	Deps *deps.Dependencies
}

func NewHandler(deps *deps.Dependencies) *PostHandler {
	return &PostHandler{
		Deps: deps,
	}
}
