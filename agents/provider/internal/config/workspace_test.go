package config

import (
	"path/filepath"
	"testing"
)

func TestReplaceOnlyCurrentHostedProfile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "agent.json")
	t.Setenv("HYPERLOOMS_AGENT_CONFIG_FILE", path)
	old := ConnectionFile{SchemaVersion: 2, NodeID: "11111111-1111-4111-8111-111111111111", ClientKey: filepath.Join(root, "a"), StateDir: root}
	next := old
	next.NodeID = "22222222-2222-4222-8222-222222222222"
	next.ClientKey = filepath.Join(root, "b")
	if err := SaveConnection(path, old); err != nil {
		t.Fatal(err)
	}
	if ChangeHosted("stale", &next) == nil || ChangeHosted(old.NodeID, &ConnectionFile{}) == nil {
		t.Fatal("invalid replacement accepted")
	}
	if err := ChangeHosted(old.NodeID, &next); err != nil {
		t.Fatal(err)
	}
	if ChangeHosted(old.NodeID, nil) == nil {
		t.Fatal("stale owner removed new pairing")
	}
	if got, err := readConnectionFile(); err != nil || got != next {
		t.Fatalf("unexpected profile: %v", err)
	}
}
