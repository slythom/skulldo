package session

import (
	"encoding/json/jsontext"
	"testing"

	"github.com/slythom/skulldo/internal/engine"
	"github.com/slythom/skulldo/internal/protocol"
)

func TestIsKnownAction(t *testing.T) {
	for _, name := range []string{
		protocol.ActionPlaceInitialDisc, protocol.ActionPlaceDisc, protocol.ActionStartChallenge,
		protocol.ActionBid, protocol.ActionPass, protocol.ActionRevealNextOwnDisc,
		protocol.ActionRevealOpponentDisc, protocol.ActionPickDiscToDiscard,
		protocol.ActionChooseDiscToDiscard, protocol.ActionTakeLastChance,
		protocol.ActionRefuseLastChance, protocol.ActionDesignateFirstPlayer,
	} {
		if !isKnownAction(name) {
			t.Errorf("isKnownAction(%q) = false", name)
		}
	}
	if isKnownAction("Unknown") || isKnownAction("Forfeit") {
		t.Fatal("unknown action reported as known")
	}
}

func TestParseEngineAction(t *testing.T) {
	cases := []struct {
		name string
		args map[string]jsontext.Value
		want engine.Action
	}{
		{protocol.ActionPlaceInitialDisc, map[string]jsontext.Value{"disc": jsontext.Value(`"skull"`)}, engine.PlaceInitialDisc{Disc: engine.Skull}},
		{protocol.ActionPlaceDisc, map[string]jsontext.Value{"disc": jsontext.Value(`"flower"`)}, engine.PlaceDisc{Disc: engine.Flower}},
		{protocol.ActionStartChallenge, map[string]jsontext.Value{"n": jsontext.Value(`3`)}, engine.StartChallenge{N: 3}},
		{protocol.ActionBid, map[string]jsontext.Value{"k": jsontext.Value(`4`)}, engine.Bid{K: 4}},
		{protocol.ActionPass, nil, engine.Pass{}},
		{protocol.ActionRevealNextOwnDisc, nil, engine.RevealNextOwnDisc{}},
		{protocol.ActionRevealOpponentDisc, map[string]jsontext.Value{"target": jsontext.Value(`2`)}, engine.RevealOpponentDisc{Target: 2}},
		{protocol.ActionPickDiscToDiscard, map[string]jsontext.Value{"index": jsontext.Value(`1`)}, engine.PickDiscToDiscard{Index: 1}},
		{protocol.ActionChooseDiscToDiscard, map[string]jsontext.Value{"disc": jsontext.Value(`"skull"`)}, engine.ChooseDiscToDiscard{Disc: engine.Skull}},
		{protocol.ActionTakeLastChance, nil, engine.TakeLastChance{}},
		{protocol.ActionRefuseLastChance, nil, engine.RefuseLastChance{}},
		{protocol.ActionDesignateFirstPlayer, map[string]jsontext.Value{"player": jsontext.Value(`0`)}, engine.DesignateFirstPlayer{Player: 0}},
	}
	for _, tc := range cases {
		got, err := parseEngineAction(tc.name, tc.args)
		if err != nil {
			t.Fatalf("parseEngineAction(%q) error = %v", tc.name, err)
		}
		if got != tc.want {
			t.Errorf("parseEngineAction(%q) = %#v, want %#v", tc.name, got, tc.want)
		}
	}
}

func TestParseEngineActionErrors(t *testing.T) {
	if _, err := parseEngineAction("Unknown", nil); err == nil {
		t.Fatal("unknown action should fail")
	}
	badArgs := []struct {
		name string
		args map[string]jsontext.Value
	}{
		{protocol.ActionPlaceInitialDisc, nil},
		{protocol.ActionPlaceInitialDisc, map[string]jsontext.Value{"disc": jsontext.Value(`1`)}},
		{protocol.ActionPlaceDisc, map[string]jsontext.Value{"disc": jsontext.Value(`true`)}},
		{protocol.ActionStartChallenge, nil},
		{protocol.ActionStartChallenge, map[string]jsontext.Value{"n": jsontext.Value(`"3"`)}},
		{protocol.ActionBid, map[string]jsontext.Value{"k": jsontext.Value(`"3"`)}},
		{protocol.ActionRevealOpponentDisc, map[string]jsontext.Value{"target": jsontext.Value(`"1"`)}},
		{protocol.ActionPickDiscToDiscard, map[string]jsontext.Value{"index": jsontext.Value(`false`)}},
		{protocol.ActionChooseDiscToDiscard, map[string]jsontext.Value{"disc": jsontext.Value(`null`)}},
		{protocol.ActionDesignateFirstPlayer, map[string]jsontext.Value{"player": jsontext.Value(`1.5`)}},
	}
	for _, tc := range badArgs {
		if _, err := parseEngineAction(tc.name, tc.args); err == nil {
			t.Errorf("parseEngineAction(%q, %v) should fail", tc.name, tc.args)
		}
	}
}

func TestHasLegalActionName(t *testing.T) {
	actions := []engine.Action{
		engine.PlaceDisc{Disc: engine.Flower},
		engine.StartChallenge{N: 1},
	}
	if !hasLegalActionName(actions, protocol.ActionPlaceDisc) {
		t.Fatal("PlaceDisc should be found")
	}
	if !hasLegalActionName(actions, protocol.ActionStartChallenge) {
		t.Fatal("StartChallenge should be found")
	}
	if hasLegalActionName(actions, protocol.ActionPass) {
		t.Fatal("Pass should not be found")
	}
	if hasLegalActionName(nil, protocol.ActionPass) {
		t.Fatal("nil actions should not match")
	}
}
