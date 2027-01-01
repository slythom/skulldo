package protocol

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
)

const (
	ActionPlaceInitialDisc     = "PlaceInitialDisc"
	ActionPlaceDisc            = "PlaceDisc"
	ActionStartChallenge       = "StartChallenge"
	ActionBid                  = "Bid"
	ActionPass                 = "Pass"
	ActionRevealNextOwnDisc    = "RevealNextOwnDisc"
	ActionRevealOpponentDisc   = "RevealOpponentDisc"
	ActionPickDiscToDiscard    = "PickDiscToDiscard"
	ActionChooseDiscToDiscard  = "ChooseDiscToDiscard"
	ActionTakeLastChance       = "TakeLastChance"
	ActionRefuseLastChance     = "RefuseLastChance"
	ActionDesignateFirstPlayer = "DesignateFirstPlayer"
)

func ValidateActionArgs(action string, args map[string]jsontext.Value) error {
	switch action {
	case ActionPlaceInitialDisc, ActionPlaceDisc:
		return validateDiscArg(action, args)
	case ActionStartChallenge:
		return validatePositiveIntArg(action, args, "n")
	case ActionBid:
		return validatePositiveIntArg(action, args, "k")
	case ActionPass, ActionRevealNextOwnDisc, ActionTakeLastChance, ActionRefuseLastChance:
		return validateNoArgs(action, args)
	case ActionRevealOpponentDisc:
		return validateNonNegativeIntArg(action, args, "target")
	case ActionPickDiscToDiscard:
		return validateNonNegativeIntArg(action, args, "index")
	case ActionChooseDiscToDiscard:
		return validateDiscArg(action, args)
	case ActionDesignateFirstPlayer:
		return validateNonNegativeIntArg(action, args, "player")
	default:
		return protocolError(CodeUnknownAction, "unknown action %q", action)
	}
}

func validateNoArgs(action string, args map[string]jsontext.Value) error {
	if len(args) != 0 {
		for key := range args {
			return protocolError(CodeInvalidArgs, "%s does not accept argument %q", action, key)
		}
	}
	return nil
}

func validateDiscArg(action string, args map[string]jsontext.Value) error {
	if err := validateOnlyArg(action, args, "disc"); err != nil {
		return err
	}
	raw, ok := args["disc"]
	if !ok {
		return protocolError(CodeInvalidArgs, "%s requires argument \"disc\"", action)
	}
	text, err := decodeStringRaw(raw)
	if err != nil {
		return protocolError(CodeInvalidArgs, "disc must be a string")
	}
	disc := Disc(text)
	if !validDisc(disc) {
		return protocolError(CodeInvalidArgs, "invalid disc %q", text)
	}
	return nil
}

func validatePositiveIntArg(action string, args map[string]jsontext.Value, name string) error {
	if err := validateOnlyArg(action, args, name); err != nil {
		return err
	}
	raw, ok := args[name]
	if !ok {
		return protocolError(CodeInvalidArgs, "%s requires argument %q", action, name)
	}
	value, err := decodeIntRaw(raw)
	if err != nil || value < 1 {
		return protocolError(CodeInvalidArgs, "%s argument %q must be a positive integer", action, name)
	}
	return nil
}

func validateNonNegativeIntArg(action string, args map[string]jsontext.Value, name string) error {
	if err := validateOnlyArg(action, args, name); err != nil {
		return err
	}
	raw, ok := args[name]
	if !ok {
		return protocolError(CodeInvalidArgs, "%s requires argument %q", action, name)
	}
	value, err := decodeIntRaw(raw)
	if err != nil || value < 0 {
		return protocolError(CodeInvalidArgs, "%s argument %q must be a non-negative integer", action, name)
	}
	return nil
}

func validateOnlyArg(action string, args map[string]jsontext.Value, allowed string) error {
	for key := range args {
		if key != allowed {
			return protocolError(CodeInvalidArgs, "%s does not accept argument %q", action, key)
		}
	}
	return nil
}

type ActionMessage struct {
	ID     string                    `json:"id,omitempty"`
	Action string                    `json:"action"`
	Args   map[string]jsontext.Value `json:"args,omitempty"`
}

func (m ActionMessage) Type() string      { return TypeAction }
func (m ActionMessage) RequestID() string { return m.ID }
func (m ActionMessage) ValidateArgs() error {
	return ValidateActionArgs(m.Action, m.Args)
}

func (m ActionMessage) MarshalJSON() ([]byte, error) {
	type wire struct {
		Type   string                    `json:"type"`
		ID     string                    `json:"id,omitempty"`
		Action string                    `json:"action"`
		Args   map[string]jsontext.Value `json:"args,omitempty"`
	}
	if m.Args == nil {
		m.Args = map[string]jsontext.Value{}
	}
	return json.Marshal(wire{Type: TypeAction, ID: m.ID, Action: m.Action, Args: m.Args})
}
