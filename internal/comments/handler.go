package comments

import "github.com/witpeek/internal/deps"

type CommentHandler struct {
	Deps *deps.Dependencies
}

func NewHandler(deps *deps.Dependencies) *CommentHandler {
	return &CommentHandler{
		Deps: deps,
	}
}
