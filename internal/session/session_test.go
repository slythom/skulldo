package session

import (
	"encoding/json/jsontext"
	"math/rand/v2"
	"sync"
	"testing"

	"github.com/slythom/skulldo/internal/protocol"
)

type captureDeliverer struct {
	mu       sync.Mutex
	messages map[int64][]protocol.ServerMessage
}

func newCaptureDeliverer() *captureDeliverer {
	return &captureDeliverer{messages: make(map[int64][]protocol.ServerMessage)}
}

func (c *captureDeliverer) Deliver(accountID int64, message protocol.ServerMessage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.messages[accountID] = append(c.messages[accountID], message)
}

func (c *captureDeliverer) Messages(accountID int64) []protocol.ServerMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]protocol.ServerMessage(nil), c.messages[accountID]...)
}

func (c *captureDeliverer) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.messages = make(map[int64][]protocol.ServerMessage)
}

func newTestRegistry(t *testing.T, maxRooms int) (*Registry, *captureDeliverer) {
	t.Helper()
	deliverer := newCaptureDeliverer()
	registry := NewRegistry(Config{
		MaxRooms:  maxRooms,
		Deliverer: deliverer,
		NewRNG: func() *rand.Rand {
			return rand.New(rand.NewPCG(1, 1))
		},
	})
	return registry, deliverer
}

func createAndStart(t *testing.T, registry *Registry, accounts []int64, names []string, firstPlayer *int) string {
	t.Helper()
	room, err := registry.CreateRoom(accounts[0], names[0], protocol.RulesPatch{}, "create")
	if err != nil {
		t.Fatalf("CreateRoom() error = %v", err)
	}
	for i := 1; i < len(accounts); i++ {
		if _, err := registry.JoinRoom(accounts[i], names[i], room.Code, "join"); err != nil {
			t.Fatalf("JoinRoom(%d) error = %v", accounts[i], err)
		}
	}
	if _, err := registry.StartGame(accounts[0], firstPlayer, "start"); err != nil {
		t.Fatalf("StartGame() error = %v", err)
	}
	return room.Code
}

func views(msgs []protocol.ServerMessage) []protocol.ViewMessage {
	out := []protocol.ViewMessage{}
	for _, msg := range msgs {
		if viewMsg, ok := msg.(protocol.ViewMessage); ok {
			out = append(out, viewMsg)
		}
	}
	return out
}

func events(msgs []protocol.ServerMessage) []protocol.EventMessage {
	out := []protocol.EventMessage{}
	for _, msg := range msgs {
		if eventMsg, ok := msg.(protocol.EventMessage); ok {
			out = append(out, eventMsg)
		}
	}
	return out
}

func rooms(msgs []protocol.ServerMessage) []protocol.RoomMessage {
	out := []protocol.RoomMessage{}
	for _, msg := range msgs {
		if roomMsg, ok := msg.(protocol.RoomMessage); ok {
			out = append(out, roomMsg)
		}
	}
	return out
}

func errorsIn(msgs []protocol.ServerMessage) []*protocol.ErrorMessage {
	out := []*protocol.ErrorMessage{}
	for _, msg := range msgs {
		if protoErr, ok := msg.(*protocol.ErrorMessage); ok {
			out = append(out, protoErr)
		}
	}
	return out
}

func messageTypes(msgs []protocol.ServerMessage) []string {
	out := make([]string, len(msgs))
	for i, msg := range msgs {
		out[i] = msg.Type()
	}
	return out
}

func TestCreateJoinStartBroadcast(t *testing.T) {
	registry, deliverer := newTestRegistry(t, 10)
	room, err := registry.CreateRoom(1, "alice", protocol.RulesPatch{}, "c-1")
	if err != nil {
		t.Fatalf("CreateRoom() error = %v", err)
	}
	if room.Code == "" || room.State != "LOBBY" || len(room.Players) != 1 {
		t.Fatalf("created room = %+v", room)
	}
	created := deliverer.Messages(1)
	if len(created) != 1 || created[0].Type() != protocol.TypeRoom {
		t.Fatalf("creator messages = %v", messageTypes(created))
	}

	if _, err := registry.JoinRoom(2, "bob", room.Code, "c-2"); err != nil {
		t.Fatalf("JoinRoom(2) error = %v", err)
	}
	if _, err := registry.JoinRoom(3, "carol", "  "+room.Code+"  ", "c-3"); err != nil {
		t.Fatalf("JoinRoom(3) error = %v", err)
	}
	if got := rooms(deliverer.Messages(1)); len(got) != 3 || len(got[2].Room.Players) != 3 {
		t.Fatalf("alice room messages = %+v", got)
	}
	if got := rooms(deliverer.Messages(2)); len(got) != 2 {
		t.Fatalf("bob room messages = %+v", got)
	}

	deliverer.Clear()
	started, err := registry.StartGame(1, new(0), "c-4")
	if err != nil {
		t.Fatalf("StartGame() error = %v", err)
	}
	if started.State != "IN_GAME" || len(started.Players) != 3 {
		t.Fatalf("started room = %+v", started)
	}
	for accountID := int64(1); accountID <= 3; accountID++ {
		msgs := deliverer.Messages(accountID)
		types := messageTypes(msgs)
		want := []string{protocol.TypeRoom, protocol.TypeEvent, protocol.TypeEvent, protocol.TypeView}
		if len(types) != len(want) {
			t.Fatalf("account %d message types = %v, want %v", accountID, types, want)
		}
		for i := range want {
			if types[i] != want[i] {
				t.Fatalf("account %d message types = %v, want %v", accountID, types, want)
			}
		}
		roomMsg := msgs[0].(protocol.RoomMessage)
		if roomMsg.Room.State != "IN_GAME" {
			t.Fatalf("room state = %q", roomMsg.Room.State)
		}
		evs := events(msgs)
		if evs[0].Seq != 1 || evs[0].Event.Kind() != protocol.EventGameStarted || evs[1].Event.Kind() != protocol.EventRoundStarted {
			t.Fatalf("initial events = %+v", evs)
		}
		viewMsg := views(msgs)[0]
		if viewMsg.Seq != 1 || viewMsg.View.State != "ROUND_PREP" || viewMsg.View.Self.PlayerID != int(accountID-1) {
			t.Fatalf("initial view = %+v", viewMsg)
		}
		if len(viewMsg.View.ExpectedActors) != 3 {
			t.Fatalf("expected actors = %v", viewMsg.View.ExpectedActors)
		}
	}
}

func TestActionFlowEventsThenViews(t *testing.T) {
	registry, deliverer := newTestRegistry(t, 10)
	createAndStart(t, registry, []int64{1, 2, 3}, []string{"alice", "bob", "carol"}, new(0))
	deliverer.Clear()

	// Round prep: each player places one disc.
	actions := []struct {
		account int64
		disc    string
	}{
		{1, "flower"},
		{2, "skull"},
		{3, "flower"},
	}
	for i, tc := range actions {
		msg := protocol.ActionMessage{
			ID:     "a-" + string(rune('0'+i)),
			Action: protocol.ActionPlaceInitialDisc,
			Args:   map[string]jsontext.Value{"disc": jsontext.Value(`"` + tc.disc + `"`)},
		}
		if err := registry.Action(tc.account, msg); err != nil {
			t.Fatalf("PlaceInitialDisc account %d error = %v", tc.account, err)
		}
		wantSeq := i + 2
		for accountID := int64(1); accountID <= 3; accountID++ {
			msgs := deliverer.Messages(accountID)
			// Check the last event + view for this action.
			viewMsgs := views(msgs)
			evMsgs := events(msgs)
			if len(viewMsgs) != i+1 || len(evMsgs) != i+1 {
				t.Fatalf("account %d counts events=%d views=%d", accountID, len(evMsgs), len(viewMsgs))
			}
			if evMsgs[i].Seq != wantSeq || evMsgs[i].Event.Kind() != protocol.EventInitialDiscPlaced {
				t.Fatalf("event = %+v", evMsgs[i])
			}
			if viewMsgs[i].Seq != wantSeq {
				t.Fatalf("view seq = %d, want %d", viewMsgs[i].Seq, wantSeq)
			}
		}
	}
	// The last view is PLACE_OR_CHALLENGE, current player is alice (0).
	aliceView := views(deliverer.Messages(1))[2]
	if aliceView.View.State != "PLACE_OR_CHALLENGE" || len(aliceView.View.Self.LegalActions) != 2 {
		t.Fatalf("alice view = %+v", aliceView.View)
	}
	bobView := views(deliverer.Messages(2))[2]
	if len(bobView.View.Self.LegalActions) != 0 {
		t.Fatalf("bob legal actions = %+v", bobView.View.Self.LegalActions)
	}

	// Start challenge with 1 -> BIDDING.
	if err := registry.Action(1, protocol.ActionMessage{
		ID:     "a-3",
		Action: protocol.ActionStartChallenge,
		Args:   map[string]jsontext.Value{"n": jsontext.Value(`1`)},
	}); err != nil {
		t.Fatalf("StartChallenge error = %v", err)
	}
	// Bob bids max (3 total discs) -> BiddingEnded and REVEAL_OWN.
	if err := registry.Action(2, protocol.ActionMessage{
		ID:     "a-4",
		Action: protocol.ActionBid,
		Args:   map[string]jsontext.Value{"k": jsontext.Value(`3`)},
	}); err != nil {
		t.Fatalf("Bid error = %v", err)
	}
	bobEvents := events(deliverer.Messages(2))
	if len(bobEvents) < 6 || bobEvents[len(bobEvents)-2].Event.Kind() != protocol.EventBidPlaced || bobEvents[len(bobEvents)-1].Event.Kind() != protocol.EventBiddingEnded {
		t.Fatalf("bob events = %+v", bobEvents)
	}
	lastView := views(deliverer.Messages(1))
	final := lastView[len(lastView)-1]
	if final.Seq != 6 || final.View.State != "REVEAL_OWN" || final.View.Table.Challenger == nil || *final.View.Table.Challenger != 1 || final.View.Table.Target == nil || *final.View.Table.Target != 3 {
		t.Fatalf("final view = %+v", final)
	}
}

func TestActionErrorsDoNotConsumeSeq(t *testing.T) {
	registry, deliverer := newTestRegistry(t, 10)
	createAndStart(t, registry, []int64{1, 2, 3}, []string{"alice", "bob", "carol"}, new(0))
	deliverer.Clear()

	// Unknown action by an expected actor.
	err := registry.Action(1, protocol.ActionMessage{ID: "e-1", Action: "Nope"})
	assertErrorCode(t, err, protocol.CodeUnknownAction)
	msgs := deliverer.Messages(1)
	if len(msgs) != 2 || msgs[0].Type() != protocol.TypeError || msgs[1].Type() != protocol.TypeView {
		t.Fatalf("error messages = %v", messageTypes(msgs))
	}
	protoErr := msgs[0].(*protocol.ErrorMessage)
	if protoErr.ID != "e-1" || protoErr.Code != protocol.CodeUnknownAction {
		t.Fatalf("error = %+v", protoErr)
	}
	if viewMsg := msgs[1].(protocol.ViewMessage); viewMsg.Seq != 1 {
		t.Fatalf("error view seq = %d, want 1", viewMsg.Seq)
	}

	// Valid action after error must use seq 2 (no seq consumed by error).
	if err := registry.Action(1, protocol.ActionMessage{
		ID: "a-1", Action: protocol.ActionPlaceInitialDisc,
		Args: map[string]jsontext.Value{"disc": jsontext.Value(`"flower"`)},
	}); err != nil {
		t.Fatalf("valid action after error = %v", err)
	}
	aliceViews := views(deliverer.Messages(1))
	if aliceViews[len(aliceViews)-1].Seq != 2 {
		t.Fatalf("valid action seq = %d, want 2", aliceViews[len(aliceViews)-1].Seq)
	}
	// Finish round prep for all players.
	_ = registry.Action(2, protocol.ActionMessage{ID: "a-2", Action: protocol.ActionPlaceInitialDisc, Args: map[string]jsontext.Value{"disc": jsontext.Value(`"flower"`)}})
	_ = registry.Action(3, protocol.ActionMessage{ID: "a-3", Action: protocol.ActionPlaceInitialDisc, Args: map[string]jsontext.Value{"disc": jsontext.Value(`"flower"`)}})
	deliverer.Clear()

	// Not expected actor (bob while alice is current).
	err = registry.Action(2, protocol.ActionMessage{ID: "e-2", Action: protocol.ActionStartChallenge, Args: map[string]jsontext.Value{"n": jsontext.Value(`1`)}})
	assertErrorCode(t, err, protocol.CodeNotExpectedActor)
	// Expected actor but illegal action in state.
	err = registry.Action(1, protocol.ActionMessage{ID: "e-3", Action: protocol.ActionRevealNextOwnDisc})
	assertErrorCode(t, err, protocol.CodeIllegalAction)
	// Legal action with invalid args.
	err = registry.Action(1, protocol.ActionMessage{ID: "e-4", Action: protocol.ActionStartChallenge, Args: map[string]jsontext.Value{"n": jsontext.Value(`0`)}})
	assertErrorCode(t, err, protocol.CodeInvalidArgs)
	for _, accountID := range []int64{1, 2} {
		msgs := deliverer.Messages(accountID)
		if len(msgs) == 0 || msgs[0].Type() != protocol.TypeError {
			t.Fatalf("account %d error messages = %v", accountID, messageTypes(msgs))
		}
		if viewMsg := views(msgs)[0]; viewMsg.Seq != 4 {
			t.Fatalf("account %d error view seq = %d, want 4", accountID, viewMsg.Seq)
		}
	}
	// No error consumed seq: valid challenge is seq 5.
	if err := registry.Action(1, protocol.ActionMessage{ID: "a-4", Action: protocol.ActionStartChallenge, Args: map[string]jsontext.Value{"n": jsontext.Value(`1`)}}); err != nil {
		t.Fatalf("valid StartChallenge error = %v", err)
	}
	last := views(deliverer.Messages(1))
	if last[len(last)-1].Seq != 5 {
		t.Fatalf("challenge seq = %d, want 5", last[len(last)-1].Seq)
	}

	// Account not in any room.
	deliverer.Clear()
	err = registry.Action(99, protocol.ActionMessage{ID: "e-5", Action: protocol.ActionPass})
	assertErrorCode(t, err, protocol.CodeNotInGame)
	msgs = deliverer.Messages(99)
	if len(msgs) != 1 || msgs[0].Type() != protocol.TypeError {
		t.Fatalf("outside action messages = %v", messageTypes(msgs))
	}
}

func TestForfeitGameEndAndRematch(t *testing.T) {
	registry, deliverer := newTestRegistry(t, 10)
	createAndStart(t, registry, []int64{1, 2, 3}, []string{"alice", "bob", "carol"}, new(0))
	deliverer.Clear()

	// First forfeit: game continues, eliminated player stays member and receives views.
	if err := registry.Forfeit(2, "f-1"); err != nil {
		t.Fatalf("Forfeit(2) error = %v", err)
	}
	for accountID := int64(1); accountID <= 3; accountID++ {
		msgs := deliverer.Messages(accountID)
		if len(msgs) != 2 || msgs[0].Type() != protocol.TypeEvent || msgs[1].Type() != protocol.TypeView {
			t.Fatalf("account %d messages = %v", accountID, messageTypes(msgs))
		}
		ev := msgs[0].(protocol.EventMessage)
		if ev.Seq != 2 || ev.Event.Kind() != protocol.EventPlayerEliminated {
			t.Fatalf("forfeit event = %+v", ev)
		}
		viewMsg := msgs[1].(protocol.ViewMessage)
		if viewMsg.Seq != 2 || viewMsg.View.State != "ROUND_PREP" || !viewMsg.View.Players[1].Eliminated {
			t.Fatalf("forfeit view = %+v", viewMsg.View)
		}
	}
	// Second forfeit by already eliminated player while game is active.
	err := registry.Forfeit(2, "f-2")
	assertErrorCode(t, err, protocol.CodeAlreadyEliminated)

	// Second elimination leaves a last survivor: GAME_END, then room returns to LOBBY.
	deliverer.Clear()
	if err := registry.Forfeit(3, "f-3"); err != nil {
		t.Fatalf("Forfeit(3) error = %v", err)
	}
	for accountID := int64(1); accountID <= 3; accountID++ {
		msgs := deliverer.Messages(accountID)
		types := messageTypes(msgs)
		want := []string{protocol.TypeEvent, protocol.TypeEvent, protocol.TypeEvent, protocol.TypeView, protocol.TypeRoom}
		if len(types) != len(want) {
			t.Fatalf("account %d types = %v, want %v", accountID, types, want)
		}
		for i := range want {
			if types[i] != want[i] {
				t.Fatalf("account %d types = %v, want %v", accountID, types, want)
			}
		}
		viewMsg := msgs[3].(protocol.ViewMessage)
		if viewMsg.Seq != 3 || viewMsg.View.State != "GAME_END" || viewMsg.View.Winner == nil || *viewMsg.View.Winner != 0 {
			t.Fatalf("final view = %+v", viewMsg)
		}
		if viewMsg.View.EndReason == nil || *viewMsg.View.EndReason != "last_survivor" {
			t.Fatalf("end reason = %v", viewMsg.View.EndReason)
		}
		roomMsg := msgs[4].(protocol.RoomMessage)
		if roomMsg.Room.State != "LOBBY" || len(roomMsg.Room.Players) != 3 {
			t.Fatalf("post-game room = %+v", roomMsg.Room)
		}
	}

	// Action and forfeit after game end return GAME_OVER (with final view).
	err = registry.Action(1, protocol.ActionMessage{ID: "g-1", Action: protocol.ActionPass})
	assertErrorCode(t, err, protocol.CodeGameOver)
	err = registry.Forfeit(1, "g-2")
	assertErrorCode(t, err, protocol.CodeGameOver)

	// Rematch: same players, seq continues (4), first player can be chosen.
	deliverer.Clear()
	if _, err := registry.StartGame(1, new(2), "start-2"); err != nil {
		t.Fatalf("rematch StartGame() error = %v", err)
	}
	msgs := deliverer.Messages(1)
	types := messageTypes(msgs)
	want := []string{protocol.TypeRoom, protocol.TypeEvent, protocol.TypeEvent, protocol.TypeView}
	if len(types) != len(want) {
		t.Fatalf("rematch message types = %v", types)
	}
	viewMsg := msgs[3].(protocol.ViewMessage)
	if viewMsg.Seq != 4 || viewMsg.View.State != "ROUND_PREP" || viewMsg.View.FirstPlayer != 2 {
		t.Fatalf("rematch view = %+v", viewMsg)
	}
	for _, player := range viewMsg.View.Players {
		if player.Eliminated {
			t.Fatalf("rematch player should be alive: %+v", player)
		}
	}
}

func TestForfeitOutsideGame(t *testing.T) {
	registry, deliverer := newTestRegistry(t, 10)
	if _, err := registry.CreateRoom(1, "alice", protocol.RulesPatch{}, "c-1"); err != nil {
		t.Fatal(err)
	}
	deliverer.Clear()
	err := registry.Forfeit(1, "f-lobby")
	assertErrorCode(t, err, protocol.CodeNotInGame)
	msgs := deliverer.Messages(1)
	if len(msgs) != 1 || msgs[0].Type() != protocol.TypeError {
		t.Fatalf("lobby forfeit messages = %v", messageTypes(msgs))
	}
	err = registry.Forfeit(99, "f-none")
	assertErrorCode(t, err, protocol.CodeNotInGame)
}

func TestLobbyOperationsThroughRegistry(t *testing.T) {
	registry, deliverer := newTestRegistry(t, 2)

	// Create / errors.
	if _, err := registry.CreateRoom(1, "alice", protocol.RulesPatch{}, "c-1"); err != nil {
		t.Fatal(err)
	}
	_, err := registry.CreateRoom(1, "alice", protocol.RulesPatch{}, "c-dup")
	assertErrorCode(t, err, protocol.CodeAlreadyInRoom)
	if errs := errorsIn(deliverer.Messages(1)); len(errs) == 0 || errs[len(errs)-1].ID != "c-dup" {
		t.Fatalf("duplicate create errors = %+v", errs)
	}
	bad := "other"
	_, err = registry.CreateRoom(3, "carol", protocol.RulesPatch{DoubleEliminationFirstPlayer: &bad}, "c-rules")
	assertErrorCode(t, err, protocol.CodeInvalidRules)
	if _, err := registry.CreateRoom(2, "bob", protocol.RulesPatch{}, "c-2"); err != nil {
		t.Fatal(err)
	}
	_, err = registry.CreateRoom(3, "carol", protocol.RulesPatch{}, "c-3")
	assertErrorCode(t, err, protocol.CodeServerBusy)

	room1 := registry.actorForAccount(1)
	code := room1.room.Code
	deliverer.Clear()

	// Join errors and success.
	_, err = registry.JoinRoom(3, "carol", "UNKNOWN", "j-unknown")
	assertErrorCode(t, err, protocol.CodeRoomNotFound)
	if _, err := registry.JoinRoom(3, "carol", code, "j-1"); err != nil {
		t.Fatal(err)
	}
	_, err = registry.JoinRoom(3, "carol", code, "j-dup")
	assertErrorCode(t, err, protocol.CodeAlreadyInRoom)
	if _, err := registry.JoinRoom(4, "dave", code, "j-2"); err != nil {
		t.Fatal(err)
	}
	deliverer.Clear()

	// Update errors and success.
	_, err = registry.UpdateRoom(4, protocol.RulesPatch{}, "u-nonhost")
	assertErrorCode(t, err, protocol.CodeNotHost)
	_, err = registry.UpdateRoom(1, protocol.RulesPatch{DoubleEliminationFirstPlayer: &bad}, "u-bad")
	assertErrorCode(t, err, protocol.CodeInvalidRules)
	if _, err := registry.UpdateRoom(1, protocol.RulesPatch{LastChanceDisc: new(true)}, "u-ok"); err != nil {
		t.Fatal(err)
	}
	if got := rooms(deliverer.Messages(4)); len(got) == 0 || !got[len(got)-1].Room.Rules.LastChanceDisc {
		t.Fatalf("updated room messages = %+v", got)
	}

	// Kick errors and success.
	err = registry.KickPlayer(4, 0, "k-nonhost")
	assertErrorCode(t, err, protocol.CodeNotHost)
	err = registry.KickPlayer(1, 0, "k-host")
	assertErrorCode(t, err, protocol.CodeInvalidArgs)
	err = registry.KickPlayer(1, 99, "k-unknown")
	assertErrorCode(t, err, protocol.CodeInvalidArgs)
	deliverer.Clear()
	if err := registry.KickPlayer(1, 1, "k-ok"); err != nil {
		t.Fatalf("KickPlayer() error = %v", err)
	}
	kickedMsgs := deliverer.Messages(3)
	if len(kickedMsgs) != 1 || kickedMsgs[0].Type() != protocol.TypeRoomLeft || kickedMsgs[0].(protocol.RoomLeft).Reason != protocol.RoomLeftReasonKicked {
		t.Fatalf("kicked messages = %v", messageTypes(kickedMsgs))
	}
	if got := rooms(deliverer.Messages(1)); len(got) == 0 || len(got[len(got)-1].Room.Players) != 2 {
		t.Fatalf("remaining room = %+v", got)
	}
	// Kicked account is no longer in a room.
	err = registry.LeaveRoom(3, "l-kicked")
	assertErrorCode(t, err, protocol.CodeNotInRoom)

	// Non-host leave in a non-empty room keeps the room and broadcasts it.
	deliverer.Clear()
	if err := registry.LeaveRoom(4, "l-dave"); err != nil {
		t.Fatalf("LeaveRoom(4) error = %v", err)
	}
	if msgs := deliverer.Messages(4); len(msgs) != 1 || msgs[0].Type() != protocol.TypeRoomLeft || msgs[0].(protocol.RoomLeft).Reason != protocol.RoomLeftReasonLeft {
		t.Fatalf("dave leave messages = %v", messageTypes(msgs))
	}
	if got := rooms(deliverer.Messages(1)); len(got) == 0 || len(got[len(got)-1].Room.Players) != 1 {
		t.Fatalf("alice room after dave leave = %+v", got)
	}

	// Leave last member destroys the room.
	if err := registry.LeaveRoom(2, "l-1"); err != nil {
		t.Fatalf("LeaveRoom(2) error = %v", err)
	}
	msgs := deliverer.Messages(2)
	if len(msgs) != 1 || msgs[0].Type() != protocol.TypeRoomLeft || msgs[0].(protocol.RoomLeft).Reason != protocol.RoomLeftReasonLeft {
		t.Fatalf("leave messages = %v", messageTypes(msgs))
	}
	if registry.actorForAccount(2) != nil {
		t.Fatal("destroyed room actor still registered")
	}
	err = registry.LeaveRoom(2, "l-again")
	assertErrorCode(t, err, protocol.CodeNotInRoom)

	// StartGame errors through registry.
	_, err = registry.StartGame(99, nil, "s-none")
	assertErrorCode(t, err, protocol.CodeNotInRoom)
	_, err = registry.StartGame(1, nil, "s-few")
	assertErrorCode(t, err, protocol.CodeNotEnoughPlayers)
	_, err = registry.UpdateRoom(99, protocol.RulesPatch{}, "u-none")
	assertErrorCode(t, err, protocol.CodeNotInRoom)
	err = registry.KickPlayer(99, 0, "k-none")
	assertErrorCode(t, err, protocol.CodeNotInRoom)

	// Last member of room 1 leaves: room is destroyed and account is free.
	if err := registry.LeaveRoom(1, "l-alice"); err != nil {
		t.Fatalf("LeaveRoom(1) error = %v", err)
	}
	if registry.actorForAccount(1) != nil {
		t.Fatal("room 1 actor still registered after last leave")
	}
	if _, err := registry.CreateRoom(1, "alice", protocol.RulesPatch{}, "c-again"); err != nil {
		t.Fatalf("CreateRoom after room destruction error = %v", err)
	}
}

func TestLobbyInGameErrors(t *testing.T) {
	registry, _ := newTestRegistry(t, 10)
	createAndStart(t, registry, []int64{1, 2, 3}, []string{"alice", "bob", "carol"}, new(0))
	err := registry.LeaveRoom(2, "l-game")
	assertErrorCode(t, err, protocol.CodeRoomInGame)
	_, err = registry.UpdateRoom(1, protocol.RulesPatch{}, "u-game")
	assertErrorCode(t, err, protocol.CodeRoomInGame)
	err = registry.KickPlayer(1, 1, "k-game")
	assertErrorCode(t, err, protocol.CodeRoomInGame)
}

func TestConcurrentActionsSerialized(t *testing.T) {
	registry, deliverer := newTestRegistry(t, 10)
	createAndStart(t, registry, []int64{1, 2, 3}, []string{"alice", "bob", "carol"}, new(0))
	deliverer.Clear()

	var wg sync.WaitGroup
	errs := make([]error, 3)
	for i := range 3 {
		wg.Go(func() {
			errs[i] = registry.Action(int64(i+1), protocol.ActionMessage{
				ID:     "conc-" + string(rune('0'+i)),
				Action: protocol.ActionPlaceInitialDisc,
				Args:   map[string]jsontext.Value{"disc": jsontext.Value(`"flower"`)},
			})
		})
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent action %d error = %v", i, err)
		}
	}
	for accountID := int64(1); accountID <= 3; accountID++ {
		viewMsgs := views(deliverer.Messages(accountID))
		if len(viewMsgs) != 3 {
			t.Fatalf("account %d views = %d, want 3", accountID, len(viewMsgs))
		}
		seen := map[int]bool{}
		for _, msg := range viewMsgs {
			seen[msg.Seq] = true
		}
		for seq := 2; seq <= 4; seq++ {
			if !seen[seq] {
				t.Fatalf("account %d missing seq %d in %+v", accountID, seq, viewMsgs)
			}
		}
	}

	// Two concurrent actions from the same account: only one succeeds.
	deliverer.Clear()
	errs = make([]error, 2)
	for i := range 2 {
		wg.Go(func() {
			errs[i] = registry.Action(1, protocol.ActionMessage{
				ID:     "same-" + string(rune('0'+i)),
				Action: protocol.ActionStartChallenge,
				Args:   map[string]jsontext.Value{"n": jsontext.Value(`1`)},
			})
		})
	}
	wg.Wait()
	successes, failures := 0, 0
	for _, err := range errs {
		if err == nil {
			successes++
			continue
		}
		failures++
		assertErrorCode(t, err, protocol.CodeNotExpectedActor)
	}
	if successes != 1 || failures != 1 {
		t.Fatalf("same-account concurrent actions: successes=%d failures=%d errs=%v", successes, failures, errs)
	}
}

func TestEndedGameClearedOnMembershipChange(t *testing.T) {
	registry, deliverer := newTestRegistry(t, 10)
	createAndStart(t, registry, []int64{1, 2, 3}, []string{"alice", "bob", "carol"}, new(0))
	if err := registry.Forfeit(2, "f-1"); err != nil {
		t.Fatal(err)
	}
	if err := registry.Forfeit(3, "f-2"); err != nil {
		t.Fatal(err)
	}
	if err := registry.LeaveRoom(2, "l-1"); err != nil {
		t.Fatalf("LeaveRoom after game end error = %v", err)
	}
	deliverer.Clear()
	err := registry.Action(1, protocol.ActionMessage{ID: "a-late", Action: protocol.ActionPass})
	assertErrorCode(t, err, protocol.CodeNotInGame)
	if len(views(deliverer.Messages(1))) != 0 {
		t.Fatal("late action after membership change should not send a stale view")
	}
}

func TestDefaultRegistryConfiguration(t *testing.T) {
	registry := NewRegistry(Config{MaxRooms: 1})
	if registry.cfg.Deliverer == nil || registry.cfg.NewRNG == nil {
		t.Fatal("default registry configuration not normalized")
	}
	if rng := defaultNewRNG(); rng == nil {
		t.Fatal("defaultNewRNG returned nil")
	}
	if _, err := registry.CreateRoom(1, "alice", protocol.RulesPatch{}, "c-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.JoinRoom(2, "bob", registry.actorForAccount(1).room.Code, "c-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.JoinRoom(3, "carol", registry.actorForAccount(1).room.Code, "c-3"); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.StartGame(1, nil, "s-1"); err != nil {
		t.Fatalf("StartGame with default RNG error = %v", err)
	}
}

func assertErrorCode(t *testing.T, err error, want protocol.ErrorCode) {
	t.Helper()
	if err == nil {
		t.Fatalf("error = nil, want code %s", want)
	}
	code, ok := protocol.ErrorCodeOf(err)
	if !ok || code != want {
		t.Fatalf("error = %v (code %q ok=%v), want %q", err, code, ok, want)
	}
}
