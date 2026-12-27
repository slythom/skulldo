package engine

import (
	"reflect"
	"testing"
)

func TestDiscHelpers(t *testing.T) {
	if !Flower.IsFlower() || !LastChance.IsFlower() || Skull.IsFlower() {
		t.Fatal("IsFlower mismatch")
	}
	if !Skull.IsSkull() || Flower.IsSkull() || LastChance.IsSkull() {
		t.Fatal("IsSkull mismatch")
	}
	p := &Player{ID: 0}
	g := &Game{Players: []Player{*p}, Revealed: []RevealedDisc{{Player: 0, Disc: Flower}}}
	if got := g.hiddenCount(p); got != 0 {
		t.Fatalf("hiddenCount = %d, want 0", got)
	}
	if removeOneDisc(p, Flower) {
		t.Fatal("removeOneDisc should return false when absent")
	}
}

func TestEngine_ExtraErrorBranches(t *testing.T) {
	g := setupRevealOwn(t, [][]Disc{{Flower}, {Flower}, {Flower}}, 2)
	applyErr(t, g, 0, PlaceDisc{Disc: Flower}, ErrIllegalAction)

	g2 := setupRevealOwn(t, [][]Disc{{}, {Flower}, {Flower}}, 2)
	applyErr(t, g2, 0, RevealNextOwnDisc{}, ErrIllegalAction)

	g3 := setupRevealOthers(t,
		[][]Disc{{Flower}, {Flower}, {Flower}},
		[]RevealedDisc{{Player: 0, Disc: Flower}, {Player: 1, Disc: Flower}},
		3,
	)
	applyErr(t, g3, 0, RevealOpponentDisc{Target: 1}, ErrInvalidArgs)
	applyErr(t, g3, 0, RevealNextOwnDisc{}, ErrIllegalAction)

	g4 := setupPenaltyOwn(t, []Disc{Flower, Skull}, nil, RulesConfig{})
	applyErr(t, g4, 0, PickDiscToDiscard{Index: 0}, ErrIllegalAction)

	g5 := setupPenaltyAdverse(t, []Disc{Flower, Skull}, []Disc{Flower}, RulesConfig{})
	applyErr(t, g5, 1, ChooseDiscToDiscard{Disc: Flower}, ErrIllegalAction)

	g6 := newTestGame(t, 3, RulesConfig{}, 0, 1)
	g6.State = StateDesignateFirstPlayer
	g6.Players[0].Eliminated = true
	g6.Players[0].Hand = nil
	g6.Players[0].Stack = nil
	g6.setChallenger(0)
	g6.setSkullOwner(0)
	applyErr(t, g6, 0, RevealNextOwnDisc{}, ErrIllegalAction)

	g7 := newTestGame(t, 3, RulesConfig{LastChanceDisc: true}, 0, 1)
	g7.State = StateLastChanceOffer
	g7.Players[0].Hand = nil
	g7.Players[0].Stack = nil
	g7.setChallenger(0)
	g7.setSkullOwner(1)
	g7.LastChance = LastChanceState{Status: LastChanceConsumed}
	applyErr(t, g7, 0, TakeLastChance{}, ErrIllegalAction)
}

func TestEngine_DoubleEliminationNextAfterChallenger(t *testing.T) {
	g := setupRevealOthers(t,
		[][]Disc{{Flower}, {Skull}, {Flower}, {Flower}},
		[]RevealedDisc{{Player: 0, Disc: Flower}},
		3,
	)
	g.Players[0].Hand = nil
	g.Players[1].Hand = nil

	events := applyOK(t, g, 0, RevealOpponentDisc{Target: 1})
	wantKinds(t, events, EventDiscRevealed, EventChallengeFailed, EventPlayerEliminated)
	events = applyOK(t, g, 1, PickDiscToDiscard{Index: 0})
	wantKinds(t, events, EventDiscDiscarded, EventPlayerEliminated, EventRoundEnded, EventRoundStarted)
	re := events[2].(RoundEnded)
	if re.NextFirstPlayer == nil || *re.NextFirstPlayer != 2 {
		t.Fatalf("next first player = %v, want 2", re.NextFirstPlayer)
	}
	if g.FirstPlayer != 2 || g.State != StateRoundPrep {
		t.Fatalf("first=%d state=%s", g.FirstPlayer, g.State)
	}
	if v := invariantViolations(g); len(v) > 0 {
		t.Fatalf("invariant violations: %v", v)
	}
}

func TestEngine_LastChanceRefusedDoubleElimination(t *testing.T) {
	g := setupRevealOthers(t,
		[][]Disc{{Flower}, {Skull}, {Flower}, {Flower}},
		[]RevealedDisc{{Player: 0, Disc: Flower}},
		3,
	)
	g.Players[0].Hand = nil
	g.Players[1].Hand = nil
	g.Config.LastChanceDisc = true
	g.LastChance = LastChanceState{Status: LastChanceAvailable}

	applyOK(t, g, 0, RevealOpponentDisc{Target: 1})
	events := applyOK(t, g, 1, PickDiscToDiscard{Index: 0})
	wantKinds(t, events, EventDiscDiscarded, EventLastChanceOffered)
	events = applyOK(t, g, 0, RefuseLastChance{})
	wantKinds(t, events, EventLastChanceRefused, EventPlayerEliminated, EventRoundEnded, EventRoundStarted)
	if g.FirstPlayer != 2 {
		t.Fatalf("first player = %d, want 2", g.FirstPlayer)
	}
	if v := invariantViolations(g); len(v) > 0 {
		t.Fatalf("invariant violations: %v", v)
	}
}

func TestEngine_TableDrivenRejections(t *testing.T) {
	setupPlaceOrChallenge := func(t *testing.T) *Game {
		t.Helper()
		g := newTestGame(t, 3, RulesConfig{}, 0, 1)
		for _, id := range []PlayerID{0, 1, 2} {
			applyOK(t, g, id, PlaceInitialDisc{Disc: Flower})
		}
		return g
	}
	setupLastChance := func(t *testing.T) *Game {
		t.Helper()
		g := newTestGame(t, 3, RulesConfig{LastChanceDisc: true}, 0, 1)
		g.State = StateLastChanceOffer
		g.Players[0].Hand = nil
		g.Players[0].Stack = nil
		g.setChallenger(0)
		g.setSkullOwner(1)
		g.LastChance = LastChanceState{Status: LastChanceAvailable}
		return g
	}
	setupDesignate := func(t *testing.T) *Game {
		t.Helper()
		g := newTestGame(t, 3, RulesConfig{}, 0, 1)
		g.State = StateDesignateFirstPlayer
		g.Players[0].Eliminated = true
		g.Players[0].Hand = nil
		g.Players[0].Stack = nil
		g.setChallenger(0)
		g.setSkullOwner(0)
		return g
	}

	tests := []struct {
		name   string
		setup  func(*testing.T) *Game
		actor  PlayerID
		action Action
		want   error
	}{
		{
			name: "round prep wrong action",
			setup: func(t *testing.T) *Game {
				return newTestGame(t, 3, RulesConfig{}, 0, 1)
			},
			actor: 0, action: Bid{K: 1}, want: ErrIllegalAction,
		},
		{
			name: "round prep invalid disc",
			setup: func(t *testing.T) *Game {
				return newTestGame(t, 3, RulesConfig{}, 0, 1)
			},
			actor: 0, action: PlaceInitialDisc{Disc: LastChance}, want: ErrInvalidArgs,
		},
		{
			name: "round prep player already placed",
			setup: func(t *testing.T) *Game {
				g := newTestGame(t, 3, RulesConfig{}, 0, 1)
				applyOK(t, g, 0, PlaceInitialDisc{Disc: Flower})
				return g
			},
			actor: 0, action: PlaceInitialDisc{Disc: Flower}, want: ErrNotExpectedActor,
		},
		{
			name:  "place or challenge wrong action",
			setup: setupPlaceOrChallenge,
			actor: 0, action: RevealNextOwnDisc{}, want: ErrIllegalAction,
		},
		{
			name:  "place or challenge invalid challenge",
			setup: setupPlaceOrChallenge,
			actor: 0, action: StartChallenge{N: 0}, want: ErrInvalidArgs,
		},
		{
			name: "bidding wrong action",
			setup: func(t *testing.T) *Game {
				return setupBidding(t, []int{2, 2, 1}, 1, 0, 1)
			},
			actor: 1, action: PlaceDisc{Disc: Flower}, want: ErrIllegalAction,
		},
		{
			name: "reveal own wrong action",
			setup: func(t *testing.T) *Game {
				return setupRevealOwn(t, [][]Disc{{Flower}, {Flower}, {Flower}}, 2)
			},
			actor: 0, action: PlaceDisc{Disc: Flower}, want: ErrIllegalAction,
		},
		{
			name: "reveal others wrong action",
			setup: func(t *testing.T) *Game {
				return setupRevealOthers(t,
					[][]Disc{{Flower}, {Flower}, {Flower}},
					[]RevealedDisc{{Player: 0, Disc: Flower}}, 2)
			},
			actor: 0, action: RevealNextOwnDisc{}, want: ErrIllegalAction,
		},
		{
			name: "penalty wrong action",
			setup: func(t *testing.T) *Game {
				return setupPenaltyOwn(t, []Disc{Flower, Skull}, nil, RulesConfig{})
			},
			actor: 0, action: PickDiscToDiscard{Index: 0}, want: ErrIllegalAction,
		},
		{
			name:  "last chance wrong action",
			setup: setupLastChance,
			actor: 0, action: ChooseDiscToDiscard{Disc: Flower}, want: ErrIllegalAction,
		},
		{
			name:  "designate wrong action",
			setup: setupDesignate,
			actor: 0, action: RevealNextOwnDisc{}, want: ErrIllegalAction,
		},
		{
			name:  "designate invalid target",
			setup: setupDesignate,
			actor: 0, action: DesignateFirstPlayer{Player: 0}, want: ErrInvalidArgs,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			g := tc.setup(t)
			before := snapshot(g)
			applyErr(t, g, tc.actor, tc.action, tc.want)
			if !reflect.DeepEqual(before, snapshot(g)) {
				t.Fatal("rejected action mutated game state")
			}
		})
	}
}
