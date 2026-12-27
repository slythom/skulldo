package engine

import (
	"errors"
	"fmt"
	"math/rand/v2"
)

type PlayerID int

type Disc string

const (
	Flower     Disc = "flower"
	Skull      Disc = "skull"
	LastChance Disc = "last_chance"
)

func (d Disc) IsFlower() bool {
	return d == Flower || d == LastChance
}

func (d Disc) IsSkull() bool {
	return d == Skull
}

type RulesConfig struct {
	LastChanceDisc               bool
	DoubleEliminationFirstPlayer string
}

const DoubleEliminationNextAfterChallenger = "next_after_challenger"

func (c RulesConfig) normalize() (RulesConfig, error) {
	if c.DoubleEliminationFirstPlayer == "" {
		c.DoubleEliminationFirstPlayer = DoubleEliminationNextAfterChallenger
	}
	if c.DoubleEliminationFirstPlayer != DoubleEliminationNextAfterChallenger {
		return c, fmt.Errorf("%w: unsupported double_elimination_first_player %q", ErrInvalidConfig, c.DoubleEliminationFirstPlayer)
	}
	return c, nil
}

type Player struct {
	ID            PlayerID
	Hand          []Disc
	Stack         []Disc
	MatFlipped    bool
	ChallengesWon int
	HasLastChance bool
	Eliminated    bool
}

func (p *Player) TotalDiscs() int {
	return len(p.Hand) + len(p.Stack)
}

type Game struct {
	Config      RulesConfig
	Players     []Player
	FirstPlayer PlayerID
	RoundNumber int
	State       State
	Winner      *PlayerID
	EndReason   EndReason

	InitialPlaced map[PlayerID]bool
	CurrentPlayer *PlayerID
	Bidding       *BiddingState
	Challenger    *PlayerID
	Target        int
	Revealed      []RevealedDisc
	Penalty       *PenaltyState
	SkullOwner    *PlayerID
	LastChance    LastChanceState

	rng *rand.Rand
}

var (
	ErrInvalidPlayerCount = errors.New("engine: player count must be between 3 and 6")
	ErrInvalidConfig      = errors.New("engine: invalid rules config")
	ErrNilRNG             = errors.New("engine: rng must not be nil")
	ErrInvalidPlayer      = errors.New("engine: invalid player")
	ErrGameOver           = errors.New("engine: game is over")
	ErrEliminated         = errors.New("engine: player is eliminated")
	ErrNotExpectedActor   = errors.New("engine: player is not an expected actor")
	ErrUnknownAction      = errors.New("engine: unknown action")
	ErrIllegalAction      = errors.New("engine: illegal action")
	ErrInvalidArgs        = errors.New("engine: invalid action arguments")
)

func NewGame(playerCount int, cfg RulesConfig, firstPlayer *PlayerID, rng *rand.Rand) (*Game, []Event, error) {
	if playerCount < 3 || playerCount > 6 {
		return nil, nil, ErrInvalidPlayerCount
	}
	cfg, err := cfg.normalize()
	if err != nil {
		return nil, nil, err
	}
	if rng == nil {
		return nil, nil, ErrNilRNG
	}

	players := make([]Player, playerCount)
	for i := range players {
		players[i] = Player{
			ID:   PlayerID(i),
			Hand: []Disc{Flower, Flower, Flower, Skull},
		}
	}

	var fp PlayerID
	if firstPlayer != nil {
		if *firstPlayer < 0 || int(*firstPlayer) >= playerCount {
			return nil, nil, ErrInvalidPlayer
		}
		fp = *firstPlayer
	} else {
		fp = PlayerID(rng.IntN(playerCount))
	}

	lastChance := LastChanceState{Status: LastChanceDisabled}
	if cfg.LastChanceDisc {
		lastChance.Status = LastChanceAvailable
	}

	g := &Game{
		Config:        cfg,
		Players:       players,
		FirstPlayer:   fp,
		RoundNumber:   1,
		State:         StateRoundPrep,
		InitialPlaced: make(map[PlayerID]bool),
		LastChance:    lastChance,
		rng:           rng,
	}
	events := []Event{
		GameStarted{FirstPlayer: fp},
		RoundStarted{RoundNumber: 1, FirstPlayer: fp},
	}
	return g, events, nil
}

func (g *Game) player(id PlayerID) (*Player, error) {
	if id < 0 || int(id) >= len(g.Players) {
		return nil, ErrInvalidPlayer
	}
	return &g.Players[id], nil
}

func (g *Game) alivePlayers() []PlayerID {
	ids := make([]PlayerID, 0, len(g.Players))
	for i := range g.Players {
		if !g.Players[i].Eliminated {
			ids = append(ids, g.Players[i].ID)
		}
	}
	return ids
}

func (g *Game) nextAliveAfter(id PlayerID) (PlayerID, bool) {
	n := len(g.Players)
	for i := 1; i <= n; i++ {
		candidate := PlayerID((int(id) + i) % n)
		if !g.Players[candidate].Eliminated {
			return candidate, true
		}
	}
	return 0, false
}

func (g *Game) revealedCountFor(id PlayerID) int {
	count := 0
	for _, r := range g.Revealed {
		if r.Player == id {
			count++
		}
	}
	return count
}

func (g *Game) hiddenCount(p *Player) int {
	n := len(p.Stack) - g.revealedCountFor(p.ID)
	if n < 0 {
		return 0
	}
	return n
}

func (g *Game) TotalDiscsOnMats() int {
	total := 0
	for i := range g.Players {
		p := &g.Players[i]
		if p.Eliminated {
			continue
		}
		if g.State == StatePenalty && g.Challenger != nil && p.ID == *g.Challenger {
			continue
		}
		total += len(p.Stack)
	}
	return total
}

func (g *Game) combinedDiscs(p *Player) []Disc {
	out := make([]Disc, 0, len(p.Hand)+len(p.Stack))
	out = append(out, p.Hand...)
	out = append(out, p.Stack...)
	return out
}

func removeOneDisc(p *Player, d Disc) bool {
	for i, x := range p.Hand {
		if x == d {
			p.Hand = append(p.Hand[:i], p.Hand[i+1:]...)
			return true
		}
	}
	for i, x := range p.Stack {
		if x == d {
			p.Stack = append(p.Stack[:i], p.Stack[i+1:]...)
			return true
		}
	}
	return false
}

func uniqueDiscKinds(discs []Disc) []Disc {
	seen := map[Disc]bool{}
	for _, d := range discs {
		seen[d] = true
	}
	out := make([]Disc, 0, 3)
	for _, d := range []Disc{Flower, Skull, LastChance} {
		if seen[d] {
			out = append(out, d)
		}
	}
	return out
}

func (g *Game) setCurrentPlayer(id PlayerID) {
	p := id
	g.CurrentPlayer = &p
}

func (g *Game) setChallenger(id PlayerID) {
	p := id
	g.Challenger = &p
}

func (g *Game) setSkullOwner(id PlayerID) {
	p := id
	g.SkullOwner = &p
}
