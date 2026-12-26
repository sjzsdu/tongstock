package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDiscoverCandidatesAcceptsSingleCandidate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "one.json")
	body := `{"name":"放量突破","entry_rule":{"type":"compare","op":"gt","left":{"type":"indicator","indicator":"volratio5"},"right":{"type":"constant","value":2}}}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := loadDiscoverCandidates(path)
	if err != nil {
		t.Fatalf("loadDiscoverCandidates: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("candidates = %d, want 1", len(got))
	}
	if got[0].Name != "放量突破" {
		t.Fatalf("name = %q", got[0].Name)
	}
	if got[0].Entry == nil {
		t.Fatal("entry rule should be preserved")
	}
}

func TestLoadDiscoverCandidatesAcceptsArray(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "many.json")
	if err := os.WriteFile(path, []byte(`[{"name":"a"},{"name":"b"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := loadDiscoverCandidates(path)
	if err != nil {
		t.Fatalf("loadDiscoverCandidates: %v", err)
	}
	if len(got) != 2 || got[0].Name != "a" || got[1].Name != "b" {
		t.Fatalf("candidates = %#v", got)
	}
}

func TestLoadDiscoverCandidatesFailsClosed(t *testing.T) {
	dir := t.TempDir()
	cases := map[string]string{
		"broken.json": `{`,
		"empty.json":  "   ",
	}
	for name, body := range cases {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadDiscoverCandidates(path); err == nil {
			t.Fatalf("%s: expected error", name)
		}
	}
	if _, err := loadDiscoverCandidates(filepath.Join(dir, "missing.json")); err == nil {
		t.Fatal("missing file: expected error")
	}
}
