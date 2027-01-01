package protocol

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
)

type Disc string

const (
	DiscFlower     Disc = "flower"
	DiscSkull      Disc = "skull"
	DiscLastChance Disc = "last_chance"
)

func validDisc(d Disc) bool {
	return d == DiscFlower || d == DiscSkull || d == DiscLastChance
}

type View struct {
	State          string       `json:"state"`
	RoundNumber    int          `json:"round_number"`
	FirstPlayer    int          `json:"first_player"`
	ExpectedActors []int        `json:"expected_actors"`
	Winner         *int         `json:"winner"`
	EndReason      *string      `json:"end_reason"`
	Players        []PlayerView `json:"players"`
	Table          TableView    `json:"table"`
	Self           SelfView     `json:"self"`
}

type PlayerView struct {
	ID            int    `json:"id"`
	Username      string `json:"username"`
	Eliminated    bool   `json:"eliminated"`
	MatFlipped    bool   `json:"mat_flipped"`
	ChallengesWon int    `json:"challenges_won"`
	StackCount    int    `json:"stack_count"`
	HandCount     int    `json:"hand_count"`
}

type TableView struct {
	TotalDiscsOnMats int            `json:"total_discs_on_mats"`
	Challenger       *int           `json:"challenger"`
	Target           *int           `json:"target"`
	Revealed         []RevealedDisc `json:"revealed"`
	Bidding          *BiddingView   `json:"bidding"`
	Penalty          *PenaltyView   `json:"penalty"`
	LastChance       LastChanceView `json:"last_chance"`
}

type RevealedDisc struct {
	Player int  `json:"player"`
	Disc   Disc `json:"disc"`
}

type BiddingView struct {
	CurrentBid    int   `json:"current_bid"`
	CurrentBidder int   `json:"current_bidder"`
	Passed        []int `json:"passed"`
}

type PenaltyView struct {
	SkullOwner  int `json:"skull_owner"`
	Chooser     int `json:"chooser"`
	SpreadCount int `json:"spread_count"`
}

type LastChanceView struct {
	Enabled bool   `json:"enabled"`
	Status  string `json:"status"`
	Holder  *int   `json:"holder"`
}

type SelfView struct {
	PlayerID     int           `json:"player_id"`
	Hand         []Disc        `json:"hand"`
	LegalActions []LegalAction `json:"legal_actions"`
}

type LegalAction struct {
	Action string                   `json:"action"`
	Args   map[string]ArgConstraint `json:"args"`
}

type ArgConstraint struct {
	Enum []any `json:"enum,omitempty"`
	Min  *int  `json:"min,omitempty"`
	Max  *int  `json:"max,omitempty"`
}

func decodeView(raw jsontext.Value) (View, error) {
	obj, err := decodeObjectRaw(raw, CodeProtocolError, "view")
	if err != nil {
		return View{}, err
	}
	if err := requireKeys(obj, "state", "round_number", "first_player", "expected_actors", "winner", "end_reason", "players", "table", "self"); err != nil {
		return View{}, err
	}
	if err := validateTableView(obj["table"]); err != nil {
		return View{}, err
	}
	if err := validateSelfView(obj["self"]); err != nil {
		return View{}, err
	}
	var view View
	if err := json.Unmarshal(raw, &view); err != nil {
		return View{}, protocolError(CodeProtocolError, "invalid view: %v", err)
	}
	if view.ExpectedActors == nil {
		view.ExpectedActors = []int{}
	}
	if view.Players == nil {
		view.Players = []PlayerView{}
	}
	if view.Table.Revealed == nil {
		view.Table.Revealed = []RevealedDisc{}
	}
	if view.Self.Hand == nil {
		view.Self.Hand = []Disc{}
	}
	if view.Self.LegalActions == nil {
		view.Self.LegalActions = []LegalAction{}
	}
	for _, revealed := range view.Table.Revealed {
		if !validDisc(revealed.Disc) {
			return View{}, protocolError(CodeProtocolError, "invalid revealed disc %q", revealed.Disc)
		}
	}
	for _, disc := range view.Self.Hand {
		if !validDisc(disc) {
			return View{}, protocolError(CodeProtocolError, "invalid hand disc %q", disc)
		}
	}
	return view, nil
}

func validateTableView(raw jsontext.Value) error {
	obj, err := decodeObjectRaw(raw, CodeProtocolError, "table")
	if err != nil {
		return err
	}
	if err := requireKeys(obj, "total_discs_on_mats", "challenger", "target", "revealed", "bidding", "penalty", "last_chance"); err != nil {
		return err
	}
	lastChance, err := decodeObjectRaw(obj["last_chance"], CodeProtocolError, "last_chance")
	if err != nil {
		return err
	}
	return requireKeys(lastChance, "enabled", "status", "holder")
}

func validateSelfView(raw jsontext.Value) error {
	obj, err := decodeObjectRaw(raw, CodeProtocolError, "self")
	if err != nil {
		return err
	}
	return requireKeys(obj, "player_id", "hand", "legal_actions")
}
