package view

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/slythom/skulldo/internal/engine"
	"github.com/slythom/skulldo/internal/protocol"
)

var updateGolden = flag.Bool("update", false, "update golden files")

func TestGoldenViews(t *testing.T) {
	drawGame := gameEndGame(t)
	drawGame.Winner = nil
	drawGame.EndReason = engine.EndReasonDraw

	cases := []struct {
		name string
		view protocol.View
	}{
		{"round_prep_bob", Build(roundPrepGame(t), testUsernames, 1)},
		{"place_or_challenge_alice", Build(placeOrChallengeGame(t), testUsernames, 0)},
		{"bidding_carol", Build(biddingGame(t), testUsernames, 2)},
		{"reveal_others_bob", Build(revealOthersGame(t), testUsernames, 1)},
		{"penalty_adverse_owner", Build(penaltyAdverseGame(t), testUsernames, 2)},
		{"penalty_adverse_challenger", Build(penaltyAdverseGame(t), testUsernames, 1)},
		{"penalty_own_challenger", Build(penaltyOwnGame(t), testUsernames, 1)},
		{"last_chance_offer_bob", Build(lastChanceGame(t), testUsernames, 1)},
		{"designate_first_player_bob", Build(designateGame(t), testUsernames, 1)},
		{"game_end_bob", Build(gameEndGame(t), testUsernames, 1)},
		{"game_end_draw_alice", Build(drawGame, testUsernames, 0)},
	}

	if *updateGolden {
		if err := os.MkdirAll("testdata/golden", 0o755); err != nil {
			t.Fatalf("mkdir golden: %v", err)
		}
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(tc.view)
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
