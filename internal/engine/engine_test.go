package engine

import (
	"errors"
	"math/rand/v2"
	"reflect"
	"testing"
)

func newTestGame(t *testing.T, n int, cfg RulesConfig, first PlayerID, seed int64) *Game {
	t.Helper()
	fp := first
	g, events, err := NewGame(n, cfg, &fp, rand.New(rand.NewPCG(uint64(seed), uint64(seed))))
	if err != nil {
		t.Fatalf("NewGame() error = %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("NewGame() events = %d, want 2", len(events))
	}
	return g
}

func applyOK(t *testing.T, g *Game, actor PlayerID, action Action) []Event {
	t.Helper()
	events, err := g.Apply(actor, action)
	if err != nil {
		t.Fatalf("Apply(%d, %T) error = %v", actor, action, err)
	}
	return events
}

func applyErr(t *testing.T, g *Game, actor PlayerID, action Action, want error) {
	t.Helper()
	events, err := g.Apply(actor, action)
	if !errors.Is(err, want) {
		t.Fatalf("Apply(%d, %T) error = %v, want %v", actor, action, err, want)
	}
	if len(events) != 0 {
		t.Fatalf("Apply(%d, %T) returned %d events on error", actor, action, len(events))
	}
}

func kinds(events []Event) []EventKind {
	out := make([]EventKind, len(events))
	for i, e := range events {
		out[i] = e.Kind()
	}
	return out
}

func wantKinds(t *testing.T, events []Event, want ...EventKind) {
	t.Helper()
	if got := kinds(events); !reflect.DeepEqual(got, want) {
		t.Fatalf("event kinds = %v, want %v", got, want)
	}
}

func TestNewGameValidation(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 1))
	for _, n := range []int{0, 2, 7} {
		if _, _, err := NewGame(n, RulesConfig{}, nil, rng); !errors.Is(err, ErrInvalidPlayerCount) {
			t.Fatalf("NewGame(%d) error = %v, want %v", n, err, ErrInvalidPlayerCount)
		}
	}
	if _, _, err := NewGame(3, RulesConfig{DoubleEliminationFirstPlayer: "other"}, nil, rng); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("NewGame invalid config error = %v", err)
	}
	if _, _, err := NewGame(3, RulesConfig{}, nil, nil); !errors.Is(err, ErrNilRNG) {
		t.Fatalf("NewGame nil rng error = %v", err)
	}
	bad := PlayerID(3)
	if _, _, err := NewGame(3, RulesConfig{}, &bad, rng); !errors.Is(err, ErrInvalidPlayer) {
		t.Fatalf("NewGame invalid first player error = %v", err)
	}
}

func TestNewGameInitialState(t *testing.T) {
	g, events, err := NewGame(4, RulesConfig{LastChanceDisc: true}, nil, rand.New(rand.NewPCG(7, 7)))
	if err != nil {
		t.Fatalf("NewGame() error = %v", err)
	}
	if g.State != StateRoundPrep || g.RoundNumber != 1 {
		t.Fatalf("state = %s, round = %d", g.State, g.RoundNumber)
	}
	if g.FirstPlayer < 0 || int(g.FirstPlayer) >= 4 {
		t.Fatalf("first player = %d", g.FirstPlayer)
	}
	if g.LastChance.Status != LastChanceAvailable {
		t.Fatalf("last chance status = %s", g.LastChance.Status)
	}
	if len(g.Players) != 4 {
		t.Fatalf("players = %d", len(g.Players))
	}
	for _, p := range g.Players {
		if len(p.Hand) != 4 || len(p.Stack) != 0 || p.TotalDiscs() != 4 {
			t.Fatalf("player %d initial discs = hand %d stack %d", p.ID, len(p.Hand), len(p.Stack))
		}
	}
	wantKinds(t, events, EventGameStarted, EventRoundStarted)

	noLC, _, err := NewGame(3, RulesConfig{}, nil, rand.New(rand.NewPCG(1, 1)))
	if err != nil {
		t.Fatal(err)
	}
	if noLC.LastChance.Status != LastChanceDisabled {
		t.Fatalf("last chance status = %s, want disabled", noLC.LastChance.Status)
	}
}

func TestApplyErrorsAndRoundPrep(t *testing.T) {
	g := newTestGame(t, 3, RulesConfig{}, 0, 1)
	if got := g.ExpectedActors(); !reflect.DeepEqual(got, []PlayerID{0, 1, 2}) {
		t.Fatalf("expected actors = %v", got)
	}
	if got := len(g.LegalActions(0)); got != 2 {
		t.Fatalf("legal actions = %d, want 2", got)
	}
	if g.LegalActions(99) != nil {
		t.Fatal("expected nil for invalid player")
	}

	applyErr(t, g, 0, nil, ErrUnknownAction)
	applyErr(t, g, 99, PlaceInitialDisc{Disc: Flower}, ErrInvalidPlayer)
	applyErr(t, g, 0, fakeAction{}, ErrUnknownAction)
	applyErr(t, g, 0, Bid{K: 1}, ErrIllegalAction)
	applyErr(t, g, 0, PlaceInitialDisc{Disc: LastChance}, ErrInvalidArgs)

	events := applyOK(t, g, 1, PlaceInitialDisc{Disc: Skull})
	wantKinds(t, events, EventInitialDiscPlaced)
	if got := g.ExpectedActors(); !reflect.DeepEqual(got, []PlayerID{0, 2}) {
		t.Fatalf("expected actors = %v", got)
	}
	applyErr(t, g, 1, PlaceInitialDisc{Disc: Flower}, ErrNotExpectedActor)

	applyOK(t, g, 0, PlaceInitialDisc{Disc: Flower})
	events = applyOK(t, g, 2, PlaceInitialDisc{Disc: Flower})
	wantKinds(t, events, EventInitialDiscPlaced)
	if g.State != StatePlaceOrChallenge {
		t.Fatalf("state = %s, want %s", g.State, StatePlaceOrChallenge)
	}
	if g.CurrentPlayer == nil || *g.CurrentPlayer != 0 {
		t.Fatalf("current player = %v", g.CurrentPlayer)
	}
	if g.Players[1].Stack[0] != Skull || len(g.Players[1].Hand) != 3 {
		t.Fatalf("player 1 after initial placement: hand=%v stack=%v", g.Players[1].Hand, g.Players[1].Stack)
	}
}

type fakeAction struct{}

func (fakeAction) Name() ActionName { return "Bogus" }

func TestPlaceOrChallenge(t *testing.T) {
	g := newTestGame(t, 3, RulesConfig{}, 0, 1)
	for _, id := range []PlayerID{0, 1, 2} {
		applyOK(t, g, id, PlaceInitialDisc{Disc: Flower})
	}

	actions := g.LegalActions(0)
	if len(actions) != 5 { // PlaceDisc flower/skull + StartChallenge 1..3
		t.Fatalf("legal actions = %v", actions)
	}
	applyErr(t, g, 1, PlaceDisc{Disc: Flower}, ErrNotExpectedActor)
	applyErr(t, g, 0, PlaceDisc{Disc: LastChance}, ErrInvalidArgs)
	applyErr(t, g, 0, StartChallenge{N: 0}, ErrInvalidArgs)
	applyErr(t, g, 0, StartChallenge{N: 4}, ErrInvalidArgs)

	events := applyOK(t, g, 0, PlaceDisc{Disc: Skull})
	wantKinds(t, events, EventDiscPlaced)
	if g.CurrentPlayer == nil || *g.CurrentPlayer != 1 {
		t.Fatalf("current player = %v, want 1", g.CurrentPlayer)
	}
	if len(g.Players[0].Stack) != 2 || len(g.Players[0].Hand) != 2 {
		t.Fatalf("player 0 hand/stack = %d/%d", len(g.Players[0].Hand), len(g.Players[0].Stack))
	}

	// Empty hand: PlaceDisc is illegal, StartChallenge remains legal.
	g.Players[1].Hand = nil
	applyErr(t, g, 1, PlaceDisc{Disc: Flower}, ErrIllegalAction)
	actions = g.LegalActions(1)
	if len(actions) != 4 { // StartChallenge 1..4 (total discs = 1+1+2? actually stacks: p0 2, p1 1, p2 1 => 4)
		t.Fatalf("legal actions with empty hand = %v", actions)
	}

	events = applyOK(t, g, 1, StartChallenge{N: 4})
	wantKinds(t, events, EventChallengeStarted)
	if g.State != StateBidding || g.Bidding == nil {
		t.Fatalf("state = %s, bidding = %v", g.State, g.Bidding)
	}
	if g.Bidding.CurrentBid != 4 || g.Bidding.CurrentBidder != 1 || g.Bidding.Actor != 2 {
		t.Fatalf("bidding = %+v", g.Bidding)
	}
	if g.CurrentPlayer != nil || g.Challenger != nil {
		t.Fatalf("unexpected current/challenger: %v %v", g.CurrentPlayer, g.Challenger)
	}
	applyErr(t, g, 2, PlaceDisc{Disc: Flower}, ErrIllegalAction)
}

func TestBiddingAndEndConditions(t *testing.T) {
	g := setupBidding(t, []int{2, 2, 1}, 1, 0, 1)

	if got := g.ExpectedActors(); !reflect.DeepEqual(got, []PlayerID{1}) {
		t.Fatalf("expected actors = %v", got)
	}
	actions := g.LegalActions(1)
	if len(actions) != 5 { // Bid 2..5 + Pass
		t.Fatalf("legal actions = %v", actions)
	}
	applyErr(t, g, 0, Bid{K: 2}, ErrNotExpectedActor)
	applyErr(t, g, 1, Bid{K: 1}, ErrInvalidArgs)
	applyErr(t, g, 1, Bid{K: 6}, ErrInvalidArgs)

	events := applyOK(t, g, 1, Bid{K: 3})
	wantKinds(t, events, EventBidPlaced)
	if g.Bidding.CurrentBid != 3 || g.Bidding.CurrentBidder != 1 || g.Bidding.Actor != 2 {
		t.Fatalf("bidding = %+v", g.Bidding)
	}

	events = applyOK(t, g, 2, Pass{})
	wantKinds(t, events, EventPassed)
	if g.Bidding.Actor != 0 {
		t.Fatalf("actor = %d, want 0", g.Bidding.Actor)
	}

	events = applyOK(t, g, 0, Pass{})
	wantKinds(t, events, EventPassed, EventBiddingEnded)
	if g.State != StateRevealOwn || g.Challenger == nil || *g.Challenger != 1 || g.Target != 3 {
		t.Fatalf("state=%s challenger=%v target=%d", g.State, g.Challenger, g.Target)
	}
	if g.Bidding != nil {
		t.Fatal("bidding should be nil")
	}

	g2 := setupBidding(t, []int{2, 2, 1}, 1, 0, 1)
	events = applyOK(t, g2, 1, Bid{K: 5})
	wantKinds(t, events, EventBidPlaced, EventBiddingEnded)
	if g2.State != StateRevealOwn || *g2.Challenger != 1 || g2.Target != 5 {
		t.Fatalf("max bid end: state=%s challenger=%v target=%d", g2.State, g2.Challenger, g2.Target)
	}

	g3 := setupBidding(t, []int{2, 2, 1}, 5, 0, 1)
	applyErr(t, g3, 1, Bid{K: 6}, ErrInvalidArgs)
	if got := len(g3.LegalActions(1)); got != 1 { // only Pass
		t.Fatalf("legal actions at max bid = %d, want 1", got)
	}
	events = applyOK(t, g3, 1, Pass{})
	wantKinds(t, events, EventPassed)
	if g3.Bidding.Actor != 2 {
		t.Fatalf("actor after first pass = %d, want 2", g3.Bidding.Actor)
	}
	events = applyOK(t, g3, 2, Pass{})
	wantKinds(t, events, EventPassed, EventBiddingEnded)
	if g3.State != StateRevealOwn || *g3.Challenger != 0 || g3.Target != 5 {
		t.Fatalf("extinction: state=%s challenger=%v target=%d", g3.State, g3.Challenger, g3.Target)
	}

	g4 := setupBidding(t, []int{2, 2, 1}, 1, 0, 1)
	g4.Bidding.Actor = 0
	applyErr(t, g4, 0, Pass{}, ErrIllegalAction)
}

func setupBidding(t *testing.T, stacks []int, bid int, bidder, actor PlayerID) *Game {
	t.Helper()
	n := len(stacks)
	g := newTestGame(t, n, RulesConfig{}, 0, 1)
	for i, size := range stacks {
		stack := make([]Disc, size)
		for j := range stack {
			stack[j] = Flower
		}
		g.Players[i].Stack = stack
		g.Players[i].Hand = []Disc{Flower}
	}
	g.State = StateBidding
	g.InitialPlaced = nil
	g.CurrentPlayer = nil
	g.Challenger = nil
	g.Target = 0
	g.Revealed = nil
	g.Penalty = nil
	g.SkullOwner = nil
	g.Bidding = &BiddingState{
		CurrentBid:    bid,
		CurrentBidder: bidder,
		Actor:         actor,
		Passed:        make(map[PlayerID]bool),
	}
	return g
}

func TestRevealOwnSuccessAndTransition(t *testing.T) {
	g := setupRevealOwn(t, [][]Disc{
		{Flower, Flower, Flower},
		{Flower, Flower, Skull},
		{Flower, Skull},
	}, 2)
	g.Players[0].Hand = []Disc{Skull}

	events := applyOK(t, g, 0, RevealNextOwnDisc{})
	wantKinds(t, events, EventDiscRevealed)
	if len(g.Revealed) != 1 || g.Revealed[0].Disc != Flower {
		t.Fatalf("revealed = %+v", g.Revealed)
	}
	events = applyOK(t, g, 0, RevealNextOwnDisc{})
	wantKinds(t, events, EventDiscRevealed, EventChallengeSucceeded, EventRoundEnded, EventRoundStarted)
	if g.State != StateRoundPrep || g.RoundNumber != 2 {
		t.Fatalf("state=%s round=%d", g.State, g.RoundNumber)
	}
	if g.Players[0].ChallengesWon != 1 || !g.Players[0].MatFlipped {
		t.Fatalf("player 0 challenges=%d flipped=%v", g.Players[0].ChallengesWon, g.Players[0].MatFlipped)
	}
	if g.FirstPlayer != 0 {
		t.Fatalf("first player = %d, want 0", g.FirstPlayer)
	}
	if len(g.Revealed) != 0 || g.Target != 0 || g.Challenger != nil {
		t.Fatalf("round state not cleared: revealed=%v target=%d challenger=%v", g.Revealed, g.Target, g.Challenger)
	}
	if len(g.Players[0].Stack) != 0 || len(g.Players[0].Hand) != 4 {
		t.Fatalf("recovery failed: hand=%d stack=%d", len(g.Players[0].Hand), len(g.Players[0].Stack))
	}
	applyErr(t, g, 0, RevealNextOwnDisc{}, ErrIllegalAction)
}

func TestRevealOwnToOthersAndSuccess(t *testing.T) {
	g := setupRevealOwn(t, [][]Disc{
		{Flower, Flower},
		{Flower, Skull},
		{Flower},
	}, 3)
	g.Players[0].Hand = nil

	applyOK(t, g, 0, RevealNextOwnDisc{})
	events := applyOK(t, g, 0, RevealNextOwnDisc{})
	wantKinds(t, events, EventDiscRevealed)
	if g.State != StateRevealOthers {
		t.Fatalf("state = %s, want %s", g.State, StateRevealOthers)
	}
	if got := len(g.LegalActions(0)); got != 2 {
		t.Fatalf("legal opponent targets = %d, want 2", got)
	}
	applyErr(t, g, 0, RevealOpponentDisc{Target: 0}, ErrInvalidArgs)
	applyErr(t, g, 0, RevealOpponentDisc{Target: 99}, ErrInvalidArgs)
	applyErr(t, g, 1, RevealOpponentDisc{Target: 0}, ErrNotExpectedActor)
	g.Players[2].Eliminated = true
	applyErr(t, g, 0, RevealOpponentDisc{Target: 2}, ErrInvalidArgs)
	g.Players[2].Eliminated = false

	events = applyOK(t, g, 0, RevealOpponentDisc{Target: 2})
	wantKinds(t, events, EventDiscRevealed, EventChallengeSucceeded, EventRoundEnded, EventRoundStarted)
	if g.Players[0].ChallengesWon != 1 {
		t.Fatalf("challenges = %d", g.Players[0].ChallengesWon)
	}
}

func TestRevealOwnSkullOwnPenalty(t *testing.T) {
	g := setupRevealOwn(t, [][]Disc{
		{Flower, Skull},
		{Flower, Flower},
		{Flower},
	}, 2)
	g.Players[0].Hand = []Disc{Flower}

	events := applyOK(t, g, 0, RevealNextOwnDisc{})
	wantKinds(t, events, EventDiscRevealed, EventChallengeFailed)
	if g.State != StatePenalty || g.Penalty == nil {
		t.Fatalf("state=%s penalty=%v", g.State, g.Penalty)
	}
	if g.Penalty.SkullOwner != 0 || g.Penalty.Chooser != 0 {
		t.Fatalf("penalty = %+v", g.Penalty)
	}
	if got := g.LegalActions(0); len(got) != 2 {
		t.Fatalf("legal actions = %v", got)
	}
	applyErr(t, g, 0, PickDiscToDiscard{Index: 0}, ErrIllegalAction)
	applyErr(t, g, 0, ChooseDiscToDiscard{Disc: LastChance}, ErrInvalidArgs)

	events = applyOK(t, g, 0, ChooseDiscToDiscard{Disc: Skull})
	wantKinds(t, events, EventDiscDiscarded, EventRoundEnded, EventRoundStarted)
	if g.Players[0].TotalDiscs() != 2 { // started 4: 1 flower in hand, 2 stack -> discard 1 => 2
		t.Fatalf("player 0 total = %d, want 2", g.Players[0].TotalDiscs())
	}
}

func TestRevealOwnSkullEliminationAndDesignate(t *testing.T) {
	g := setupRevealOwn(t, [][]Disc{
		{Skull},
		{Flower, Flower},
		{Flower},
	}, 2)
	g.Players[0].Hand = nil
	events := applyOK(t, g, 0, RevealNextOwnDisc{})
	wantKinds(t, events, EventDiscRevealed, EventChallengeFailed)
	events = applyOK(t, g, 0, ChooseDiscToDiscard{Disc: Skull})
	wantKinds(t, events, EventDiscDiscarded, EventPlayerEliminated)
	if g.State != StateDesignateFirstPlayer {
		t.Fatalf("state = %s, want %s", g.State, StateDesignateFirstPlayer)
	}
	if !g.Players[0].Eliminated {
		t.Fatal("challenger should be eliminated")
	}
	if got := g.ExpectedActors(); !reflect.DeepEqual(got, []PlayerID{0}) {
		t.Fatalf("expected actors = %v", got)
	}
	if got := len(g.LegalActions(0)); got != 2 {
		t.Fatalf("legal actions = %d, want 2", got)
	}
	applyErr(t, g, 0, DesignateFirstPlayer{Player: 0}, ErrInvalidArgs)
	applyErr(t, g, 0, DesignateFirstPlayer{Player: 99}, ErrInvalidArgs)
	events = applyOK(t, g, 0, DesignateFirstPlayer{Player: 2})
	wantKinds(t, events, EventFirstPlayerDesignated, EventRoundEnded, EventRoundStarted)
	if g.FirstPlayer != 2 || g.State != StateRoundPrep || g.RoundNumber != 2 {
		t.Fatalf("first=%d state=%s round=%d", g.FirstPlayer, g.State, g.RoundNumber)
	}
}

func TestPenaltyAdverseAndLastChance(t *testing.T) {
	g := setupPenaltyAdverse(t, []Disc{Flower}, []Disc{Flower}, RulesConfig{LastChanceDisc: true})
	g.LastChance = LastChanceState{Status: LastChanceAvailable}
	if got := g.ExpectedActors(); !reflect.DeepEqual(got, []PlayerID{1}) {
		t.Fatalf("expected actors = %v", got)
	}
	if got := len(g.LegalActions(1)); got != 1 {
		t.Fatalf("legal actions = %d, want 1", got)
	}
	applyErr(t, g, 1, PickDiscToDiscard{Index: -1}, ErrInvalidArgs)
	applyErr(t, g, 1, PickDiscToDiscard{Index: 1}, ErrInvalidArgs)
	applyErr(t, g, 1, ChooseDiscToDiscard{Disc: Flower}, ErrIllegalAction)

	events := applyOK(t, g, 1, PickDiscToDiscard{Index: 0})
	if g.State != StateLastChanceOffer {
		t.Fatalf("state = %s, want %s (events %v)", g.State, StateLastChanceOffer, kinds(events))
	}
	wantKinds(t, events, EventDiscDiscarded, EventLastChanceOffered)
	if g.Penalty != nil {
		t.Fatal("penalty should be nil in LAST_CHANCE_OFFER")
	}
	if got := g.ExpectedActors(); !reflect.DeepEqual(got, []PlayerID{0}) {
		t.Fatalf("expected actors = %v", got)
	}
	applyErr(t, g, 0, ChooseDiscToDiscard{Disc: Flower}, ErrIllegalAction)

	events = applyOK(t, g, 0, TakeLastChance{})
	wantKinds(t, events, EventLastChanceTaken, EventRoundEnded, EventRoundStarted)
	if g.LastChance.Status != LastChanceInUse || g.LastChance.Holder == nil || *g.LastChance.Holder != 0 {
		t.Fatalf("last chance = %+v", g.LastChance)
	}
	if !g.Players[0].HasLastChance || !containsDisc(g.Players[0].Hand, LastChance) {
		t.Fatalf("player 0 hand = %v", g.Players[0].Hand)
	}
}

func TestPenaltyLastChanceRefusedAndAdverseElimination(t *testing.T) {
	g := setupPenaltyAdverse(t, []Disc{Skull}, nil, RulesConfig{LastChanceDisc: true})
	g.LastChance = LastChanceState{Status: LastChanceAvailable}
	events := applyOK(t, g, 1, PickDiscToDiscard{Index: 0})
	wantKinds(t, events, EventDiscDiscarded, EventLastChanceOffered)

	events = applyOK(t, g, 0, RefuseLastChance{})
	wantKinds(t, events, EventLastChanceRefused, EventPlayerEliminated, EventRoundEnded, EventRoundStarted)
	if !g.Players[0].Eliminated {
		t.Fatal("player 0 should be eliminated")
	}
	if g.LastChance.Status != LastChanceAvailable {
		t.Fatalf("last chance status = %s, want available", g.LastChance.Status)
	}
}

func TestPenaltyAdverseSuccessWithRemainingDisc(t *testing.T) {
	g := setupPenaltyAdverse(t, []Disc{Flower, Skull}, []Disc{Flower}, RulesConfig{})
	events := applyOK(t, g, 1, PickDiscToDiscard{Index: 1})
	wantKinds(t, events, EventDiscDiscarded, EventRoundEnded, EventRoundStarted)
	if g.Players[0].TotalDiscs() != 1 {
		t.Fatalf("player 0 total = %d, want 1", g.Players[0].TotalDiscs())
	}
	if g.FirstPlayer != 0 {
		t.Fatalf("first player = %d, want 0", g.FirstPlayer)
	}
}

func TestPenaltyOwnSkullLastChanceRefusedDesignates(t *testing.T) {
	g := setupPenaltyOwn(t, []Disc{Skull}, nil, RulesConfig{LastChanceDisc: true})
	g.LastChance = LastChanceState{Status: LastChanceAvailable}
	events := applyOK(t, g, 0, ChooseDiscToDiscard{Disc: Skull})
	wantKinds(t, events, EventDiscDiscarded, EventLastChanceOffered)
	if g.State != StateLastChanceOffer {
		t.Fatalf("state = %s", g.State)
	}
	events = applyOK(t, g, 0, RefuseLastChance{})
	wantKinds(t, events, EventLastChanceRefused, EventPlayerEliminated)
	if g.State != StateDesignateFirstPlayer {
		t.Fatalf("state = %s, want %s", g.State, StateDesignateFirstPlayer)
	}
}

func TestPenaltyLastChanceDiscConsumed(t *testing.T) {
	g := setupPenaltyOwn(t, []Disc{LastChance, Flower}, []Disc{Flower}, RulesConfig{LastChanceDisc: true})
	g.Players[0].HasLastChance = true
	holder := PlayerID(0)
	g.LastChance = LastChanceState{Status: LastChanceInUse, Holder: &holder}
	events := applyOK(t, g, 0, ChooseDiscToDiscard{Disc: LastChance})
	wantKinds(t, events, EventDiscDiscarded, EventRoundEnded, EventRoundStarted)
	if g.LastChance.Status != LastChanceConsumed || g.Players[0].HasLastChance {
		t.Fatalf("last chance = %+v, has=%v", g.LastChance, g.Players[0].HasLastChance)
	}
	if g.Players[0].TotalDiscs() != 2 {
		t.Fatalf("player 0 total = %d, want 2", g.Players[0].TotalDiscs())
	}
}

func TestLoneSkullOpponentEliminationAndPenaltyContinues(t *testing.T) {
	g := setupRevealOthers(t, [][]Disc{
		{Flower, Flower},
		{Skull},
		{Flower, Flower},
	}, []RevealedDisc{{Player: 0, Disc: Flower}, {Player: 0, Disc: Flower}}, 3)
	g.Players[0].Hand = nil
	g.Players[1].Hand = nil

	events := applyOK(t, g, 0, RevealOpponentDisc{Target: 1})
	wantKinds(t, events, EventDiscRevealed, EventChallengeFailed, EventPlayerEliminated)
	if !g.Players[1].Eliminated {
		t.Fatal("player 1 should be eliminated by lone skull")
	}
	if g.State != StatePenalty || g.Penalty == nil || g.Penalty.Chooser != 1 {
		t.Fatalf("state=%s penalty=%+v", g.State, g.Penalty)
	}
	if got := g.ExpectedActors(); !reflect.DeepEqual(got, []PlayerID{1}) {
		t.Fatalf("expected actors = %v", got)
	}
	if got := len(g.LegalActions(1)); got != 2 { // challenger 0 has hand0 stack2 (gathered)
		t.Fatalf("legal actions = %d, want 2", got)
	}
	// chooser is eliminated but still expected for this final action
	events = applyOK(t, g, 1, PickDiscToDiscard{Index: 0})
	wantKinds(t, events, EventDiscDiscarded, EventRoundEnded, EventRoundStarted)
}

func TestPenaltyDoubleEliminationDraw(t *testing.T) {
	g := setupRevealOthers(t, [][]Disc{
		{Flower},
		{Skull},
		{Flower},
	}, []RevealedDisc{{Player: 0, Disc: Flower}}, 2)
	g.Players[0].Hand = nil
	g.Players[1].Hand = nil
	g.Players[2].Eliminated = true
	g.Players[2].Hand = nil
	g.Players[2].Stack = nil

	events := applyOK(t, g, 0, RevealOpponentDisc{Target: 1})
	wantKinds(t, events, EventDiscRevealed, EventChallengeFailed, EventPlayerEliminated)
	events = applyOK(t, g, 1, PickDiscToDiscard{Index: 0})
	wantKinds(t, events, EventDiscDiscarded, EventPlayerEliminated, EventRoundEnded, EventGameEnded)
	if g.State != StateGameEnd || g.Winner != nil || g.EndReason != EndReasonDraw {
		t.Fatalf("state=%s winner=%v reason=%s", g.State, g.Winner, g.EndReason)
	}
}

func setupRevealOwn(t *testing.T, stacks [][]Disc, target int) *Game {
	t.Helper()
	n := len(stacks)
	g := newTestGame(t, n, RulesConfig{}, 0, 1)
	for i := range g.Players {
		g.Players[i].Stack = append([]Disc(nil), stacks[i]...)
		g.Players[i].Hand = nil
	}
	g.State = StateRevealOwn
	g.InitialPlaced = nil
	g.CurrentPlayer = nil
	g.setChallenger(0)
	g.Target = target
	g.Revealed = nil
	g.Penalty = nil
	g.SkullOwner = nil
	g.Bidding = nil
	return g
}

func setupRevealOthers(t *testing.T, stacks [][]Disc, revealed []RevealedDisc, target int) *Game {
	t.Helper()
	g := setupRevealOwn(t, stacks, target)
	g.State = StateRevealOthers
	g.Revealed = append([]RevealedDisc(nil), revealed...)
	return g
}

func setupPenaltyAdverse(t *testing.T, challengerStack, skullOwnerStack []Disc, cfg RulesConfig) *Game {
	t.Helper()
	g := newTestGame(t, 3, cfg, 0, 1)
	g.Players[0].Stack = append([]Disc(nil), challengerStack...)
	g.Players[0].Hand = nil
	g.Players[1].Stack = append([]Disc(nil), skullOwnerStack...)
	g.Players[1].Hand = []Disc{Flower}
	g.Players[2].Stack = []Disc{Flower}
	g.Players[2].Hand = []Disc{Flower}
	g.State = StatePenalty
	g.InitialPlaced = nil
	g.CurrentPlayer = nil
	g.setChallenger(0)
	g.setSkullOwner(1)
	g.Target = 2
	g.Revealed = nil
	g.Bidding = nil
	g.Penalty = &PenaltyState{
		SkullOwner: 1,
		Chooser:    1,
		Gathered:   g.combinedDiscs(&g.Players[0]),
	}
	if cfg.LastChanceDisc {
		g.LastChance = LastChanceState{Status: LastChanceAvailable}
	}
	return g
}

func setupPenaltyOwn(t *testing.T, challengerStack, challengerHand []Disc, cfg RulesConfig) *Game {
	t.Helper()
	g := newTestGame(t, 3, cfg, 0, 1)
	g.Players[0].Stack = append([]Disc(nil), challengerStack...)
	g.Players[0].Hand = append([]Disc(nil), challengerHand...)
	g.Players[1].Stack = []Disc{Flower}
	g.Players[1].Hand = []Disc{Flower}
	g.Players[2].Stack = []Disc{Flower}
	g.Players[2].Hand = []Disc{Flower}
	g.State = StatePenalty
	g.InitialPlaced = nil
	g.CurrentPlayer = nil
	g.setChallenger(0)
	g.setSkullOwner(0)
	g.Target = 2
	g.Revealed = nil
	g.Bidding = nil
	g.Penalty = &PenaltyState{
		SkullOwner: 0,
		Chooser:    0,
		Gathered:   g.combinedDiscs(&g.Players[0]),
	}
	if cfg.LastChanceDisc {
		g.LastChance = LastChanceState{Status: LastChanceAvailable}
	}
	return g
}
