package engine

func (g *Game) Apply(actor PlayerID, action Action) ([]Event, error) {
	if action == nil {
		return nil, ErrUnknownAction
	}
	if _, err := g.player(actor); err != nil {
		return nil, err
	}
	if g.State == StateGameEnd {
		return nil, ErrGameOver
	}

	switch action.Name() {
	case ActionPlaceInitialDisc, ActionPlaceDisc, ActionStartChallenge,
		ActionBid, ActionPass, ActionRevealNextOwnDisc, ActionRevealOpponentDisc,
		ActionPickDiscToDiscard, ActionChooseDiscToDiscard, ActionTakeLastChance,
		ActionRefuseLastChance, ActionDesignateFirstPlayer, ActionForfeit:
	default:
		return nil, ErrUnknownAction
	}

	if action.Name() == ActionForfeit {
		if g.Players[actor].Eliminated {
			return nil, ErrEliminated
		}
		return g.applyForfeit(actor)
	}

	if !g.isExpectedActor(actor) {
		return nil, ErrNotExpectedActor
	}

	switch g.State {
	case StateRoundPrep:
		return g.applyRoundPrep(actor, action)
	case StatePlaceOrChallenge:
		return g.applyPlaceOrChallenge(actor, action)
	case StateBidding:
		return g.applyBidding(actor, action)
	case StateRevealOwn:
		return g.applyRevealOwn(actor, action)
	case StateRevealOthers:
		return g.applyRevealOthers(actor, action)
	case StatePenalty:
		return g.applyPenalty(actor, action)
	case StateLastChanceOffer:
		return g.applyLastChanceOffer(actor, action)
	case StateDesignateFirstPlayer:
		return g.applyDesignateFirstPlayer(actor, action)
	default:
		return nil, ErrIllegalAction
	}
}

func (g *Game) isExpectedActor(actor PlayerID) bool {
	for _, id := range g.ExpectedActors() {
		if id == actor {
			return true
		}
	}
	return false
}

func (g *Game) ExpectedActors() []PlayerID {
	switch g.State {
	case StateRoundPrep:
		ids := make([]PlayerID, 0, len(g.Players))
		for i := range g.Players {
			p := &g.Players[i]
			if !p.Eliminated && !g.InitialPlaced[p.ID] {
				ids = append(ids, p.ID)
			}
		}
		return ids
	case StatePlaceOrChallenge:
		if g.CurrentPlayer != nil && !g.Players[*g.CurrentPlayer].Eliminated {
			return []PlayerID{*g.CurrentPlayer}
		}
	case StateBidding:
		if g.Bidding != nil {
			return []PlayerID{g.Bidding.Actor}
		}
	case StateRevealOwn, StateRevealOthers, StateLastChanceOffer, StateDesignateFirstPlayer:
		if g.Challenger != nil {
			return []PlayerID{*g.Challenger}
		}
	case StatePenalty:
		if g.Penalty != nil {
			return []PlayerID{g.Penalty.Chooser}
		}
	}
	return nil
}

func (g *Game) LegalActions(player PlayerID) []Action {
	p, err := g.player(player)
	if err != nil || g.State == StateGameEnd || !g.isExpectedActor(player) {
		return nil
	}

	switch g.State {
	case StateRoundPrep:
		if p.Eliminated || g.InitialPlaced[player] {
			return nil
		}
		kinds := uniqueDiscKinds(p.Hand)
		out := make([]Action, 0, len(kinds))
		for _, d := range kinds {
			out = append(out, PlaceInitialDisc{Disc: d})
		}
		return out
	case StatePlaceOrChallenge:
		if g.CurrentPlayer == nil || *g.CurrentPlayer != player {
			return nil
		}
		out := make([]Action, 0, 4)
		for _, d := range uniqueDiscKinds(p.Hand) {
			out = append(out, PlaceDisc{Disc: d})
		}
		total := g.TotalDiscsOnMats()
		for n := 1; n <= total; n++ {
			out = append(out, StartChallenge{N: n})
		}
		return out
	case StateBidding:
		if g.Bidding == nil || g.Bidding.Actor != player {
			return nil
		}
		out := make([]Action, 0, 4)
		total := g.TotalDiscsOnMats()
		for k := g.Bidding.CurrentBid + 1; k <= total; k++ {
			out = append(out, Bid{K: k})
		}
		out = append(out, Pass{})
		return out
	case StateRevealOwn:
		if g.Challenger != nil && *g.Challenger == player {
			return []Action{RevealNextOwnDisc{}}
		}
	case StateRevealOthers:
		if g.Challenger == nil || *g.Challenger != player {
			return nil
		}
		out := make([]Action, 0, len(g.Players))
		for i := range g.Players {
			op := &g.Players[i]
			if op.ID == player || op.Eliminated {
				continue
			}
			if g.hiddenCount(op) > 0 {
				out = append(out, RevealOpponentDisc{Target: op.ID})
			}
		}
		return out
	case StatePenalty:
		if g.Penalty == nil || g.Penalty.Chooser != player {
			return nil
		}
		if g.SkullOwner != nil && g.Challenger != nil && *g.SkullOwner == *g.Challenger {
			kinds := uniqueDiscKinds(g.combinedDiscs(p))
			out := make([]Action, 0, len(kinds))
			for _, d := range kinds {
				out = append(out, ChooseDiscToDiscard{Disc: d})
			}
			return out
		}
		out := make([]Action, 0, len(g.Penalty.Gathered))
		for i := range g.Penalty.Gathered {
			out = append(out, PickDiscToDiscard{Index: i})
		}
		return out
	case StateLastChanceOffer:
		if g.Challenger != nil && *g.Challenger == player {
			return []Action{TakeLastChance{}, RefuseLastChance{}}
		}
	case StateDesignateFirstPlayer:
		if g.Challenger != nil && *g.Challenger == player {
			out := make([]Action, 0, len(g.Players))
			for i := range g.Players {
				if !g.Players[i].Eliminated {
					out = append(out, DesignateFirstPlayer{Player: g.Players[i].ID})
				}
			}
			return out
		}
	}
	return nil
}

func (g *Game) applyRoundPrep(actor PlayerID, action Action) ([]Event, error) {
	a, ok := action.(PlaceInitialDisc)
	if !ok {
		return nil, ErrIllegalAction
	}
	p, err := g.player(actor)
	if err != nil {
		return nil, err
	}
	if !containsDisc(p.Hand, a.Disc) {
		return nil, ErrInvalidArgs
	}
	removeOneDisc(p, a.Disc)
	p.Stack = append(p.Stack, a.Disc)
	g.InitialPlaced[actor] = true

	events := []Event{InitialDiscPlaced{Player: actor}}
	if len(g.ExpectedActors()) == 0 {
		g.State = StatePlaceOrChallenge
		fp := g.FirstPlayer
		if g.Players[fp].Eliminated {
			if next, ok := g.nextAliveAfter(fp); ok {
				fp = next
			}
		}
		g.FirstPlayer = fp
		g.setCurrentPlayer(fp)
	}
	return events, nil
}

func (g *Game) applyPlaceOrChallenge(actor PlayerID, action Action) ([]Event, error) {
	switch a := action.(type) {
	case PlaceDisc:
		p, err := g.player(actor)
		if err != nil {
			return nil, err
		}
		if len(p.Hand) == 0 {
			return nil, ErrIllegalAction
		}
		if !containsDisc(p.Hand, a.Disc) {
			return nil, ErrInvalidArgs
		}
		removeOneDisc(p, a.Disc)
		p.Stack = append(p.Stack, a.Disc)
		events := []Event{DiscPlaced{Player: actor}}
		if next, ok := g.nextAliveAfter(actor); ok {
			g.setCurrentPlayer(next)
		}
		return events, nil
	case StartChallenge:
		total := g.TotalDiscsOnMats()
		if a.N < 1 || a.N > total {
			return nil, ErrInvalidArgs
		}
		next, ok := g.nextAliveAfter(actor)
		if !ok {
			return nil, ErrIllegalAction
		}
		g.Bidding = &BiddingState{
			CurrentBid:    a.N,
			CurrentBidder: actor,
			Actor:         next,
			Passed:        make(map[PlayerID]bool),
		}
		g.State = StateBidding
		g.CurrentPlayer = nil
		g.Challenger = nil
		g.Target = 0
		g.Revealed = nil
		g.Penalty = nil
		g.SkullOwner = nil
		return []Event{ChallengeStarted{Player: actor, Amount: a.N}}, nil
	default:
		return nil, ErrIllegalAction
	}
}

func (g *Game) applyBidding(actor PlayerID, action Action) ([]Event, error) {
	if g.Bidding == nil {
		return nil, ErrIllegalAction
	}
	switch a := action.(type) {
	case Bid:
		total := g.TotalDiscsOnMats()
		if a.K <= g.Bidding.CurrentBid || a.K > total {
			return nil, ErrInvalidArgs
		}
		events := []Event{BidPlaced{Player: actor, Amount: a.K}}
		g.Bidding.CurrentBid = a.K
		g.Bidding.CurrentBidder = actor
		if a.K == total {
			return append(events, g.endBidding(actor, a.K)...), nil
		}
		if next, ok := g.nextBiddingActor(actor, actor, g.Bidding.Passed); ok {
			g.Bidding.Actor = next
			return events, nil
		}
		return append(events, g.endBidding(actor, a.K)...), nil
	case Pass:
		if actor == g.Bidding.CurrentBidder {
			return nil, ErrIllegalAction
		}
		g.Bidding.Passed[actor] = true
		events := []Event{Passed{Player: actor}}
		if next, ok := g.nextBiddingActor(actor, g.Bidding.CurrentBidder, g.Bidding.Passed); ok {
			g.Bidding.Actor = next
			return events, nil
		}
		challenger := g.Bidding.CurrentBidder
		target := g.Bidding.CurrentBid
		return append(events, g.endBidding(challenger, target)...), nil
	default:
		return nil, ErrIllegalAction
	}
}

func (g *Game) nextBiddingActor(after, currentBidder PlayerID, passed map[PlayerID]bool) (PlayerID, bool) {
	n := len(g.Players)
	for i := 1; i <= n; i++ {
		id := PlayerID((int(after) + i) % n)
		if id == currentBidder {
			continue
		}
		p := &g.Players[id]
		if p.Eliminated || passed[id] {
			continue
		}
		return id, true
	}
	return 0, false
}

func (g *Game) endBidding(challenger PlayerID, target int) []Event {
	g.Bidding = nil
	g.setChallenger(challenger)
	g.Target = target
	g.Revealed = nil
	g.Penalty = nil
	g.SkullOwner = nil
	g.CurrentPlayer = nil
	g.State = StateRevealOwn
	return []Event{BiddingEnded{Challenger: challenger, Target: target}}
}

func (g *Game) applyRevealOwn(actor PlayerID, action Action) ([]Event, error) {
	if _, ok := action.(RevealNextOwnDisc); !ok {
		return nil, ErrIllegalAction
	}
	p, err := g.player(actor)
	if err != nil {
		return nil, err
	}
	idx := len(p.Stack) - 1 - g.revealedCountFor(actor)
	if idx < 0 {
		return nil, ErrIllegalAction
	}
	disc := p.Stack[idx]
	g.Revealed = append(g.Revealed, RevealedDisc{Player: actor, Disc: disc})
	events := []Event{DiscRevealed{Challenger: actor, Owner: actor, Disc: disc}}
	if disc.IsSkull() {
		return append(events, g.enterPenalty(actor)...), nil
	}
	if len(g.Revealed) >= g.Target {
		return append(events, g.handleChallengeSuccess(actor)...), nil
	}
	if g.hiddenCount(p) == 0 {
		g.State = StateRevealOthers
	}
	return events, nil
}

func (g *Game) applyRevealOthers(actor PlayerID, action Action) ([]Event, error) {
	a, ok := action.(RevealOpponentDisc)
	if !ok {
		return nil, ErrIllegalAction
	}
	if a.Target == actor {
		return nil, ErrInvalidArgs
	}
	tp, err := g.player(a.Target)
	if err != nil || tp.Eliminated {
		return nil, ErrInvalidArgs
	}
	idx := len(tp.Stack) - 1 - g.revealedCountFor(a.Target)
	if idx < 0 {
		return nil, ErrInvalidArgs
	}
	disc := tp.Stack[idx]
	g.Revealed = append(g.Revealed, RevealedDisc{Player: a.Target, Disc: disc})
	events := []Event{DiscRevealed{Challenger: actor, Owner: a.Target, Disc: disc}}
	if disc.IsSkull() {
		return append(events, g.enterPenalty(a.Target)...), nil
	}
	if len(g.Revealed) >= g.Target {
		return append(events, g.handleChallengeSuccess(actor)...), nil
	}
	return events, nil
}

func (g *Game) handleChallengeSuccess(challenger PlayerID) []Event {
	p := &g.Players[challenger]
	p.ChallengesWon++
	p.MatFlipped = true
	events := []Event{ChallengeSucceeded{Challenger: challenger, Target: g.Target}}
	c := challenger
	return append(events, g.finishRound(RoundResultChallengeSucceeded, true, &c, challenger)...)
}

func (g *Game) enterPenalty(skullOwner PlayerID) []Event {
	challenger := *g.Challenger
	g.setSkullOwner(skullOwner)
	events := []Event{ChallengeFailed{Challenger: challenger, SkullOwner: skullOwner}}

	if skullOwner != challenger {
		owner := &g.Players[skullOwner]
		if owner.TotalDiscs() == 1 && len(owner.Stack) == 1 && len(owner.Hand) == 0 {
			owner.Eliminated = true
			owner.Hand = nil
			owner.Stack = nil
			g.clearLastChanceHolder(owner)
			if g.FirstPlayer == skullOwner {
				if next, ok := g.nextAliveAfter(skullOwner); ok {
					g.FirstPlayer = next
				}
			}
			events = append(events, PlayerEliminated{Player: skullOwner, Reason: EliminationLoneSkull})
		}
	}

	challengerP := &g.Players[challenger]
	gathered := g.combinedDiscs(challengerP)
	if skullOwner != challenger {
		g.rng.Shuffle(len(gathered), func(i, j int) {
			gathered[i], gathered[j] = gathered[j], gathered[i]
		})
	}
	g.Penalty = &PenaltyState{SkullOwner: skullOwner, Chooser: skullOwner, Gathered: gathered}
	g.State = StatePenalty
	g.Bidding = nil
	g.CurrentPlayer = nil
	return events
}

func (g *Game) applyPenalty(actor PlayerID, action Action) ([]Event, error) {
	if g.Penalty == nil || g.Challenger == nil || g.SkullOwner == nil {
		return nil, ErrIllegalAction
	}
	challenger := *g.Challenger
	skullOwner := *g.SkullOwner
	p := &g.Players[challenger]

	if skullOwner == challenger {
		a, ok := action.(ChooseDiscToDiscard)
		if !ok {
			return nil, ErrIllegalAction
		}
		if !containsDisc(g.combinedDiscs(p), a.Disc) {
			return nil, ErrInvalidArgs
		}
		removeOneDisc(p, a.Disc)
		p.Hand = append(p.Hand, p.Stack...)
		p.Stack = nil
		g.consumeDiscardedLastChance(p, a.Disc)
		g.Penalty = nil
		events := []Event{DiscDiscarded{Player: challenger, Disc: a.Disc}}
		return append(events, g.resolvePenalty()...), nil
	}

	a, ok := action.(PickDiscToDiscard)
	if !ok {
		return nil, ErrIllegalAction
	}
	if a.Index < 0 || a.Index >= len(g.Penalty.Gathered) {
		return nil, ErrInvalidArgs
	}
	chosen := g.Penalty.Gathered[a.Index]
	if !removeOneDisc(p, chosen) {
		return nil, ErrIllegalAction
	}
	p.Hand = append(p.Hand, p.Stack...)
	p.Stack = nil
	g.consumeDiscardedLastChance(p, chosen)
	g.Penalty = nil
	events := []Event{DiscDiscarded{Player: challenger, Disc: chosen}}
	return append(events, g.resolvePenalty()...), nil
}

func (g *Game) resolvePenalty() []Event {
	challenger := *g.Challenger
	skullOwner := *g.SkullOwner
	p := &g.Players[challenger]

	if p.TotalDiscs() >= 1 {
		c := challenger
		return g.finishRound(RoundResultChallengeFailed, false, &c, challenger)
	}

	if g.Config.LastChanceDisc && g.LastChance.Status == LastChanceAvailable {
		g.State = StateLastChanceOffer
		g.Penalty = nil
		return []Event{LastChanceOffered{Player: challenger}}
	}

	p.Eliminated = true
	p.Hand = nil
	p.Stack = nil
	events := []Event{PlayerEliminated{Player: challenger, Reason: EliminationNoDiscs}}
	if skullOwner == challenger {
		g.State = StateDesignateFirstPlayer
		g.Penalty = nil
		return events
	}

	next := skullOwner
	if g.Players[skullOwner].Eliminated {
		if n, ok := g.nextAliveAfter(challenger); ok {
			next = n
		}
	}
	c := challenger
	return append(events, g.finishRound(RoundResultChallengeFailed, false, &c, next)...)
}

func (g *Game) applyLastChanceOffer(actor PlayerID, action Action) ([]Event, error) {
	if g.Challenger == nil || g.SkullOwner == nil {
		return nil, ErrIllegalAction
	}
	challenger := *g.Challenger
	p := &g.Players[challenger]

	switch action.(type) {
	case TakeLastChance:
		if g.LastChance.Status != LastChanceAvailable {
			return nil, ErrIllegalAction
		}
		g.LastChance.Status = LastChanceInUse
		holder := challenger
		g.LastChance.Holder = &holder
		p.HasLastChance = true
		p.Hand = append(p.Hand, LastChance)
		events := []Event{LastChanceTaken{Player: challenger}}
		c := challenger
		return append(events, g.finishRound(RoundResultChallengeFailed, false, &c, challenger)...), nil
	case RefuseLastChance:
		events := []Event{LastChanceRefused{Player: challenger}}
		p.Eliminated = true
		p.Hand = nil
		p.Stack = nil
		events = append(events, PlayerEliminated{Player: challenger, Reason: EliminationNoDiscs})
		if *g.SkullOwner == challenger {
			g.State = StateDesignateFirstPlayer
			return events, nil
		}
		next := *g.SkullOwner
		if g.Players[next].Eliminated {
			if n, ok := g.nextAliveAfter(challenger); ok {
				next = n
			}
		}
		c := challenger
		return append(events, g.finishRound(RoundResultChallengeFailed, false, &c, next)...), nil
	default:
		return nil, ErrIllegalAction
	}
}

func (g *Game) applyDesignateFirstPlayer(actor PlayerID, action Action) ([]Event, error) {
	a, ok := action.(DesignateFirstPlayer)
	if !ok {
		return nil, ErrIllegalAction
	}
	if a.Player < 0 || int(a.Player) >= len(g.Players) || g.Players[a.Player].Eliminated {
		return nil, ErrInvalidArgs
	}
	by := actor
	events := []Event{FirstPlayerDesignated{By: by, Player: a.Player}}
	return append(events, g.finishRound(RoundResultChallengeFailed, false, &by, a.Player)...), nil
}

func (g *Game) finishRound(result RoundResult, success bool, challenger *PlayerID, nextFirst PlayerID) []Event {
	for i := range g.Players {
		p := &g.Players[i]
		if p.Eliminated {
			p.Hand = nil
			p.Stack = nil
			continue
		}
		p.Hand = append(p.Hand, p.Stack...)
		p.Stack = nil
	}

	roundNumber := g.RoundNumber
	g.Bidding = nil
	g.CurrentPlayer = nil
	g.Challenger = nil
	g.Target = 0
	g.Revealed = nil
	g.Penalty = nil
	g.SkullOwner = nil
	g.InitialPlaced = nil

	var winner *PlayerID
	var reason EndReason
	if success && challenger != nil && g.Players[*challenger].ChallengesWon == 2 {
		w := *challenger
		winner = &w
		reason = EndReasonChallengesWon
	} else {
		alive := g.alivePlayers()
		switch len(alive) {
		case 1:
			w := alive[0]
			winner = &w
			reason = EndReasonLastSurvivor
		case 0:
			winner = nil
			reason = EndReasonDraw
		}
	}

	if winner != nil || reason == EndReasonDraw {
		g.State = StateGameEnd
		g.Winner = winner
		g.EndReason = reason
		events := []Event{RoundEnded{RoundNumber: roundNumber, Result: result}}
		events = append(events, GameEnded{Winner: winner, Reason: reason})
		return events
	}

	g.FirstPlayer = nextFirst
	g.RoundNumber = roundNumber + 1
	g.State = StateRoundPrep
	g.InitialPlaced = make(map[PlayerID]bool)
	nf := nextFirst
	return []Event{
		RoundEnded{RoundNumber: roundNumber, Result: result, NextFirstPlayer: &nf},
		RoundStarted{RoundNumber: g.RoundNumber, FirstPlayer: nextFirst},
	}
}

func containsDisc(discs []Disc, d Disc) bool {
	for _, x := range discs {
		if x == d {
			return true
		}
	}
	return false
}

func (g *Game) consumeDiscardedLastChance(p *Player, d Disc) {
	if d == LastChance && p.HasLastChance {
		p.HasLastChance = false
		g.LastChance.Status = LastChanceConsumed
		g.LastChance.Holder = nil
	}
}

func (g *Game) clearLastChanceHolder(p *Player) {
	if p.HasLastChance {
		p.HasLastChance = false
		g.LastChance.Status = LastChanceConsumed
		g.LastChance.Holder = nil
	}
}
