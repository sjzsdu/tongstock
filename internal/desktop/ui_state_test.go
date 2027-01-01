package desktop

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func useTempUIState(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ui-state.json")
	old := uiStatePathOverride
	uiStatePathOverride = path
	t.Cleanup(func() { uiStatePathOverride = old })
	return path
}

func TestUIStateRoundTripsRecentVisits(t *testing.T) {
	path := useTempUIState(t)
	at := time.Date(2026, 12, 19, 9, 30, 0, 0, time.UTC)
	state := UIState{
		Version: uiStateVersion,
		Visits: []RecentVisit{
			{Route: "/stock/600519", Code: "600519", At: at},
			{Route: "/today", At: at.Add(-time.Hour)},
		},
	}
	if err := writeUIState(state); err != nil {
		t.Fatal(err)
	}
	got, err := readUIState()
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != uiStateVersion || len(got.Visits) != 2 {
		t.Fatalf("got %+v, want two visits", got)
	}
	if got.Visits[0].Route != "/stock/600519" || got.Visits[0].Code != "600519" || !got.Visits[0].At.Equal(at) {
		t.Fatalf("the first visit did not round trip: %+v", got.Visits[0])
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the state file was not renamed into place: %v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == ".tmp" {
			t.Fatalf("a temporary state file was left behind: %s", entry.Name())
		}
	}
}

func TestUIStateMovesARepeatedVisitToTheFront(t *testing.T) {
	useTempUIState(t)
	recordRecentVisit("/today", "")
	recordRecentVisit("/stock/600519", "600519")
	recordRecentVisit("/today", "")

	visits := recentVisits()
	if len(visits) != 2 {
		t.Fatalf("got %d visits, want 2: %+v", len(visits), visits)
	}
	if visits[0].Route != "/today" || visits[1].Route != "/stock/600519" {
		t.Fatalf("the repeated visit was not moved to the front: %+v", visits)
	}
}

func TestUIStateKeepsAtMostMaxVisits(t *testing.T) {
	useTempUIState(t)
	for i := 0; i < maxRecentVisits+2; i++ {
		recordRecentVisit("/settings/"+strconv.Itoa(i), "")
	}
	if got := len(recentVisits()); got != maxRecentVisits {
		t.Fatalf("got %d visits, want %d", got, maxRecentVisits)
	}
}

func TestUIStateTreatsADamagedFileAsEmptyState(t *testing.T) {
	path := useTempUIState(t)
	if err := os.WriteFile(path, []byte("{not-json"), 0644); err != nil {
		t.Fatal(err)
	}
	state := loadUIState()
	if len(state.Visits) != 0 {
		t.Fatalf("a damaged file produced %d visits, want none", len(state.Visits))
	}
	recordRecentVisit("/today", "")
	if got := recentVisits(); len(got) != 1 || got[0].Route != "/today" {
		t.Fatalf("the state did not recover after a damaged file: %+v", got)
	}
}
