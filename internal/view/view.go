package view

import (
	"slices"

	"github.com/slythom/skulldo/internal/engine"
	"github.com/slythom/skulldo/internal/protocol"
)

func Build(g *engine.Game, usernames []string, viewer engine.PlayerID) protocol.View {
	view := protocol.View{
		State:          string(g.State),
		RoundNumber:    g.RoundNumber,
		FirstPlayer:    int(g.FirstPlayer),
		ExpectedActors: expectedActors(g),
		Winner:         playerIDPtr(g.Winner),
		EndReason:      endReasonPtr(g.EndReason),
		Players:        buildPlayers(g, usernames),
		Table:          buildTable(g),
		Self: protocol.SelfView{
			PlayerID:     int(viewer),
			Hand:         buildSelfHand(g, viewer),
			LegalActions: buildLegalActions(g, viewer),
		},
	}
	return view
}

func expectedActors(g *engine.Game) []int {
	actors := g.ExpectedActors()
	out := make([]int, 0, len(actors))
	for _, actor := range actors {
		out = append(out, int(actor))
	}
	return out
}

func buildPlayers(g *engine.Game, usernames []string) []protocol.PlayerView {
	players := make([]protocol.PlayerView, 0, len(g.Players))
	for i := range g.Players {
		player := &g.Players[i]
		username := ""
		if int(player.ID) < len(usernames) {
			username = usernames[player.ID]
		}
		stackCount := len(player.Stack)
		handCount := len(player.Hand)
		if g.State == engine.StatePenalty && g.Challenger != nil && player.ID == *g.Challenger {
			stackCount = 0
			if g.Penalty != nil {
				handCount = len(g.Penalty.Gathered)
			}
		}
		players = append(players, protocol.PlayerView{
			ID:            int(player.ID),
			Username:      username,
			Eliminated:    player.Eliminated,
			MatFlipped:    player.MatFlipped,
			ChallengesWon: player.ChallengesWon,
			StackCount:    stackCount,
			HandCount:     handCount,
		})
	}
	return players
}

func buildTable(g *engine.Game) protocol.TableView {
	table := protocol.TableView{
		TotalDiscsOnMats: g.TotalDiscsOnMats(),
		Challenger:       playerIDPtr(g.Challenger),
		Target:           targetPtr(g.Target),
		Revealed:         make([]protocol.RevealedDisc, 0, len(g.Revealed)),
		Bidding:          nil,
		Penalty:          nil,
		LastChance: protocol.LastChanceView{
			Enabled: g.Config.LastChanceDisc,
			Status:  string(g.LastChance.Status),
			Holder:  playerIDPtr(g.LastChance.Holder),
		},
	}
	for _, revealed := range g.Revealed {
		table.Revealed = append(table.Revealed, protocol.RevealedDisc{
			Player: int(revealed.Player),
			Disc:   protocol.Disc(revealed.Disc),
		})
	}
	if g.State == engine.StateBidding && g.Bidding != nil {
		passed := make([]int, 0, len(g.Bidding.Passed))
		for i := range g.Players {
			if g.Bidding.Passed[g.Players[i].ID] {
				passed = append(passed, int(g.Players[i].ID))
			}
		}
		slices.Sort(passed)
		table.Bidding = &protocol.BiddingView{
			CurrentBid:    g.Bidding.CurrentBid,
			CurrentBidder: int(g.Bidding.CurrentBidder),
			Passed:        passed,
		}
	}
	if g.State == engine.StatePenalty && g.Penalty != nil {
		table.Penalty = &protocol.PenaltyView{
			SkullOwner:  int(g.Penalty.SkullOwner),
			Chooser:     int(g.Penalty.Chooser),
			SpreadCount: len(g.Penalty.Gathered),
		}
	}
	return table
}

func buildSelfHand(g *engine.Game, viewer engine.PlayerID) []protocol.Disc {
	hand := []protocol.Disc{}
	if viewer < 0 || int(viewer) >= len(g.Players) {
		return hand
	}
	player := &g.Players[viewer]
	if player.Eliminated {
		return hand
	}
	if g.State == engine.StatePenalty && g.Challenger != nil && *g.Challenger == viewer && g.Penalty != nil {
		if g.Penalty.SkullOwner == viewer {
			for _, disc := range combinedDiscs(player) {
				hand = append(hand, protocol.Disc(disc))
			}
			return hand
		}
		for _, disc := range player.Hand {
			hand = append(hand, protocol.Disc(disc))
		}
		return hand
	}
	for _, disc := range player.Hand {
		hand = append(hand, protocol.Disc(disc))
	}
	return hand
}

func combinedDiscs(player *engine.Player) []engine.Disc {
	return append(append([]engine.Disc(nil), player.Hand...), player.Stack...)
}

func buildLegalActions(g *engine.Game, viewer engine.PlayerID) []protocol.LegalAction {
	actions := g.LegalActions(viewer)
	if len(actions) == 0 {
		return []protocol.LegalAction{}
	}
	order := make([]string, 0, 4)
	byName := make(map[string]*protocol.LegalAction, 4)
	for _, action := range actions {
		name := string(action.Name())
		entry, ok := byName[name]
		if !ok {
			entry = &protocol.LegalAction{Action: name, Args: map[string]protocol.ArgConstraint{}}
			byName[name] = entry
			order = append(order, name)
		}
		switch typed := action.(type) {
		case engine.PlaceInitialDisc:
			appendDiscEnum(entry, "disc", typed.Disc)
		case engine.PlaceDisc:
			appendDiscEnum(entry, "disc", typed.Disc)
		case engine.StartChallenge:
			addIntRange(entry, "n", typed.N)
		case engine.Bid:
			addIntRange(entry, "k", typed.K)
		case engine.RevealOpponentDisc:
			appendIntEnum(entry, "target", int(typed.Target))
		case engine.PickDiscToDiscard:
			addIntRange(entry, "index", typed.Index)
		case engine.ChooseDiscToDiscard:
			appendDiscEnum(entry, "disc", typed.Disc)
		case engine.DesignateFirstPlayer:
			appendIntEnum(entry, "player", int(typed.Player))
		case engine.Pass, engine.RevealNextOwnDisc, engine.TakeLastChance, engine.RefuseLastChance:
		}
	}
	out := make([]protocol.LegalAction, 0, len(order))
	for _, name := range order {
		out = append(out, *byName[name])
	}
	return out
}

func appendDiscEnum(action *protocol.LegalAction, arg string, disc engine.Disc) {
	constraint := action.Args[arg]
	value := string(disc)
	for _, existing := range constraint.Enum {
		if existing == value {
			return
		}
	}
	constraint.Enum = append(constraint.Enum, value)
	action.Args[arg] = constraint
}

func appendIntEnum(action *protocol.LegalAction, arg string, value int) {
	constraint := action.Args[arg]
	for _, existing := range constraint.Enum {
		if existingInt, ok := existing.(int); ok && existingInt == value {
			return
		}
	}
	constraint.Enum = append(constraint.Enum, value)
	action.Args[arg] = constraint
}

func addIntRange(action *protocol.LegalAction, arg string, value int) {
	constraint := action.Args[arg]
	if constraint.Min == nil || value < *constraint.Min {
		v := value
		constraint.Min = &v
	}
	if constraint.Max == nil || value > *constraint.Max {
		v := value
		constraint.Max = &v
	}
	action.Args[arg] = constraint
}

func playerIDPtr(id *engine.PlayerID) *int {
	if id == nil {
		return nil
	}
	value := int(*id)
	return &value
}

func targetPtr(target int) *int {
	if target <= 0 {
		return nil
	}
	value := target
	return &value
}

func endReasonPtr(reason engine.EndReason) *string {
	if reason == "" {
		return nil
	}
	value := string(reason)
	return &value
}
