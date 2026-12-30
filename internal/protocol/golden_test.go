package protocol

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

var updateGolden = flag.Bool("update", false, "update golden files")

func TestGoldenMessages(t *testing.T) {
	view := sampleView()
	gameEnd := View{
		State:          "GAME_END",
		RoundNumber:    4,
		FirstPlayer:    1,
		ExpectedActors: []int{},
		Winner:         new(1),
		EndReason:      new("challenges_won"),
		Players: []PlayerView{
			{ID: 0, Username: "alice", Eliminated: true},
			{ID: 1, Username: "bob", MatFlipped: true, ChallengesWon: 2, HandCount: 2},
			{ID: 2, Username: "carol", MatFlipped: true, ChallengesWon: 1, HandCount: 3},
		},
		Table: TableView{
			Revealed:   []RevealedDisc{},
			LastChance: LastChanceView{Status: "disabled"},
		},
		Self: SelfView{
			PlayerID:     1,
			Hand:         []Disc{DiscFlower, DiscFlower},
			LegalActions: []LegalAction{},
		},
	}

	cases := []struct {
		name    string
		message Message
	}{
		{"client_hello", Hello{ID: "c-1", Protocol: 1, Token: "opaque-token"}},
		{"client_register", Register{ID: "c-2", Username: "alice", Email: "alice@example.com", Password: "correct-horse-battery"}},
		{"client_create_room", CreateRoom{ID: "c-3", Rules: &RulesPatch{LastChanceDisc: new(true)}}},
		{"client_action", ActionMessage{ID: "c-42", Action: ActionStartChallenge, Args: map[string]jsontext.Value{"n": jsontext.Value(`3`)}}},
		{"server_welcome", Welcome{Protocol: 1, Account: &Account{Username: "alice", Email: "alice@example.com"}}},
		{"server_session", Session{Account: &Account{Username: "alice", Email: "alice@example.com"}, Token: "opaque-token"}},
		{"server_room", RoomMessage{Room: RoomView{
			Code: "K7M2QX", State: "LOBBY", Host: 0,
			Players: []RoomPlayer{{ID: 0, Username: "alice", Connected: true}, {ID: 1, Username: "bob", Connected: true}},
			Rules:   DefaultRules(),
		}}},
		{"server_room_left", RoomLeft{Reason: RoomLeftReasonKicked}},
		{"server_view_bidding", ViewMessage{Seq: 7, View: view}},
		{"server_view_game_end", ViewMessage{Seq: 37, View: gameEnd}},
		{"server_event_disc_revealed", EventMessage{Seq: 7, Event: DiscRevealed{Challenger: 1, Owner: 2, Disc: DiscSkull}}},
		{"server_event_disc_discarded_public", EventMessage{Seq: 12, Event: DiscDiscarded{Player: 1}}},
		{"server_event_disc_discarded_private", EventMessage{Seq: 12, Event: DiscDiscarded{Player: 1, Disc: new(DiscFlower)}}},
		{"server_event_game_ended_draw", EventMessage{Seq: 38, Event: GameEnded{Winner: nil, Reason: "draw"}}},
		{"server_error", ErrorMessage{ID: "c-42", Code: CodeIllegalAction, Message: "illegal action", Details: map[string]any{"state": "ROUND_PREP"}}},
	}

	if *updateGolden {
		if err := os.MkdirAll("testdata/golden", 0o755); err != nil {
			t.Fatalf("mkdir golden: %v", err)
		}
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(tc.message)
			if err != nil {
				t.Fatalf("json.Marshal() error = %v", err)
			}
			pretty := jsontext.Value(raw)
			if err := pretty.Indent(jsontext.WithIndent("  ")); err != nil {
				t.Fatalf("Indent() error = %v", err)
			}
			pretty = append(pretty, '\n')
			path := filepath.Join("testdata", "golden", tc.name+".json")
			if *updateGolden {
				if err := os.WriteFile(path, pretty, 0o644); err != nil {
					t.Fatalf("write golden %s: %v", path, err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read golden %s: %v", path, err)
			}
			if !bytes.Equal(pretty, want) {
				t.Fatalf("golden mismatch for %s\n got:\n%s\nwant:\n%s", tc.name, pretty, want)
			}
		})
	}
}
