package version

import (
	"encoding/json/v2"
	"testing"
)

func TestCurrentJSON(t *testing.T) {
	oldVersion, oldCommit := Version, Commit
	t.Cleanup(func() {
		Version, Commit = oldVersion, oldCommit
	})

	Version, Commit = "1.2.3", "abc123"
	got, err := json.Marshal(Current())
	if err != nil {
		t.Fatalf("json.Marshal(Current()) error = %v", err)
	}

	const want = `{"version":"1.2.3","commit":"abc123"}`
	if string(got) != want {
		t.Fatalf("json.Marshal(Current()) = %s, want %s", got, want)
	}
}
