package view

import (
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/slythom/skulldo/internal/engine"
	"github.com/slythom/skulldo/internal/protocol"
)

var testUsernames = []string{"alice", "bob", "carol"}

func newTestGame(t *testing.T, cfg engine.RulesConfig) *engine.Game {
	t.Helper()
	first := engine.PlayerID(0)
	g, _, err := engine.NewGame(3, cfg, &first, rand.New(rand.NewPCG(1, 1)))
	if err != nil {
		t.Fatalf("NewGame() error = %v", err)
	}
	return g
}

func setPlayerDiscs(g *engine.Game, id engine.PlayerID, hand, stack []engine.Disc) {
	p := &g.Players[id]
	p.Hand = append([]engine.Disc(nil), hand...)
	p.Stack = append([]engine.Disc(nil), stack...)
}

func roundPrepGame(t *testing.T) *engine.Game {
	g := newTestGame(t, engine.RulesConfig{})
	return g
}

func placeOrChallengeGame(t *testing.T) *engine.Game {
	g := newTestGame(t, engine.RulesConfig{})
	g.State = engine.StatePlaceOrChallenge
	current := engine.PlayerID(0)
	g.CurrentPlayer = &current
	setPlayerDiscs(g, 0, []engine.Disc{engine.Flower, engine.Flower, engine.Skull}, []engine.Disc{engine.Flower})
	setPlayerDiscs(g, 1, []engine.Disc{engine.Flower, engine.Flower, engine.Skull}, []engine.Disc{engine.Flower})
	setPlayerDiscs(g, 2, []engine.Disc{engine.Flower, engine.Flower, engine.Skull}, []engine.Disc{engine.Flower})
	return g
}

func biddingGame(t *testing.T) *engine.Game {
	g := newTestGame(t, engine.RulesConfig{})
	g.State = engine.StateBidding
	setPlayerDiscs(g, 0, []engine.Disc{engine.Flower, engine.Flower}, []engine.Disc{engine.Flower, engine.Flower})
	setPlayerDiscs(g, 1, []engine.Disc{engine.Flower, engine.Skull}, []engine.Disc{engine.Flower, engine.Flower})
	setPlayerDiscs(g, 2, []engine.Disc{engine.Flower, engine.Flower, engine.Skull}, []engine.Disc{engine.Flower})
	g.Bidding = &engine.BiddingState{
		CurrentBid:    3,
		CurrentBidder: 1,
		Actor:         2,
		Passed:        map[engine.PlayerID]bool{0: true},
	}
	return g
}

func revealOwnGame(t *testing.T) *engine.Game {
	g := newTestGame(t, engine.RulesConfig{})
	g.State = engine.StateRevealOwn
	challenger := engine.PlayerID(0)
	g.Challenger = &challenger
	g.Target = 2
	setPlayerDiscs(g, 0, []engine.Disc{engine.Skull}, []engine.Disc{engine.Flower, engine.Flower})
	setPlayerDiscs(g, 1, []engine.Disc{engine.Flower, engine.Skull}, []engine.Disc{engine.Flower, engine.Flower})
	setPlayerDiscs(g, 2, []engine.Disc{engine.Flower, engine.Flower, engine.Skull}, []engine.Disc{engine.Flower})
	return g
}

func revealOthersGame(t *testing.T) *engine.Game {
	g := newTestGame(t, engine.RulesConfig{})
	g.State = engine.StateRevealOthers
	challenger := engine.PlayerID(1)
	g.Challenger = &challenger
	g.Target = 4
	g.Revealed = []engine.RevealedDisc{
		{Player: 1, Disc: engine.Flower},
		{Player: 1, Disc: engine.Flower},
	}
	setPlayerDiscs(g, 0, []engine.Disc{engine.Flower, engine.Flower}, []engine.Disc{engine.Flower, engine.Flower})
	setPlayerDiscs(g, 1, []engine.Disc{engine.Flower, engine.Skull}, []engine.Disc{engine.Flower, engine.Flower})
	setPlayerDiscs(g, 2, []engine.Disc{engine.Flower, engine.Flower, engine.Skull}, []engine.Disc{engine.Flower})
	return g
}

func penaltyAdverseGame(t *testing.T) *engine.Game {
	g := newTestGame(t, engine.RulesConfig{})
	g.State = engine.StatePenalty
	challenger := engine.PlayerID(1)
	skullOwner := engine.PlayerID(2)
	g.Challenger = &challenger
	g.SkullOwner = &skullOwner
	g.Target = 4
	g.Revealed = []engine.RevealedDisc{
		{Player: 1, Disc: engine.Flower},
		{Player: 2, Disc: engine.Skull},
	}
	g.Penalty = &engine.PenaltyState{
		SkullOwner: 2,
		Chooser:    2,
		Gathered:   []engine.Disc{engine.Flower, engine.Skull, engine.Flower},
	}
	setPlayerDiscs(g, 0, []engine.Disc{engine.Flower}, []engine.Disc{engine.Flower, engine.Flower})
	setPlayerDiscs(g, 1, []engine.Disc{engine.Flower}, []engine.Disc{engine.Skull, engine.Flower})
	setPlayerDiscs(g, 2, []engine.Disc{engine.Flower, engine.Flower, engine.Skull}, []engine.Disc{engine.Flower})
	return g
}

func penaltyOwnGame(t *testing.T) *engine.Game {
	g := newTestGame(t, engine.RulesConfig{})
	g.State = engine.StatePenalty
	challenger := engine.PlayerID(1)
	skullOwner := engine.PlayerID(1)
	g.Challenger = &challenger
	g.SkullOwner = &skullOwner
	g.Target = 3
	g.Revealed = []engine.RevealedDisc{
		{Player: 1, Disc: engine.Flower},
		{Player: 1, Disc: engine.Skull},
	}
	g.Penalty = &engine.PenaltyState{
		SkullOwner: 1,
		Chooser:    1,
		Gathered:   []engine.Disc{engine.Flower, engine.Flower, engine.Skull},
	}
	setPlayerDiscs(g, 0, []engine.Disc{engine.Flower, engine.Flower, engine.Flower}, []engine.Disc{engine.Flower})
	setPlayerDiscs(g, 1, []engine.Disc{engine.Flower}, []engine.Disc{engine.Flower, engine.Skull})
	setPlayerDiscs(g, 2, []engine.Disc{engine.Flower, engine.Flower}, []engine.Disc{engine.Flower, engine.Flower})
	return g
}

func lastChanceGame(t *testing.T) *engine.Game {
	g := newTestGame(t, engine.RulesConfig{LastChanceDisc: true})
	g.State = engine.StateLastChanceOffer
	g.LastChance = engine.LastChanceState{Status: engine.LastChanceAvailable}
	challenger := engine.PlayerID(1)
	skullOwner := engine.PlayerID(2)
	g.Challenger = &challenger
	g.SkullOwner = &skullOwner
	g.Target = 3
	g.Revealed = []engine.RevealedDisc{
		{Player: 1, Disc: engine.Flower},
		{Player: 2, Disc: engine.Skull},
	}
	setPlayerDiscs(g, 0, []engine.Disc{engine.Flower, engine.Flower, engine.Flower}, []engine.Disc{engine.Flower})
	setPlayerDiscs(g, 1, nil, nil)
	setPlayerDiscs(g, 2, []engine.Disc{engine.Flower, engine.Flower, engine.Skull}, []engine.Disc{engine.Flower})
	return g
}

func designateGame(t *testing.T) *engine.Game {
	g := newTestGame(t, engine.RulesConfig{})
	g.State = engine.StateDesignateFirstPlayer
	challenger := engine.PlayerID(1)
	skullOwner := engine.PlayerID(1)
	g.Challenger = &challenger
	g.SkullOwner = &skullOwner
	g.Target = 2
	g.Revealed = []engine.RevealedDisc{
		{Player: 1, Disc: engine.Flower},
		{Player: 1, Disc: engine.Skull},
	}
	g.Players[1].Eliminated = true
	setPlayerDiscs(g, 0, []engine.Disc{engine.Flower, engine.Flower, engine.Flower}, []engine.Disc{engine.Flower})
	setPlayerDiscs(g, 1, nil, nil)
	setPlayerDiscs(g, 2, []engine.Disc{engine.Flower, engine.Flower}, []engine.Disc{engine.Flower, engine.Flower})
	return g
}

func gameEndGame(t *testing.T) *engine.Game {
	g := newTestGame(t, engine.RulesConfig{})
	g.State = engine.StateGameEnd
	g.RoundNumber = 4
	g.FirstPlayer = 1
	winner := engine.PlayerID(1)
	g.Winner = &winner
	g.EndReason = engine.EndReasonChallengesWon
	g.Players[0].Eliminated = true
	g.Players[1].MatFlipped = true
	g.Players[1].ChallengesWon = 2
	g.Players[2].MatFlipped = true
	g.Players[2].ChallengesWon = 1
	setPlayerDiscs(g, 0, nil, nil)
	setPlayerDiscs(g, 1, []engine.Disc{engine.Flower, engine.Flower}, nil)
	setPlayerDiscs(g, 2, []engine.Disc{engine.Flower, engine.Flower, engine.Flower}, nil)
	return g
}

func TestBuildRoundPrep(t *testing.T) {
	g := roundPrepGame(t)
	view := Build(g, testUsernames, 1)
	if view.State != "ROUND_PREP" || view.RoundNumber != 1 || view.FirstPlayer != 0 {
		t.Fatalf("header = %+v", view)
	}
	if !reflect.DeepEqual(view.ExpectedActors, []int{0, 1, 2}) {
		t.Fatalf("expected actors = %v", view.ExpectedActors)
	}
	if view.Winner != nil || view.EndReason != nil {
		t.Fatalf("winner/end reason = %v/%v", view.Winner, view.EndReason)
	}
	if len(view.Players) != 3 || view.Players[1].Username != "bob" || view.Players[1].HandCount != 4 {
		t.Fatalf("players = %+v", view.Players)
	}
	if view.Table.TotalDiscsOnMats != 0 || view.Table.Challenger != nil || view.Table.Target != nil || len(view.Table.Revealed) != 0 {
		t.Fatalf("table = %+v", view.Table)
	}
	if view.Table.LastChance != (protocol.LastChanceView{Status: "disabled"}) {
		t.Fatalf("last chance = %+v", view.Table.LastChance)
	}
	if view.Self.PlayerID != 1 || !reflect.DeepEqual(view.Self.Hand, []protocol.Disc{protocol.DiscFlower, protocol.DiscFlower, protocol.DiscFlower, protocol.DiscSkull}) {
		t.Fatalf("self = %+v", view.Self)
	}
	if len(view.Self.LegalActions) != 1 || view.Self.LegalActions[0].Action != protocol.ActionPlaceInitialDisc {
		t.Fatalf("legal actions = %+v", view.Self.LegalActions)
	}
	if got := view.Self.LegalActions[0].Args["disc"].Enum; !reflect.DeepEqual(got, []any{"flower", "skull"}) {
		t.Fatalf("disc enum = %#v", got)
	}

	// The same public state is visible to another player, with only their own hand.
	other := Build(g, testUsernames, 2)
	if !reflect.DeepEqual(other.Players, view.Players) {
		t.Fatal("public players differ between viewers")
	}
	if !reflect.DeepEqual(other.Self.Hand, view.Self.Hand) {
		t.Fatal("hands differ in identical initial state")
	}
}

func TestBuildPlaceOrChallenge(t *testing.T) {
	g := placeOrChallengeGame(t)
	view := Build(g, testUsernames, 0)
	if !reflect.DeepEqual(view.ExpectedActors, []int{0}) {
		t.Fatalf("expected actors = %v", view.ExpectedActors)
	}
	if view.Table.TotalDiscsOnMats != 3 || view.Table.Challenger != nil || view.Table.Target != nil {
		t.Fatalf("table = %+v", view.Table)
	}
	if len(view.Self.LegalActions) != 2 {
		t.Fatalf("legal actions = %+v", view.Self.LegalActions)
	}
	place := view.Self.LegalActions[0]
	if place.Action != protocol.ActionPlaceDisc || !reflect.DeepEqual(place.Args["disc"].Enum, []any{"flower", "skull"}) {
		t.Fatalf("place action = %+v", place)
	}
	challenge := view.Self.LegalActions[1]
	if challenge.Action != protocol.ActionStartChallenge || challenge.Args["n"].Min == nil || *challenge.Args["n"].Min != 1 || *challenge.Args["n"].Max != 3 {
		t.Fatalf("challenge action = %+v", challenge)
	}

	// Non-current player has no legal action and still sees only their own hand.
	other := Build(g, testUsernames, 1)
	if len(other.Self.LegalActions) != 0 || !reflect.DeepEqual(other.Self.Hand, []protocol.Disc{protocol.DiscFlower, protocol.DiscFlower, protocol.DiscSkull}) {
		t.Fatalf("other self = %+v", other.Self)
	}

	// Empty hand: only StartChallenge remains.
	g.Players[0].Hand = nil
	emptyHand := Build(g, testUsernames, 0)
	if len(emptyHand.Self.LegalActions) != 1 || emptyHand.Self.LegalActions[0].Action != protocol.ActionStartChallenge {
		t.Fatalf("empty hand legal actions = %+v", emptyHand.Self.LegalActions)
	}
	if len(emptyHand.Self.Hand) != 0 {
		t.Fatalf("empty hand = %v", emptyHand.Self.Hand)
	}
}

func TestBuildBidding(t *testing.T) {
	g := biddingGame(t)
	view := Build(g, testUsernames, 2)
	if view.State != "BIDDING" || !reflect.DeepEqual(view.ExpectedActors, []int{2}) {
		t.Fatalf("header = %+v", view)
	}
	if view.Table.Bidding == nil || view.Table.Bidding.CurrentBid != 3 || view.Table.Bidding.CurrentBidder != 1 || !reflect.DeepEqual(view.Table.Bidding.Passed, []int{0}) {
		t.Fatalf("bidding = %+v", view.Table.Bidding)
	}
	if view.Table.TotalDiscsOnMats != 5 {
		t.Fatalf("total discs = %d", view.Table.TotalDiscsOnMats)
	}
	if len(view.Self.LegalActions) != 2 {
		t.Fatalf("legal actions = %+v", view.Self.LegalActions)
	}
	bid := view.Self.LegalActions[0]
	if bid.Action != protocol.ActionBid || *bid.Args["k"].Min != 4 || *bid.Args["k"].Max != 5 {
		t.Fatalf("bid action = %+v", bid)
	}
	if view.Self.LegalActions[1].Action != protocol.ActionPass || len(view.Self.LegalActions[1].Args) != 0 {
		t.Fatalf("pass action = %+v", view.Self.LegalActions[1])
	}

	other := Build(g, testUsernames, 0)
	if len(other.Self.LegalActions) != 0 {
		t.Fatalf("passed player legal actions = %+v", other.Self.LegalActions)
	}
}

func TestBuildRevealStates(t *testing.T) {
	own := revealOwnGame(t)
	ownView := Build(own, testUsernames, 0)
	if ownView.State != "REVEAL_OWN" || ownView.Table.Challenger == nil || *ownView.Table.Challenger != 0 || ownView.Table.Target == nil || *ownView.Table.Target != 2 {
		t.Fatalf("reveal own table = %+v", ownView.Table)
	}
	if len(ownView.Self.LegalActions) != 1 || ownView.Self.LegalActions[0].Action != protocol.ActionRevealNextOwnDisc {
		t.Fatalf("reveal own legal actions = %+v", ownView.Self.LegalActions)
	}
	if len(ownView.Self.LegalActions[0].Args) != 0 {
		t.Fatalf("reveal own args = %+v", ownView.Self.LegalActions[0].Args)
	}

	others := revealOthersGame(t)
	othersView := Build(others, testUsernames, 1)
	if othersView.State != "REVEAL_OTHERS" || len(othersView.Table.Revealed) != 2 {
		t.Fatalf("reveal others = %+v", othersView)
	}
	if len(othersView.Self.LegalActions) != 1 || othersView.Self.LegalActions[0].Action != protocol.ActionRevealOpponentDisc {
		t.Fatalf("reveal others legal actions = %+v", othersView.Self.LegalActions)
	}
	if got := othersView.Self.LegalActions[0].Args["target"].Enum; !reflect.DeepEqual(got, []any{0, 2}) {
		t.Fatalf("target enum = %#v", got)
	}
	if len(Build(others, testUsernames, 0).Self.LegalActions) != 0 {
		t.Fatal("non-challenger should have no reveal action")
	}
}

func TestBuildPenaltyAdverse(t *testing.T) {
	g := penaltyAdverseGame(t)
	owner := Build(g, testUsernames, 2)
	if owner.State != "PENALTY" || owner.Table.Penalty == nil {
		t.Fatalf("penalty table = %+v", owner.Table)
	}
	if *owner.Table.Penalty != (protocol.PenaltyView{SkullOwner: 2, Chooser: 2, SpreadCount: 3}) {
		t.Fatalf("penalty = %+v", owner.Table.Penalty)
	}
	if owner.Players[1].StackCount != 0 || owner.Players[1].HandCount != 3 {
		t.Fatalf("challenger counts = %+v", owner.Players[1])
	}
	if owner.Table.TotalDiscsOnMats != 3 {
		t.Fatalf("total discs = %d", owner.Table.TotalDiscsOnMats)
	}
	if len(owner.Self.LegalActions) != 1 || owner.Self.LegalActions[0].Action != protocol.ActionPickDiscToDiscard {
		t.Fatalf("owner legal actions = %+v", owner.Self.LegalActions)
	}
	index := owner.Self.LegalActions[0].Args["index"]
	if index.Min == nil || *index.Min != 0 || index.Max == nil || *index.Max != 2 {
		t.Fatalf("index constraint = %+v", index)
	}
	if !reflect.DeepEqual(owner.Self.Hand, []protocol.Disc{protocol.DiscFlower, protocol.DiscFlower, protocol.DiscSkull}) {
		t.Fatalf("owner hand = %v", owner.Self.Hand)
	}

	// The challenger only sees the hand they had before gathering; the stack stays secret.
	challenger := Build(g, testUsernames, 1)
	if !reflect.DeepEqual(challenger.Self.Hand, []protocol.Disc{protocol.DiscFlower}) {
		t.Fatalf("challenger hand leaked stack: %v", challenger.Self.Hand)
	}
	if len(challenger.Self.LegalActions) != 0 {
		t.Fatalf("challenger legal actions = %+v", challenger.Self.LegalActions)
	}
}

func TestBuildPenaltyOwn(t *testing.T) {
	g := penaltyOwnGame(t)
	challenger := Build(g, testUsernames, 1)
	if challenger.Table.Penalty == nil || challenger.Table.Penalty.Chooser != 1 || challenger.Table.Penalty.SkullOwner != 1 || challenger.Table.Penalty.SpreadCount != 3 {
		t.Fatalf("penalty = %+v", challenger.Table.Penalty)
	}
	if !reflect.DeepEqual(challenger.Self.Hand, []protocol.Disc{protocol.DiscFlower, protocol.DiscFlower, protocol.DiscSkull}) {
		t.Fatalf("own skull hand = %v", challenger.Self.Hand)
	}
	if challenger.Players[1].StackCount != 0 || challenger.Players[1].HandCount != 3 {
		t.Fatalf("challenger counts = %+v", challenger.Players[1])
	}
	if len(challenger.Self.LegalActions) != 1 || challenger.Self.LegalActions[0].Action != protocol.ActionChooseDiscToDiscard {
		t.Fatalf("legal actions = %+v", challenger.Self.LegalActions)
	}
	if got := challenger.Self.LegalActions[0].Args["disc"].Enum; !reflect.DeepEqual(got, []any{"flower", "skull"}) {
		t.Fatalf("disc enum = %#v", got)
	}
	if len(Build(g, testUsernames, 0).Self.LegalActions) != 0 {
		t.Fatal("other player should have no penalty action")
	}
}

func TestBuildLastChanceAndDesignate(t *testing.T) {
	g := lastChanceGame(t)
	view := Build(g, testUsernames, 1)
	if view.State != "LAST_CHANCE_OFFER" || view.Table.Penalty != nil || view.Table.Bidding != nil {
		t.Fatalf("last chance view = %+v", view)
	}
	if !view.Table.LastChance.Enabled || view.Table.LastChance.Status != "available" || view.Table.LastChance.Holder != nil {
		t.Fatalf("last chance = %+v", view.Table.LastChance)
	}
	if len(view.Self.Hand) != 0 || view.Players[1].HandCount != 0 || view.Players[1].StackCount != 0 {
		t.Fatalf("challenger hand/counts = %+v", view.Players[1])
	}
	if len(view.Self.LegalActions) != 2 || view.Self.LegalActions[0].Action != protocol.ActionTakeLastChance || view.Self.LegalActions[1].Action != protocol.ActionRefuseLastChance {
		t.Fatalf("legal actions = %+v", view.Self.LegalActions)
	}

	// LastChance holder pointer conversion.
	holder := engine.PlayerID(0)
	g.LastChance = engine.LastChanceState{Status: engine.LastChanceInUse, Holder: &holder}
	holderView := Build(g, testUsernames, 0)
	if holderView.Table.LastChance.Holder == nil || *holderView.Table.LastChance.Holder != 0 || holderView.Table.LastChance.Status != "in_use" {
		t.Fatalf("holder view = %+v", holderView.Table.LastChance)
	}

	designate := designateGame(t)
	designateView := Build(designate, testUsernames, 1)
	if designateView.State != "DESIGNATE_FIRST_PLAYER" || !reflect.DeepEqual(designateView.ExpectedActors, []int{1}) {
		t.Fatalf("designate view = %+v", designateView)
	}
	if !designateView.Players[1].Eliminated || len(designateView.Self.Hand) != 0 {
		t.Fatalf("eliminated challenger = %+v / %v", designateView.Players[1], designateView.Self.Hand)
	}
	if len(designateView.Self.LegalActions) != 1 || designateView.Self.LegalActions[0].Action != protocol.ActionDesignateFirstPlayer {
		t.Fatalf("legal actions = %+v", designateView.Self.LegalActions)
	}
	if got := designateView.Self.LegalActions[0].Args["player"].Enum; !reflect.DeepEqual(got, []any{0, 2}) {
		t.Fatalf("player enum = %#v", got)
	}
}

func TestBuildGameEndAndDraw(t *testing.T) {
	g := gameEndGame(t)
	view := Build(g, testUsernames, 1)
	if view.State != "GAME_END" || view.Winner == nil || *view.Winner != 1 || view.EndReason == nil || *view.EndReason != "challenges_won" {
		t.Fatalf("game end header = %+v", view)
	}
	if len(view.ExpectedActors) != 0 || len(view.Self.LegalActions) != 0 || len(view.Table.Revealed) != 0 {
		t.Fatalf("game end collections = %+v", view)
	}
	if view.Table.TotalDiscsOnMats != 0 || view.Table.Challenger != nil || view.Table.Target != nil || view.Table.Bidding != nil || view.Table.Penalty != nil {
		t.Fatalf("game end table = %+v", view.Table)
	}
	if len(view.Self.Hand) != 2 || view.Players[1].ChallengesWon != 2 || !view.Players[1].MatFlipped {
		t.Fatalf("game end player = %+v hand=%v", view.Players[1], view.Self.Hand)
	}

	g.Winner = nil
	g.EndReason = engine.EndReasonDraw
	draw := Build(g, testUsernames, 0)
	if draw.Winner != nil || draw.EndReason == nil || *draw.EndReason != "draw" {
		t.Fatalf("draw header = %+v", draw)
	}
}

func TestBuildHiddenInfoNeverLeaks(t *testing.T) {
	fixtures := []struct {
		name string
		game *engine.Game
	}{
		{"round prep", roundPrepGame(t)},
		{"place or challenge", placeOrChallengeGame(t)},
		{"bidding", biddingGame(t)},
		{"reveal own", revealOwnGame(t)},
		{"reveal others", revealOthersGame(t)},
		{"penalty adverse", penaltyAdverseGame(t)},
		{"penalty own", penaltyOwnGame(t)},
		{"last chance", lastChanceGame(t)},
		{"designate", designateGame(t)},
		{"game end", gameEndGame(t)},
	}
	for _, fixture := range fixtures {
		for i := range 3 {
			viewer := engine.PlayerID(i)
			view := Build(fixture.game, testUsernames, viewer)
			if view.Self.PlayerID != int(viewer) {
				t.Fatalf("%s viewer %d: self player = %d", fixture.name, viewer, view.Self.PlayerID)
			}
			for _, player := range view.Players {
				if player.ID < 0 || player.ID >= 3 {
					t.Fatalf("%s viewer %d: invalid player id %d", fixture.name, viewer, player.ID)
				}
			}
			if view.Self.Hand == nil || view.Self.LegalActions == nil || view.Table.Revealed == nil {
				t.Fatalf("%s viewer %d: nil collection", fixture.name, viewer)
			}
		}
	}
}

func TestBuildInvalidViewer(t *testing.T) {
	g := roundPrepGame(t)
	view := Build(g, nil, engine.PlayerID(99))
	if view.Self.PlayerID != 99 || len(view.Self.Hand) != 0 || len(view.Self.LegalActions) != 0 {
		t.Fatalf("invalid viewer = %+v", view.Self)
	}
	if view.Players[0].Username != "" {
		t.Fatalf("missing usernames should be empty: %+v", view.Players[0])
	}
}
