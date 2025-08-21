package chats

import (
	"github.com/witpeek/internal/deps"
	ws "github.com/witpeek/internal/websocket"
)

type Handler struct {
	Deps     *deps.Dependencies
	wsServer *ws.WSServer
}

func NewHandler(deps *deps.Dependencies, ws *ws.WSServer) *Handler {
	return &Handler{
		Deps:     deps,
		wsServer: ws,
	}
}
