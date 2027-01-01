package protocol

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
)

const ProtocolVersion = 1

const (
	TypeHello                = "hello"
	TypeRegister             = "register"
	TypeLogin                = "login"
	TypeLogout               = "logout"
	TypeRequestPasswordReset = "request_password_reset"
	TypeResetPassword        = "reset_password"
	TypeCreateRoom           = "create_room"
	TypeJoinRoom             = "join_room"
	TypeLeaveRoom            = "leave_room"
	TypeUpdateRoom           = "update_room"
	TypeKickPlayer           = "kick_player"
	TypeStartGame            = "start_game"
	TypeAction               = "action"
	TypeForfeit              = "forfeit"
	TypePing                 = "ping"
	TypePong                 = "pong"

	TypeWelcome                = "welcome"
	TypeSession                = "session"
	TypePasswordResetRequested = "password_reset_requested"
	TypePasswordReset          = "password_reset"
	TypeRoom                   = "room"
	TypeRoomLeft               = "room_left"
	TypeView                   = "view"
	TypeEvent                  = "event"
	TypeError                  = "error"
)

type Message interface {
	Type() string
}

type ClientMessage interface {
	Message
	RequestID() string
}

type ServerMessage interface {
	Message
}

type Hello struct {
	ID       string `json:"id,omitempty"`
	Protocol int    `json:"protocol"`
	Token    string `json:"token,omitempty"`
}

func (m Hello) Type() string      { return TypeHello }
func (m Hello) RequestID() string { return m.ID }
func (m Hello) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type     string `json:"type"`
		ID       string `json:"id,omitempty"`
		Protocol int    `json:"protocol"`
		Token    string `json:"token,omitempty"`
	}
	return json.Marshal(wire{Type: TypeHello, ID: m.ID, Protocol: m.Protocol, Token: m.Token})
}

type Register struct {
	ID       string `json:"id,omitempty"`
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (m Register) Type() string      { return TypeRegister }
func (m Register) RequestID() string { return m.ID }
func (m Register) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type     string `json:"type"`
		ID       string `json:"id,omitempty"`
		Username string `json:"username"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	return json.Marshal(wire{Type: TypeRegister, ID: m.ID, Username: m.Username, Email: m.Email, Password: m.Password})
}

type Login struct {
	ID         string `json:"id,omitempty"`
	Identifier string `json:"identifier"`
	Password   string `json:"password"`
}

func (m Login) Type() string      { return TypeLogin }
func (m Login) RequestID() string { return m.ID }
func (m Login) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type       string `json:"type"`
		ID         string `json:"id,omitempty"`
		Identifier string `json:"identifier"`
		Password   string `json:"password"`
	}
	return json.Marshal(wire{Type: TypeLogin, ID: m.ID, Identifier: m.Identifier, Password: m.Password})
}

type Logout struct {
	ID string `json:"id,omitempty"`
}

func (m Logout) Type() string      { return TypeLogout }
func (m Logout) RequestID() string { return m.ID }
func (m Logout) MarshalJSON() ([]byte, error) {
	type alias Logout
	return marshalTyped(TypeLogout, alias(m))
}

type RequestPasswordReset struct {
	ID    string `json:"id,omitempty"`
	Email string `json:"email"`
}

func (m RequestPasswordReset) Type() string      { return TypeRequestPasswordReset }
func (m RequestPasswordReset) RequestID() string { return m.ID }
func (m RequestPasswordReset) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type  string `json:"type"`
		ID    string `json:"id,omitempty"`
		Email string `json:"email"`
	}
	return json.Marshal(wire{Type: TypeRequestPasswordReset, ID: m.ID, Email: m.Email})
}

type ResetPassword struct {
	ID          string `json:"id,omitempty"`
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
}

func (m ResetPassword) Type() string      { return TypeResetPassword }
func (m ResetPassword) RequestID() string { return m.ID }
func (m ResetPassword) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type        string `json:"type"`
		ID          string `json:"id,omitempty"`
		Token       string `json:"token"`
		NewPassword string `json:"new_password"`
	}
	return json.Marshal(wire{Type: TypeResetPassword, ID: m.ID, Token: m.Token, NewPassword: m.NewPassword})
}

type CreateRoom struct {
	ID    string      `json:"id,omitempty"`
	Rules *RulesPatch `json:"rules,omitempty"`
}

func (m CreateRoom) Type() string      { return TypeCreateRoom }
func (m CreateRoom) RequestID() string { return m.ID }
func (m CreateRoom) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type  string      `json:"type"`
		ID    string      `json:"id,omitempty"`
		Rules *RulesPatch `json:"rules,omitempty"`
	}
	return json.Marshal(wire{Type: TypeCreateRoom, ID: m.ID, Rules: m.Rules})
}

type JoinRoom struct {
	ID   string `json:"id,omitempty"`
	Code string `json:"code"`
}

func (m JoinRoom) Type() string      { return TypeJoinRoom }
func (m JoinRoom) RequestID() string { return m.ID }
func (m JoinRoom) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type string `json:"type"`
		ID   string `json:"id,omitempty"`
		Code string `json:"code"`
	}
	return json.Marshal(wire{Type: TypeJoinRoom, ID: m.ID, Code: m.Code})
}

type LeaveRoom struct {
	ID string `json:"id,omitempty"`
}

func (m LeaveRoom) Type() string      { return TypeLeaveRoom }
func (m LeaveRoom) RequestID() string { return m.ID }
func (m LeaveRoom) MarshalJSON() ([]byte, error) {
	type alias LeaveRoom
	return marshalTyped(TypeLeaveRoom, alias(m))
}

type UpdateRoom struct {
	ID    string     `json:"id,omitempty"`
	Rules RulesPatch `json:"rules"`
}

func (m UpdateRoom) Type() string      { return TypeUpdateRoom }
func (m UpdateRoom) RequestID() string { return m.ID }
func (m UpdateRoom) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type  string     `json:"type"`
		ID    string     `json:"id,omitempty"`
		Rules RulesPatch `json:"rules"`
	}
	return json.Marshal(wire{Type: TypeUpdateRoom, ID: m.ID, Rules: m.Rules})
}

type KickPlayer struct {
	ID       string `json:"id,omitempty"`
	PlayerID int    `json:"player_id"`
}

func (m KickPlayer) Type() string      { return TypeKickPlayer }
func (m KickPlayer) RequestID() string { return m.ID }
func (m KickPlayer) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type     string `json:"type"`
		ID       string `json:"id,omitempty"`
		PlayerID int    `json:"player_id"`
	}
	return json.Marshal(wire{Type: TypeKickPlayer, ID: m.ID, PlayerID: m.PlayerID})
}

type StartGame struct {
	ID          string `json:"id,omitempty"`
	FirstPlayer *int   `json:"first_player,omitempty"`
}

func (m StartGame) Type() string      { return TypeStartGame }
func (m StartGame) RequestID() string { return m.ID }
func (m StartGame) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type        string `json:"type"`
		ID          string `json:"id,omitempty"`
		FirstPlayer *int   `json:"first_player,omitempty"`
	}
	return json.Marshal(wire{Type: TypeStartGame, ID: m.ID, FirstPlayer: m.FirstPlayer})
}

type Forfeit struct {
	ID string `json:"id,omitempty"`
}

func (m Forfeit) Type() string      { return TypeForfeit }
func (m Forfeit) RequestID() string { return m.ID }
func (m Forfeit) MarshalJSON() ([]byte, error) {
	type alias Forfeit
	return marshalTyped(TypeForfeit, alias(m))
}

type Ping struct {
	ID string `json:"id,omitempty"`
}

func (m Ping) Type() string      { return TypePing }
func (m Ping) RequestID() string { return m.ID }
func (m Ping) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type string `json:"type"`
		ID   string `json:"id,omitempty"`
	}
	return json.Marshal(wire{Type: TypePing, ID: m.ID})
}

type Pong struct {
	ID string `json:"id,omitempty"`
}

func (m Pong) Type() string      { return TypePong }
func (m Pong) RequestID() string { return m.ID }
func (m Pong) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type string `json:"type"`
		ID   string `json:"id,omitempty"`
	}
	return json.Marshal(wire{Type: TypePong, ID: m.ID})
}

type Account struct {
	Username string `json:"username"`
	Email    string `json:"email"`
}

type Welcome struct {
	Protocol int      `json:"protocol"`
	Account  *Account `json:"account"`
}

func (m Welcome) Type() string { return TypeWelcome }
func (m Welcome) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type     string   `json:"type"`
		Protocol int      `json:"protocol"`
		Account  *Account `json:"account"`
	}
	return json.Marshal(wire{Type: TypeWelcome, Protocol: m.Protocol, Account: m.Account})
}

type Session struct {
	Account *Account `json:"account"`
	Token   string   `json:"token,omitempty"`
}

func (m Session) Type() string { return TypeSession }
func (m Session) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type    string   `json:"type"`
		Account *Account `json:"account"`
		Token   string   `json:"token,omitempty"`
	}
	return json.Marshal(wire{Type: TypeSession, Account: m.Account, Token: m.Token})
}

type PasswordResetRequested struct{}

func (PasswordResetRequested) Type() string { return TypePasswordResetRequested }
func (PasswordResetRequested) MarshalJSON() ([]byte, error) {
	type alias PasswordResetRequested
	return marshalTyped(TypePasswordResetRequested, alias{})
}

type PasswordReset struct{}

func (PasswordReset) Type() string { return TypePasswordReset }
func (PasswordReset) MarshalJSON() ([]byte, error) {
	type alias PasswordReset
	return marshalTyped(TypePasswordReset, alias{})
}

type RoomLeftReason string

const (
	RoomLeftReasonLeft       RoomLeftReason = "left"
	RoomLeftReasonKicked     RoomLeftReason = "kicked"
	RoomLeftReasonRoomClosed RoomLeftReason = "room_closed"
)

type RoomLeft struct {
	Reason RoomLeftReason `json:"reason"`
}

func (m RoomLeft) Type() string { return TypeRoomLeft }
func (m RoomLeft) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type   string         `json:"type"`
		Reason RoomLeftReason `json:"reason"`
	}
	return json.Marshal(wire{Type: TypeRoomLeft, Reason: m.Reason})
}

type RoomPlayer struct {
	ID        int    `json:"id"`
	Username  string `json:"username"`
	Connected bool   `json:"connected"`
}

type RoomView struct {
	Code    string       `json:"code"`
	State   string       `json:"state"`
	Host    int          `json:"host"`
	Players []RoomPlayer `json:"players"`
	Rules   Rules        `json:"rules"`
}

type RoomMessage struct {
	Room RoomView `json:"room"`
}

func (m RoomMessage) Type() string { return TypeRoom }
func (m RoomMessage) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type string   `json:"type"`
		Room RoomView `json:"room"`
	}
	return json.Marshal(wire{Type: TypeRoom, Room: m.Room})
}

type ViewMessage struct {
	Seq  int  `json:"seq"`
	View View `json:"view"`
}

func (m ViewMessage) Type() string { return TypeView }
func (m ViewMessage) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type string `json:"type"`
		Seq  int    `json:"seq"`
		View View   `json:"view"`
	}
	return json.Marshal(wire{Type: TypeView, Seq: m.Seq, View: m.View})
}

type UnknownMessage struct {
	TypeName string
	Raw      jsontext.Value
}

func (m UnknownMessage) Type() string { return m.TypeName }
func (m UnknownMessage) MarshalJSON() ([]byte, error) {
	return append([]byte(nil), m.Raw...), nil
}

func DecodeClient(data []byte) (ClientMessage, error) {
	obj, err := decodeObject(data)
	if err != nil {
		return nil, err
	}
	typ, err := requiredString(obj, "type")
	if err != nil {
		return nil, err
	}
	id, err := optionalID(obj)
	if err != nil {
		return nil, err
	}
	msg, err := decodeClientMessage(typ, id, obj)
	if err != nil {
		return nil, attachErrorID(err, id)
	}
	return msg, nil
}

func decodeClientMessage(typ, id string, obj map[string]jsontext.Value) (ClientMessage, error) {
	switch typ {
	case TypeHello:
		protocolVersion, err := requiredInt(obj, "protocol")
		if err != nil {
			return nil, err
		}
		token, err := optionalString(obj, "token")
		if err != nil {
			return nil, err
		}
		return Hello{ID: id, Protocol: protocolVersion, Token: token}, nil
	case TypeRegister:
		username, err := requiredString(obj, "username")
		if err != nil {
			return nil, err
		}
		email, err := requiredString(obj, "email")
		if err != nil {
			return nil, err
		}
		password, err := requiredString(obj, "password")
		if err != nil {
			return nil, err
		}
		return Register{ID: id, Username: username, Email: email, Password: password}, nil
	case TypeLogin:
		identifier, err := requiredString(obj, "identifier")
		if err != nil {
			return nil, err
		}
		password, err := requiredString(obj, "password")
		if err != nil {
			return nil, err
		}
		return Login{ID: id, Identifier: identifier, Password: password}, nil
	case TypeLogout:
		return Logout{ID: id}, nil
	case TypeRequestPasswordReset:
		email, err := requiredString(obj, "email")
		if err != nil {
			return nil, err
		}
		return RequestPasswordReset{ID: id, Email: email}, nil
	case TypeResetPassword:
		token, err := requiredString(obj, "token")
		if err != nil {
			return nil, err
		}
		newPassword, err := requiredString(obj, "new_password")
		if err != nil {
			return nil, err
		}
		return ResetPassword{ID: id, Token: token, NewPassword: newPassword}, nil
	case TypeCreateRoom:
		var rules *RulesPatch
		if raw, ok := obj["rules"]; ok {
			patch, err := decodeRulesPatch(raw)
			if err != nil {
				return nil, err
			}
			rules = &patch
		}
		return CreateRoom{ID: id, Rules: rules}, nil
	case TypeJoinRoom:
		code, err := requiredString(obj, "code")
		if err != nil {
			return nil, err
		}
		return JoinRoom{ID: id, Code: code}, nil
	case TypeLeaveRoom:
		return LeaveRoom{ID: id}, nil
	case TypeUpdateRoom:
		raw, ok := obj["rules"]
		if !ok {
			return nil, protocolError(CodeProtocolError, "missing required field \"rules\"")
		}
		patch, err := decodeRulesPatch(raw)
		if err != nil {
			return nil, err
		}
		return UpdateRoom{ID: id, Rules: patch}, nil
	case TypeKickPlayer:
		playerID, err := requiredInt(obj, "player_id")
		if err != nil {
			return nil, err
		}
		return KickPlayer{ID: id, PlayerID: playerID}, nil
	case TypeStartGame:
		firstPlayer, err := optionalIntPtr(obj, "first_player")
		if err != nil {
			return nil, err
		}
		return StartGame{ID: id, FirstPlayer: firstPlayer}, nil
	case TypeAction:
		action, err := requiredString(obj, "action")
		if err != nil {
			return nil, err
		}
		args := map[string]jsontext.Value{}
		if raw, ok := obj["args"]; ok {
			args, err = decodeObjectRaw(raw, CodeInvalidArgs, "args")
			if err != nil {
				return nil, err
			}
		}
		return ActionMessage{ID: id, Action: action, Args: args}, nil
	case TypeForfeit:
		return Forfeit{ID: id}, nil
	case TypePing:
		return Ping{ID: id}, nil
	case TypePong:
		return Pong{ID: id}, nil
	default:
		return nil, protocolError(CodeProtocolError, "unknown message type %q", typ)
	}
}

func DecodeServer(data []byte) (ServerMessage, error) {
	obj, err := decodeObject(data)
	if err != nil {
		return nil, err
	}
	typ, err := requiredString(obj, "type")
	if err != nil {
		return nil, err
	}
	switch typ {
	case TypeWelcome:
		protocolVersion, err := requiredInt(obj, "protocol")
		if err != nil {
			return nil, err
		}
		account, err := requiredNullableAccount(obj, "account")
		if err != nil {
			return nil, err
		}
		return Welcome{Protocol: protocolVersion, Account: account}, nil
	case TypeSession:
		account, err := requiredNullableAccount(obj, "account")
		if err != nil {
			return nil, err
		}
		token, err := optionalString(obj, "token")
		if err != nil {
			return nil, err
		}
		return Session{Account: account, Token: token}, nil
	case TypePasswordResetRequested:
		return PasswordResetRequested{}, nil
	case TypePasswordReset:
		return PasswordReset{}, nil
	case TypeRoom:
		raw, ok := obj["room"]
		if !ok {
			return nil, protocolError(CodeProtocolError, "missing required field \"room\"")
		}
		room, err := decodeRoom(raw)
		if err != nil {
			return nil, err
		}
		return RoomMessage{Room: room}, nil
	case TypeRoomLeft:
		reasonText, err := requiredString(obj, "reason")
		if err != nil {
			return nil, err
		}
		reason := RoomLeftReason(reasonText)
		switch reason {
		case RoomLeftReasonLeft, RoomLeftReasonKicked, RoomLeftReasonRoomClosed:
		default:
			return nil, protocolError(CodeProtocolError, "invalid room_left reason %q", reasonText)
		}
		return RoomLeft{Reason: reason}, nil
	case TypeView:
		seq, err := requiredInt(obj, "seq")
		if err != nil {
			return nil, err
		}
		raw, ok := obj["view"]
		if !ok {
			return nil, protocolError(CodeProtocolError, "missing required field \"view\"")
		}
		view, err := decodeView(raw)
		if err != nil {
			return nil, err
		}
		return ViewMessage{Seq: seq, View: view}, nil
	case TypeEvent:
		return decodeEventMessage(obj)
	case TypeError:
		id, err := optionalID(obj)
		if err != nil {
			return nil, err
		}
		codeText, err := requiredString(obj, "code")
		if err != nil {
			return nil, err
		}
		message, err := requiredString(obj, "message")
		if err != nil {
			return nil, err
		}
		details, err := optionalDetails(obj)
		if err != nil {
			return nil, err
		}
		return &ErrorMessage{ID: id, Code: ErrorCode(codeText), Message: message, Details: details}, nil
	case TypePing:
		id, err := optionalID(obj)
		if err != nil {
			return nil, err
		}
		return Ping{ID: id}, nil
	case TypePong:
		id, err := optionalID(obj)
		if err != nil {
			return nil, err
		}
		return Pong{ID: id}, nil
	default:
		return UnknownMessage{TypeName: typ, Raw: append([]byte(nil), data...)}, nil
	}
}

func requiredNullableAccount(obj map[string]jsontext.Value, key string) (*Account, error) {
	raw, ok := obj[key]
	if !ok {
		return nil, protocolError(CodeProtocolError, "missing required field %q", key)
	}
	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	accountObj, err := decodeObjectRaw(trimmed, CodeProtocolError, "account")
	if err != nil {
		return nil, err
	}
	username, err := requiredString(accountObj, "username")
	if err != nil {
		return nil, err
	}
	email, err := requiredString(accountObj, "email")
	if err != nil {
		return nil, err
	}
	return &Account{Username: username, Email: email}, nil
}

func optionalDetails(obj map[string]jsontext.Value) (map[string]any, error) {
	raw, ok := obj["details"]
	if !ok {
		return nil, nil
	}
	trimmed := bytes.TrimSpace(raw)
	if bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	detailsObj, err := decodeObjectRaw(trimmed, CodeProtocolError, "details")
	if err != nil {
		return nil, err
	}
	details := make(map[string]any, len(detailsObj))
	for key, value := range detailsObj {
		var decoded any
		if err := json.Unmarshal(value, &decoded); err != nil {
			return nil, protocolError(CodeProtocolError, "invalid details")
		}
		details[key] = decoded
	}
	return details, nil
}

func decodeRoom(raw jsontext.Value) (RoomView, error) {
	obj, err := decodeObjectRaw(raw, CodeProtocolError, "room")
	if err != nil {
		return RoomView{}, err
	}
	if err := requireKeys(obj, "code", "state", "host", "players", "rules"); err != nil {
		return RoomView{}, err
	}
	code, err := requiredString(obj, "code")
	if err != nil {
		return RoomView{}, err
	}
	state, err := requiredString(obj, "state")
	if err != nil {
		return RoomView{}, err
	}
	host, err := requiredInt(obj, "host")
	if err != nil {
		return RoomView{}, err
	}
	var rawPlayers []jsontext.Value
	if err := decodeArrayRaw(obj["players"], CodeProtocolError, "players", &rawPlayers); err != nil {
		return RoomView{}, err
	}
	players := make([]RoomPlayer, 0, len(rawPlayers))
	for _, rawPlayer := range rawPlayers {
		playerObj, err := decodeObjectRaw(rawPlayer, CodeProtocolError, "player")
		if err != nil {
			return RoomView{}, err
		}
		if err := requireKeys(playerObj, "id", "username", "connected"); err != nil {
			return RoomView{}, err
		}
		id, err := requiredInt(playerObj, "id")
		if err != nil {
			return RoomView{}, err
		}
		username, err := requiredString(playerObj, "username")
		if err != nil {
			return RoomView{}, err
		}
		connectedRaw, ok := playerObj["connected"]
		if !ok {
			return RoomView{}, protocolError(CodeProtocolError, "missing required field \"connected\"")
		}
		connected, err := decodeBoolRaw(connectedRaw)
		if err != nil {
			return RoomView{}, protocolError(CodeProtocolError, "connected must be a boolean")
		}
		players = append(players, RoomPlayer{ID: id, Username: username, Connected: connected})
	}
	rules, err := decodeRules(obj["rules"])
	if err != nil {
		return RoomView{}, err
	}
	return RoomView{Code: code, State: state, Host: host, Players: players, Rules: rules}, nil
}
