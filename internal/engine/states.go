package engine

type State string

const (
	StateRoundPrep            State = "ROUND_PREP"
	StatePlaceOrChallenge     State = "PLACE_OR_CHALLENGE"
	StateBidding              State = "BIDDING"
	StateRevealOwn            State = "REVEAL_OWN"
	StateRevealOthers         State = "REVEAL_OTHERS"
	StatePenalty              State = "PENALTY"
	StateLastChanceOffer      State = "LAST_CHANCE_OFFER"
	StateDesignateFirstPlayer State = "DESIGNATE_FIRST_PLAYER"
	StateGameEnd              State = "GAME_END"
)

type RoundResult string

const (
	RoundResultChallengeSucceeded RoundResult = "challenge_succeeded"
	RoundResultChallengeFailed    RoundResult = "challenge_failed"
	RoundResultAborted            RoundResult = "aborted"
)

type EndReason string

const (
	EndReasonChallengesWon EndReason = "challenges_won"
	EndReasonLastSurvivor  EndReason = "last_survivor"
	EndReasonDraw          EndReason = "draw"
)

type BiddingState struct {
	CurrentBid    int
	CurrentBidder PlayerID
	Actor         PlayerID
	Passed        map[PlayerID]bool
}

type PenaltyState struct {
	SkullOwner PlayerID
	Chooser    PlayerID
	Gathered   []Disc
}

type RevealedDisc struct {
	Player PlayerID
	Disc   Disc
}

type LastChanceStatus string

const (
	LastChanceDisabled  LastChanceStatus = "disabled"
	LastChanceAvailable LastChanceStatus = "available"
	LastChanceInUse     LastChanceStatus = "in_use"
	LastChanceConsumed  LastChanceStatus = "consumed"
)

type LastChanceState struct {
	Status LastChanceStatus
	Holder *PlayerID
}
