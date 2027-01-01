package view

import (
	"github.com/slythom/skulldo/internal/engine"
	"github.com/slythom/skulldo/internal/protocol"
)

func FilterEvents(events []engine.Event, viewer engine.PlayerID) []protocol.Event {
	out := make([]protocol.Event, 0, len(events))
	for _, event := range events {
		if filtered, ok := FilterEvent(event, viewer); ok {
			out = append(out, filtered)
		}
	}
	return out
}

func FilterEvent(event engine.Event, viewer engine.PlayerID) (protocol.Event, bool) {
	switch typed := event.(type) {
	case engine.GameStarted:
		return protocol.GameStarted{FirstPlayer: int(typed.FirstPlayer)}, true
	case engine.RoundStarted:
		return protocol.RoundStarted{RoundNumber: typed.RoundNumber, FirstPlayer: int(typed.FirstPlayer)}, true
	case engine.InitialDiscPlaced:
		return protocol.InitialDiscPlaced{Player: int(typed.Player)}, true
	case engine.DiscPlaced:
		return protocol.DiscPlaced{Player: int(typed.Player)}, true
	case engine.ChallengeStarted:
		return protocol.ChallengeStarted{Player: int(typed.Player), Amount: typed.Amount}, true
	case engine.BidPlaced:
		return protocol.BidPlaced{Player: int(typed.Player), Amount: typed.Amount}, true
	case engine.Passed:
		return protocol.Passed{Player: int(typed.Player)}, true
	case engine.BiddingEnded:
		return protocol.BiddingEnded{Challenger: int(typed.Challenger), Target: typed.Target}, true
	case engine.DiscRevealed:
		return protocol.DiscRevealed{Challenger: int(typed.Challenger), Owner: int(typed.Owner), Disc: protocol.Disc(typed.Disc)}, true
	case engine.ChallengeSucceeded:
		return protocol.ChallengeSucceeded{Challenger: int(typed.Challenger), Target: typed.Target}, true
	case engine.ChallengeFailed:
		return protocol.ChallengeFailed{Challenger: int(typed.Challenger), SkullOwner: int(typed.SkullOwner)}, true
	case engine.DiscDiscarded:
		public := protocol.DiscDiscarded{Player: int(typed.Player)}
		if typed.Player == viewer && typed.Disc != "" {
			disc := protocol.Disc(typed.Disc)
			public.Disc = &disc
		}
		return public, true
	case engine.PlayerEliminated:
		return protocol.PlayerEliminated{Player: int(typed.Player), Reason: string(typed.Reason)}, true
	case engine.LastChanceOffered:
		return protocol.LastChanceOffered{Player: int(typed.Player)}, true
	case engine.LastChanceTaken:
		return protocol.LastChanceTaken{Player: int(typed.Player)}, true
	case engine.LastChanceRefused:
		return protocol.LastChanceRefused{Player: int(typed.Player)}, true
	case engine.FirstPlayerDesignated:
		return protocol.FirstPlayerDesignated{By: int(typed.By), Player: int(typed.Player)}, true
	case engine.RoundEnded:
		return protocol.RoundEnded{
			RoundNumber:     typed.RoundNumber,
			Result:          string(typed.Result),
			NextFirstPlayer: playerIDPtr(typed.NextFirstPlayer),
		}, true
	case engine.GameEnded:
		return protocol.GameEnded{
			Winner: playerIDPtr(typed.Winner),
			Reason: string(typed.Reason),
		}, true
	default:
		return nil, false
	}
}
