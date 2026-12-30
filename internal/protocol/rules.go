package protocol

import (
	"encoding/json/jsontext"
)

const DoubleEliminationNextAfterChallenger = "next_after_challenger"

type Rules struct {
	LastChanceDisc               bool   `json:"last_chance_disc"`
	DoubleEliminationFirstPlayer string `json:"double_elimination_first_player"`
}

func DefaultRules() Rules {
	return Rules{DoubleEliminationFirstPlayer: DoubleEliminationNextAfterChallenger}
}

type RulesPatch struct {
	LastChanceDisc               *bool   `json:"last_chance_disc,omitempty"`
	DoubleEliminationFirstPlayer *string `json:"double_elimination_first_player,omitempty"`
}

func (p *RulesPatch) UnmarshalJSON(data []byte) error {
	parsed, err := decodeRulesPatch(data)
	if err != nil {
		return err
	}
	*p = parsed
	return nil
}

func decodeRulesPatch(raw jsontext.Value) (RulesPatch, error) {
	obj, err := decodeObjectRaw(raw, CodeInvalidRules, "rules")
	if err != nil {
		return RulesPatch{}, err
	}
	var patch RulesPatch
	for key, value := range obj {
		switch key {
		case "last_chance_disc":
			parsed, err := decodeBoolRaw(value)
			if err != nil {
				return RulesPatch{}, protocolError(CodeInvalidRules, "last_chance_disc must be a boolean")
			}
			patch.LastChanceDisc = &parsed
		case "double_elimination_first_player":
			parsed, err := decodeStringRaw(value)
			if err != nil || parsed != DoubleEliminationNextAfterChallenger {
				return RulesPatch{}, protocolError(CodeInvalidRules, "invalid double_elimination_first_player")
			}
			patch.DoubleEliminationFirstPlayer = &parsed
		default:
			return RulesPatch{}, protocolError(CodeInvalidRules, "unknown rules key %q", key)
		}
	}
	return patch, nil
}

func (p RulesPatch) Empty() bool {
	return p.LastChanceDisc == nil && p.DoubleEliminationFirstPlayer == nil
}

func (p RulesPatch) Apply(base Rules) (Rules, error) {
	effective := base
	if effective.DoubleEliminationFirstPlayer == "" {
		effective.DoubleEliminationFirstPlayer = DoubleEliminationNextAfterChallenger
	}
	if p.LastChanceDisc != nil {
		effective.LastChanceDisc = *p.LastChanceDisc
	}
	if p.DoubleEliminationFirstPlayer != nil {
		if *p.DoubleEliminationFirstPlayer != DoubleEliminationNextAfterChallenger {
			return Rules{}, protocolError(CodeInvalidRules, "invalid double_elimination_first_player")
		}
		effective.DoubleEliminationFirstPlayer = *p.DoubleEliminationFirstPlayer
	}
	return effective, nil
}

func decodeRules(raw jsontext.Value) (Rules, error) {
	obj, err := decodeObjectRaw(raw, CodeProtocolError, "rules")
	if err != nil {
		return Rules{}, err
	}
	if err := requireKeys(obj, "last_chance_disc", "double_elimination_first_player"); err != nil {
		return Rules{}, err
	}
	var rules Rules
	if rawLastChance, ok := obj["last_chance_disc"]; ok {
		parsed, err := decodeBoolRaw(rawLastChance)
		if err != nil {
			return Rules{}, protocolError(CodeProtocolError, "last_chance_disc must be a boolean")
		}
		rules.LastChanceDisc = parsed
	}
	rawElimination, _ := obj["double_elimination_first_player"]
	elimination, err := decodeStringRaw(rawElimination)
	if err != nil {
		return Rules{}, protocolError(CodeProtocolError, "double_elimination_first_player must be a string")
	}
	if elimination != DoubleEliminationNextAfterChallenger {
		return Rules{}, protocolError(CodeProtocolError, "invalid double_elimination_first_player")
	}
	rules.DoubleEliminationFirstPlayer = elimination
	return rules, nil
}
