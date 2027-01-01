package lobby

import "errors"

var (
	ErrRoomNotFound        = errors.New("lobby: room not found")
	ErrRoomFull            = errors.New("lobby: room is full")
	ErrRoomInGame          = errors.New("lobby: room is in game")
	ErrAlreadyInRoom       = errors.New("lobby: account already in a room")
	ErrNotInRoom           = errors.New("lobby: account not in a room")
	ErrNotHost             = errors.New("lobby: account is not the host")
	ErrInvalidRules        = errors.New("lobby: invalid rules")
	ErrNotEnoughPlayers    = errors.New("lobby: not enough players")
	ErrPlayersDisconnected = errors.New("lobby: players disconnected")
	ErrInvalidArgs         = errors.New("lobby: invalid arguments")
	ErrServerBusy          = errors.New("lobby: server busy")
	ErrCodeGeneration      = errors.New("lobby: unable to generate room code")
)
