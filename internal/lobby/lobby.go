package lobby

import (
	"crypto/rand"
	"fmt"
	"io"
	"strings"

	"github.com/slythom/skulldo/internal/protocol"
)

const (
	roomCodeLength    = 6
	roomCodeAlphabet  = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	maxPlayersPerRoom = 6
	minPlayersPerRoom = 3
	maxCodeAttempts   = 100
)

type State string

const (
	StateLobby  State = "LOBBY"
	StateInGame State = "IN_GAME"
)

type Player struct {
	ID        int
	AccountID int64
	Username  string
	Connected bool
}

type Room struct {
	Code    string
	State   State
	Host    int
	Players []Player
	Rules   protocol.Rules
}

func (r *Room) Snapshot() protocol.RoomView {
	players := make([]protocol.RoomPlayer, 0, len(r.Players))
	for _, player := range r.Players {
		players = append(players, protocol.RoomPlayer{
			ID:        player.ID,
			Username:  player.Username,
			Connected: player.Connected,
		})
	}
	return protocol.RoomView{
		Code:    r.Code,
		State:   string(r.State),
		Host:    r.Host,
		Players: players,
		Rules:   r.Rules,
	}
}

func (r *Room) PlayerByID(id int) (*Player, bool) {
	for i := range r.Players {
		if r.Players[i].ID == id {
			return &r.Players[i], true
		}
	}
	return nil, false
}

type Manager struct {
	maxRooms     int
	rooms        map[string]*Room
	generateCode func() (string, error)
}

func NewManager(maxRooms int) *Manager {
	return &Manager{
		maxRooms:     maxRooms,
		rooms:        make(map[string]*Room),
		generateCode: randomRoomCode,
	}
}

func (m *Manager) CreateRoom(accountID int64, username string, patch protocol.RulesPatch) (*Room, error) {
	if m.roomForAccount(accountID) != nil {
		return nil, ErrAlreadyInRoom
	}
	if len(m.rooms) >= m.maxRooms {
		return nil, ErrServerBusy
	}
	rules, err := patch.Apply(protocol.DefaultRules())
	if err != nil {
		return nil, ErrInvalidRules
	}
	code, err := m.newRoomCode()
	if err != nil {
		return nil, err
	}
	room := &Room{
		Code:  code,
		State: StateLobby,
		Host:  0,
		Players: []Player{{
			ID:        0,
			AccountID: accountID,
			Username:  username,
			Connected: true,
		}},
		Rules: rules,
	}
	m.rooms[code] = room
	return room, nil
}

func (m *Manager) JoinRoom(code string, accountID int64, username string) (*Room, error) {
	if m.roomForAccount(accountID) != nil {
		return nil, ErrAlreadyInRoom
	}
	room, ok := m.RoomByCode(code)
	if !ok {
		return nil, ErrRoomNotFound
	}
	if room.State != StateLobby {
		return nil, ErrRoomInGame
	}
	if len(room.Players) >= maxPlayersPerRoom {
		return nil, ErrRoomFull
	}
	room.Players = append(room.Players, Player{
		ID:        len(room.Players),
		AccountID: accountID,
		Username:  username,
		Connected: true,
	})
	return room, nil
}

func (m *Manager) LeaveRoom(accountID int64) (*Room, bool, error) {
	room := m.roomForAccount(accountID)
	if room == nil {
		return nil, false, ErrNotInRoom
	}
	if room.State != StateLobby {
		return nil, false, ErrRoomInGame
	}
	index := room.playerIndexByAccount(accountID)
	if index < 0 {
		return nil, false, ErrNotInRoom
	}
	removePlayerAt(room, index)
	if len(room.Players) == 0 {
		delete(m.rooms, room.Code)
		return nil, true, nil
	}
	return room, false, nil
}

func (m *Manager) KickPlayer(accountID int64, targetID int) (*Room, int64, error) {
	room := m.roomForAccount(accountID)
	if room == nil {
		return nil, 0, ErrNotInRoom
	}
	if room.Host != playerIDForAccount(room, accountID) {
		return nil, 0, ErrNotHost
	}
	if room.State != StateLobby {
		return nil, 0, ErrRoomInGame
	}
	if targetID == room.Host {
		return nil, 0, ErrInvalidArgs
	}
	index := room.playerIndexByID(targetID)
	if index < 0 {
		return nil, 0, ErrInvalidArgs
	}
	kickedAccountID := room.Players[index].AccountID
	removePlayerAt(room, index)
	return room, kickedAccountID, nil
}

func (m *Manager) UpdateRoom(accountID int64, patch protocol.RulesPatch) (*Room, error) {
	room := m.roomForAccount(accountID)
	if room == nil {
		return nil, ErrNotInRoom
	}
	if room.State != StateLobby {
		return nil, ErrRoomInGame
	}
	if room.Host != playerIDForAccount(room, accountID) {
		return nil, ErrNotHost
	}
	rules, err := patch.Apply(room.Rules)
	if err != nil {
		return nil, ErrInvalidRules
	}
	room.Rules = rules
	return room, nil
}

func (m *Manager) StartGame(accountID int64, firstPlayer *int) (*Room, error) {
	room := m.roomForAccount(accountID)
	if room == nil {
		return nil, ErrNotInRoom
	}
	if room.Host != playerIDForAccount(room, accountID) {
		return nil, ErrNotHost
	}
	if room.State != StateLobby {
		return nil, ErrRoomInGame
	}
	if len(room.Players) < minPlayersPerRoom || len(room.Players) > maxPlayersPerRoom {
		return nil, ErrNotEnoughPlayers
	}
	for _, player := range room.Players {
		if !player.Connected {
			return nil, ErrPlayersDisconnected
		}
	}
	if firstPlayer != nil {
		if _, ok := room.PlayerByID(*firstPlayer); !ok {
			return nil, ErrInvalidArgs
		}
	}
	room.State = StateInGame
	return room, nil
}

func (m *Manager) SetConnected(accountID int64, connected bool) (*Room, error) {
	room := m.roomForAccount(accountID)
	if room == nil {
		return nil, ErrNotInRoom
	}
	index := room.playerIndexByAccount(accountID)
	if index < 0 {
		return nil, ErrNotInRoom
	}
	room.Players[index].Connected = connected
	if !connected && room.State == StateLobby && room.Players[index].ID == room.Host && len(room.Players) > 1 {
		start := (index + 1) % len(room.Players)
		hostIndex := chooseHostIndex(room.Players, start)
		room.Host = room.Players[hostIndex].ID
	}
	return room, nil
}

func (m *Manager) DestroyRoom(code string) (*Room, bool) {
	code = normalizeCode(code)
	room, ok := m.rooms[code]
	if !ok {
		return nil, false
	}
	delete(m.rooms, code)
	return room, true
}

func (m *Manager) RoomByCode(code string) (*Room, bool) {
	room, ok := m.rooms[normalizeCode(code)]
	return room, ok
}

func (m *Manager) RoomByAccount(accountID int64) (*Room, bool) {
	room := m.roomForAccount(accountID)
	return room, room != nil
}

func (m *Manager) roomForAccount(accountID int64) *Room {
	for _, room := range m.rooms {
		if room.playerIndexByAccount(accountID) >= 0 {
			return room
		}
	}
	return nil
}

func (m *Manager) newRoomCode() (string, error) {
	for range maxCodeAttempts {
		code, err := m.generateCode()
		if err != nil {
			return "", fmt.Errorf("%w: %v", ErrCodeGeneration, err)
		}
		if !isValidRoomCode(code) {
			return "", fmt.Errorf("%w: invalid code %q", ErrCodeGeneration, code)
		}
		if _, exists := m.rooms[code]; exists {
			continue
		}
		return code, nil
	}
	return "", fmt.Errorf("%w: exhausted attempts", ErrCodeGeneration)
}

func randomRoomCode() (string, error) {
	raw := make([]byte, roomCodeLength)
	if _, err := io.ReadFull(rand.Reader, raw); err != nil {
		return "", err
	}
	var builder strings.Builder
	builder.Grow(roomCodeLength)
	for _, b := range raw {
		builder.WriteByte(roomCodeAlphabet[int(b)%len(roomCodeAlphabet)])
	}
	return builder.String(), nil
}

func normalizeCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

func isValidRoomCode(code string) bool {
	if len(code) != roomCodeLength {
		return false
	}
	for i := range len(code) {
		if !strings.ContainsRune(roomCodeAlphabet, rune(code[i])) {
			return false
		}
	}
	return true
}

func (r *Room) playerIndexByAccount(accountID int64) int {
	for i := range r.Players {
		if r.Players[i].AccountID == accountID {
			return i
		}
	}
	return -1
}

func (r *Room) playerIndexByID(id int) int {
	for i := range r.Players {
		if r.Players[i].ID == id {
			return i
		}
	}
	return -1
}

func playerIDForAccount(room *Room, accountID int64) int {
	index := room.playerIndexByAccount(accountID)
	if index < 0 {
		return -1
	}
	return room.Players[index].ID
}

func removePlayerAt(room *Room, index int) {
	oldHostAccountID := room.Players[room.Host].AccountID
	hostRemoved := room.Players[index].AccountID == oldHostAccountID
	room.Players = append(room.Players[:index], room.Players[index+1:]...)
	for i := range room.Players {
		room.Players[i].ID = i
	}
	if len(room.Players) == 0 {
		room.Host = -1
		return
	}
	if hostRemoved {
		start := index
		if start >= len(room.Players) {
			start = 0
		}
		hostIndex := chooseHostIndex(room.Players, start)
		room.Host = room.Players[hostIndex].ID
		return
	}
	for i := range room.Players {
		if room.Players[i].AccountID == oldHostAccountID {
			room.Host = i
			return
		}
	}
}

func chooseHostIndex(players []Player, start int) int {
	n := len(players)
	if n == 0 {
		return -1
	}
	start %= n
	for i := range n {
		index := (start + i) % n
		if players[index].Connected {
			return index
		}
	}
	return start
}
