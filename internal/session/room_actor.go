package session

import (
	"slices"

	"github.com/slythom/skulldo/internal/engine"
	"github.com/slythom/skulldo/internal/lobby"
	"github.com/slythom/skulldo/internal/protocol"
	viewpkg "github.com/slythom/skulldo/internal/view"
)

type RoomActor struct {
	registry *Registry
	room     *lobby.Room
	commands chan func()
	seq      int
	game     *engine.Game
}

func newRoomActor(registry *Registry, room *lobby.Room) *RoomActor {
	actor := &RoomActor{
		registry: registry,
		room:     room,
		commands: make(chan func()),
	}
	go actor.run()
	return actor
}

func (a *RoomActor) run() {
	for command := range a.commands {
		command()
	}
}

func (a *RoomActor) call(fn func()) {
	done := make(chan struct{})
	a.commands <- func() {
		fn()
		close(done)
	}
	<-done
}

func (a *RoomActor) deliver(accountID int64, message protocol.ServerMessage) {
	a.registry.deliver(accountID, message)
}

func (a *RoomActor) usernames() []string {
	usernames := make([]string, len(a.room.Players))
	for _, player := range a.room.Players {
		if player.ID >= 0 && player.ID < len(usernames) {
			usernames[player.ID] = player.Username
		}
	}
	return usernames
}

func (a *RoomActor) playerIDForAccount(accountID int64) (engine.PlayerID, bool) {
	for _, player := range a.room.Players {
		if player.AccountID == accountID {
			return engine.PlayerID(player.ID), true
		}
	}
	return 0, false
}

func (a *RoomActor) broadcastRoom() {
	snapshot := a.room.Snapshot()
	for _, player := range a.room.Players {
		if player.Connected {
			a.deliver(player.AccountID, protocol.RoomMessage{Room: snapshot})
		}
	}
}

func (a *RoomActor) deliverEventsAndViews(seq int, events []engine.Event) {
	if a.game == nil {
		return
	}
	usernames := a.usernames()
	for _, player := range a.room.Players {
		if !player.Connected {
			continue
		}
		viewer := engine.PlayerID(player.ID)
		for _, event := range viewpkg.FilterEvents(events, viewer) {
			a.deliver(player.AccountID, protocol.EventMessage{Seq: seq, Event: event})
		}
		view := viewpkg.Build(a.game, usernames, viewer)
		a.deliver(player.AccountID, protocol.ViewMessage{Seq: seq, View: view})
	}
}

func (a *RoomActor) finishGameIfNeeded() {
	if a.game == nil || a.game.State != engine.StateGameEnd {
		return
	}
	a.room.State = lobby.StateLobby
	a.broadcastRoom()
}

func (a *RoomActor) clearEndedGameOnMembershipChange() {
	if a.game != nil && a.game.State == engine.StateGameEnd {
		a.game = nil
	}
}

func (a *RoomActor) sendActionError(accountID int64, protoErr *protocol.ErrorMessage) {
	a.deliver(accountID, protoErr)
	if a.game == nil {
		return
	}
	playerID, ok := a.playerIDForAccount(accountID)
	if !ok {
		return
	}
	view := viewpkg.Build(a.game, a.usernames(), playerID)
	a.deliver(accountID, protocol.ViewMessage{Seq: a.seq, View: view})
}

func (a *RoomActor) joinRoom(accountID int64, username, requestID string) (protocol.RoomView, error) {
	a.registry.lobbyMu.Lock()
	room, err := a.registry.lobby.JoinRoom(a.room.Code, accountID, username)
	a.registry.lobbyMu.Unlock()
	if err != nil {
		protoErr := lobbyError(requestID, err)
		a.deliver(accountID, protoErr)
		return protocol.RoomView{}, protoErr
	}
	a.clearEndedGameOnMembershipChange()
	a.registry.attachAccount(accountID, a)
	a.broadcastRoom()
	return room.Snapshot(), nil
}

func (a *RoomActor) leaveRoom(accountID int64, requestID string) error {
	a.registry.lobbyMu.Lock()
	_, destroyed, err := a.registry.lobby.LeaveRoom(accountID)
	a.registry.lobbyMu.Unlock()
	if err != nil {
		protoErr := lobbyError(requestID, err)
		a.deliver(accountID, protoErr)
		return protoErr
	}
	a.registry.detachAccount(accountID, a)
	a.deliver(accountID, protocol.RoomLeft{Reason: protocol.RoomLeftReasonLeft})
	if destroyed {
		a.registry.removeActor(a)
		return nil
	}
	a.clearEndedGameOnMembershipChange()
	a.broadcastRoom()
	return nil
}

func (a *RoomActor) kickPlayer(accountID int64, targetID int, requestID string) error {
	a.registry.lobbyMu.Lock()
	_, kickedAccountID, err := a.registry.lobby.KickPlayer(accountID, targetID)
	a.registry.lobbyMu.Unlock()
	if err != nil {
		protoErr := lobbyError(requestID, err)
		a.deliver(accountID, protoErr)
		return protoErr
	}
	a.registry.detachAccount(kickedAccountID, a)
	a.deliver(kickedAccountID, protocol.RoomLeft{Reason: protocol.RoomLeftReasonKicked})
	a.clearEndedGameOnMembershipChange()
	a.broadcastRoom()
	return nil
}

func (a *RoomActor) updateRoom(accountID int64, patch protocol.RulesPatch, requestID string) (protocol.RoomView, error) {
	a.registry.lobbyMu.Lock()
	room, err := a.registry.lobby.UpdateRoom(accountID, patch)
	a.registry.lobbyMu.Unlock()
	if err != nil {
		protoErr := lobbyError(requestID, err)
		a.deliver(accountID, protoErr)
		return protocol.RoomView{}, protoErr
	}
	a.broadcastRoom()
	return room.Snapshot(), nil
}

func (a *RoomActor) startGame(accountID int64, firstPlayer *int, requestID string) (protocol.RoomView, error) {
	a.registry.lobbyMu.Lock()
	room, err := a.registry.lobby.StartGame(accountID, firstPlayer)
	a.registry.lobbyMu.Unlock()
	if err != nil {
		protoErr := lobbyError(requestID, err)
		a.deliver(accountID, protoErr)
		return protocol.RoomView{}, protoErr
	}

	rules := engine.RulesConfig{
		LastChanceDisc:               room.Rules.LastChanceDisc,
		DoubleEliminationFirstPlayer: room.Rules.DoubleEliminationFirstPlayer,
	}
	var firstPlayerID *engine.PlayerID
	if firstPlayer != nil {
		value := engine.PlayerID(*firstPlayer)
		firstPlayerID = &value
	}
	rng := a.registry.cfg.NewRNG()
	if rng == nil {
		rng = defaultNewRNG()
	}
	game, initialEvents, err := engine.NewGame(len(room.Players), rules, firstPlayerID, rng)
	if err != nil {
		room.State = lobby.StateLobby
		protoErr := newProtocolError(requestID, protocol.CodeInternalError, "unable to start game")
		a.deliver(accountID, protoErr)
		return protocol.RoomView{}, protoErr
	}
	a.game = game
	a.seq++
	a.broadcastRoom()
	a.deliverEventsAndViews(a.seq, initialEvents)
	return room.Snapshot(), nil
}

func (a *RoomActor) action(accountID int64, message protocol.ActionMessage) error {
	playerID, ok := a.playerIDForAccount(accountID)
	if !ok {
		protoErr := newProtocolError(message.ID, protocol.CodeNotInGame, "account is not in a game")
		a.sendActionError(accountID, protoErr)
		return protoErr
	}
	if a.game == nil || a.room.State != lobby.StateInGame {
		code := protocol.CodeNotInGame
		if a.game != nil && a.game.State == engine.StateGameEnd {
			code = protocol.CodeGameOver
		}
		protoErr := newProtocolError(message.ID, code, "account is not in an active game")
		a.sendActionError(accountID, protoErr)
		return protoErr
	}
	if a.game.State == engine.StateGameEnd {
		protoErr := newProtocolError(message.ID, protocol.CodeGameOver, "game is over")
		a.sendActionError(accountID, protoErr)
		return protoErr
	}
	if !isKnownAction(message.Action) {
		protoErr := newProtocolError(message.ID, protocol.CodeUnknownAction, "unknown action")
		a.sendActionError(accountID, protoErr)
		return protoErr
	}
	if !slices.Contains(a.game.ExpectedActors(), playerID) {
		protoErr := newProtocolError(message.ID, protocol.CodeNotExpectedActor, "player is not an expected actor")
		a.sendActionError(accountID, protoErr)
		return protoErr
	}
	if !hasLegalActionName(a.game.LegalActions(playerID), message.Action) {
		protoErr := newProtocolError(message.ID, protocol.CodeIllegalAction, "action is not legal in the current state")
		a.sendActionError(accountID, protoErr)
		return protoErr
	}
	if err := protocol.ValidateActionArgs(message.Action, message.Args); err != nil {
		code := protocol.CodeInvalidArgs
		if errorCode, ok := protocol.ErrorCodeOf(err); ok {
			code = errorCode
		}
		protoErr := newProtocolError(message.ID, code, "invalid action arguments")
		a.sendActionError(accountID, protoErr)
		return protoErr
	}
	engineAction, err := parseEngineAction(message.Action, message.Args)
	if err != nil {
		protoErr := newProtocolError(message.ID, protocol.CodeInvalidArgs, "invalid action arguments")
		a.sendActionError(accountID, protoErr)
		return protoErr
	}
	events, err := a.game.Apply(playerID, engineAction)
	if err != nil {
		protoErr := engineError(message.ID, err)
		a.sendActionError(accountID, protoErr)
		return protoErr
	}
	a.seq++
	a.deliverEventsAndViews(a.seq, events)
	a.finishGameIfNeeded()
	return nil
}

func (a *RoomActor) forfeit(accountID int64, requestID string) error {
	playerID, ok := a.playerIDForAccount(accountID)
	if !ok {
		protoErr := newProtocolError(requestID, protocol.CodeNotInGame, "account is not in a game")
		a.sendActionError(accountID, protoErr)
		return protoErr
	}
	if a.game == nil || a.room.State != lobby.StateInGame {
		code := protocol.CodeNotInGame
		if a.game != nil && a.game.State == engine.StateGameEnd {
			code = protocol.CodeGameOver
		}
		protoErr := newProtocolError(requestID, code, "account is not in an active game")
		a.sendActionError(accountID, protoErr)
		return protoErr
	}
	if a.game.State == engine.StateGameEnd {
		protoErr := newProtocolError(requestID, protocol.CodeGameOver, "game is over")
		a.sendActionError(accountID, protoErr)
		return protoErr
	}
	if a.game.Players[playerID].Eliminated {
		protoErr := newProtocolError(requestID, protocol.CodeAlreadyEliminated, "player is already eliminated")
		a.sendActionError(accountID, protoErr)
		return protoErr
	}
	events, err := a.game.Apply(playerID, engine.Forfeit{})
	if err != nil {
		protoErr := engineError(requestID, err)
		a.sendActionError(accountID, protoErr)
		return protoErr
	}
	a.seq++
	a.deliverEventsAndViews(a.seq, events)
	a.finishGameIfNeeded()
	return nil
}
