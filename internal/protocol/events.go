package protocol

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
)

type EventKind string

const (
	EventGameStarted           EventKind = "GameStarted"
	EventRoundStarted          EventKind = "RoundStarted"
	EventInitialDiscPlaced     EventKind = "InitialDiscPlaced"
	EventDiscPlaced            EventKind = "DiscPlaced"
	EventChallengeStarted      EventKind = "ChallengeStarted"
	EventBidPlaced             EventKind = "BidPlaced"
	EventPassed                EventKind = "Passed"
	EventBiddingEnded          EventKind = "BiddingEnded"
	EventDiscRevealed          EventKind = "DiscRevealed"
	EventChallengeSucceeded    EventKind = "ChallengeSucceeded"
	EventChallengeFailed       EventKind = "ChallengeFailed"
	EventDiscDiscarded         EventKind = "DiscDiscarded"
	EventPlayerEliminated      EventKind = "PlayerEliminated"
	EventLastChanceOffered     EventKind = "LastChanceOffered"
	EventLastChanceTaken       EventKind = "LastChanceTaken"
	EventLastChanceRefused     EventKind = "LastChanceRefused"
	EventFirstPlayerDesignated EventKind = "FirstPlayerDesignated"
	EventRoundEnded            EventKind = "RoundEnded"
	EventGameEnded             EventKind = "GameEnded"
)

type Event interface {
	Kind() EventKind
}

type GameStarted struct {
	FirstPlayer int `json:"first_player"`
}

func (e GameStarted) Kind() EventKind { return EventGameStarted }
func (e GameStarted) MarshalJSON() ([]byte, error) {
	type alias GameStarted
	return marshalEvent(string(EventGameStarted), alias(e))
}

type RoundStarted struct {
	RoundNumber int `json:"round_number"`
	FirstPlayer int `json:"first_player"`
}

func (e RoundStarted) Kind() EventKind { return EventRoundStarted }
func (e RoundStarted) MarshalJSON() ([]byte, error) {
	type alias RoundStarted
	return marshalEvent(string(EventRoundStarted), alias(e))
}

type InitialDiscPlaced struct {
	Player int `json:"player"`
}

func (e InitialDiscPlaced) Kind() EventKind { return EventInitialDiscPlaced }
func (e InitialDiscPlaced) MarshalJSON() ([]byte, error) {
	type alias InitialDiscPlaced
	return marshalEvent(string(EventInitialDiscPlaced), alias(e))
}

type DiscPlaced struct {
	Player int `json:"player"`
}

func (e DiscPlaced) Kind() EventKind { return EventDiscPlaced }
func (e DiscPlaced) MarshalJSON() ([]byte, error) {
	type alias DiscPlaced
	return marshalEvent(string(EventDiscPlaced), alias(e))
}

type ChallengeStarted struct {
	Player int `json:"player"`
	Amount int `json:"amount"`
}

func (e ChallengeStarted) Kind() EventKind { return EventChallengeStarted }
func (e ChallengeStarted) MarshalJSON() ([]byte, error) {
	type alias ChallengeStarted
	return marshalEvent(string(EventChallengeStarted), alias(e))
}

type BidPlaced struct {
	Player int `json:"player"`
	Amount int `json:"amount"`
}

func (e BidPlaced) Kind() EventKind { return EventBidPlaced }
func (e BidPlaced) MarshalJSON() ([]byte, error) {
	type alias BidPlaced
	return marshalEvent(string(EventBidPlaced), alias(e))
}

type Passed struct {
	Player int `json:"player"`
}

func (e Passed) Kind() EventKind { return EventPassed }
func (e Passed) MarshalJSON() ([]byte, error) {
	type alias Passed
	return marshalEvent(string(EventPassed), alias(e))
}

type BiddingEnded struct {
	Challenger int `json:"challenger"`
	Target     int `json:"target"`
}

func (e BiddingEnded) Kind() EventKind { return EventBiddingEnded }
func (e BiddingEnded) MarshalJSON() ([]byte, error) {
	type alias BiddingEnded
	return marshalEvent(string(EventBiddingEnded), alias(e))
}

type DiscRevealed struct {
	Challenger int  `json:"challenger"`
	Owner      int  `json:"owner"`
	Disc       Disc `json:"disc"`
}

func (e DiscRevealed) Kind() EventKind { return EventDiscRevealed }
func (e DiscRevealed) MarshalJSON() ([]byte, error) {
	type alias DiscRevealed
	return marshalEvent(string(EventDiscRevealed), alias(e))
}

type ChallengeSucceeded struct {
	Challenger int `json:"challenger"`
	Target     int `json:"target"`
}

func (e ChallengeSucceeded) Kind() EventKind { return EventChallengeSucceeded }
func (e ChallengeSucceeded) MarshalJSON() ([]byte, error) {
	type alias ChallengeSucceeded
	return marshalEvent(string(EventChallengeSucceeded), alias(e))
}

type ChallengeFailed struct {
	Challenger int `json:"challenger"`
	SkullOwner int `json:"skull_owner"`
}

func (e ChallengeFailed) Kind() EventKind { return EventChallengeFailed }
func (e ChallengeFailed) MarshalJSON() ([]byte, error) {
	type alias ChallengeFailed
	return marshalEvent(string(EventChallengeFailed), alias(e))
}

type DiscDiscarded struct {
	Player int   `json:"player"`
	Disc   *Disc `json:"disc,omitempty"`
}

func (e DiscDiscarded) Kind() EventKind { return EventDiscDiscarded }
func (e DiscDiscarded) MarshalJSON() ([]byte, error) {
	type alias DiscDiscarded
	return marshalEvent(string(EventDiscDiscarded), alias(e))
}

type PlayerEliminated struct {
	Player int    `json:"player"`
	Reason string `json:"reason"`
}

func (e PlayerEliminated) Kind() EventKind { return EventPlayerEliminated }
func (e PlayerEliminated) MarshalJSON() ([]byte, error) {
	type alias PlayerEliminated
	return marshalEvent(string(EventPlayerEliminated), alias(e))
}

type LastChanceOffered struct {
	Player int `json:"player"`
}

func (e LastChanceOffered) Kind() EventKind { return EventLastChanceOffered }
func (e LastChanceOffered) MarshalJSON() ([]byte, error) {
	type alias LastChanceOffered
	return marshalEvent(string(EventLastChanceOffered), alias(e))
}

type LastChanceTaken struct {
	Player int `json:"player"`
}

func (e LastChanceTaken) Kind() EventKind { return EventLastChanceTaken }
func (e LastChanceTaken) MarshalJSON() ([]byte, error) {
	type alias LastChanceTaken
	return marshalEvent(string(EventLastChanceTaken), alias(e))
}

type LastChanceRefused struct {
	Player int `json:"player"`
}

func (e LastChanceRefused) Kind() EventKind { return EventLastChanceRefused }
func (e LastChanceRefused) MarshalJSON() ([]byte, error) {
	type alias LastChanceRefused
	return marshalEvent(string(EventLastChanceRefused), alias(e))
}

type FirstPlayerDesignated struct {
	By     int `json:"by"`
	Player int `json:"player"`
}

func (e FirstPlayerDesignated) Kind() EventKind { return EventFirstPlayerDesignated }
func (e FirstPlayerDesignated) MarshalJSON() ([]byte, error) {
	type alias FirstPlayerDesignated
	return marshalEvent(string(EventFirstPlayerDesignated), alias(e))
}

type RoundEnded struct {
	RoundNumber     int    `json:"round_number"`
	Result          string `json:"result"`
	NextFirstPlayer *int   `json:"next_first_player"`
}

func (e RoundEnded) Kind() EventKind { return EventRoundEnded }
func (e RoundEnded) MarshalJSON() ([]byte, error) {
	type alias RoundEnded
	return marshalEvent(string(EventRoundEnded), alias(e))
}

type GameEnded struct {
	Winner *int   `json:"winner"`
	Reason string `json:"reason"`
}

func (e GameEnded) Kind() EventKind { return EventGameEnded }
func (e GameEnded) MarshalJSON() ([]byte, error) {
	type alias GameEnded
	return marshalEvent(string(EventGameEnded), alias(e))
}

type UnknownEvent struct {
	KindName EventKind
	Raw      jsontext.Value
}

func (e UnknownEvent) Kind() EventKind { return e.KindName }
func (e UnknownEvent) MarshalJSON() ([]byte, error) {
	if len(e.Raw) == 0 {
		return nil, protocolError(CodeProtocolError, "unknown event has no payload")
	}
	return append([]byte(nil), e.Raw...), nil
}

type EventMessage struct {
	Seq   int
	Event Event
}

func (m EventMessage) Type() string { return TypeEvent }

func (m EventMessage) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type  string `json:"type"`
		Seq   int    `json:"seq"`
		Event Event  `json:"event"`
	}
	return json.Marshal(wire{Type: TypeEvent, Seq: m.Seq, Event: m.Event})
}

func decodeEvent(raw jsontext.Value) (Event, error) {
	obj, err := decodeObjectRaw(raw, CodeProtocolError, "event")
	if err != nil {
		return nil, err
	}
	kindText, err := requiredString(obj, "kind")
	if err != nil {
		return nil, err
	}
	kind := EventKind(kindText)
	switch kind {
	case EventGameStarted:
		firstPlayer, err := requiredInt(obj, "first_player")
		if err != nil {
			return nil, err
		}
		return GameStarted{FirstPlayer: firstPlayer}, nil
	case EventRoundStarted:
		roundNumber, err := requiredInt(obj, "round_number")
		if err != nil {
			return nil, err
		}
		firstPlayer, err := requiredInt(obj, "first_player")
		if err != nil {
			return nil, err
		}
		return RoundStarted{RoundNumber: roundNumber, FirstPlayer: firstPlayer}, nil
	case EventInitialDiscPlaced:
		player, err := requiredInt(obj, "player")
		if err != nil {
			return nil, err
		}
		return InitialDiscPlaced{Player: player}, nil
	case EventDiscPlaced:
		player, err := requiredInt(obj, "player")
		if err != nil {
			return nil, err
		}
		return DiscPlaced{Player: player}, nil
	case EventChallengeStarted:
		player, err := requiredInt(obj, "player")
		if err != nil {
			return nil, err
		}
		amount, err := requiredInt(obj, "amount")
		if err != nil {
			return nil, err
		}
		return ChallengeStarted{Player: player, Amount: amount}, nil
	case EventBidPlaced:
		player, err := requiredInt(obj, "player")
		if err != nil {
			return nil, err
		}
		amount, err := requiredInt(obj, "amount")
		if err != nil {
			return nil, err
		}
		return BidPlaced{Player: player, Amount: amount}, nil
	case EventPassed:
		player, err := requiredInt(obj, "player")
		if err != nil {
			return nil, err
		}
		return Passed{Player: player}, nil
	case EventBiddingEnded:
		challenger, err := requiredInt(obj, "challenger")
		if err != nil {
			return nil, err
		}
		target, err := requiredInt(obj, "target")
		if err != nil {
			return nil, err
		}
		return BiddingEnded{Challenger: challenger, Target: target}, nil
	case EventDiscRevealed:
		challenger, err := requiredInt(obj, "challenger")
		if err != nil {
			return nil, err
		}
		owner, err := requiredInt(obj, "owner")
		if err != nil {
			return nil, err
		}
		discText, err := requiredString(obj, "disc")
		if err != nil {
			return nil, err
		}
		disc := Disc(discText)
		if !validDisc(disc) {
			return nil, protocolError(CodeProtocolError, "invalid disc %q", disc)
		}
		return DiscRevealed{Challenger: challenger, Owner: owner, Disc: disc}, nil
	case EventChallengeSucceeded:
		challenger, err := requiredInt(obj, "challenger")
		if err != nil {
			return nil, err
		}
		target, err := requiredInt(obj, "target")
		if err != nil {
			return nil, err
		}
		return ChallengeSucceeded{Challenger: challenger, Target: target}, nil
	case EventChallengeFailed:
		challenger, err := requiredInt(obj, "challenger")
		if err != nil {
			return nil, err
		}
		skullOwner, err := requiredInt(obj, "skull_owner")
		if err != nil {
			return nil, err
		}
		return ChallengeFailed{Challenger: challenger, SkullOwner: skullOwner}, nil
	case EventDiscDiscarded:
		player, err := requiredInt(obj, "player")
		if err != nil {
			return nil, err
		}
		var discPtr *Disc
		if rawDisc, ok := obj["disc"]; ok {
			discText, err := decodeStringRaw(rawDisc)
			if err != nil {
				return nil, protocolError(CodeProtocolError, "disc must be a string")
			}
			disc := Disc(discText)
			if !validDisc(disc) {
				return nil, protocolError(CodeProtocolError, "invalid disc %q", disc)
			}
			discPtr = &disc
		}
		return DiscDiscarded{Player: player, Disc: discPtr}, nil
	case EventPlayerEliminated:
		player, err := requiredInt(obj, "player")
		if err != nil {
			return nil, err
		}
		reason, err := requiredString(obj, "reason")
		if err != nil {
			return nil, err
		}
		switch reason {
		case "no_discs", "lone_skull", "forfeit":
		default:
			return nil, protocolError(CodeProtocolError, "invalid elimination reason %q", reason)
		}
		return PlayerEliminated{Player: player, Reason: reason}, nil
	case EventLastChanceOffered:
		player, err := requiredInt(obj, "player")
		if err != nil {
			return nil, err
		}
		return LastChanceOffered{Player: player}, nil
	case EventLastChanceTaken:
		player, err := requiredInt(obj, "player")
		if err != nil {
			return nil, err
		}
		return LastChanceTaken{Player: player}, nil
	case EventLastChanceRefused:
		player, err := requiredInt(obj, "player")
		if err != nil {
			return nil, err
		}
		return LastChanceRefused{Player: player}, nil
	case EventFirstPlayerDesignated:
		by, err := requiredInt(obj, "by")
		if err != nil {
			return nil, err
		}
		player, err := requiredInt(obj, "player")
		if err != nil {
			return nil, err
		}
		return FirstPlayerDesignated{By: by, Player: player}, nil
	case EventRoundEnded:
		roundNumber, err := requiredInt(obj, "round_number")
		if err != nil {
			return nil, err
		}
		result, err := requiredString(obj, "result")
		if err != nil {
			return nil, err
		}
		switch result {
		case "challenge_succeeded", "challenge_failed", "aborted":
		default:
			return nil, protocolError(CodeProtocolError, "invalid round result %q", result)
		}
		nextFirst, err := requiredNullableIntPtr(obj, "next_first_player")
		if err != nil {
			return nil, err
		}
		return RoundEnded{RoundNumber: roundNumber, Result: result, NextFirstPlayer: nextFirst}, nil
	case EventGameEnded:
		winner, err := requiredNullableIntPtr(obj, "winner")
		if err != nil {
			return nil, err
		}
		reason, err := requiredString(obj, "reason")
		if err != nil {
			return nil, err
		}
		switch reason {
		case "challenges_won", "last_survivor", "draw":
		default:
			return nil, protocolError(CodeProtocolError, "invalid game end reason %q", reason)
		}
		return GameEnded{Winner: winner, Reason: reason}, nil
	default:
		return UnknownEvent{KindName: kind, Raw: append([]byte(nil), raw...)}, nil
	}
}

func decodeEventMessage(obj map[string]jsontext.Value) (ServerMessage, error) {
	seq, err := requiredInt(obj, "seq")
	if err != nil {
		return nil, err
	}
	rawEvent, ok := obj["event"]
	if !ok {
		return nil, protocolError(CodeProtocolError, "missing required field \"event\"")
	}
	if bytes.TrimSpace(rawEvent)[0] != '{' {
		return nil, protocolError(CodeProtocolError, "event must be a JSON object")
	}
	event, err := decodeEvent(rawEvent)
	if err != nil {
		return nil, err
	}
	return EventMessage{Seq: seq, Event: event}, nil
}
