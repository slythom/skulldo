package engine

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"reflect"
	"testing"

	"pgregory.net/rapid"
)

type gameSnapshot struct {
	Config        RulesConfig
	Players       []Player
	FirstPlayer   PlayerID
	RoundNumber   int
	State         State
	Winner        *PlayerID
	EndReason     EndReason
	InitialPlaced map[PlayerID]bool
	CurrentPlayer *PlayerID
	Bidding       *BiddingState
	Challenger    *PlayerID
	Target        int
	Revealed      []RevealedDisc
	Penalty       *PenaltyState
	SkullOwner    *PlayerID
	LastChance    LastChanceState
}

func copyPlayerID(p *PlayerID) *PlayerID {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func snapshot(g *Game) gameSnapshot {
	s := gameSnapshot{
		Config:      g.Config,
		FirstPlayer: g.FirstPlayer,
		RoundNumber: g.RoundNumber,
		State:       g.State,
		Winner:      copyPlayerID(g.Winner),
		EndReason:   g.EndReason,
		Challenger:  copyPlayerID(g.Challenger),
		Target:      g.Target,
		SkullOwner:  copyPlayerID(g.SkullOwner),
		LastChance:  LastChanceState{Status: g.LastChance.Status, Holder: copyPlayerID(g.LastChance.Holder)},
		Players:     make([]Player, len(g.Players)),
	}
	for i, p := range g.Players {
		p.Hand = append([]Disc(nil), p.Hand...)
		p.Stack = append([]Disc(nil), p.Stack...)
		s.Players[i] = p
	}
	if g.InitialPlaced != nil {
		s.InitialPlaced = make(map[PlayerID]bool, len(g.InitialPlaced))
		maps.Copy(s.InitialPlaced, g.InitialPlaced)
	}
	if g.CurrentPlayer != nil {
		v := *g.CurrentPlayer
		s.CurrentPlayer = &v
	}
	if g.Bidding != nil {
		b := *g.Bidding
		b.Passed = make(map[PlayerID]bool, len(g.Bidding.Passed))
		maps.Copy(b.Passed, g.Bidding.Passed)
		s.Bidding = &b
	}
	if len(g.Revealed) > 0 {
		s.Revealed = append([]RevealedDisc(nil), g.Revealed...)
	}
	if g.Penalty != nil {
		p := *g.Penalty
		p.Gathered = append([]Disc(nil), g.Penalty.Gathered...)
		s.Penalty = &p
	}
	return s
}

func randomDisc(rng *rand.Rand) Disc {
	return []Disc{Flower, Skull, LastChance}[rng.IntN(3)]
}

func randomAction(rng *rand.Rand, g *Game) Action {
	n := len(g.Players)
	switch rng.IntN(13) {
	case 0:
		return PlaceInitialDisc{Disc: randomDisc(rng)}
	case 1:
		return PlaceDisc{Disc: randomDisc(rng)}
	case 2:
		return StartChallenge{N: rng.IntN(g.TotalDiscsOnMats()+3) - 1}
	case 3:
		return Bid{K: rng.IntN(g.TotalDiscsOnMats()+3) - 1}
	case 4:
		return Pass{}
	case 5:
		return RevealNextOwnDisc{}
	case 6:
		return RevealOpponentDisc{Target: PlayerID(rng.IntN(n + 1))}
	case 7:
		return PickDiscToDiscard{Index: rng.IntN(6) - 1}
	case 8:
		return ChooseDiscToDiscard{Disc: randomDisc(rng)}
	case 9:
		return TakeLastChance{}
	case 10:
		return RefuseLastChance{}
	case 11:
		return DesignateFirstPlayer{Player: PlayerID(rng.IntN(n + 1))}
	default:
		return Forfeit{}
	}
}

func chooseLegalAction(rng *rand.Rand, g *Game) (PlayerID, Action, bool) {
	if rng.IntN(100) < 5 {
		alive := g.alivePlayers()
		if len(alive) > 0 {
			return alive[rng.IntN(len(alive))], Forfeit{}, true
		}
	}
	expected := g.ExpectedActors()
	if len(expected) == 0 {
		return 0, nil, false
	}
	actor := expected[rng.IntN(len(expected))]
	actions := g.LegalActions(actor)
	if len(actions) == 0 {
		return 0, nil, false
	}
	return actor, actions[rng.IntN(len(actions))], true
}

func firstEventIndex(events []Event, kind EventKind) int {
	for i, e := range events {
		if e.Kind() == kind {
			return i
		}
	}
	return -1
}

func eventSequenceViolations(g *Game, action Action, events []Event) []string {
	var out []string
	add := func(format string, args ...any) {
		out = append(out, fmt.Sprintf(format, args...))
	}
	if len(events) == 0 {
		add("accepted action %s emitted no events", action.Name())
		return out
	}
	wantFirst := map[ActionName]EventKind{
		ActionPlaceInitialDisc:     EventInitialDiscPlaced,
		ActionPlaceDisc:            EventDiscPlaced,
		ActionStartChallenge:       EventChallengeStarted,
		ActionBid:                  EventBidPlaced,
		ActionPass:                 EventPassed,
		ActionRevealNextOwnDisc:    EventDiscRevealed,
		ActionRevealOpponentDisc:   EventDiscRevealed,
		ActionPickDiscToDiscard:    EventDiscDiscarded,
		ActionChooseDiscToDiscard:  EventDiscDiscarded,
		ActionTakeLastChance:       EventLastChanceTaken,
		ActionRefuseLastChance:     EventLastChanceRefused,
		ActionDesignateFirstPlayer: EventFirstPlayerDesignated,
		ActionForfeit:              EventPlayerEliminated,
	}
	if want, ok := wantFirst[action.Name()]; ok && events[0].Kind() != want {
		add("first event for %s = %s, want %s", action.Name(), events[0].Kind(), want)
	}
	if action.Name() == ActionForfeit {
		if pe, ok := events[0].(PlayerEliminated); !ok || pe.Reason != EliminationForfeit {
			add("first forfeit event = %#v, want forfeit elimination", events[0])
		}
	}

	pairs := [][2]EventKind{
		{EventDiscRevealed, EventChallengeSucceeded},
		{EventDiscRevealed, EventChallengeFailed},
		{EventChallengeFailed, EventPlayerEliminated},
		{EventDiscDiscarded, EventLastChanceOffered},
		{EventDiscDiscarded, EventPlayerEliminated},
		{EventDiscDiscarded, EventRoundEnded},
		{EventChallengeSucceeded, EventRoundEnded},
		{EventChallengeFailed, EventRoundEnded},
		{EventLastChanceTaken, EventRoundEnded},
		{EventLastChanceRefused, EventRoundEnded},
		{EventFirstPlayerDesignated, EventRoundEnded},
		{EventPlayerEliminated, EventRoundEnded},
	}
	for _, pair := range pairs {
		i := firstEventIndex(events, pair[0])
		j := firstEventIndex(events, pair[1])
		if i >= 0 && j >= 0 && i >= j {
			add("event order violation: %s (%d) must precede %s (%d)", pair[0], i, pair[1], j)
		}
	}

	for i, e := range events {
		switch e.Kind() {
		case EventGameEnded, EventRoundStarted:
			if i != len(events)-1 {
				add("%s is not the last event", e.Kind())
			}
		case EventRoundEnded:
			if i+2 != len(events) {
				add("RoundEnded at %d is not followed by exactly one terminal event", i)
			} else if next := events[i+1].Kind(); next != EventGameEnded && next != EventRoundStarted {
				add("RoundEnded followed by %s", next)
			}
		}
	}

	if reIdx := firstEventIndex(events, EventRoundEnded); reIdx >= 0 {
		re := events[reIdx].(RoundEnded)
		switch action.Name() {
		case ActionForfeit:
			if re.Result != RoundResultAborted {
				add("forfeit RoundEnded result = %s, want aborted", re.Result)
			}
		case ActionTakeLastChance, ActionRefuseLastChance, ActionDesignateFirstPlayer,
			ActionPickDiscToDiscard, ActionChooseDiscToDiscard:
			if re.Result != RoundResultChallengeFailed {
				add("%s RoundEnded result = %s, want challenge_failed", action.Name(), re.Result)
			}
		}
		if firstEventIndex(events, EventChallengeSucceeded) >= 0 && re.Result != RoundResultChallengeSucceeded {
			add("success RoundEnded result = %s", re.Result)
		}
		if firstEventIndex(events, EventChallengeFailed) >= 0 && re.Result != RoundResultChallengeFailed {
			add("failure RoundEnded result = %s", re.Result)
		}
		if reIdx+1 < len(events) {
			if rs, ok := events[reIdx+1].(RoundStarted); ok {
				if re.NextFirstPlayer == nil || *re.NextFirstPlayer != rs.FirstPlayer {
					add("RoundEnded next first player mismatch")
				}
			}
			if _, ok := events[reIdx+1].(GameEnded); ok && re.NextFirstPlayer != nil {
				add("RoundEnded next first player should be nil on game end")
			}
		}
	}

	last := events[len(events)-1]
	switch e := last.(type) {
	case GameEnded:
		if g.State != StateGameEnd {
			add("GameEnded event but state = %s", g.State)
		}
		if (e.Winner == nil) != (g.Winner == nil) || (e.Winner != nil && *e.Winner != *g.Winner) {
			add("GameEnded winner mismatch")
		}
		if e.Reason != g.EndReason {
			add("GameEnded reason mismatch: %s vs %s", e.Reason, g.EndReason)
		}
	case RoundStarted:
		if g.State != StateRoundPrep {
			add("RoundStarted event but state = %s", g.State)
		}
		if e.RoundNumber != g.RoundNumber || e.FirstPlayer != g.FirstPlayer {
			add("RoundStarted mismatch: %+v vs round %d first %d", e, g.RoundNumber, g.FirstPlayer)
		}
	}
	if g.State == StateGameEnd && last.Kind() != EventGameEnded {
		add("state GAME_END without final GameEnded event")
	}
	return out
}

func playRandom(t *rapid.T, g *Game, rng *rand.Rand, maxSteps int, allowIllegal bool) int {
	accepted := 0
	for step := 0; step < maxSteps && g.State != StateGameEnd; step++ {
		var actor PlayerID
		var action Action
		if allowIllegal && rng.IntN(100) < 30 {
			actor = PlayerID(rng.IntN(len(g.Players) + 1))
			action = randomAction(rng, g)
		} else {
			var ok bool
			actor, action, ok = chooseLegalAction(rng, g)
			if !ok {
				t.Fatalf("step %d: no legal action in state %s", step, g.State)
			}
		}
		before := snapshot(g)
		events, err := g.Apply(actor, action)
		if err != nil {
			if !reflect.DeepEqual(before, snapshot(g)) {
				t.Fatalf("step %d: rejected action %T mutated state", step, action)
			}
		} else {
			accepted++
			if v := eventSequenceViolations(g, action, events); len(v) > 0 {
				t.Fatalf("step %d: event sequence violations: %v", step, v)
			}
		}
		if v := invariantViolations(g); len(v) > 0 {
			t.Fatalf("step %d (action %T accepted=%v): invariants violated: %v", step, action, err == nil, v)
		}
	}
	return accepted
}

func TestEngine_InvariantsHold(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		players := rapid.IntRange(3, 6).Draw(t, "players")
		lastChance := rapid.Bool().Draw(t, "lastChance")
		seed := int64(rapid.IntRange(0, 1<<30).Draw(t, "seed"))
		rng := rand.New(rand.NewPCG(uint64(seed), uint64(seed)))
		g, _, err := NewGame(players, RulesConfig{LastChanceDisc: lastChance}, nil, rng)
		if err != nil {
			t.Fatalf("NewGame error = %v", err)
		}
		if v := invariantViolations(g); len(v) > 0 {
			t.Fatalf("initial invariants violated: %v", v)
		}
		playRandom(t, g, rng, 300, true)
	})
}

func TestEngine_IllegalActionDoesNotMutate(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		players := rapid.IntRange(3, 6).Draw(t, "players")
		lastChance := rapid.Bool().Draw(t, "lastChance")
		seed := int64(rapid.IntRange(0, 1<<30).Draw(t, "seed"))
		rng := rand.New(rand.NewPCG(uint64(seed), uint64(seed)))
		g, _, err := NewGame(players, RulesConfig{LastChanceDisc: lastChance}, nil, rng)
		if err != nil {
			t.Fatalf("NewGame error = %v", err)
		}
		// Advance a little so the property is checked in non-trivial states too.
		playRandom(t, g, rng, rng.IntN(25), false)

		// Guaranteed rejection.
		before := snapshot(g)
		if _, err := g.Apply(PlayerID(-1), Forfeit{}); err == nil {
			t.Fatal("invalid player action was accepted")
		}
		if !reflect.DeepEqual(before, snapshot(g)) {
			t.Fatal("invalid player action mutated state")
		}
		before = snapshot(g)
		if _, err := g.Apply(0, fakeAction{}); err == nil {
			t.Fatal("unknown action was accepted")
		}
		if !reflect.DeepEqual(before, snapshot(g)) {
			t.Fatal("unknown action mutated state")
		}

		for range 20 {
			actor := PlayerID(rng.IntN(len(g.Players) + 1))
			action := randomAction(rng, g)
			before := snapshot(g)
			if _, err := g.Apply(actor, action); err != nil {
				if !reflect.DeepEqual(before, snapshot(g)) {
					t.Fatalf("rejected %T by %d mutated state", action, actor)
				}
			}
		}
	})
}

func TestEngine_Terminates(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		players := rapid.IntRange(3, 6).Draw(t, "players")
		lastChance := rapid.Bool().Draw(t, "lastChance")
		seed := int64(rapid.IntRange(0, 1<<30).Draw(t, "seed"))
		rng := rand.New(rand.NewPCG(uint64(seed), uint64(seed)))
		g, _, err := NewGame(players, RulesConfig{LastChanceDisc: lastChance}, nil, rng)
		if err != nil {
			t.Fatalf("NewGame error = %v", err)
		}
		accepted := playRandom(t, g, rng, 10000, false)
		if g.State != StateGameEnd {
			t.Fatalf("game did not terminate after %d accepted actions (state=%s)", accepted, g.State)
		}
		if accepted > 10000 {
			t.Fatalf("accepted actions = %d, exceeds bound", accepted)
		}
	})
}

func TestEngine_EventsSequence(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		players := rapid.IntRange(3, 6).Draw(t, "players")
		lastChance := rapid.Bool().Draw(t, "lastChance")
		seed := int64(rapid.IntRange(0, 1<<30).Draw(t, "seed"))
		rng := rand.New(rand.NewPCG(uint64(seed), uint64(seed)))
		g, _, err := NewGame(players, RulesConfig{LastChanceDisc: lastChance}, nil, rng)
		if err != nil {
			t.Fatalf("NewGame error = %v", err)
		}
		playRandom(t, g, rng, 200, false)
	})
}

type engineModel struct {
	totals     map[PlayerID]int
	eliminated map[PlayerID]bool
	challenges map[PlayerID]int
	flipped    map[PlayerID]bool
	round      int
	first      PlayerID
	ended      bool
	winner     *PlayerID
}

func newEngineModel(g *Game) *engineModel {
	m := &engineModel{
		totals:     make(map[PlayerID]int, len(g.Players)),
		eliminated: make(map[PlayerID]bool, len(g.Players)),
		challenges: make(map[PlayerID]int, len(g.Players)),
		flipped:    make(map[PlayerID]bool, len(g.Players)),
		round:      g.RoundNumber,
		first:      g.FirstPlayer,
	}
	for i := range g.Players {
		p := &g.Players[i]
		m.totals[p.ID] = p.TotalDiscs()
		m.eliminated[p.ID] = p.Eliminated
		m.challenges[p.ID] = p.ChallengesWon
		m.flipped[p.ID] = p.MatFlipped
	}
	return m
}

func (m *engineModel) nextAliveAfter(id PlayerID, n int) PlayerID {
	for i := 1; i <= n; i++ {
		c := PlayerID((int(id) + i) % n)
		if !m.eliminated[c] {
			return c
		}
	}
	return id
}

func (m *engineModel) applyEvents(events []Event, n int) {
	for _, e := range events {
		switch ev := e.(type) {
		case DiscDiscarded:
			m.totals[ev.Player]--
		case LastChanceTaken:
			m.totals[ev.Player]++
		case PlayerEliminated:
			m.totals[ev.Player] = 0
			m.eliminated[ev.Player] = true
			if ev.Player == m.first && (ev.Reason == EliminationForfeit || ev.Reason == EliminationLoneSkull) {
				m.first = m.nextAliveAfter(ev.Player, n)
			}
		case ChallengeSucceeded:
			m.challenges[ev.Challenger]++
			m.flipped[ev.Challenger] = true
		case RoundStarted:
			m.round = ev.RoundNumber
			m.first = ev.FirstPlayer
		case GameEnded:
			m.ended = true
			m.winner = ev.Winner
		}
	}
}

func (m *engineModel) check(t *rapid.T, g *Game) {
	for i := range g.Players {
		p := &g.Players[i]
		if m.totals[p.ID] != p.TotalDiscs() {
			t.Fatalf("player %d total: model %d engine %d", p.ID, m.totals[p.ID], p.TotalDiscs())
		}
		if m.eliminated[p.ID] != p.Eliminated {
			t.Fatalf("player %d eliminated: model %v engine %v", p.ID, m.eliminated[p.ID], p.Eliminated)
		}
		if m.challenges[p.ID] != p.ChallengesWon {
			t.Fatalf("player %d challenges: model %d engine %d", p.ID, m.challenges[p.ID], p.ChallengesWon)
		}
		if m.flipped[p.ID] != p.MatFlipped {
			t.Fatalf("player %d flipped: model %v engine %v", p.ID, m.flipped[p.ID], p.MatFlipped)
		}
	}
	if m.round != g.RoundNumber {
		t.Fatalf("round: model %d engine %d", m.round, g.RoundNumber)
	}
	if m.first != g.FirstPlayer {
		t.Fatalf("first player: model %d engine %d", m.first, g.FirstPlayer)
	}
	if m.ended != (g.State == StateGameEnd) {
		t.Fatalf("ended: model %v state %s", m.ended, g.State)
	}
	if m.ended {
		if (m.winner == nil) != (g.Winner == nil) || (m.winner != nil && *m.winner != *g.Winner) {
			t.Fatalf("winner: model %v engine %v", m.winner, g.Winner)
		}
	}
}

func TestEngine_Stateful(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		players := rapid.IntRange(3, 6).Draw(t, "players")
		lastChance := rapid.Bool().Draw(t, "lastChance")
		seed := int64(rapid.IntRange(0, 1<<30).Draw(t, "seed"))
		rng := rand.New(rand.NewPCG(uint64(seed), uint64(seed)))
		g, _, err := NewGame(players, RulesConfig{LastChanceDisc: lastChance}, nil, rng)
		if err != nil {
			t.Fatalf("NewGame error = %v", err)
		}
		m := newEngineModel(g)
		for step := 0; step < 300 && g.State != StateGameEnd; step++ {
			actor, action, ok := chooseLegalAction(rng, g)
			if !ok {
				t.Fatalf("no legal action in state %s", g.State)
			}
			events, err := g.Apply(actor, action)
			if err != nil {
				t.Fatalf("legal action %T rejected: %v", action, err)
			}
			m.applyEvents(events, len(g.Players))
			m.check(t, g)
			if v := invariantViolations(g); len(v) > 0 {
				t.Fatalf("invariants violated: %v", v)
			}
		}
	})
}
