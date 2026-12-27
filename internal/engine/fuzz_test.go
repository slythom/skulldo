package engine

import (
	"math/rand"
	"testing"
)

func fuzzAction(kind, arg byte, g *Game) Action {
	n := len(g.Players)
	disc := []Disc{Flower, Skull, LastChance}[int(arg)%3]
	switch int(kind) % 13 {
	case 0:
		return PlaceInitialDisc{Disc: disc}
	case 1:
		return PlaceDisc{Disc: disc}
	case 2:
		return StartChallenge{N: int(arg)%(g.TotalDiscsOnMats()+2) - 1}
	case 3:
		return Bid{K: int(arg)%(g.TotalDiscsOnMats()+2) - 1}
	case 4:
		return Pass{}
	case 5:
		return RevealNextOwnDisc{}
	case 6:
		return RevealOpponentDisc{Target: PlayerID(int(arg) % (n + 1))}
	case 7:
		return PickDiscToDiscard{Index: int(arg)%6 - 1}
	case 8:
		return ChooseDiscToDiscard{Disc: disc}
	case 9:
		return TakeLastChance{}
	case 10:
		return RefuseLastChance{}
	case 11:
		return DesignateFirstPlayer{Player: PlayerID(int(arg) % (n + 1))}
	default:
		return Forfeit{}
	}
}

func FuzzEngineActionSequence(f *testing.F) {
	f.Add([]byte{3, 0, 0, 0, 1, 0, 2, 3})
	f.Add([]byte{6, 1, 1, 0, 2, 4, 5, 1, 9, 2, 3, 4})
	f.Add([]byte{4, 1, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 6, 6, 7, 7, 8})

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 {
			data = []byte{3}
		}
		players := 3 + int(data[0])%4
		cfg := RulesConfig{LastChanceDisc: len(data) > 1 && data[1]%2 == 1}
		var seed int64 = 1
		for _, b := range data {
			seed = seed*31 + int64(b)
		}
		rng := rand.New(rand.NewSource(seed))
		g, _, err := NewGame(players, cfg, nil, rng)
		if err != nil {
			t.Fatalf("NewGame error = %v", err)
		}
		if v := invariantViolations(g); len(v) > 0 {
			t.Fatalf("initial invariants violated: %v", v)
		}

		maxActions := len(data)
		if maxActions > 500 {
			maxActions = 500
		}
		for i := 0; i < maxActions && g.State != StateGameEnd; i++ {
			base := 2 + i*3
			var actor PlayerID
			var action Action
			if base+2 < len(data) {
				actor = PlayerID(int(data[base]) % (len(g.Players) + 1))
				action = fuzzAction(data[base+1], data[base+2], g)
			} else {
				var ok bool
				actor, action, ok = chooseLegalAction(rng, g)
				if !ok {
					break
				}
			}
			events, err := g.Apply(actor, action)
			if err == nil {
				if v := eventSequenceViolations(g, action, events); len(v) > 0 {
					t.Fatalf("event sequence violations: %v", v)
				}
			}
			if v := invariantViolations(g); len(v) > 0 {
				t.Fatalf("invariants violated at step %d: %v", i, v)
			}
		}
	})
}
