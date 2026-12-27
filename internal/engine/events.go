package engine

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
	FirstPlayer PlayerID
}

func (GameStarted) Kind() EventKind { return EventGameStarted }

type RoundStarted struct {
	RoundNumber int
	FirstPlayer PlayerID
}

func (RoundStarted) Kind() EventKind { return EventRoundStarted }

type InitialDiscPlaced struct {
	Player PlayerID
}

func (InitialDiscPlaced) Kind() EventKind { return EventInitialDiscPlaced }

type DiscPlaced struct {
	Player PlayerID
}

func (DiscPlaced) Kind() EventKind { return EventDiscPlaced }

type ChallengeStarted struct {
	Player PlayerID
	Amount int
}

func (ChallengeStarted) Kind() EventKind { return EventChallengeStarted }

type BidPlaced struct {
	Player PlayerID
	Amount int
}

func (BidPlaced) Kind() EventKind { return EventBidPlaced }

type Passed struct {
	Player PlayerID
}

func (Passed) Kind() EventKind { return EventPassed }

type BiddingEnded struct {
	Challenger PlayerID
	Target     int
}

func (BiddingEnded) Kind() EventKind { return EventBiddingEnded }

type DiscRevealed struct {
	Challenger PlayerID
	Owner      PlayerID
	Disc       Disc
}

func (DiscRevealed) Kind() EventKind { return EventDiscRevealed }

type ChallengeSucceeded struct {
	Challenger PlayerID
	Target     int
}

func (ChallengeSucceeded) Kind() EventKind { return EventChallengeSucceeded }

type ChallengeFailed struct {
	Challenger PlayerID
	SkullOwner PlayerID
}

func (ChallengeFailed) Kind() EventKind { return EventChallengeFailed }

type DiscDiscarded struct {
	Player PlayerID
	Disc   Disc
}

func (DiscDiscarded) Kind() EventKind { return EventDiscDiscarded }

type EliminationReason string

const (
	EliminationNoDiscs   EliminationReason = "no_discs"
	EliminationLoneSkull EliminationReason = "lone_skull"
	EliminationForfeit   EliminationReason = "forfeit"
)

type PlayerEliminated struct {
	Player PlayerID
	Reason EliminationReason
}

func (PlayerEliminated) Kind() EventKind { return EventPlayerEliminated }

type LastChanceOffered struct {
	Player PlayerID
}

func (LastChanceOffered) Kind() EventKind { return EventLastChanceOffered }

type LastChanceTaken struct {
	Player PlayerID
}

func (LastChanceTaken) Kind() EventKind { return EventLastChanceTaken }

type LastChanceRefused struct {
	Player PlayerID
}

func (LastChanceRefused) Kind() EventKind { return EventLastChanceRefused }

type FirstPlayerDesignated struct {
	By     PlayerID
	Player PlayerID
}

func (FirstPlayerDesignated) Kind() EventKind { return EventFirstPlayerDesignated }

type RoundEnded struct {
	RoundNumber     int
	Result          RoundResult
	NextFirstPlayer *PlayerID
}

func (RoundEnded) Kind() EventKind { return EventRoundEnded }

type GameEnded struct {
	Winner *PlayerID
	Reason EndReason
}

func (GameEnded) Kind() EventKind { return EventGameEnded }
