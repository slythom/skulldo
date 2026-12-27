package engine

func (g *Game) applyForfeit(actor PlayerID) ([]Event, error) {
	p := &g.Players[actor]
	if p.Eliminated {
		return nil, ErrEliminated
	}

	blocking := false
	switch g.State {
	case StateBidding:
		if g.Bidding != nil && g.Bidding.CurrentBidder == actor {
			blocking = true
		}
	case StateRevealOwn, StateRevealOthers, StateLastChanceOffer:
		if g.Challenger != nil && *g.Challenger == actor {
			blocking = true
		}
	case StatePenalty:
		if g.Challenger != nil && *g.Challenger == actor {
			blocking = true
		}
		if g.Penalty != nil && g.Penalty.Chooser == actor {
			blocking = true
		}
	}

	p.Eliminated = true
	p.Hand = nil
	p.Stack = nil
	if len(g.Revealed) > 0 {
		filtered := g.Revealed[:0]
		for _, r := range g.Revealed {
			if r.Player != actor {
				filtered = append(filtered, r)
			}
		}
		g.Revealed = filtered
	}
	g.clearLastChanceHolder(p)
	if g.FirstPlayer == actor {
		if next, ok := g.nextAliveAfter(actor); ok {
			g.FirstPlayer = next
		}
	}
	if g.InitialPlaced != nil {
		delete(g.InitialPlaced, actor)
	}

	events := []Event{PlayerEliminated{Player: actor, Reason: EliminationForfeit}}
	alive := g.alivePlayers()

	if !blocking {
		switch g.State {
		case StateBidding:
			if g.Bidding != nil && g.Bidding.CurrentBid > g.TotalDiscsOnMats() {
				blocking = true
			}
		case StateRevealOwn, StateRevealOthers:
			if g.Target > g.TotalDiscsOnMats() {
				blocking = true
			}
			if !blocking && g.State == StateRevealOthers && g.Challenger != nil {
				hasHidden := false
				for i := range g.Players {
					op := &g.Players[i]
					if op.ID == *g.Challenger || op.Eliminated {
						continue
					}
					if g.hiddenCount(op) > 0 {
						hasHidden = true
						break
					}
				}
				if !hasHidden {
					blocking = true
				}
			}
		}
	}

	if len(alive) <= 1 || blocking {
		next := g.FirstPlayer
		if g.Players[next].Eliminated {
			if n, ok := g.nextAliveAfter(next); ok {
				next = n
			}
		}
		return append(events, g.finishRound(RoundResultAborted, false, nil, next)...), nil
	}

	switch g.State {
	case StateRoundPrep:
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
	case StatePlaceOrChallenge:
		if g.CurrentPlayer != nil && *g.CurrentPlayer == actor {
			if next, ok := g.nextAliveAfter(actor); ok {
				g.setCurrentPlayer(next)
			}
		}
	case StateBidding:
		if g.Bidding != nil {
			delete(g.Bidding.Passed, actor)
			if g.Bidding.Actor == actor {
				if next, ok := g.nextBiddingActor(actor, g.Bidding.CurrentBidder, g.Bidding.Passed); ok {
					g.Bidding.Actor = next
				} else {
					challenger := g.Bidding.CurrentBidder
					target := g.Bidding.CurrentBid
					events = append(events, g.endBidding(challenger, target)...)
				}
			}
		}
	case StateRevealOwn, StateRevealOthers, StatePenalty, StateLastChanceOffer, StateDesignateFirstPlayer:
		// La manche continue dans l'état courant avec l'acteur restant.
	}

	return events, nil
}
