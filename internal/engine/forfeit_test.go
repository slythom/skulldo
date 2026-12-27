package engine

import (
	"errors"
	"reflect"
	"testing"
)

func TestEngine_Forfeit_RoundPrep(t *testing.T) {
	g := newTestGame(t, 3, RulesConfig{}, 0, 1)
	applyOK(t, g, 0, PlaceInitialDisc{Disc: Flower})
	applyOK(t, g, 1, PlaceInitialDisc{Disc: Flower})

	events := applyOK(t, g, 2, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated)
	if !g.Players[2].Eliminated {
		t.Fatal("player 2 should be eliminated")
	}
	if g.State != StatePlaceOrChallenge {
		t.Fatalf("state = %s, want %s", g.State, StatePlaceOrChallenge)
	}
	if g.CurrentPlayer == nil || *g.CurrentPlayer != 0 {
		t.Fatalf("current player = %v, want 0", g.CurrentPlayer)
	}

	g2 := newTestGame(t, 4, RulesConfig{}, 1, 1)
	events = applyOK(t, g2, 3, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated)
	if g2.State != StateRoundPrep {
		t.Fatalf("state = %s, want ROUND_PREP", g2.State)
	}
	if got := g2.ExpectedActors(); !reflect.DeepEqual(got, []PlayerID{0, 1, 2}) {
		t.Fatalf("expected actors = %v", got)
	}

	g3 := newTestGame(t, 3, RulesConfig{}, 0, 1)
	applyOK(t, g3, 0, Forfeit{})
	if g3.FirstPlayer != 1 {
		t.Fatalf("first player = %d, want 1", g3.FirstPlayer)
	}
	if got := g3.ExpectedActors(); !reflect.DeepEqual(got, []PlayerID{1, 2}) {
		t.Fatalf("expected actors = %v", got)
	}

	g4 := newTestGame(t, 3, RulesConfig{}, 0, 1)
	events = applyOK(t, g4, 1, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated)
	events = applyOK(t, g4, 2, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated, EventRoundEnded, EventGameEnded)
	if g4.State != StateGameEnd || g4.Winner == nil || *g4.Winner != 0 || g4.EndReason != EndReasonLastSurvivor {
		t.Fatalf("state=%s winner=%v reason=%s", g4.State, g4.Winner, g4.EndReason)
	}
	if re, ok := events[1].(RoundEnded); !ok || re.Result != RoundResultAborted || re.NextFirstPlayer != nil {
		t.Fatalf("round ended event = %#v", events[1])
	}
}

func TestEngine_Forfeit_PlaceOrChallenge(t *testing.T) {
	g := newTestGame(t, 4, RulesConfig{}, 0, 1)
	for _, id := range []PlayerID{0, 1, 2, 3} {
		applyOK(t, g, id, PlaceInitialDisc{Disc: Flower})
	}
	events := applyOK(t, g, 0, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated)
	if g.State != StatePlaceOrChallenge || g.CurrentPlayer == nil || *g.CurrentPlayer != 1 {
		t.Fatalf("state=%s current=%v", g.State, g.CurrentPlayer)
	}
	if g.FirstPlayer != 1 {
		t.Fatalf("first player = %d, want 1", g.FirstPlayer)
	}
	events = applyOK(t, g, 3, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated)
	if g.CurrentPlayer == nil || *g.CurrentPlayer != 1 {
		t.Fatalf("current player changed to %v", g.CurrentPlayer)
	}
	if got := len(g.LegalActions(1)); got == 0 {
		t.Fatal("current player should still have legal actions")
	}
}

func TestEngine_Forfeit_Bidding(t *testing.T) {
	// Current bidder forfeits: round aborted, next first player updated.
	g := newTestGame(t, 4, RulesConfig{}, 0, 1)
	for i := range g.Players {
		g.Players[i].Stack = []Disc{Flower, Flower}
		g.Players[i].Hand = []Disc{Flower, Flower}
	}
	g.State = StateBidding
	g.InitialPlaced = nil
	g.Bidding = &BiddingState{CurrentBid: 2, CurrentBidder: 0, Actor: 1, Passed: map[PlayerID]bool{}}
	events := applyOK(t, g, 0, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated, EventRoundEnded, EventRoundStarted)
	if g.State != StateRoundPrep || g.FirstPlayer != 1 || g.RoundNumber != 2 {
		t.Fatalf("state=%s first=%d round=%d", g.State, g.FirstPlayer, g.RoundNumber)
	}
	if re := events[1].(RoundEnded); re.Result != RoundResultAborted || re.NextFirstPlayer == nil || *re.NextFirstPlayer != 1 {
		t.Fatalf("round ended = %#v", re)
	}

	// Current actor forfeits: next eligible actor.
	g2 := newTestGame(t, 4, RulesConfig{}, 0, 1)
	for i := range g2.Players {
		g2.Players[i].Stack = []Disc{Flower, Flower}
		g2.Players[i].Hand = []Disc{Flower, Flower}
	}
	g2.State = StateBidding
	g2.InitialPlaced = nil
	g2.Bidding = &BiddingState{CurrentBid: 2, CurrentBidder: 0, Actor: 1, Passed: map[PlayerID]bool{}}
	events = applyOK(t, g2, 1, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated)
	if g2.State != StateBidding || g2.Bidding.Actor != 2 {
		t.Fatalf("state=%s bidding=%+v", g2.State, g2.Bidding)
	}

	// Current actor forfeits, no eligible bidder left: bidding ends.
	g3 := newTestGame(t, 4, RulesConfig{}, 0, 1)
	for i := range g3.Players {
		g3.Players[i].Stack = []Disc{Flower, Flower}
		g3.Players[i].Hand = []Disc{Flower, Flower}
	}
	g3.State = StateBidding
	g3.InitialPlaced = nil
	g3.Bidding = &BiddingState{CurrentBid: 3, CurrentBidder: 0, Actor: 1, Passed: map[PlayerID]bool{2: true, 3: true}}
	events = applyOK(t, g3, 1, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated, EventBiddingEnded)
	if g3.State != StateRevealOwn || g3.Challenger == nil || *g3.Challenger != 0 || g3.Target != 3 {
		t.Fatalf("state=%s challenger=%v target=%d", g3.State, g3.Challenger, g3.Target)
	}

	// Non-actor, non-current bidder forfeits: bidding continues unchanged.
	g4 := newTestGame(t, 4, RulesConfig{}, 0, 1)
	for i := range g4.Players {
		g4.Players[i].Stack = []Disc{Flower, Flower}
		g4.Players[i].Hand = []Disc{Flower, Flower}
	}
	g4.State = StateBidding
	g4.InitialPlaced = nil
	g4.Bidding = &BiddingState{CurrentBid: 2, CurrentBidder: 0, Actor: 1, Passed: map[PlayerID]bool{2: true}}
	events = applyOK(t, g4, 2, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated)
	if g4.State != StateBidding || g4.Bidding.Actor != 1 {
		t.Fatalf("state=%s bidding=%+v", g4.State, g4.Bidding)
	}
	if g4.Bidding.Passed[2] {
		t.Fatal("eliminated player should be removed from passed")
	}
}

func TestEngine_Forfeit_RevealOwn(t *testing.T) {
	// Challenger forfeits: aborted round.
	g := setupRevealOwn(t, [][]Disc{{Flower, Flower, Flower}, {Flower, Flower}, {Flower}}, 2)
	events := applyOK(t, g, 0, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated, EventRoundEnded, EventRoundStarted)
	if g.State != StateRoundPrep || g.RoundNumber != 2 {
		t.Fatalf("state=%s round=%d", g.State, g.RoundNumber)
	}

	// Non-challenger forfeits but target remains possible: continue.
	g2 := setupRevealOwn(t, [][]Disc{{Flower, Flower, Flower}, {Flower, Flower}, {Flower}}, 2)
	events = applyOK(t, g2, 1, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated)
	if g2.State != StateRevealOwn {
		t.Fatalf("state = %s, want REVEAL_OWN", g2.State)
	}
	if got := g2.ExpectedActors(); !reflect.DeepEqual(got, []PlayerID{0}) {
		t.Fatalf("expected actors = %v", got)
	}

	// Non-challenger forfeits and target becomes impossible: aborted round.
	g3 := setupRevealOwn(t, [][]Disc{{Flower}, {Flower}, {Flower}}, 3)
	events = applyOK(t, g3, 1, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated, EventRoundEnded, EventRoundStarted)
	if g3.State != StateRoundPrep {
		t.Fatalf("state = %s, want ROUND_PREP", g3.State)
	}
}

func TestEngine_Forfeit_RevealOthers(t *testing.T) {
	setup := func() *Game {
		t.Helper()
		return setupRevealOthers(t,
			[][]Disc{{Flower}, {Flower}, {Flower}, {Flower}},
			[]RevealedDisc{{Player: 0, Disc: Flower}, {Player: 3, Disc: Flower}},
			3,
		)
	}

	// Challenger forfeits: aborted round.
	g := setup()
	events := applyOK(t, g, 0, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated, EventRoundEnded, EventRoundStarted)

	// Non-challenger forfeits while another hidden target remains: continue.
	g2 := setup()
	events = applyOK(t, g2, 1, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated)
	if g2.State != StateRevealOthers {
		t.Fatalf("state = %s, want REVEAL_OTHERS", g2.State)
	}

	// Last hidden opponent forfeits: no hidden target remains, round aborted.
	events = applyOK(t, g2, 2, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated, EventRoundEnded, EventRoundStarted)
	if g2.State != StateRoundPrep {
		t.Fatalf("state = %s, want ROUND_PREP", g2.State)
	}
}

func TestEngine_Forfeit_Penalty(t *testing.T) {
	// Challenger forfeits: aborted.
	g := setupPenaltyAdverse(t, []Disc{Flower, Skull}, []Disc{Flower}, RulesConfig{})
	events := applyOK(t, g, 0, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated, EventRoundEnded, EventRoundStarted)
	if g.State != StateRoundPrep {
		t.Fatalf("state = %s, want ROUND_PREP", g.State)
	}

	// Chooser (skull owner) forfeits: aborted.
	g2 := setupPenaltyAdverse(t, []Disc{Flower, Skull}, []Disc{Flower}, RulesConfig{})
	events = applyOK(t, g2, 1, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated, EventRoundEnded, EventRoundStarted)

	// Third player forfeits: penalty continues.
	g3 := setupPenaltyAdverse(t, []Disc{Flower, Skull}, []Disc{Flower}, RulesConfig{})
	events = applyOK(t, g3, 2, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated)
	if g3.State != StatePenalty || g3.Penalty == nil || g3.Penalty.Chooser != 1 {
		t.Fatalf("state=%s penalty=%+v", g3.State, g3.Penalty)
	}
	if got := g3.ExpectedActors(); !reflect.DeepEqual(got, []PlayerID{1}) {
		t.Fatalf("expected actors = %v", got)
	}
}

func TestEngine_Forfeit_LastChanceOffer(t *testing.T) {
	// Reach LAST_CHANCE_OFFER.
	makeOffer := func() *Game {
		t.Helper()
		g := setupPenaltyAdverse(t, []Disc{Flower}, []Disc{Flower}, RulesConfig{LastChanceDisc: true})
		applyOK(t, g, 1, PickDiscToDiscard{Index: 0})
		if g.State != StateLastChanceOffer {
			t.Fatalf("state = %s, want LAST_CHANCE_OFFER", g.State)
		}
		return g
	}

	// Challenger forfeits: aborted.
	g := makeOffer()
	events := applyOK(t, g, 0, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated, EventRoundEnded, EventRoundStarted)
	if g.State != StateRoundPrep {
		t.Fatalf("state = %s, want ROUND_PREP", g.State)
	}

	// Another player forfeits: offer continues.
	g2 := makeOffer()
	events = applyOK(t, g2, 2, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated)
	if g2.State != StateLastChanceOffer {
		t.Fatalf("state = %s, want LAST_CHANCE_OFFER", g2.State)
	}
	if got := g2.ExpectedActors(); !reflect.DeepEqual(got, []PlayerID{0}) {
		t.Fatalf("expected actors = %v", got)
	}

	// Only the pending challenger remains: last survivor wins, offer unresolved.
	g3 := makeOffer()
	g3.Players[2].Eliminated = true
	g3.Players[2].Hand = nil
	g3.Players[2].Stack = nil
	events = applyOK(t, g3, 1, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated, EventRoundEnded, EventGameEnded)
	if g3.State != StateGameEnd || g3.Winner == nil || *g3.Winner != 0 || g3.EndReason != EndReasonLastSurvivor {
		t.Fatalf("state=%s winner=%v reason=%s", g3.State, g3.Winner, g3.EndReason)
	}
	if g3.Players[0].TotalDiscs() != 0 || g3.LastChance.Status != LastChanceAvailable {
		t.Fatalf("pending challenger discs=%d last chance=%s", g3.Players[0].TotalDiscs(), g3.LastChance.Status)
	}
	if v := invariantViolations(g3); len(v) > 0 {
		t.Fatalf("invariant violations: %v", v)
	}
}

func TestEngine_Forfeit_DesignateFirstPlayer(t *testing.T) {
	// Build a 4-player DESIGNATE state with the challenger eliminated.
	makeDesignate := func() *Game {
		t.Helper()
		g := newTestGame(t, 4, RulesConfig{}, 0, 1)
		g.State = StateDesignateFirstPlayer
		g.InitialPlaced = nil
		g.Players[0].Eliminated = true
		g.Players[0].Hand = nil
		g.Players[0].Stack = nil
		g.setChallenger(0)
		return g
	}

	// Non-expected player forfeits, two players remain: designation continues.
	g := makeDesignate()
	events := applyOK(t, g, 1, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated)
	if g.State != StateDesignateFirstPlayer {
		t.Fatalf("state = %s, want DESIGNATE_FIRST_PLAYER", g.State)
	}
	if got := len(g.LegalActions(0)); got != 2 {
		t.Fatalf("legal designations = %d, want 2", got)
	}

	// Non-expected player forfeits, one survivor remains: game ends.
	g2 := makeDesignate()
	g2.Players[3].Eliminated = true
	g2.Players[3].Hand = nil
	g2.Players[3].Stack = nil
	events = applyOK(t, g2, 1, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated, EventRoundEnded, EventGameEnded)
	if g2.State != StateGameEnd || g2.Winner == nil || *g2.Winner != 2 {
		t.Fatalf("state=%s winner=%v", g2.State, g2.Winner)
	}
}

func TestEngine_Forfeit_LastChanceHolderAndErrors(t *testing.T) {
	g := newTestGame(t, 4, RulesConfig{LastChanceDisc: true}, 0, 1)
	holder := PlayerID(2)
	g.Players[2].HasLastChance = true
	g.LastChance = LastChanceState{Status: LastChanceInUse, Holder: &holder}
	events := applyOK(t, g, 2, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated)
	if g.LastChance.Status != LastChanceConsumed || g.LastChance.Holder != nil {
		t.Fatalf("last chance = %+v", g.LastChance)
	}

	applyErr(t, g, 2, Forfeit{}, ErrEliminated)

	g.State = StateGameEnd
	applyErr(t, g, 0, Forfeit{}, ErrGameOver)
	applyErr(t, g, 0, Pass{}, ErrGameOver)
}

func TestEngine_Forfeit_AbortedNextFirstPlayer(t *testing.T) {
	// First player is not the forfeiting bidder: next first player is unchanged.
	g := newTestGame(t, 4, RulesConfig{}, 0, 1)
	for i := range g.Players {
		g.Players[i].Stack = []Disc{Flower, Flower}
		g.Players[i].Hand = []Disc{Flower, Flower}
	}
	g.State = StateBidding
	g.InitialPlaced = nil
	g.Bidding = &BiddingState{CurrentBid: 2, CurrentBidder: 1, Actor: 2, Passed: map[PlayerID]bool{}}
	events := applyOK(t, g, 1, Forfeit{})
	wantKinds(t, events, EventPlayerEliminated, EventRoundEnded, EventRoundStarted)
	re := events[1].(RoundEnded)
	if re.Result != RoundResultAborted || re.NextFirstPlayer == nil || *re.NextFirstPlayer != 0 {
		t.Fatalf("round ended = %#v", re)
	}
	if g.FirstPlayer != 0 {
		t.Fatalf("first player = %d, want 0", g.FirstPlayer)
	}
}

func TestEngine_Forfeit_Errors(t *testing.T) {
	g := newTestGame(t, 3, RulesConfig{}, 0, 1)
	if _, err := g.Apply(99, Forfeit{}); !errors.Is(err, ErrInvalidPlayer) {
		t.Fatalf("invalid player error = %v", err)
	}
	if _, err := g.Apply(0, nil); !errors.Is(err, ErrUnknownAction) {
		t.Fatalf("nil action error = %v", err)
	}
}
