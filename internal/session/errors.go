package session

import (
	"errors"

	"github.com/slythom/skulldo/internal/engine"
	"github.com/slythom/skulldo/internal/lobby"
	"github.com/slythom/skulldo/internal/protocol"
)

func newProtocolError(id string, code protocol.ErrorCode, message string) *protocol.ErrorMessage {
	return protocol.NewError(id, code, message, nil)
}

func lobbyError(id string, err error) *protocol.ErrorMessage {
	switch {
	case errors.Is(err, lobby.ErrRoomNotFound):
		return newProtocolError(id, protocol.CodeRoomNotFound, "room not found")
	case errors.Is(err, lobby.ErrRoomFull):
		return newProtocolError(id, protocol.CodeRoomFull, "room is full")
	case errors.Is(err, lobby.ErrRoomInGame):
		return newProtocolError(id, protocol.CodeRoomInGame, "room is in game")
	case errors.Is(err, lobby.ErrAlreadyInRoom):
		return newProtocolError(id, protocol.CodeAlreadyInRoom, "account is already in a room")
	case errors.Is(err, lobby.ErrNotInRoom):
		return newProtocolError(id, protocol.CodeNotInRoom, "account is not in a room")
	case errors.Is(err, lobby.ErrNotHost):
		return newProtocolError(id, protocol.CodeNotHost, "account is not the host")
	case errors.Is(err, lobby.ErrInvalidRules):
		return newProtocolError(id, protocol.CodeInvalidRules, "invalid rules")
	case errors.Is(err, lobby.ErrNotEnoughPlayers):
		return newProtocolError(id, protocol.CodeNotEnoughPlayers, "not enough players")
	case errors.Is(err, lobby.ErrPlayersDisconnected):
		return newProtocolError(id, protocol.CodePlayersDisconnected, "players are disconnected")
	case errors.Is(err, lobby.ErrInvalidArgs):
		return newProtocolError(id, protocol.CodeInvalidArgs, "invalid arguments")
	case errors.Is(err, lobby.ErrServerBusy):
		return newProtocolError(id, protocol.CodeServerBusy, "server is busy")
	default:
		return newProtocolError(id, protocol.CodeInternalError, "internal error")
	}
}

func engineError(id string, err error) *protocol.ErrorMessage {
	switch {
	case errors.Is(err, engine.ErrGameOver):
		return newProtocolError(id, protocol.CodeGameOver, "game is over")
	case errors.Is(err, engine.ErrEliminated):
		return newProtocolError(id, protocol.CodeAlreadyEliminated, "player is already eliminated")
	case errors.Is(err, engine.ErrUnknownAction):
		return newProtocolError(id, protocol.CodeUnknownAction, "unknown action")
	case errors.Is(err, engine.ErrNotExpectedActor):
		return newProtocolError(id, protocol.CodeNotExpectedActor, "player is not an expected actor")
	case errors.Is(err, engine.ErrIllegalAction):
		return newProtocolError(id, protocol.CodeIllegalAction, "action is not legal in the current state")
	case errors.Is(err, engine.ErrInvalidArgs):
		return newProtocolError(id, protocol.CodeInvalidArgs, "invalid action arguments")
	default:
		return newProtocolError(id, protocol.CodeInternalError, "internal error")
	}
}
