package protocol

import (
	"encoding/json/v2"
	"errors"
	"fmt"
)

type ErrorCode string

const (
	CodeProtocolError        ErrorCode = "PROTOCOL_ERROR"
	CodeHelloRequired        ErrorCode = "HELLO_REQUIRED"
	CodeUnsupportedProtocol  ErrorCode = "UNSUPPORTED_PROTOCOL"
	CodeMessageTooLarge      ErrorCode = "MESSAGE_TOO_LARGE"
	CodeNotAuthenticated     ErrorCode = "NOT_AUTHENTICATED"
	CodeAlreadyAuthenticated ErrorCode = "ALREADY_AUTHENTICATED"
	CodeInvalidUsername      ErrorCode = "INVALID_USERNAME"
	CodeInvalidPassword      ErrorCode = "INVALID_PASSWORD"
	CodeUsernameTaken        ErrorCode = "USERNAME_TAKEN"
	CodeInvalidEmail         ErrorCode = "INVALID_EMAIL"
	CodeEmailTaken           ErrorCode = "EMAIL_TAKEN"
	CodeInvalidCredentials   ErrorCode = "INVALID_CREDENTIALS"
	CodeInvalidResetToken    ErrorCode = "INVALID_RESET_TOKEN"
	CodeInRoom               ErrorCode = "IN_ROOM"
	CodeAlreadyInRoom        ErrorCode = "ALREADY_IN_ROOM"
	CodeRoomNotFound         ErrorCode = "ROOM_NOT_FOUND"
	CodeRoomFull             ErrorCode = "ROOM_FULL"
	CodeRoomInGame           ErrorCode = "ROOM_IN_GAME"
	CodeNotInRoom            ErrorCode = "NOT_IN_ROOM"
	CodeNotHost              ErrorCode = "NOT_HOST"
	CodeInvalidRules         ErrorCode = "INVALID_RULES"
	CodeNotEnoughPlayers     ErrorCode = "NOT_ENOUGH_PLAYERS"
	CodePlayersDisconnected  ErrorCode = "PLAYERS_DISCONNECTED"
	CodeInvalidArgs          ErrorCode = "INVALID_ARGS"
	CodeNotInGame            ErrorCode = "NOT_IN_GAME"
	CodeUnknownAction        ErrorCode = "UNKNOWN_ACTION"
	CodeNotExpectedActor     ErrorCode = "NOT_EXPECTED_ACTOR"
	CodeIllegalAction        ErrorCode = "ILLEGAL_ACTION"
	CodeGameOver             ErrorCode = "GAME_OVER"
	CodeAlreadyEliminated    ErrorCode = "ALREADY_ELIMINATED"
	CodeRateLimited          ErrorCode = "RATE_LIMITED"
	CodeServerBusy           ErrorCode = "SERVER_BUSY"
	CodeInternalError        ErrorCode = "INTERNAL_ERROR"
)

var allErrorCodes = []ErrorCode{
	CodeProtocolError, CodeHelloRequired, CodeUnsupportedProtocol, CodeMessageTooLarge,
	CodeNotAuthenticated, CodeAlreadyAuthenticated, CodeInvalidUsername, CodeInvalidPassword,
	CodeUsernameTaken, CodeInvalidEmail, CodeEmailTaken, CodeInvalidCredentials,
	CodeInvalidResetToken, CodeInRoom, CodeAlreadyInRoom, CodeRoomNotFound, CodeRoomFull,
	CodeRoomInGame, CodeNotInRoom, CodeNotHost, CodeInvalidRules, CodeNotEnoughPlayers,
	CodePlayersDisconnected, CodeInvalidArgs, CodeNotInGame, CodeUnknownAction,
	CodeNotExpectedActor, CodeIllegalAction, CodeGameOver, CodeAlreadyEliminated,
	CodeRateLimited, CodeServerBusy, CodeInternalError,
}

type ErrorMessage struct {
	ID      string         `json:"id,omitempty"`
	Code    ErrorCode      `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

func (e ErrorMessage) Type() string {
	return TypeError
}

func (e ErrorMessage) Error() string {
	if e.Message == "" {
		return string(e.Code)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e ErrorMessage) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type    string         `json:"type"`
		ID      string         `json:"id,omitempty"`
		Code    ErrorCode      `json:"code"`
		Message string         `json:"message"`
		Details map[string]any `json:"details,omitempty"`
	}
	return json.Marshal(wire{
		Type:    TypeError,
		ID:      e.ID,
		Code:    e.Code,
		Message: e.Message,
		Details: e.Details,
	})
}

func NewError(id string, code ErrorCode, message string, details map[string]any) *ErrorMessage {
	return &ErrorMessage{ID: id, Code: code, Message: message, Details: details}
}

func protocolError(code ErrorCode, format string, args ...any) *ErrorMessage {
	return &ErrorMessage{Code: code, Message: fmt.Sprintf(format, args...)}
}

func attachErrorID(err error, id string) error {
	if id == "" || err == nil {
		return err
	}
	if protoErr, ok := errors.AsType[*ErrorMessage](err); ok && protoErr.ID == "" {
		protoErr.ID = id
	}
	return err
}

func ErrorCodeOf(err error) (ErrorCode, bool) {
	protoErr, ok := errors.AsType[*ErrorMessage](err)
	if ok {
		return protoErr.Code, true
	}
	return "", false
}
