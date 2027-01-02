package session

import (
	cryptorand "crypto/rand"
	"encoding/binary"
	"math/rand/v2"
	"strings"
	"sync"

	"github.com/slythom/skulldo/internal/lobby"
	"github.com/slythom/skulldo/internal/protocol"
)

type Deliverer interface {
	Deliver(accountID int64, message protocol.ServerMessage)
}

type Config struct {
	MaxRooms  int
	Deliverer Deliverer
	NewRNG    func() *rand.Rand
}

type Registry struct {
	cfg Config

	lobbyMu sync.Mutex
	lobby   *lobby.Manager

	mu            sync.Mutex
	actors        map[string]*RoomActor
	accountActors map[int64]*RoomActor
}

func NewRegistry(cfg Config) *Registry {
	if cfg.Deliverer == nil {
		cfg.Deliverer = nopDeliverer{}
	}
	if cfg.NewRNG == nil {
		cfg.NewRNG = defaultNewRNG
	}
	return &Registry{
		cfg:           cfg,
		lobby:         lobby.NewManager(cfg.MaxRooms),
		actors:        make(map[string]*RoomActor),
		accountActors: make(map[int64]*RoomActor),
	}
}

type nopDeliverer struct{}

func (nopDeliverer) Deliver(int64, protocol.ServerMessage) {}

func defaultNewRNG() *rand.Rand {
	var seed [16]byte
	if _, err := cryptorand.Read(seed[:]); err == nil {
		return rand.New(rand.NewPCG(
			binary.LittleEndian.Uint64(seed[:8]),
			binary.LittleEndian.Uint64(seed[8:]),
		))
	}
	return rand.New(rand.NewPCG(1, 1))
}

func (r *Registry) CreateRoom(accountID int64, username string, patch protocol.RulesPatch, requestID string) (protocol.RoomView, error) {
	r.lobbyMu.Lock()
	room, err := r.lobby.CreateRoom(accountID, username, patch)
	r.lobbyMu.Unlock()
	if err != nil {
		protoErr := lobbyError(requestID, err)
		r.deliver(accountID, protoErr)
		return protocol.RoomView{}, protoErr
	}
	actor := newRoomActor(r, room)
	r.mu.Lock()
	r.actors[room.Code] = actor
	r.accountActors[accountID] = actor
	r.mu.Unlock()

	snapshot := room.Snapshot()
	r.deliver(accountID, protocol.RoomMessage{Room: snapshot})
	return snapshot, nil
}

func (r *Registry) JoinRoom(accountID int64, username, code, requestID string) (protocol.RoomView, error) {
	actor := r.actorForCode(code)
	if actor == nil {
		protoErr := newProtocolError(requestID, protocol.CodeRoomNotFound, "room not found")
		r.deliver(accountID, protoErr)
		return protocol.RoomView{}, protoErr
	}
	var (
		result protocol.RoomView
		err    error
	)
	actor.call(func() {
		result, err = actor.joinRoom(accountID, username, requestID)
	})
	return result, err
}

func (r *Registry) LeaveRoom(accountID int64, requestID string) error {
	actor := r.actorForAccount(accountID)
	if actor == nil {
		protoErr := newProtocolError(requestID, protocol.CodeNotInRoom, "account is not in a room")
		r.deliver(accountID, protoErr)
		return protoErr
	}
	var err error
	actor.call(func() {
		err = actor.leaveRoom(accountID, requestID)
	})
	return err
}

func (r *Registry) KickPlayer(accountID int64, targetID int, requestID string) error {
	actor := r.actorForAccount(accountID)
	if actor == nil {
		protoErr := newProtocolError(requestID, protocol.CodeNotInRoom, "account is not in a room")
		r.deliver(accountID, protoErr)
		return protoErr
	}
	var err error
	actor.call(func() {
		err = actor.kickPlayer(accountID, targetID, requestID)
	})
	return err
}

func (r *Registry) UpdateRoom(accountID int64, patch protocol.RulesPatch, requestID string) (protocol.RoomView, error) {
	actor := r.actorForAccount(accountID)
	if actor == nil {
		protoErr := newProtocolError(requestID, protocol.CodeNotInRoom, "account is not in a room")
		r.deliver(accountID, protoErr)
		return protocol.RoomView{}, protoErr
	}
	var (
		result protocol.RoomView
		err    error
	)
	actor.call(func() {
		result, err = actor.updateRoom(accountID, patch, requestID)
	})
	return result, err
}

func (r *Registry) StartGame(accountID int64, firstPlayer *int, requestID string) (protocol.RoomView, error) {
	actor := r.actorForAccount(accountID)
	if actor == nil {
		protoErr := newProtocolError(requestID, protocol.CodeNotInRoom, "account is not in a room")
		r.deliver(accountID, protoErr)
		return protocol.RoomView{}, protoErr
	}
	var (
		result protocol.RoomView
		err    error
	)
	actor.call(func() {
		result, err = actor.startGame(accountID, firstPlayer, requestID)
	})
	return result, err
}

func (r *Registry) Action(accountID int64, message protocol.ActionMessage) error {
	actor := r.actorForAccount(accountID)
	if actor == nil {
		protoErr := newProtocolError(message.ID, protocol.CodeNotInGame, "account is not in a game")
		r.deliver(accountID, protoErr)
		return protoErr
	}
	var err error
	actor.call(func() {
		err = actor.action(accountID, message)
	})
	return err
}

func (r *Registry) Forfeit(accountID int64, requestID string) error {
	actor := r.actorForAccount(accountID)
	if actor == nil {
		protoErr := newProtocolError(requestID, protocol.CodeNotInGame, "account is not in a game")
		r.deliver(accountID, protoErr)
		return protoErr
	}
	var err error
	actor.call(func() {
		err = actor.forfeit(accountID, requestID)
	})
	return err
}

func (r *Registry) actorForCode(code string) *RoomActor {
	code = normalizeRoomCode(code)
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.actors[code]
}

func (r *Registry) actorForAccount(accountID int64) *RoomActor {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.accountActors[accountID]
}

func (r *Registry) attachAccount(accountID int64, actor *RoomActor) {
	r.mu.Lock()
	r.accountActors[accountID] = actor
	r.mu.Unlock()
}

func (r *Registry) detachAccount(accountID int64, actor *RoomActor) {
	r.mu.Lock()
	if r.accountActors[accountID] == actor {
		delete(r.accountActors, accountID)
	}
	r.mu.Unlock()
}

func (r *Registry) removeActor(actor *RoomActor) {
	r.mu.Lock()
	delete(r.actors, actor.room.Code)
	for accountID, current := range r.accountActors {
		if current == actor {
			delete(r.accountActors, accountID)
		}
	}
	r.mu.Unlock()
}

func (r *Registry) deliver(accountID int64, message protocol.ServerMessage) {
	r.cfg.Deliverer.Deliver(accountID, message)
}

func normalizeRoomCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}
