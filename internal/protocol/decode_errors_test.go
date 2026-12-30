package protocol

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strings"
	"testing"
)

func TestEventKindsAndUnknownHelpers(t *testing.T) {
	events := []Event{
		GameStarted{}, RoundStarted{}, InitialDiscPlaced{}, DiscPlaced{},
		ChallengeStarted{}, BidPlaced{}, Passed{}, BiddingEnded{}, DiscRevealed{},
		ChallengeSucceeded{}, ChallengeFailed{}, DiscDiscarded{}, PlayerEliminated{},
		LastChanceOffered{}, LastChanceTaken{}, LastChanceRefused{},
		FirstPlayerDesignated{}, RoundEnded{}, GameEnded{},
	}
	for _, ev := range events {
		if ev.Kind() == "" {
			t.Errorf("%T.Kind() is empty", ev)
		}
	}
	unknown := UnknownEvent{KindName: "Future", Raw: jsontext.Value(`{"kind":"Future"}`)}
	if unknown.Kind() != "Future" {
		t.Fatalf("UnknownEvent.Kind() = %q", unknown.Kind())
	}
	if _, err := (UnknownEvent{}).MarshalJSON(); err == nil {
		t.Fatal("empty UnknownEvent should fail to marshal")
	}
	if got := (UnknownMessage{TypeName: "future"}).Type(); got != "future" {
		t.Fatalf("UnknownMessage.Type() = %q", got)
	}
}

func TestEventDecodeErrors(t *testing.T) {
	cases := []struct {
		name    string
		payload string
	}{
		{"missing kind", `{}`},
		{"missing first_player", `{"kind":"GameStarted"}`},
		{"round missing number", `{"kind":"RoundStarted","first_player":0}`},
		{"round missing first", `{"kind":"RoundStarted","round_number":1}`},
		{"initial missing player", `{"kind":"InitialDiscPlaced"}`},
		{"disc placed missing player", `{"kind":"DiscPlaced"}`},
		{"challenge missing player", `{"kind":"ChallengeStarted","amount":1}`},
		{"challenge missing amount", `{"kind":"ChallengeStarted","player":1}`},
		{"bid missing amount", `{"kind":"BidPlaced","player":1}`},
		{"passed missing player", `{"kind":"Passed"}`},
		{"bidding ended missing challenger", `{"kind":"BiddingEnded","target":1}`},
		{"bidding ended missing target", `{"kind":"BiddingEnded","challenger":1}`},
		{"revealed missing challenger", `{"kind":"DiscRevealed","owner":1,"disc":"flower"}`},
		{"revealed missing owner", `{"kind":"DiscRevealed","challenger":1,"disc":"flower"}`},
		{"revealed missing disc", `{"kind":"DiscRevealed","challenger":1,"owner":2}`},
		{"revealed invalid disc", `{"kind":"DiscRevealed","challenger":1,"owner":2,"disc":"bogus"}`},
		{"succeeded missing challenger", `{"kind":"ChallengeSucceeded","target":1}`},
		{"succeeded missing target", `{"kind":"ChallengeSucceeded","challenger":1}`},
		{"failed missing challenger", `{"kind":"ChallengeFailed","skull_owner":1}`},
		{"failed missing owner", `{"kind":"ChallengeFailed","challenger":1}`},
		{"discarded missing player", `{"kind":"DiscDiscarded"}`},
		{"discarded disc wrong type", `{"kind":"DiscDiscarded","player":1,"disc":1}`},
		{"discarded invalid disc", `{"kind":"DiscDiscarded","player":1,"disc":"bogus"}`},
		{"eliminated missing player", `{"kind":"PlayerEliminated","reason":"forfeit"}`},
		{"eliminated missing reason", `{"kind":"PlayerEliminated","player":1}`},
		{"eliminated invalid reason", `{"kind":"PlayerEliminated","player":1,"reason":"bogus"}`},
		{"last chance offered missing player", `{"kind":"LastChanceOffered"}`},
		{"last chance taken missing player", `{"kind":"LastChanceTaken"}`},
		{"last chance refused missing player", `{"kind":"LastChanceRefused"}`},
		{"designated missing by", `{"kind":"FirstPlayerDesignated","player":1}`},
		{"designated missing player", `{"kind":"FirstPlayerDesignated","by":1}`},
		{"round ended missing number", `{"kind":"RoundEnded","result":"aborted","next_first_player":null}`},
		{"round ended invalid result", `{"kind":"RoundEnded","round_number":1,"result":"bogus","next_first_player":null}`},
		{"round ended missing next", `{"kind":"RoundEnded","round_number":1,"result":"aborted"}`},
		{"round ended bad next", `{"kind":"RoundEnded","round_number":1,"result":"aborted","next_first_player":"x"}`},
		{"game ended missing winner", `{"kind":"GameEnded","reason":"draw"}`},
		{"game ended invalid reason", `{"kind":"GameEnded","winner":null,"reason":"bogus"}`},
		{"game ended bad winner", `{"kind":"GameEnded","winner":"x","reason":"draw"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeServer([]byte(`{"type":"event","seq":1,"event":` + tc.payload + `}`))
			if err == nil {
				t.Fatal("DecodeServer() should fail")
			}
			if code, ok := ErrorCodeOf(err); !ok || code != CodeProtocolError {
				t.Fatalf("error = %v (code %q ok=%v)", err, code, ok)
			}
		})
	}

	_, err := DecodeServer([]byte(`{"type":"event","seq":"1","event":{"kind":"Passed","player":1}}`))
	if err == nil {
		t.Fatal("invalid seq should fail")
	}
	_, err = DecodeServer([]byte(`{"type":"event","seq":1}`))
	if err == nil {
		t.Fatal("missing event should fail")
	}
	_, err = DecodeServer([]byte(`{"type":"event","seq":1,"event":[]}`))
	if err == nil {
		t.Fatal("non-object event should fail")
	}
}

func TestAdditionalClientDecodeErrors(t *testing.T) {
	cases := []struct {
		name  string
		input string
		code  ErrorCode
	}{
		{"register missing username", `{"type":"register","email":"a@b.com","password":"password1"}`, CodeProtocolError},
		{"register missing email", `{"type":"register","username":"alice","password":"password1"}`, CodeProtocolError},
		{"register missing password", `{"type":"register","username":"alice","email":"a@b.com"}`, CodeProtocolError},
		{"login missing identifier", `{"type":"login","password":"password1"}`, CodeProtocolError},
		{"login missing password", `{"type":"login","identifier":"alice"}`, CodeProtocolError},
		{"request reset missing email", `{"type":"request_password_reset"}`, CodeProtocolError},
		{"reset missing token", `{"type":"reset_password","new_password":"password1"}`, CodeProtocolError},
		{"reset missing new password", `{"type":"reset_password","token":"t"}`, CodeProtocolError},
		{"join missing code", `{"type":"join_room"}`, CodeProtocolError},
		{"create rules wrong bool", `{"type":"create_room","rules":{"last_chance_disc":1}}`, CodeInvalidRules},
		{"create rules not object", `{"type":"create_room","rules":null}`, CodeInvalidRules},
		{"update rules null", `{"type":"update_room","rules":null}`, CodeInvalidRules},
		{"start first null", `{"type":"start_game","first_player":null}`, CodeProtocolError},
		{"action args string", `{"type":"action","action":"Pass","args":"x"}`, CodeInvalidArgs},
		{"action action number", `{"type":"action","action":1}`, CodeProtocolError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeClient([]byte(tc.input))
			if err == nil {
				t.Fatal("DecodeClient() should fail")
			}
			if code, ok := ErrorCodeOf(err); !ok || code != tc.code {
				t.Fatalf("error = %v (code %q ok=%v), want %q", err, code, ok, tc.code)
			}
		})
	}
}

func TestAdditionalServerDecodeErrors(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		{"welcome missing protocol", `{"type":"welcome","account":null}`},
		{"welcome account not object", `{"type":"welcome","protocol":1,"account":[]}`},
		{"welcome account missing username", `{"type":"welcome","protocol":1,"account":{"email":"a@b.com"}}`},
		{"welcome account missing email", `{"type":"welcome","protocol":1,"account":{"username":"alice"}}`},
		{"session missing account", `{"type":"session"}`},
		{"session token wrong type", `{"type":"session","account":null,"token":1}`},
		{"room missing room", `{"type":"room"}`},
		{"room not object", `{"type":"room","room":[]}`},
		{"room missing code", `{"type":"room","room":{"state":"LOBBY","host":0,"players":[],"rules":{"last_chance_disc":false,"double_elimination_first_player":"next_after_challenger"}}}`},
		{"room missing state", `{"type":"room","room":{"code":"K7M2QX","host":0,"players":[],"rules":{"last_chance_disc":false,"double_elimination_first_player":"next_after_challenger"}}}`},
		{"room missing host", `{"type":"room","room":{"code":"K7M2QX","state":"LOBBY","players":[],"rules":{"last_chance_disc":false,"double_elimination_first_player":"next_after_challenger"}}}`},
		{"room players not array", `{"type":"room","room":{"code":"K7M2QX","state":"LOBBY","host":0,"players":{},"rules":{"last_chance_disc":false,"double_elimination_first_player":"next_after_challenger"}}}`},
		{"room player not object", `{"type":"room","room":{"code":"K7M2QX","state":"LOBBY","host":0,"players":[1],"rules":{"last_chance_disc":false,"double_elimination_first_player":"next_after_challenger"}}}`},
		{"room player missing id", `{"type":"room","room":{"code":"K7M2QX","state":"LOBBY","host":0,"players":[{"username":"a","connected":true}],"rules":{"last_chance_disc":false,"double_elimination_first_player":"next_after_challenger"}}}`},
		{"room player missing username", `{"type":"room","room":{"code":"K7M2QX","state":"LOBBY","host":0,"players":[{"id":0,"connected":true}],"rules":{"last_chance_disc":false,"double_elimination_first_player":"next_after_challenger"}}}`},
		{"room player missing connected", `{"type":"room","room":{"code":"K7M2QX","state":"LOBBY","host":0,"players":[{"id":0,"username":"a"}],"rules":{"last_chance_disc":false,"double_elimination_first_player":"next_after_challenger"}}}`},
		{"room player connected wrong", `{"type":"room","room":{"code":"K7M2QX","state":"LOBBY","host":0,"players":[{"id":0,"username":"a","connected":1}],"rules":{"last_chance_disc":false,"double_elimination_first_player":"next_after_challenger"}}}`},
		{"room missing rules", `{"type":"room","room":{"code":"K7M2QX","state":"LOBBY","host":0,"players":[]}}`},
		{"room rules not object", `{"type":"room","room":{"code":"K7M2QX","state":"LOBBY","host":0,"players":[],"rules":[]}}`},
		{"room rules missing keys", `{"type":"room","room":{"code":"K7M2QX","state":"LOBBY","host":0,"players":[],"rules":{}}}`},
		{"room rules bad bool", `{"type":"room","room":{"code":"K7M2QX","state":"LOBBY","host":0,"players":[],"rules":{"last_chance_disc":"x","double_elimination_first_player":"next_after_challenger"}}}`},
		{"room rules bad string", `{"type":"room","room":{"code":"K7M2QX","state":"LOBBY","host":0,"players":[],"rules":{"last_chance_disc":false,"double_elimination_first_player":1}}}`},
		{"room_left missing reason", `{"type":"room_left"}`},
		{"view missing view", `{"type":"view","seq":1}`},
		{"view missing table", `{"type":"view","seq":1,"view":{"state":"ROUND_PREP","round_number":1,"first_player":0,"expected_actors":[],"winner":null,"end_reason":null,"players":[],"self":{"player_id":0,"hand":[],"legal_actions":[]}}}`},
		{"view missing self", `{"type":"view","seq":1,"view":{"state":"ROUND_PREP","round_number":1,"first_player":0,"expected_actors":[],"winner":null,"end_reason":null,"players":[],"table":{"total_discs_on_mats":0,"challenger":null,"target":null,"revealed":[],"bidding":null,"penalty":null,"last_chance":{"enabled":false,"status":"disabled","holder":null}}}}`},
		{"view table missing last chance key", `{"type":"view","seq":1,"view":{"state":"ROUND_PREP","round_number":1,"first_player":0,"expected_actors":[],"winner":null,"end_reason":null,"players":[],"table":{"total_discs_on_mats":0,"challenger":null,"target":null,"revealed":[],"bidding":null,"penalty":null,"last_chance":{"enabled":false,"status":"disabled"}},"self":{"player_id":0,"hand":[],"legal_actions":[]}}}`},
		{"view invalid revealed disc", `{"type":"view","seq":1,"view":{"state":"REVEAL_OWN","round_number":1,"first_player":0,"expected_actors":[0],"winner":null,"end_reason":null,"players":[],"table":{"total_discs_on_mats":0,"challenger":0,"target":1,"revealed":[{"player":0,"disc":"bogus"}],"bidding":null,"penalty":null,"last_chance":{"enabled":false,"status":"disabled","holder":null}},"self":{"player_id":0,"hand":[],"legal_actions":[]}}}`},
		{"view invalid hand disc", `{"type":"view","seq":1,"view":{"state":"ROUND_PREP","round_number":1,"first_player":0,"expected_actors":[0],"winner":null,"end_reason":null,"players":[],"table":{"total_discs_on_mats":0,"challenger":null,"target":null,"revealed":[],"bidding":null,"penalty":null,"last_chance":{"enabled":false,"status":"disabled","holder":null}},"self":{"player_id":0,"hand":["bogus"],"legal_actions":[]}}}`},
		{"error missing code", `{"type":"error","message":"x"}`},
		{"error code wrong type", `{"type":"error","code":1,"message":"x"}`},
		{"error id wrong type", `{"type":"error","id":1,"code":"INTERNAL_ERROR","message":"x"}`},
		{"pong bad id", `{"type":"pong","id":1}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeServer([]byte(tc.input))
			if err == nil {
				t.Fatal("DecodeServer() should fail")
			}
			if _, ok := ErrorCodeOf(err); !ok {
				t.Fatalf("non-protocol error: %T %v", err, err)
			}
		})
	}
}

func TestRulesPatchHelpers(t *testing.T) {
	var patch RulesPatch
	if err := json.Unmarshal([]byte(`{"last_chance_disc":true,"double_elimination_first_player":"next_after_challenger"}`), &patch); err != nil {
		t.Fatalf("UnmarshalJSON() error = %v", err)
	}
	if patch.Empty() || patch.LastChanceDisc == nil || !*patch.LastChanceDisc {
		t.Fatalf("patch = %+v", patch)
	}
	if (RulesPatch{}).Empty() != true {
		t.Fatal("zero RulesPatch should be empty")
	}
	if err := json.Unmarshal([]byte(`{"unknown":true}`), &patch); err == nil {
		t.Fatal("UnmarshalJSON() unknown key should fail")
	}

	applied, err := patch.Apply(Rules{})
	if err != nil || !applied.LastChanceDisc || applied.DoubleEliminationFirstPlayer != DoubleEliminationNextAfterChallenger {
		t.Fatalf("Apply() = %+v, %v", applied, err)
	}
	applied, err = (RulesPatch{}).Apply(Rules{LastChanceDisc: true, DoubleEliminationFirstPlayer: DoubleEliminationNextAfterChallenger})
	if err != nil || !applied.LastChanceDisc {
		t.Fatalf("Apply(empty) = %+v, %v", applied, err)
	}
	bad := "other"
	if _, err := (RulesPatch{DoubleEliminationFirstPlayer: &bad}).Apply(DefaultRules()); err == nil {
		t.Fatal("Apply(invalid) should fail")
	}

	for _, raw := range []string{`[]`, `{}`, `{"last_chance_disc":"x","double_elimination_first_player":"next_after_challenger"}`, `{"last_chance_disc":false,"double_elimination_first_player":1}`, `{"last_chance_disc":false,"double_elimination_first_player":"other"}`} {
		if _, err := decodeRules(jsontext.Value(raw)); err == nil {
			t.Errorf("decodeRules(%s) should fail", raw)
		}
	}
}

func TestEventSequenceOrderingHelpers(t *testing.T) {
	// Event messages preserve the envelope ordering: type, seq, event.
	raw := mustMarshal(t, EventMessage{Seq: 3, Event: Passed{Player: 1}})
	if !strings.HasPrefix(string(raw), `{"type":"event","seq":3,"event":{"kind":"Passed"`) {
		t.Fatalf("event JSON = %s", raw)
	}
	if _, err := DecodeServer([]byte(`{"type":"event","seq":3,"event":{"kind":"UnknownKind"}}`)); err != nil {
		t.Fatalf("unknown event kind should decode: %v", err)
	}
}
