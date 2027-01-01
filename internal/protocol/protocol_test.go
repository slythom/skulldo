package protocol

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func mustMarshal(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("json.Marshal(%T) error = %v", value, err)
	}
	return raw
}

func assertJSONEqual(t *testing.T, got, want []byte) {
	t.Helper()
	var gotAny, wantAny any
	if err := json.Unmarshal(got, &gotAny); err != nil {
		t.Fatalf("invalid got JSON %s: %v", got, err)
	}
	if err := json.Unmarshal(want, &wantAny); err != nil {
		t.Fatalf("invalid want JSON %s: %v", want, err)
	}
	if !reflect.DeepEqual(gotAny, wantAny) {
		t.Fatalf("JSON mismatch:\n got: %s\nwant: %s", got, want)
	}
}

func TestErrorCatalogAndMessages(t *testing.T) {
	seen := map[ErrorCode]bool{}
	for _, code := range allErrorCodes {
		if code == "" || seen[code] {
			t.Fatalf("invalid or duplicate error code %q", code)
		}
		seen[code] = true
		msg := NewError("req-1", code, "message", map[string]any{"k": "v"})
		if msg.Error() != string(code)+": message" {
			t.Fatalf("ErrorMessage.Error() = %q", msg.Error())
		}
		raw := mustMarshal(t, msg)
		decoded, err := DecodeServer(raw)
		if err != nil {
			t.Fatalf("DecodeServer(%s) error = %v", raw, err)
		}
		errMsg, ok := decoded.(*ErrorMessage)
		if !ok || errMsg.ID != "req-1" || errMsg.Code != code || errMsg.Message != "message" {
			t.Fatalf("decoded error = %#v", decoded)
		}
		assertJSONEqual(t, mustMarshal(t, errMsg), raw)
	}

	plain := ErrorMessage{Code: CodeProtocolError}
	if plain.Error() != string(CodeProtocolError) {
		t.Fatalf("plain error = %q", plain.Error())
	}
	wrapped := errors.Join(errors.New("other"), NewError("", CodeInvalidArgs, "bad args", nil))
	if code, ok := ErrorCodeOf(wrapped); !ok || code != CodeInvalidArgs {
		t.Fatalf("ErrorCodeOf() = %q, %v", code, ok)
	}
	if _, ok := ErrorCodeOf(errors.New("other")); ok {
		t.Fatal("ErrorCodeOf should be false for non-protocol error")
	}
	if attached := attachErrorID(NewError("", CodeProtocolError, "x", nil), "req"); attached.(*ErrorMessage).ID != "req" {
		t.Fatal("attachErrorID did not set id")
	}
	if attachErrorID(nil, "req") != nil || attachErrorID(NewError("existing", CodeProtocolError, "x", nil), "req").(*ErrorMessage).ID != "existing" {
		t.Fatal("attachErrorID edge cases")
	}
}

func TestClientMessageRoundTrip(t *testing.T) {
	cases := []ClientMessage{
		Hello{ID: "c-1", Protocol: 1, Token: "opaque-token"},
		Hello{Protocol: 1},
		Register{ID: "c-2", Username: "alice", Email: "alice@example.com", Password: "correct-horse-battery"},
		Login{ID: "c-3", Identifier: "alice@example.com", Password: "correct-horse-battery"},
		Logout{ID: "c-4"},
		RequestPasswordReset{ID: "c-5", Email: "alice@example.com"},
		ResetPassword{ID: "c-6", Token: "reset-token", NewPassword: "new-password-123"},
		CreateRoom{ID: "c-7"},
		CreateRoom{ID: "c-8", Rules: &RulesPatch{LastChanceDisc: new(true)}},
		JoinRoom{ID: "c-9", Code: "K7M2QX"},
		LeaveRoom{ID: "c-10"},
		UpdateRoom{ID: "c-11", Rules: RulesPatch{LastChanceDisc: new(false), DoubleEliminationFirstPlayer: new(DoubleEliminationNextAfterChallenger)}},
		UpdateRoom{ID: "c-12", Rules: RulesPatch{}},
		KickPlayer{ID: "c-13", PlayerID: 2},
		StartGame{ID: "c-14"},
		StartGame{ID: "c-15", FirstPlayer: new(1)},
		ActionMessage{ID: "c-16", Action: ActionStartChallenge, Args: map[string]jsontext.Value{"n": jsontext.Value(`3`)}},
		ActionMessage{ID: "c-17", Action: ActionPass},
		Forfeit{ID: "c-18"},
		Ping{ID: "p-1"},
		Pong{},
	}
	for _, original := range cases {
		raw := mustMarshal(t, original)
		decoded, err := DecodeClient(raw)
		if err != nil {
			t.Errorf("DecodeClient(%s) error = %v", raw, err)
			continue
		}
		if decoded.Type() != original.Type() || decoded.RequestID() != original.RequestID() {
			t.Errorf("decoded metadata = %q/%q, want %q/%q", decoded.Type(), decoded.RequestID(), original.Type(), original.RequestID())
		}
		assertJSONEqual(t, mustMarshal(t, decoded), raw)
	}

	// Unknown top-level fields are ignored.
	msg, err := DecodeClient([]byte(`{"type":"hello","protocol":1,"future_field":true}`))
	if err != nil {
		t.Fatalf("unknown top-level field error = %v", err)
	}
	if hello, ok := msg.(Hello); !ok || hello.Protocol != 1 {
		t.Fatalf("decoded hello = %#v", msg)
	}
}

func TestServerMessageRoundTrip(t *testing.T) {
	view := sampleView()
	events := []Event{
		GameStarted{FirstPlayer: 0},
		RoundStarted{RoundNumber: 1, FirstPlayer: 0},
		InitialDiscPlaced{Player: 1},
		DiscPlaced{Player: 1},
		ChallengeStarted{Player: 1, Amount: 3},
		BidPlaced{Player: 2, Amount: 4},
		Passed{Player: 0},
		BiddingEnded{Challenger: 2, Target: 4},
		DiscRevealed{Challenger: 2, Owner: 1, Disc: DiscSkull},
		ChallengeSucceeded{Challenger: 2, Target: 4},
		ChallengeFailed{Challenger: 2, SkullOwner: 1},
		DiscDiscarded{Player: 2},
		DiscDiscarded{Player: 2, Disc: new(DiscSkull)},
		PlayerEliminated{Player: 1, Reason: "lone_skull"},
		LastChanceOffered{Player: 2},
		LastChanceTaken{Player: 2},
		LastChanceRefused{Player: 2},
		FirstPlayerDesignated{By: 2, Player: 0},
		RoundEnded{RoundNumber: 1, Result: "challenge_failed", NextFirstPlayer: new(0)},
		RoundEnded{RoundNumber: 1, Result: "aborted", NextFirstPlayer: nil},
		GameEnded{Winner: new(1), Reason: "challenges_won"},
		GameEnded{Winner: nil, Reason: "draw"},
	}
	messages := []ServerMessage{
		Welcome{Protocol: 1, Account: &Account{Username: "alice", Email: "alice@example.com"}},
		Welcome{Protocol: 1, Account: nil},
		Session{Account: &Account{Username: "alice", Email: "alice@example.com"}, Token: "opaque-token"},
		Session{Account: nil},
		PasswordResetRequested{},
		PasswordReset{},
		RoomMessage{Room: RoomView{
			Code: "K7M2QX", State: "LOBBY", Host: 0,
			Players: []RoomPlayer{{ID: 0, Username: "alice", Connected: true}, {ID: 1, Username: "bob", Connected: false}},
			Rules:   DefaultRules(),
		}},
		RoomLeft{Reason: RoomLeftReasonLeft},
		RoomLeft{Reason: RoomLeftReasonKicked},
		RoomLeft{Reason: RoomLeftReasonRoomClosed},
		ViewMessage{Seq: 7, View: view},
		ErrorMessage{ID: "c-42", Code: CodeIllegalAction, Message: "illegal", Details: map[string]any{"state": "ROUND_PREP"}},
		ErrorMessage{Code: CodeInternalError, Message: "boom"},
		Ping{ID: "s-1"},
		Pong{},
	}
	for _, ev := range events {
		messages = append(messages, EventMessage{Seq: 7, Event: ev})
	}
	for _, original := range messages {
		raw := mustMarshal(t, original)
		decoded, err := DecodeServer(raw)
		if err != nil {
			t.Errorf("DecodeServer(%s) error = %v", raw, err)
			continue
		}
		if decoded.Type() != original.Type() {
			t.Errorf("decoded type = %q, want %q", decoded.Type(), original.Type())
		}
		assertJSONEqual(t, mustMarshal(t, decoded), raw)
	}

	unknown := UnknownMessage{TypeName: "future_message", Raw: jsontext.Value(`{"type":"future_message","x":1}`)}
	raw := mustMarshal(t, unknown)
	decoded, err := DecodeServer(raw)
	if err != nil {
		t.Fatalf("DecodeServer(unknown) error = %v", err)
	}
	unknownDecoded, ok := decoded.(UnknownMessage)
	if !ok || unknownDecoded.TypeName != "future_message" {
		t.Fatalf("unknown decoded = %#v", decoded)
	}
	assertJSONEqual(t, mustMarshal(t, unknownDecoded), raw)
}

func sampleView() View {
	return View{
		State:          "BIDDING",
		RoundNumber:    1,
		FirstPlayer:    0,
		ExpectedActors: []int{2},
		Winner:         nil,
		EndReason:      nil,
		Players: []PlayerView{
			{ID: 0, Username: "alice", StackCount: 2, HandCount: 2},
			{ID: 1, Username: "bob", StackCount: 2, HandCount: 2},
			{ID: 2, Username: "carol", StackCount: 1, HandCount: 3},
		},
		Table: TableView{
			TotalDiscsOnMats: 5,
			Challenger:       nil,
			Target:           nil,
			Revealed:         []RevealedDisc{},
			Bidding:          &BiddingView{CurrentBid: 3, CurrentBidder: 1, Passed: []int{0}},
			Penalty:          nil,
			LastChance:       LastChanceView{Enabled: false, Status: "disabled", Holder: nil},
		},
		Self: SelfView{
			PlayerID: 2,
			Hand:     []Disc{DiscFlower, DiscFlower, DiscSkull},
			LegalActions: []LegalAction{
				{Action: ActionBid, Args: map[string]ArgConstraint{"k": {Min: new(4), Max: new(5)}}},
				{Action: ActionPass, Args: map[string]ArgConstraint{}},
			},
		},
	}
}

func TestClientDecodeErrors(t *testing.T) {
	longID := strings.Repeat("a", 65)
	cases := []struct {
		name     string
		input    string
		wantCode ErrorCode
	}{
		{"invalid json", `{`, CodeProtocolError},
		{"array", `[]`, CodeProtocolError},
		{"missing type", `{}`, CodeProtocolError},
		{"unknown type", `{"type":"future"}`, CodeProtocolError},
		{"hello missing protocol", `{"type":"hello"}`, CodeProtocolError},
		{"hello protocol string", `{"type":"hello","protocol":"1"}`, CodeProtocolError},
		{"hello token number", `{"type":"hello","protocol":1,"token":1}`, CodeProtocolError},
		{"register missing password", `{"type":"register","username":"a","email":"a@b.com"}`, CodeProtocolError},
		{"login wrong type", `{"type":"login","identifier":1,"password":"x"}`, CodeProtocolError},
		{"id empty", `{"type":"hello","id":"","protocol":1}`, CodeProtocolError},
		{"id too long", `{"type":"hello","id":"` + longID + `","protocol":1}`, CodeProtocolError},
		{"id wrong type", `{"type":"hello","id":1,"protocol":1}`, CodeProtocolError},
		{"create rules unknown", `{"type":"create_room","rules":{"lone_skull_elimination":false}}`, CodeInvalidRules},
		{"create rules wrong type", `{"type":"create_room","rules":{"last_chance_disc":"yes"}}`, CodeInvalidRules},
		{"create rules bad enum", `{"type":"create_room","rules":{"double_elimination_first_player":"other"}}`, CodeInvalidRules},
		{"create rules not object", `{"type":"create_room","rules":[]}`, CodeInvalidRules},
		{"update rules missing", `{"type":"update_room"}`, CodeProtocolError},
		{"kick missing player", `{"type":"kick_player"}`, CodeProtocolError},
		{"kick player string", `{"type":"kick_player","player_id":"0"}`, CodeProtocolError},
		{"start first string", `{"type":"start_game","first_player":"0"}`, CodeProtocolError},
		{"action missing action", `{"type":"action"}`, CodeProtocolError},
		{"action args array", `{"type":"action","action":"Pass","args":[]}`, CodeInvalidArgs},
		{"action args null", `{"type":"action","action":"Pass","args":null}`, CodeInvalidArgs},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeClient([]byte(tc.input))
			if err == nil {
				t.Fatal("DecodeClient() should fail")
			}
			code, ok := ErrorCodeOf(err)
			if !ok || code != tc.wantCode {
				t.Fatalf("error = %v (code %q ok=%v), want %q", err, code, ok, tc.wantCode)
			}
		})
	}

	_, err := DecodeClient([]byte(`{"type":"hello","id":"c-1"}`))
	protoErr, ok := errors.AsType[*ErrorMessage](err)
	if !ok || protoErr.ID != "c-1" {
		t.Fatalf("id not propagated to error: %#v", err)
	}
}

func TestValidateActionArgs(t *testing.T) {
	rawInt := func(n int) jsontext.Value { b, _ := json.Marshal(n); return b }
	rawString := func(s string) jsontext.Value { b, _ := json.Marshal(s); return b }

	valid := []struct {
		action string
		args   map[string]jsontext.Value
	}{
		{ActionPlaceInitialDisc, map[string]jsontext.Value{"disc": rawString("flower")}},
		{ActionPlaceDisc, map[string]jsontext.Value{"disc": rawString("last_chance")}},
		{ActionStartChallenge, map[string]jsontext.Value{"n": rawInt(1)}},
		{ActionBid, map[string]jsontext.Value{"k": rawInt(4)}},
		{ActionPass, nil},
		{ActionRevealNextOwnDisc, map[string]jsontext.Value{}},
		{ActionRevealOpponentDisc, map[string]jsontext.Value{"target": rawInt(0)}},
		{ActionPickDiscToDiscard, map[string]jsontext.Value{"index": rawInt(0)}},
		{ActionChooseDiscToDiscard, map[string]jsontext.Value{"disc": rawString("skull")}},
		{ActionTakeLastChance, nil},
		{ActionRefuseLastChance, nil},
		{ActionDesignateFirstPlayer, map[string]jsontext.Value{"player": rawInt(2)}},
	}
	for _, tc := range valid {
		if err := ValidateActionArgs(tc.action, tc.args); err != nil {
			t.Errorf("ValidateActionArgs(%s, %v) error = %v", tc.action, tc.args, err)
		}
		msg := ActionMessage{Action: tc.action, Args: tc.args}
		if err := msg.ValidateArgs(); err != nil {
			t.Errorf("ActionMessage.ValidateArgs(%s) error = %v", tc.action, err)
		}
	}

	invalid := []struct {
		name     string
		action   string
		args     map[string]jsontext.Value
		wantCode ErrorCode
	}{
		{"unknown action", "Nope", nil, CodeUnknownAction},
		{"forfeit is not an action", "Forfeit", nil, CodeUnknownAction},
		{"missing disc", ActionPlaceDisc, nil, CodeInvalidArgs},
		{"invalid disc", ActionPlaceDisc, map[string]jsontext.Value{"disc": rawString("bogus")}, CodeInvalidArgs},
		{"disc wrong type", ActionPlaceDisc, map[string]jsontext.Value{"disc": rawInt(1)}, CodeInvalidArgs},
		{"extra arg", ActionPlaceDisc, map[string]jsontext.Value{"disc": rawString("flower"), "x": rawInt(1)}, CodeInvalidArgs},
		{"start challenge zero", ActionStartChallenge, map[string]jsontext.Value{"n": rawInt(0)}, CodeInvalidArgs},
		{"bid negative", ActionBid, map[string]jsontext.Value{"k": rawInt(-1)}, CodeInvalidArgs},
		{"pass with args", ActionPass, map[string]jsontext.Value{"n": rawInt(1)}, CodeInvalidArgs},
		{"target negative", ActionRevealOpponentDisc, map[string]jsontext.Value{"target": rawInt(-1)}, CodeInvalidArgs},
		{"index wrong type", ActionPickDiscToDiscard, map[string]jsontext.Value{"index": rawString("0")}, CodeInvalidArgs},
		{"choose missing disc", ActionChooseDiscToDiscard, nil, CodeInvalidArgs},
		{"designate missing player", ActionDesignateFirstPlayer, nil, CodeInvalidArgs},
	}
	for _, tc := range invalid {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateActionArgs(tc.action, tc.args)
			if err == nil {
				t.Fatal("ValidateActionArgs() should fail")
			}
			code, ok := ErrorCodeOf(err)
			if !ok || code != tc.wantCode {
				t.Fatalf("error = %v (code %q), want %q", err, code, tc.wantCode)
			}
		})
	}
}

func TestServerDecodeErrorsAndCompatibility(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantCode ErrorCode
	}{
		{"invalid json", `{`, CodeProtocolError},
		{"missing type", `{}`, CodeProtocolError},
		{"welcome missing account", `{"type":"welcome","protocol":1}`, CodeProtocolError},
		{"welcome account missing email", `{"type":"welcome","protocol":1,"account":{"username":"alice"}}`, CodeProtocolError},
		{"session token number", `{"type":"session","account":null,"token":1}`, CodeProtocolError},
		{"room missing players", `{"type":"room","room":{"code":"K7M2QX","state":"LOBBY","host":0,"rules":{"last_chance_disc":false,"double_elimination_first_player":"next_after_challenger"}}}`, CodeProtocolError},
		{"room invalid player", `{"type":"room","room":{"code":"K7M2QX","state":"LOBBY","host":0,"players":[{"id":0,"username":"alice"}],"rules":{"last_chance_disc":false,"double_elimination_first_player":"next_after_challenger"}}}`, CodeProtocolError},
		{"room invalid rules", `{"type":"room","room":{"code":"K7M2QX","state":"LOBBY","host":0,"players":[],"rules":{"last_chance_disc":false,"double_elimination_first_player":"other"}}}`, CodeProtocolError},
		{"room_left invalid reason", `{"type":"room_left","reason":"bogus"}`, CodeProtocolError},
		{"view missing state", `{"type":"view","seq":1,"view":{}}`, CodeProtocolError},
		{"view missing table key", `{"type":"view","seq":1,"view":{"state":"ROUND_PREP","round_number":1,"first_player":0,"expected_actors":[],"winner":null,"end_reason":null,"players":[],"table":{},"self":{"player_id":0,"hand":[],"legal_actions":[]}}}`, CodeProtocolError},
		{"event missing kind", `{"type":"event","seq":1,"event":{}}`, CodeProtocolError},
		{"event bad disc", `{"type":"event","seq":1,"event":{"kind":"DiscRevealed","challenger":1,"owner":2,"disc":"bogus"}}`, CodeProtocolError},
		{"event bad result", `{"type":"event","seq":1,"event":{"kind":"RoundEnded","round_number":1,"result":"bogus","next_first_player":null}}`, CodeProtocolError},
		{"event bad reason", `{"type":"event","seq":1,"event":{"kind":"GameEnded","winner":null,"reason":"bogus"}}`, CodeProtocolError},
		{"event missing payload field", `{"type":"event","seq":1,"event":{"kind":"DiscPlaced"}}`, CodeProtocolError},
		{"error missing message", `{"type":"error","code":"INTERNAL_ERROR"}`, CodeProtocolError},
		{"error details not object", `{"type":"error","code":"INTERNAL_ERROR","message":"x","details":[]}`, CodeProtocolError},
		{"ping bad id", `{"type":"ping","id":1}`, CodeProtocolError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := DecodeServer([]byte(tc.input))
			if err == nil {
				t.Fatal("DecodeServer() should fail")
			}
			code, ok := ErrorCodeOf(err)
			if !ok || code != tc.wantCode {
				t.Fatalf("error = %v (code %q ok=%v), want %q", err, code, ok, tc.wantCode)
			}
		})
	}

	// Unknown server message type and unknown event kind are tolerated for forward compatibility.
	msg, err := DecodeServer([]byte(`{"type":"future_message","x":1}`))
	if err != nil {
		t.Fatalf("unknown server message error = %v", err)
	}
	if _, ok := msg.(UnknownMessage); !ok {
		t.Fatalf("unknown server message = %#v", msg)
	}
	msg, err = DecodeServer([]byte(`{"type":"event","seq":2,"event":{"kind":"FutureEvent","x":1}}`))
	if err != nil {
		t.Fatalf("unknown event error = %v", err)
	}
	eventMsg, ok := msg.(EventMessage)
	if !ok {
		t.Fatalf("event message = %#v", msg)
	}
	unknownEvent, ok := eventMsg.Event.(UnknownEvent)
	if !ok || unknownEvent.KindName != "FutureEvent" {
		t.Fatalf("unknown event = %#v", eventMsg.Event)
	}
	assertJSONEqual(t, mustMarshal(t, unknownEvent), []byte(`{"kind":"FutureEvent","x":1}`))

	// Unknown fields in server messages are ignored.
	msg, err = DecodeServer([]byte(`{"type":"ping","id":"p","future":true}`))
	if err != nil {
		t.Fatalf("unknown server field error = %v", err)
	}
	if ping, ok := msg.(Ping); !ok || ping.ID != "p" {
		t.Fatalf("ping = %#v", msg)
	}
}

func TestDecodeSpecExamples(t *testing.T) {
	spec, err := os.ReadFile("../../documentation/spec_protocole.md")
	if err != nil {
		t.Fatalf("read spec: %v", err)
	}
	blockPattern := regexp.MustCompile("(?s)```json\\r?\\n(.*?)\\r?\\n```")
	blocks := blockPattern.FindAllSubmatch(spec, -1)
	clientTypes := map[string]bool{
		TypeHello: true, TypeRegister: true, TypeLogin: true, TypeLogout: true,
		TypeRequestPasswordReset: true, TypeResetPassword: true, TypeCreateRoom: true,
		TypeJoinRoom: true, TypeLeaveRoom: true, TypeUpdateRoom: true, TypeKickPlayer: true,
		TypeStartGame: true, TypeAction: true, TypeForfeit: true, TypePing: true, TypePong: true,
	}
	serverTypes := map[string]bool{
		TypeWelcome: true, TypeSession: true, TypePasswordResetRequested: true,
		TypePasswordReset: true, TypeRoom: true, TypeRoomLeft: true, TypeView: true,
		TypeEvent: true, TypeError: true, TypePing: true, TypePong: true,
	}
	checked := 0
	for i, match := range blocks {
		raw := bytes.TrimSpace(match[1])
		if len(raw) == 0 || raw[0] != '{' {
			continue
		}
		var obj map[string]jsontext.Value
		if err := json.Unmarshal(raw, &obj); err != nil {
			t.Fatalf("spec JSON block %d invalid: %v\n%s", i, err, raw)
		}
		rawType, ok := obj["type"]
		if !ok {
			continue
		}
		var typ string
		if err := json.Unmarshal(rawType, &typ); err != nil {
			t.Fatalf("spec JSON block %d has invalid type: %v", i, err)
		}
		checked++
		switch {
		case clientTypes[typ]:
			msg, err := DecodeClient(raw)
			if err != nil {
				t.Fatalf("spec client example %d (%s) decode error: %v\n%s", i, typ, err, raw)
			}
			if action, ok := msg.(ActionMessage); ok {
				if err := action.ValidateArgs(); err != nil {
					t.Fatalf("spec action example %d invalid args: %v\n%s", i, err, raw)
				}
			}
		case serverTypes[typ]:
			if _, err := DecodeServer(raw); err != nil {
				t.Fatalf("spec server example %d (%s) decode error: %v\n%s", i, typ, err, raw)
			}
		default:
			t.Fatalf("spec JSON block %d has unknown message type %q", i, typ)
		}
	}
	if checked < 20 {
		t.Fatalf("only %d spec JSON examples checked, expected at least 20", checked)
	}
}
