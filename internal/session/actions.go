package session

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"

	"github.com/slythom/skulldo/internal/engine"
	"github.com/slythom/skulldo/internal/protocol"
)

func isKnownAction(name string) bool {
	switch name {
	case protocol.ActionPlaceInitialDisc, protocol.ActionPlaceDisc, protocol.ActionStartChallenge,
		protocol.ActionBid, protocol.ActionPass, protocol.ActionRevealNextOwnDisc,
		protocol.ActionRevealOpponentDisc, protocol.ActionPickDiscToDiscard,
		protocol.ActionChooseDiscToDiscard, protocol.ActionTakeLastChance,
		protocol.ActionRefuseLastChance, protocol.ActionDesignateFirstPlayer:
		return true
	default:
		return false
	}
}

func hasLegalActionName(actions []engine.Action, name string) bool {
	for _, action := range actions {
		if string(action.Name()) == name {
			return true
		}
	}
	return false
}

func parseEngineAction(name string, args map[string]jsontext.Value) (engine.Action, error) {
	switch name {
	case protocol.ActionPlaceInitialDisc:
		disc, err := parseDiscArg(args, "disc")
		if err != nil {
			return nil, err
		}
		return engine.PlaceInitialDisc{Disc: disc}, nil
	case protocol.ActionPlaceDisc:
		disc, err := parseDiscArg(args, "disc")
		if err != nil {
			return nil, err
		}
		return engine.PlaceDisc{Disc: disc}, nil
	case protocol.ActionStartChallenge:
		n, err := parseIntArg(args, "n")
		if err != nil {
			return nil, err
		}
		return engine.StartChallenge{N: n}, nil
	case protocol.ActionBid:
		k, err := parseIntArg(args, "k")
		if err != nil {
			return nil, err
		}
		return engine.Bid{K: k}, nil
	case protocol.ActionPass:
		return engine.Pass{}, nil
	case protocol.ActionRevealNextOwnDisc:
		return engine.RevealNextOwnDisc{}, nil
	case protocol.ActionRevealOpponentDisc:
		target, err := parseIntArg(args, "target")
		if err != nil {
			return nil, err
		}
		return engine.RevealOpponentDisc{Target: engine.PlayerID(target)}, nil
	case protocol.ActionPickDiscToDiscard:
		index, err := parseIntArg(args, "index")
		if err != nil {
			return nil, err
		}
		return engine.PickDiscToDiscard{Index: index}, nil
	case protocol.ActionChooseDiscToDiscard:
		disc, err := parseDiscArg(args, "disc")
		if err != nil {
			return nil, err
		}
		return engine.ChooseDiscToDiscard{Disc: disc}, nil
	case protocol.ActionTakeLastChance:
		return engine.TakeLastChance{}, nil
	case protocol.ActionRefuseLastChance:
		return engine.RefuseLastChance{}, nil
	case protocol.ActionDesignateFirstPlayer:
		player, err := parseIntArg(args, "player")
		if err != nil {
			return nil, err
		}
		return engine.DesignateFirstPlayer{Player: engine.PlayerID(player)}, nil
	default:
		return nil, fmt.Errorf("session: unknown action %q", name)
	}
}

func parseDiscArg(args map[string]jsontext.Value, key string) (engine.Disc, error) {
	raw, ok := args[key]
	if !ok {
		return "", fmt.Errorf("session: missing argument %q", key)
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil || text == "" {
		return "", fmt.Errorf("session: invalid argument %q", key)
	}
	return engine.Disc(text), nil
}

func parseIntArg(args map[string]jsontext.Value, key string) (int, error) {
	raw, ok := args[key]
	if !ok {
		return 0, fmt.Errorf("session: missing argument %q", key)
	}
	var value int
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0, fmt.Errorf("session: invalid argument %q", key)
	}
	return value, nil
}
