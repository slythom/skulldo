package engine

import (
	"fmt"
	"reflect"
	"testing"
)

func invariantViolations(g *Game) []string {
	var out []string
	add := func(format string, args ...any) {
		out = append(out, fmt.Sprintf(format, args...))
	}
	validPlayer := func(id PlayerID) bool {
		return id >= 0 && int(id) < len(g.Players)
	}

	if len(g.Players) < 3 || len(g.Players) > 6 {
		add("player count = %d", len(g.Players))
	}
	if g.RoundNumber < 1 {
		add("round number = %d", g.RoundNumber)
	}
	if !validPlayer(g.FirstPlayer) {
		add("invalid first player %d", g.FirstPlayer)
	}
	if g.State == StateGameEnd {
		if g.EndReason == "" {
			add("GAME_END without reason")
		}
		if g.EndReason == EndReasonDraw && g.Winner != nil {
			add("draw with winner %d", *g.Winner)
		}
		if g.EndReason != EndReasonDraw && g.Winner == nil {
			add("non-draw GAME_END without winner")
		}
		if g.Winner != nil {
			if !validPlayer(*g.Winner) {
				add("invalid winner %d", *g.Winner)
			} else if g.Players[*g.Winner].Eliminated {
				add("winner %d is eliminated", *g.Winner)
			}
		}
		if g.EndReason == EndReasonLastSurvivor && len(g.alivePlayers()) != 1 {
			add("last survivor winner but %d alive", len(g.alivePlayers()))
		}
	} else {
		if g.Winner != nil || g.EndReason != "" {
			add("winner/end reason set outside GAME_END")
		}
	}

	expected := g.ExpectedActors()
	if g.State != StateGameEnd && len(expected) == 0 {
		add("state %s has no expected actor", g.State)
	}
	expectedSet := make(map[PlayerID]bool, len(expected))
	for _, id := range expected {
		expectedSet[id] = true
		if !validPlayer(id) {
			add("expected actor %d invalid", id)
			continue
		}
		if len(g.LegalActions(id)) == 0 {
			add("expected actor %d has no legal action in %s", id, g.State)
		}
	}

	for i := range g.Players {
		p := &g.Players[i]
		if p.ID != PlayerID(i) {
			add("player index %d has id %d", i, p.ID)
		}
		if p.ChallengesWon < 0 || p.ChallengesWon > 2 {
			add("player %d challenges_won = %d", p.ID, p.ChallengesWon)
		}
		if p.Eliminated {
			if len(p.Hand) != 0 || len(p.Stack) != 0 {
				add("eliminated player %d still has discs", p.ID)
			}
			if expectedSet[p.ID] {
				allowed := (g.State == StateDesignateFirstPlayer && g.Challenger != nil && *g.Challenger == p.ID) ||
					(g.State == StatePenalty && g.Penalty != nil && g.Penalty.Chooser == p.ID)
				if !allowed {
					add("eliminated player %d is expected in %s", p.ID, g.State)
				}
			}
			if len(g.LegalActions(p.ID)) > 0 && !expectedSet[p.ID] {
				add("eliminated player %d has legal actions in %s", p.ID, g.State)
			}
			if g.Bidding != nil && (g.Bidding.CurrentBidder == p.ID || g.Bidding.Actor == p.ID) {
				add("eliminated player %d is in bidding", p.ID)
			}
			if g.Challenger != nil && *g.Challenger == p.ID && g.State != StateDesignateFirstPlayer {
				add("eliminated player %d is challenger in %s", p.ID, g.State)
			}
		} else if p.TotalDiscs() == 0 {
			pendingLastChance := g.State == StateLastChanceOffer
			winnerPendingLastChance := g.State == StateGameEnd && g.Winner != nil && *g.Winner == p.ID &&
				g.EndReason == EndReasonLastSurvivor && g.Config.LastChanceDisc && g.LastChance.Status == LastChanceAvailable
			if !pendingLastChance && !winnerPendingLastChance {
				add("non-eliminated player %d has no disc in %s", p.ID, g.State)
			}
		}
	}

	// LastChance disc bookkeeping.
	lastChanceDiscs := 0
	hasLastChanceFlag := 0
	for i := range g.Players {
		p := &g.Players[i]
		if p.HasLastChance {
			hasLastChanceFlag++
		}
		for _, d := range g.combinedDiscs(p) {
			if d == LastChance {
				lastChanceDiscs++
			}
		}
	}
	switch g.LastChance.Status {
	case LastChanceDisabled, LastChanceAvailable, LastChanceConsumed:
		if lastChanceDiscs != 0 || hasLastChanceFlag != 0 {
			add("last chance status %s but discs=%d flags=%d", g.LastChance.Status, lastChanceDiscs, hasLastChanceFlag)
		}
		if g.LastChance.Holder != nil {
			add("last chance status %s has holder", g.LastChance.Status)
		}
		if g.LastChance.Status == LastChanceDisabled && g.Config.LastChanceDisc {
			add("last chance disabled while config enabled")
		}
		if g.LastChance.Status == LastChanceAvailable && !g.Config.LastChanceDisc {
			add("last chance available while config disabled")
		}
	case LastChanceInUse:
		if g.LastChance.Holder == nil || !validPlayer(*g.LastChance.Holder) {
			add("last chance in use without valid holder")
		} else {
			holder := &g.Players[*g.LastChance.Holder]
			if !holder.HasLastChance {
				add("holder %d missing HasLastChance", holder.ID)
			}
		}
		if lastChanceDiscs != 1 || hasLastChanceFlag != 1 {
			add("last chance in use but discs=%d flags=%d", lastChanceDiscs, hasLastChanceFlag)
		}
	default:
		add("invalid last chance status %q", g.LastChance.Status)
	}

	// State-specific structural checks.
	switch g.State {
	case StateRoundPrep:
		if g.InitialPlaced == nil {
			add("ROUND_PREP without InitialPlaced map")
		}
		if g.Bidding != nil || g.Penalty != nil || g.Challenger != nil || g.SkullOwner != nil ||
			g.CurrentPlayer != nil || g.Target != 0 || len(g.Revealed) != 0 {
			add("ROUND_PREP has transient state")
		}
	case StatePlaceOrChallenge:
		if g.CurrentPlayer == nil || !validPlayer(*g.CurrentPlayer) || g.Players[*g.CurrentPlayer].Eliminated {
			add("PLACE_OR_CHALLENGE invalid current player")
		}
		if g.Bidding != nil || g.Penalty != nil || g.Challenger != nil || g.SkullOwner != nil ||
			g.Target != 0 || len(g.Revealed) != 0 {
			add("PLACE_OR_CHALLENGE has transient state")
		}
		if g.TotalDiscsOnMats() < len(g.alivePlayers()) {
			add("PLACE_OR_CHALLENGE total discs %d < alive %d", g.TotalDiscsOnMats(), len(g.alivePlayers()))
		}
	case StateBidding:
		if g.Bidding == nil {
			add("BIDDING without bidding state")
			break
		}
		b := g.Bidding
		if b.CurrentBid < 1 || b.CurrentBid > g.TotalDiscsOnMats() {
			add("bid %d out of bounds (total %d)", b.CurrentBid, g.TotalDiscsOnMats())
		}
		if !validPlayer(b.CurrentBidder) || g.Players[b.CurrentBidder].Eliminated {
			add("invalid current bidder %d", b.CurrentBidder)
		}
		if !validPlayer(b.Actor) || g.Players[b.Actor].Eliminated {
			add("invalid bidding actor %d", b.Actor)
		}
		if b.Actor == b.CurrentBidder {
			add("current bidder is also bidding actor")
		}
		if b.Passed[b.Actor] || b.Passed[b.CurrentBidder] {
			add("passed player is bidding actor/bidder")
		}
		for id, passed := range b.Passed {
			if passed && (!validPlayer(id) || g.Players[id].Eliminated) {
				add("invalid passed player %d", id)
			}
		}
		if g.Challenger != nil || g.Penalty != nil || g.CurrentPlayer != nil || g.SkullOwner != nil ||
			g.Target != 0 || len(g.Revealed) != 0 {
			add("BIDDING has transient state")
		}
	case StateRevealOwn:
		if g.Challenger == nil || !validPlayer(*g.Challenger) || g.Players[*g.Challenger].Eliminated {
			add("REVEAL_OWN invalid challenger")
		} else {
			ch := *g.Challenger
			if len(g.Revealed) >= g.Target {
				add("REVEAL_OWN already reached target")
			}
			if g.Target < 1 || g.Target > g.TotalDiscsOnMats() {
				add("REVEAL_OWN target %d out of bounds (total %d)", g.Target, g.TotalDiscsOnMats())
			}
			if g.hiddenCount(&g.Players[ch]) <= 0 {
				add("REVEAL_OWN challenger has no hidden disc")
			}
			for _, r := range g.Revealed {
				if r.Player != ch {
					add("REVEAL_OWN revealed opponent %d", r.Player)
				}
			}
		}
		if g.Bidding != nil || g.Penalty != nil || g.CurrentPlayer != nil || g.SkullOwner != nil {
			add("REVEAL_OWN has transient state")
		}
	case StateRevealOthers:
		if g.Challenger == nil || !validPlayer(*g.Challenger) || g.Players[*g.Challenger].Eliminated {
			add("REVEAL_OTHERS invalid challenger")
		} else {
			ch := *g.Challenger
			if len(g.Revealed) >= g.Target {
				add("REVEAL_OTHERS already reached target")
			}
			if g.Target < 1 || g.Target > g.TotalDiscsOnMats() {
				add("REVEAL_OTHERS target %d out of bounds (total %d)", g.Target, g.TotalDiscsOnMats())
			}
			if g.hiddenCount(&g.Players[ch]) != 0 {
				add("REVEAL_OTHERS challenger still has hidden disc")
			}
			hasHidden := false
			for i := range g.Players {
				op := &g.Players[i]
				if op.ID == ch || op.Eliminated {
					continue
				}
				if g.hiddenCount(op) > 0 {
					hasHidden = true
					break
				}
			}
			if !hasHidden {
				add("REVEAL_OTHERS has no hidden opponent")
			}
		}
		if g.Bidding != nil || g.Penalty != nil || g.CurrentPlayer != nil || g.SkullOwner != nil {
			add("REVEAL_OTHERS has transient state")
		}
	case StatePenalty:
		if g.Challenger == nil || !validPlayer(*g.Challenger) || g.Players[*g.Challenger].Eliminated {
			add("PENALTY invalid challenger")
		}
		if g.Penalty == nil {
			add("PENALTY without penalty state")
			break
		}
		if g.SkullOwner == nil || !validPlayer(*g.SkullOwner) || *g.SkullOwner != g.Penalty.SkullOwner {
			add("PENALTY skull owner mismatch")
		}
		if g.Penalty.Chooser != g.Penalty.SkullOwner {
			add("PENALTY chooser %d != skull owner %d", g.Penalty.Chooser, g.Penalty.SkullOwner)
		}
		if g.Challenger != nil {
			p := &g.Players[*g.Challenger]
			if len(g.Penalty.Gathered) != p.TotalDiscs() {
				add("PENALTY gathered %d != challenger discs %d", len(g.Penalty.Gathered), p.TotalDiscs())
			}
			if len(g.Penalty.Gathered) == 0 {
				add("PENALTY empty gathered pool")
			}
		}
		if g.Bidding != nil || g.CurrentPlayer != nil {
			add("PENALTY has transient state")
		}
	case StateLastChanceOffer:
		if g.Challenger == nil || !validPlayer(*g.Challenger) {
			add("LAST_CHANCE_OFFER invalid challenger")
		} else {
			p := &g.Players[*g.Challenger]
			if p.TotalDiscs() != 0 || p.Eliminated {
				add("LAST_CHANCE_OFFER challenger has discs or eliminated")
			}
		}
		if !g.Config.LastChanceDisc || g.LastChance.Status != LastChanceAvailable {
			add("LAST_CHANCE_OFFER without available last chance")
		}
		if g.Penalty != nil || g.Bidding != nil || g.CurrentPlayer != nil {
			add("LAST_CHANCE_OFFER has transient state")
		}
	case StateDesignateFirstPlayer:
		if g.Challenger == nil || !validPlayer(*g.Challenger) {
			add("DESIGNATE invalid challenger")
		} else {
			p := &g.Players[*g.Challenger]
			if !p.Eliminated || p.TotalDiscs() != 0 {
				add("DESIGNATE challenger not eliminated")
			}
		}
		if g.SkullOwner == nil || g.Challenger == nil || *g.SkullOwner != *g.Challenger {
			add("DESIGNATE skull owner is not challenger")
		}
		if len(g.alivePlayers()) < 1 {
			add("DESIGNATE without alive player")
		}
		if g.Penalty != nil || g.Bidding != nil || g.CurrentPlayer != nil {
			add("DESIGNATE has transient state")
		}
	case StateGameEnd:
		if g.Bidding != nil || g.Penalty != nil || g.Challenger != nil || g.SkullOwner != nil ||
			g.CurrentPlayer != nil || g.Target != 0 || len(g.Revealed) != 0 {
			add("GAME_END has transient state")
		}
	}

	// Revealed discs must follow top-to-bottom order for each owner.
	counts := make(map[PlayerID]int)
	for _, r := range g.Revealed {
		if !validPlayer(r.Player) {
			add("revealed invalid player %d", r.Player)
			continue
		}
		p := &g.Players[r.Player]
		c := counts[r.Player]
		if !p.Eliminated && len(p.Stack) > c {
			if got := p.Stack[len(p.Stack)-1-c]; got != r.Disc {
				add("reveal order mismatch for player %d at index %d: got %s want %s", p.ID, c, r.Disc, got)
			}
		}
		counts[r.Player] = c + 1
	}

	// Invariant 6/7: no placement after challenge, passed players cannot bid.
	for i := range g.Players {
		p := &g.Players[i]
		for _, a := range g.LegalActions(p.ID) {
			if g.State != StateRoundPrep && g.State != StatePlaceOrChallenge &&
				(a.Name() == ActionPlaceDisc || a.Name() == ActionPlaceInitialDisc) {
				add("placement legal in %s for player %d", g.State, p.ID)
			}
			if g.State == StateBidding && g.Bidding != nil && g.Bidding.Passed[p.ID] && a.Name() == ActionBid {
				add("passed player %d can bid", p.ID)
			}
		}
	}

	// Invariant 8: all non-lost discs are back in hands at round boundaries.
	if g.State == StateRoundPrep {
		for i := range g.Players {
			p := &g.Players[i]
			if p.Eliminated {
				if len(p.Hand) != 0 || len(p.Stack) != 0 {
					add("eliminated player %d has discs at round prep", p.ID)
				}
				continue
			}
			if g.InitialPlaced[p.ID] {
				if len(p.Stack) != 1 {
					add("player %d placed initial disc but stack = %d", p.ID, len(p.Stack))
				}
			} else if len(p.Stack) != 0 {
				add("player %d has stale stack at round prep", p.ID)
			}
		}
	}
	if g.State == StateGameEnd {
		for i := range g.Players {
			p := &g.Players[i]
			if p.Eliminated {
				if len(p.Hand) != 0 || len(p.Stack) != 0 {
					add("eliminated player %d has discs at game end", p.ID)
				}
			} else if len(p.Stack) != 0 {
				add("player %d still has stack at game end", p.ID)
			}
		}
	}

	// Target bounds during bidding/reveal.
	if g.State == StateBidding && g.Bidding != nil {
		if g.Bidding.CurrentBid > g.TotalDiscsOnMats() {
			add("current bid %d > total discs %d", g.Bidding.CurrentBid, g.TotalDiscsOnMats())
		}
	}
	if g.State == StateRevealOwn || g.State == StateRevealOthers {
		if g.Target > g.TotalDiscsOnMats() {
			add("target %d > total discs %d", g.Target, g.TotalDiscsOnMats())
		}
	}

	return out
}

func TestEngine_EliminatedNeverActs(t *testing.T) {
	g := setupPenaltyAdverse(t, []Disc{Flower}, []Disc{Flower}, RulesConfig{})
	g.Players[2].Eliminated = true
	g.Players[2].Hand = nil
	g.Players[2].Stack = nil
	if got := g.ExpectedActors(); !reflect.DeepEqual(got, []PlayerID{1}) {
		t.Fatalf("expected actors = %v", got)
	}
	if g.LegalActions(2) != nil {
		t.Fatalf("eliminated player legal actions = %v", g.LegalActions(2))
	}
	applyErr(t, g, 2, PickDiscToDiscard{Index: 0}, ErrNotExpectedActor)
	if v := invariantViolations(g); len(v) > 0 {
		t.Fatalf("invariant violations: %v", v)
	}
}

func TestEngine_DiscCountChanges(t *testing.T) {
	g := setupPenaltyAdverse(t, []Disc{Flower, Skull}, []Disc{Flower}, RulesConfig{})
	before := g.Players[0].TotalDiscs()
	applyOK(t, g, 1, PickDiscToDiscard{Index: 0})
	if got := g.Players[0].TotalDiscs(); got != before-1 {
		t.Fatalf("after discard total = %d, want %d", got, before-1)
	}

	g2 := newTestGame(t, 3, RulesConfig{LastChanceDisc: true}, 0, 1)
	before = g2.Players[0].TotalDiscs()
	applyOK(t, g2, 0, PlaceInitialDisc{Disc: Flower})
	if got := g2.Players[0].TotalDiscs(); got != before {
		t.Fatalf("after placement total = %d, want %d", got, before)
	}

	g3 := setupPenaltyOwn(t, []Disc{Skull}, nil, RulesConfig{LastChanceDisc: true})
	g3.LastChance = LastChanceState{Status: LastChanceAvailable}
	applyOK(t, g3, 0, ChooseDiscToDiscard{Disc: Skull})
	before = g3.Players[0].TotalDiscs()
	applyOK(t, g3, 0, TakeLastChance{})
	if got := g3.Players[0].TotalDiscs(); got != before+1 {
		t.Fatalf("after last chance total = %d, want %d", got, before+1)
	}
}

func TestEngine_BiddingEndsWithChallenger(t *testing.T) {
	g := setupBidding(t, []int{2, 2, 1}, 1, 0, 1)
	applyOK(t, g, 1, Bid{K: 5})
	if g.State != StateRevealOwn || g.Challenger == nil || *g.Challenger != 1 {
		t.Fatalf("state=%s challenger=%v", g.State, g.Challenger)
	}
	if v := invariantViolations(g); len(v) > 0 {
		t.Fatalf("invariant violations: %v", v)
	}

	g2 := setupBidding(t, []int{2, 2, 1}, 1, 0, 1)
	applyOK(t, g2, 1, Pass{})
	applyOK(t, g2, 2, Pass{})
	if g2.State != StateRevealOwn || g2.Challenger == nil || *g2.Challenger != 0 {
		t.Fatalf("state=%s challenger=%v", g2.State, g2.Challenger)
	}
	if v := invariantViolations(g2); len(v) > 0 {
		t.Fatalf("invariant violations: %v", v)
	}
}

func TestEngine_TargetBounded(t *testing.T) {
	g := setupBidding(t, []int{2, 2, 1}, 4, 0, 1)
	applyErr(t, g, 1, Bid{K: 6}, ErrInvalidArgs)
	applyOK(t, g, 1, Bid{K: 5})
	if g.Target > g.TotalDiscsOnMats() {
		t.Fatalf("target %d > total %d", g.Target, g.TotalDiscsOnMats())
	}
	if v := invariantViolations(g); len(v) > 0 {
		t.Fatalf("invariant violations: %v", v)
	}
}

func TestEngine_RevealOwnOrder(t *testing.T) {
	g := setupRevealOwn(t, [][]Disc{{Flower, Skull, Flower}, {Flower, Flower}, {Flower}}, 3)
	g.Players[0].Hand = nil
	events := applyOK(t, g, 0, RevealNextOwnDisc{})
	if events[0].(DiscRevealed).Disc != Flower {
		t.Fatalf("first revealed = %s, want flower", events[0].(DiscRevealed).Disc)
	}
	events = applyOK(t, g, 0, RevealNextOwnDisc{})
	if events[0].(DiscRevealed).Disc != Skull {
		t.Fatalf("second revealed = %s, want skull", events[0].(DiscRevealed).Disc)
	}
	if g.State != StatePenalty {
		t.Fatalf("state = %s, want PENALTY", g.State)
	}
	if v := invariantViolations(g); len(v) > 0 {
		t.Fatalf("invariant violations: %v", v)
	}
}

func TestEngine_NoPlaceAfterChallenge(t *testing.T) {
	g := newTestGame(t, 3, RulesConfig{}, 0, 1)
	for _, id := range []PlayerID{0, 1, 2} {
		applyOK(t, g, id, PlaceInitialDisc{Disc: Flower})
	}
	applyOK(t, g, 0, StartChallenge{N: 1})
	for _, id := range []PlayerID{0, 1, 2} {
		for _, a := range g.LegalActions(id) {
			if a.Name() == ActionPlaceDisc || a.Name() == ActionPlaceInitialDisc {
				t.Fatalf("placement legal after challenge: %v", a)
			}
		}
	}
	if _, err := g.Apply(0, PlaceDisc{Disc: Flower}); err == nil {
		t.Fatal("PlaceDisc accepted after challenge")
	}
	if v := invariantViolations(g); len(v) > 0 {
		t.Fatalf("invariant violations: %v", v)
	}
}

func TestEngine_PassedCannotBid(t *testing.T) {
	g := setupBidding(t, []int{2, 2, 1}, 1, 0, 1)
	applyOK(t, g, 1, Pass{})
	if got := g.ExpectedActors(); len(got) != 1 || got[0] == 1 {
		t.Fatalf("expected actors = %v", got)
	}
	if g.LegalActions(1) != nil {
		t.Fatalf("passed player legal actions = %v", g.LegalActions(1))
	}
	applyErr(t, g, 1, Bid{K: 2}, ErrNotExpectedActor)
	if v := invariantViolations(g); len(v) > 0 {
		t.Fatalf("invariant violations: %v", v)
	}
}

func TestEngine_RoundEndRecovery(t *testing.T) {
	g := setupRevealOwn(t, [][]Disc{{Flower, Flower}, {Flower, Flower}, {Flower}}, 2)
	g.Players[0].Hand = []Disc{Skull, Flower}
	g.Players[1].Hand = []Disc{Flower, Flower}
	g.Players[2].Hand = []Disc{Flower, Flower, Flower}
	applyOK(t, g, 0, RevealNextOwnDisc{})
	applyOK(t, g, 0, RevealNextOwnDisc{})
	if g.State != StateRoundPrep {
		t.Fatalf("state = %s, want ROUND_PREP", g.State)
	}
	for i := range g.Players {
		p := &g.Players[i]
		if len(p.Stack) != 0 {
			t.Fatalf("player %d stack = %v", p.ID, p.Stack)
		}
		if len(p.Hand) != 4 {
			t.Fatalf("player %d hand = %v, want 4 discs", p.ID, p.Hand)
		}
	}
	if v := invariantViolations(g); len(v) > 0 {
		t.Fatalf("invariant violations: %v", v)
	}
}

func TestEngine_PublicEventsNoHiddenDisc(t *testing.T) {
	publicEvents := []Event{
		GameStarted{}, RoundStarted{}, InitialDiscPlaced{}, DiscPlaced{},
		ChallengeStarted{}, BidPlaced{}, Passed{}, BiddingEnded{},
		DiscRevealed{}, ChallengeSucceeded{}, ChallengeFailed{},
		PlayerEliminated{}, LastChanceOffered{}, LastChanceTaken{},
		LastChanceRefused{}, FirstPlayerDesignated{}, RoundEnded{}, GameEnded{},
	}
	discType := reflect.TypeOf(Disc(""))
	for _, ev := range publicEvents {
		typ := reflect.TypeOf(ev)
		for i := 0; i < typ.NumField(); i++ {
			if typ.Field(i).Type == discType && typ != reflect.TypeOf(DiscRevealed{}) {
				t.Fatalf("public event %T has hidden disc field %s", ev, typ.Field(i).Name)
			}
		}
	}
	// DiscDiscarded carries the disc privately; it is filtered by the view layer.
	typ := reflect.TypeOf(DiscDiscarded{})
	found := false
	for i := 0; i < typ.NumField(); i++ {
		if typ.Field(i).Name == "Disc" && typ.Field(i).Type == discType {
			found = true
		}
	}
	if !found {
		t.Fatal("DiscDiscarded should carry the discarded disc for private filtering")
	}
}

func TestEngine_ForfeitNeverBlocks(t *testing.T) {
	g := setupPenaltyAdverse(t, []Disc{Flower, Skull}, []Disc{Flower}, RulesConfig{})
	applyOK(t, g, 2, Forfeit{})
	if len(g.ExpectedActors()) == 0 || len(g.LegalActions(g.Penalty.Chooser)) == 0 {
		t.Fatal("round is blocked after non-blocking forfeit")
	}
	if v := invariantViolations(g); len(v) > 0 {
		t.Fatalf("invariant violations: %v", v)
	}
}
