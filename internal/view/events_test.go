package view

import (
	"encoding/json/v2"
	"reflect"
	"testing"

	"github.com/slythom/skulldo/internal/engine"
	"github.com/slythom/skulldo/internal/protocol"
)

type unknownEngineEvent struct{}

func (unknownEngineEvent) Kind() engine.EventKind { return "UnknownEngineEvent" }

func eventJSON(t *testing.T, event protocol.Event) string {
	t.Helper()
	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("json.Marshal(%T) error = %v", event, err)
	}
	return string(raw)
}

func TestFilterEvents(t *testing.T) {
	nextFirst := engine.PlayerID(0)
	winner := engine.PlayerID(1)
	events := []engine.Event{
		engine.GameStarted{FirstPlayer: 0},
		engine.RoundStarted{RoundNumber: 1, FirstPlayer: 0},
		engine.InitialDiscPlaced{Player: 1},
		engine.DiscPlaced{Player: 1},
		engine.ChallengeStarted{Player: 1, Amount: 3},
		engine.BidPlaced{Player: 2, Amount: 4},
		engine.Passed{Player: 0},
		engine.BiddingEnded{Challenger: 2, Target: 4},
		engine.DiscRevealed{Challenger: 2, Owner: 1, Disc: engine.Skull},
		engine.ChallengeSucceeded{Challenger: 2, Target: 4},
		engine.ChallengeFailed{Challenger: 2, SkullOwner: 1},
		engine.DiscDiscarded{Player: 1, Disc: engine.Skull},
		engine.PlayerEliminated{Player: 1, Reason: engine.EliminationLoneSkull},
		engine.LastChanceOffered{Player: 2},
		engine.LastChanceTaken{Player: 2},
		engine.LastChanceRefused{Player: 2},
		engine.FirstPlayerDesignated{By: 2, Player: 0},
		engine.RoundEnded{RoundNumber: 1, Result: engine.RoundResultChallengeFailed, NextFirstPlayer: &nextFirst},
		engine.GameEnded{Winner: &winner, Reason: engine.EndReasonChallengesWon},
	}
	expected := []protocol.Event{
		protocol.GameStarted{FirstPlayer: 0},
		protocol.RoundStarted{RoundNumber: 1, FirstPlayer: 0},
		protocol.InitialDiscPlaced{Player: 1},
		protocol.DiscPlaced{Player: 1},
		protocol.ChallengeStarted{Player: 1, Amount: 3},
		protocol.BidPlaced{Player: 2, Amount: 4},
		protocol.Passed{Player: 0},
		protocol.BiddingEnded{Challenger: 2, Target: 4},
		protocol.DiscRevealed{Challenger: 2, Owner: 1, Disc: protocol.DiscSkull},
		protocol.ChallengeSucceeded{Challenger: 2, Target: 4},
		protocol.ChallengeFailed{Challenger: 2, SkullOwner: 1},
		protocol.DiscDiscarded{Player: 1},
		protocol.PlayerEliminated{Player: 1, Reason: "lone_skull"},
		protocol.LastChanceOffered{Player: 2},
		protocol.LastChanceTaken{Player: 2},
		protocol.LastChanceRefused{Player: 2},
		protocol.FirstPlayerDesignated{By: 2, Player: 0},
		protocol.RoundEnded{RoundNumber: 1, Result: "challenge_failed", NextFirstPlayer: new(0)},
		protocol.GameEnded{Winner: new(1), Reason: "challenges_won"},
	}

	filtered := FilterEvents(events, 0)
	if len(filtered) != len(expected) {
		t.Fatalf("filtered events = %d, want %d", len(filtered), len(expected))
	}
	for i := range expected {
		if got, want := eventJSON(t, filtered[i]), eventJSON(t, expected[i]); got != want {
			t.Errorf("event %d JSON = %s, want %s", i, got, want)
		}
	}

	// The discarded disc is included only in the Challenger's private copy.
	privateDisc := protocol.DiscSkull
	private, ok := FilterEvent(engine.DiscDiscarded{Player: 1, Disc: engine.Skull}, 1)
	if !ok || !reflect.DeepEqual(private, protocol.DiscDiscarded{Player: 1, Disc: &privateDisc}) {
		t.Fatalf("private DiscDiscarded = %#v, %v", private, ok)
	}
	public, ok := FilterEvent(engine.DiscDiscarded{Player: 1, Disc: engine.Skull}, 2)
	if !ok || !reflect.DeepEqual(public, protocol.DiscDiscarded{Player: 1}) {
		t.Fatalf("public DiscDiscarded = %#v, %v", public, ok)
	}
	if eventJSON(t, public) != `{"kind":"DiscDiscarded","player":1}` {
		t.Fatalf("public DiscDiscarded JSON = %s", eventJSON(t, public))
	}
}

func TestFilterEventPointersAndUnknown(t *testing.T) {
	roundEnded, ok := FilterEvent(engine.RoundEnded{RoundNumber: 2, Result: engine.RoundResultAborted}, 0)
	if !ok {
		t.Fatal("RoundEnded not filtered")
	}
	re := roundEnded.(protocol.RoundEnded)
	if re.NextFirstPlayer != nil || re.Result != "aborted" {
		t.Fatalf("RoundEnded = %+v", re)
	}

	gameEnded, ok := FilterEvent(engine.GameEnded{Reason: engine.EndReasonDraw}, 0)
	if !ok {
		t.Fatal("GameEnded not filtered")
	}
	ge := gameEnded.(protocol.GameEnded)
	if ge.Winner != nil || ge.Reason != "draw" {
		t.Fatalf("GameEnded = %+v", ge)
	}

	if event, ok := FilterEvent(unknownEngineEvent{}, 0); ok || event != nil {
		t.Fatalf("unknown event = %#v, %v", event, ok)
	}
	filtered := FilterEvents([]engine.Event{unknownEngineEvent{}, engine.Passed{Player: 0}}, 0)
	if len(filtered) != 1 || filtered[0].(protocol.Passed).Player != 0 {
		t.Fatalf("FilterEvents with unknown = %#v", filtered)
	}
}
