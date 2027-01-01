package lobby

import (
	"errors"
	"strings"
	"testing"

	"github.com/slythom/skulldo/internal/protocol"
)

func mustCreateRoom(t *testing.T, m *Manager, accountID int64, username string) *Room {
	t.Helper()
	room, err := m.CreateRoom(accountID, username, protocol.RulesPatch{})
	if err != nil {
		t.Fatalf("CreateRoom(%d, %q) error = %v", accountID, username, err)
	}
	return room
}

func mustJoinRoom(t *testing.T, m *Manager, code string, accountID int64, username string) *Room {
	t.Helper()
	room, err := m.JoinRoom(code, accountID, username)
	if err != nil {
		t.Fatalf("JoinRoom(%q, %d, %q) error = %v", code, accountID, username, err)
	}
	return room
}

func threePlayerRoom(t *testing.T) (*Manager, *Room) {
	t.Helper()
	m := NewManager(10)
	room := mustCreateRoom(t, m, 1, "alice")
	mustJoinRoom(t, m, room.Code, 2, "bob")
	mustJoinRoom(t, m, room.Code, 3, "carol")
	return m, room
}

func TestCreateRoomAndSnapshot(t *testing.T) {
	m := NewManager(2)
	patch := protocol.RulesPatch{LastChanceDisc: new(true)}
	room, err := m.CreateRoom(1, "alice", patch)
	if err != nil {
		t.Fatalf("CreateRoom() error = %v", err)
	}
	if !isValidRoomCode(room.Code) || len(room.Code) != 6 {
		t.Fatalf("room code = %q", room.Code)
	}
	if room.State != StateLobby || room.Host != 0 || len(room.Players) != 1 {
		t.Fatalf("room = %+v", room)
	}
	if !room.Players[0].Connected || room.Players[0].ID != 0 || room.Players[0].Username != "alice" || room.Players[0].AccountID != 1 {
		t.Fatalf("player = %+v", room.Players[0])
	}
	if !room.Rules.LastChanceDisc || room.Rules.DoubleEliminationFirstPlayer != protocol.DoubleEliminationNextAfterChallenger {
		t.Fatalf("rules = %+v", room.Rules)
	}

	snapshot := room.Snapshot()
	if snapshot.Code != room.Code || snapshot.State != "LOBBY" || snapshot.Host != 0 || len(snapshot.Players) != 1 {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	if snapshot.Rules != room.Rules || !snapshot.Players[0].Connected {
		t.Fatalf("snapshot details = %+v", snapshot)
	}
	if _, ok := room.PlayerByID(0); !ok {
		t.Fatal("PlayerByID(0) not found")
	}
	if _, ok := room.PlayerByID(1); ok {
		t.Fatal("PlayerByID(1) should not exist")
	}

	if _, err := m.CreateRoom(1, "alice2", protocol.RulesPatch{}); !errors.Is(err, ErrAlreadyInRoom) {
		t.Fatalf("second room for account error = %v", err)
	}
	if _, err := m.CreateRoom(2, "bob", protocol.RulesPatch{}); err != nil {
		t.Fatalf("second room error = %v", err)
	}
	if _, err := m.CreateRoom(3, "carol", protocol.RulesPatch{}); !errors.Is(err, ErrServerBusy) {
		t.Fatalf("max rooms error = %v", err)
	}
	if _, err := NewManager(0).CreateRoom(1, "alice", protocol.RulesPatch{}); !errors.Is(err, ErrServerBusy) {
		t.Fatalf("zero max rooms error = %v", err)
	}

	if found, ok := m.RoomByCode("  " + strings.ToLower(room.Code) + " "); !ok || found != room {
		t.Fatalf("RoomByCode case-insensitive lookup = %v, %v", found, ok)
	}
	if _, ok := m.RoomByCode("UNKNOWN"); ok {
		t.Fatal("unknown room should not be found")
	}
	if found, ok := m.RoomByAccount(1); !ok || found != room {
		t.Fatalf("RoomByAccount = %v, %v", found, ok)
	}
	if _, ok := m.RoomByAccount(99); ok {
		t.Fatal("unknown account should not have a room")
	}
}

func TestCreateRoomInvalidRules(t *testing.T) {
	m := NewManager(10)
	bad := "challenger_designates"
	if _, err := m.CreateRoom(1, "alice", protocol.RulesPatch{DoubleEliminationFirstPlayer: &bad}); !errors.Is(err, ErrInvalidRules) {
		t.Fatalf("invalid rules error = %v", err)
	}
	if len(m.rooms) != 0 {
		t.Fatalf("rooms created on invalid rules: %d", len(m.rooms))
	}
}

func TestCodeGeneration(t *testing.T) {
	m := NewManager(10)
	codes := []string{"AAAAAA", "AAAAAA", "BBBBBB"}
	index := 0
	m.generateCode = func() (string, error) {
		code := codes[index]
		index++
		return code, nil
	}
	room := mustCreateRoom(t, m, 1, "alice")
	if room.Code != "AAAAAA" {
		t.Fatalf("first code = %q", room.Code)
	}
	room2, err := m.CreateRoom(2, "bob", protocol.RulesPatch{})
	if err != nil {
		t.Fatal(err)
	}
	if room2.Code != "BBBBBB" {
		t.Fatalf("collision retry code = %q", room2.Code)
	}

	m.generateCode = func() (string, error) { return "bad", nil }
	if _, err := m.CreateRoom(3, "carol", protocol.RulesPatch{}); !errors.Is(err, ErrCodeGeneration) {
		t.Fatalf("invalid generated code error = %v", err)
	}
	m.generateCode = func() (string, error) { return "", errors.New("boom") }
	if _, err := m.CreateRoom(3, "carol", protocol.RulesPatch{}); !errors.Is(err, ErrCodeGeneration) {
		t.Fatalf("generator error = %v", err)
	}
	m.generateCode = func() (string, error) { return "AAAAAA", nil }
	if _, err := m.CreateRoom(3, "carol", protocol.RulesPatch{}); !errors.Is(err, ErrCodeGeneration) {
		t.Fatalf("exhausted code generation error = %v", err)
	}

	code, err := randomRoomCode()
	if err != nil || !isValidRoomCode(code) {
		t.Fatalf("randomRoomCode() = %q, %v", code, err)
	}
	for _, badCode := range []string{"", "SHORT", "AAAAA0", "AAAAAA ", "abcdef"} {
		if isValidRoomCode(badCode) {
			t.Errorf("isValidRoomCode(%q) = true", badCode)
		}
	}
	if got := normalizeCode("  k7m2qx "); got != "K7M2QX" {
		t.Fatalf("normalizeCode() = %q", got)
	}
}

func TestJoinRoom(t *testing.T) {
	m := NewManager(10)
	room := mustCreateRoom(t, m, 1, "alice")
	joined := mustJoinRoom(t, m, strings.ToLower(room.Code), 2, "bob")
	if joined != room || len(room.Players) != 2 || room.Players[1].ID != 1 || room.Players[1].Username != "bob" || !room.Players[1].Connected {
		t.Fatalf("joined room = %+v", room)
	}
	if _, err := m.JoinRoom(room.Code, 2, "bob"); !errors.Is(err, ErrAlreadyInRoom) {
		t.Fatalf("already in room error = %v", err)
	}
	if _, err := m.JoinRoom("UNKNOWN", 9, "zoe"); !errors.Is(err, ErrRoomNotFound) {
		t.Fatalf("unknown room error = %v", err)
	}
	for i := 3; i <= 6; i++ {
		mustJoinRoom(t, m, room.Code, int64(i), "player")
	}
	if len(room.Players) != 6 {
		t.Fatalf("players = %d, want 6", len(room.Players))
	}
	if _, err := m.JoinRoom(room.Code, 7, "too-many"); !errors.Is(err, ErrRoomFull) {
		t.Fatalf("full room error = %v", err)
	}

	// Joining a room in game is refused.
	m2, room2 := threePlayerRoom(t)
	if _, err := m2.StartGame(1, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := m2.JoinRoom(room2.Code, 4, "dave"); !errors.Is(err, ErrRoomInGame) {
		t.Fatalf("join in-game room error = %v", err)
	}
}

func TestLeaveRoomAndHostTransfer(t *testing.T) {
	// Non-host leaves: IDs are renumbered, host stays.
	m, room := threePlayerRoom(t)
	remaining, destroyed, err := m.LeaveRoom(2)
	if err != nil || destroyed || remaining != room {
		t.Fatalf("LeaveRoom(non-host) = %v, %v, %v", remaining, destroyed, err)
	}
	if len(room.Players) != 2 || room.Players[0].ID != 0 || room.Players[0].Username != "alice" || room.Players[1].ID != 1 || room.Players[1].Username != "carol" || room.Host != 0 {
		t.Fatalf("after non-host leave = %+v", room)
	}

	// Host leaves: next connected seat becomes host.
	m2, room2 := threePlayerRoom(t)
	if _, err := m2.SetConnected(2, false); err != nil {
		t.Fatal(err)
	}
	if _, err := m2.SetConnected(3, true); err != nil {
		t.Fatal(err)
	}
	remaining, destroyed, err = m2.LeaveRoom(1)
	if err != nil || destroyed || remaining != room2 {
		t.Fatalf("LeaveRoom(host) = %v, %v, %v", remaining, destroyed, err)
	}
	if len(room2.Players) != 2 || room2.Players[0].Username != "bob" || room2.Players[1].Username != "carol" {
		t.Fatalf("after host leave = %+v", room2)
	}
	if room2.Host != 1 {
		t.Fatalf("host after host leave = %d, want 1 (carol connected)", room2.Host)
	}

	// If no remaining player is connected, the next seat is chosen.
	m3, room3 := threePlayerRoom(t)
	_, _ = m3.SetConnected(2, false)
	_, _ = m3.SetConnected(3, false)
	remaining, destroyed, err = m3.LeaveRoom(1)
	if err != nil || destroyed || remaining != room3 {
		t.Fatalf("LeaveRoom(host, all disconnected) = %v, %v, %v", remaining, destroyed, err)
	}
	if room3.Host != 0 || room3.Players[0].Username != "bob" {
		t.Fatalf("host fallback = %+v", room3)
	}

	// Last member leaves: room destroyed immediately.
	m4, room4 := threePlayerRoom(t)
	_, _, _ = m4.LeaveRoom(1)
	_, _, _ = m4.LeaveRoom(2)
	remaining, destroyed, err = m4.LeaveRoom(3)
	if err != nil || !destroyed || remaining != nil {
		t.Fatalf("last leave = %v, %v, %v", remaining, destroyed, err)
	}
	if _, ok := m4.RoomByCode(room4.Code); ok {
		t.Fatal("empty room should be destroyed")
	}
	if _, _, err := m4.LeaveRoom(3); !errors.Is(err, ErrNotInRoom) {
		t.Fatalf("leave not in room error = %v", err)
	}

	// Leaving an in-game room is refused.
	m5, room5 := threePlayerRoom(t)
	if _, err := m5.StartGame(1, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m5.LeaveRoom(2); !errors.Is(err, ErrRoomInGame) {
		t.Fatalf("leave in-game error = %v", err)
	}
	_ = room5
}

func TestSetConnectedHostTransfer(t *testing.T) {
	m, room := threePlayerRoom(t)
	if _, err := m.SetConnected(2, false); err != nil {
		t.Fatal(err)
	}
	if room.Players[1].Connected || room.Host != 0 {
		t.Fatalf("non-host disconnect changed host: %+v", room)
	}
	if _, err := m.SetConnected(1, false); err != nil {
		t.Fatal(err)
	}
	if room.Players[0].Connected || room.Host != 2 {
		t.Fatalf("host disconnect host transfer = %+v", room)
	}
	if _, err := m.SetConnected(1, true); err != nil {
		t.Fatal(err)
	}
	if !room.Players[0].Connected || room.Host != 2 {
		t.Fatalf("reconnect changed host = %+v", room)
	}
	if _, err := m.SetConnected(99, true); !errors.Is(err, ErrNotInRoom) {
		t.Fatalf("unknown account SetConnected error = %v", err)
	}

	// Single-player room keeps its disconnected host.
	m2 := NewManager(10)
	room2 := mustCreateRoom(t, m2, 1, "alice")
	if _, err := m2.SetConnected(1, false); err != nil {
		t.Fatal(err)
	}
	if room2.Host != 0 || room2.Players[0].Connected {
		t.Fatalf("single-player host transfer = %+v", room2)
	}
}

func TestKickPlayer(t *testing.T) {
	m, room := threePlayerRoom(t)
	updated, kickedAccount, err := m.KickPlayer(1, 1)
	if err != nil || updated != room || kickedAccount != 2 {
		t.Fatalf("KickPlayer() = %v, %d, %v", updated, kickedAccount, err)
	}
	if len(room.Players) != 2 || room.Players[0].Username != "alice" || room.Players[1].Username != "carol" || room.Players[1].ID != 1 || room.Host != 0 {
		t.Fatalf("after kick = %+v", room)
	}
	if _, _, err := m.KickPlayer(1, 0); !errors.Is(err, ErrInvalidArgs) {
		t.Fatalf("kick host error = %v", err)
	}
	if _, _, err := m.KickPlayer(1, 99); !errors.Is(err, ErrInvalidArgs) {
		t.Fatalf("kick unknown error = %v", err)
	}
	if _, _, err := m.KickPlayer(3, 0); !errors.Is(err, ErrNotHost) {
		t.Fatalf("kick non-host error = %v", err)
	}
	if _, _, err := m.KickPlayer(99, 0); !errors.Is(err, ErrNotInRoom) {
		t.Fatalf("kick outside room error = %v", err)
	}

	m2, room2 := threePlayerRoom(t)
	if _, err := m2.StartGame(1, nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := m2.KickPlayer(1, 1); !errors.Is(err, ErrRoomInGame) {
		t.Fatalf("kick in-game error = %v", err)
	}
	_ = room2
}

func TestUpdateRoom(t *testing.T) {
	m, room := threePlayerRoom(t)
	updated, err := m.UpdateRoom(1, protocol.RulesPatch{LastChanceDisc: new(true)})
	if err != nil || updated != room || !room.Rules.LastChanceDisc {
		t.Fatalf("UpdateRoom() = %+v, %v", room.Rules, err)
	}
	if room.Rules.DoubleEliminationFirstPlayer != protocol.DoubleEliminationNextAfterChallenger {
		t.Fatalf("default rule lost: %+v", room.Rules)
	}
	if _, err := m.UpdateRoom(1, protocol.RulesPatch{}); err != nil {
		t.Fatalf("empty UpdateRoom() error = %v", err)
	}
	bad := "other"
	if _, err := m.UpdateRoom(1, protocol.RulesPatch{DoubleEliminationFirstPlayer: &bad}); !errors.Is(err, ErrInvalidRules) {
		t.Fatalf("invalid rules error = %v", err)
	}
	if _, err := m.UpdateRoom(2, protocol.RulesPatch{}); !errors.Is(err, ErrNotHost) {
		t.Fatalf("non-host update error = %v", err)
	}
	if _, err := m.UpdateRoom(99, protocol.RulesPatch{}); !errors.Is(err, ErrNotInRoom) {
		t.Fatalf("outside room update error = %v", err)
	}

	if _, err := m.StartGame(1, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := m.UpdateRoom(1, protocol.RulesPatch{LastChanceDisc: new(false)}); !errors.Is(err, ErrRoomInGame) {
		t.Fatalf("update in-game error = %v", err)
	}
	if room.Rules.LastChanceDisc != true {
		t.Fatal("rules changed during game")
	}
}

func TestStartGame(t *testing.T) {
	m := NewManager(10)
	room := mustCreateRoom(t, m, 1, "alice")
	mustJoinRoom(t, m, room.Code, 2, "bob")
	if _, err := m.StartGame(1, nil); !errors.Is(err, ErrNotEnoughPlayers) {
		t.Fatalf("too few players error = %v", err)
	}
	mustJoinRoom(t, m, room.Code, 3, "carol")
	if _, err := m.StartGame(2, nil); !errors.Is(err, ErrNotHost) {
		t.Fatalf("non-host start error = %v", err)
	}
	if _, err := m.StartGame(99, nil); !errors.Is(err, ErrNotInRoom) {
		t.Fatalf("outside start error = %v", err)
	}
	if _, err := m.SetConnected(2, false); err != nil {
		t.Fatal(err)
	}
	if _, err := m.StartGame(1, nil); !errors.Is(err, ErrPlayersDisconnected) {
		t.Fatalf("disconnected start error = %v", err)
	}
	if _, err := m.SetConnected(2, true); err != nil {
		t.Fatal(err)
	}
	if _, err := m.StartGame(1, new(3)); !errors.Is(err, ErrInvalidArgs) {
		t.Fatalf("invalid first player error = %v", err)
	}
	if _, err := m.StartGame(1, new(1)); err != nil {
		t.Fatalf("StartGame() error = %v", err)
	}
	if room.State != StateInGame {
		t.Fatalf("state = %s, want IN_GAME", room.State)
	}
	if _, err := m.StartGame(1, nil); !errors.Is(err, ErrRoomInGame) {
		t.Fatalf("second StartGame error = %v", err)
	}

	// Disconnecting the host in game does not transfer the host.
	if _, err := m.SetConnected(1, false); err != nil {
		t.Fatal(err)
	}
	if room.Host != 0 {
		t.Fatalf("host changed in game: %d", room.Host)
	}
}

func TestDestroyRoom(t *testing.T) {
	m := NewManager(10)
	room := mustCreateRoom(t, m, 1, "alice")
	destroyed, ok := m.DestroyRoom(strings.ToLower(room.Code))
	if !ok || destroyed != room {
		t.Fatalf("DestroyRoom() = %v, %v", destroyed, ok)
	}
	if _, ok := m.DestroyRoom(room.Code); ok {
		t.Fatal("second DestroyRoom should fail")
	}
	if _, ok := m.RoomByAccount(1); ok {
		t.Fatal("account still attached to destroyed room")
	}
	if _, err := m.CreateRoom(1, "alice", protocol.RulesPatch{}); err != nil {
		t.Fatalf("CreateRoom after destroy error = %v", err)
	}
}
