package watchlist

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/pkg/storage"
)

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := storage.New(storage.Config{Driver: "sqlite3", DSN: filepath.Join(t.TempDir(), "watchlist.db")})
	if err != nil {
		t.Fatalf("storage.New: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	store, err := New(s)
	if err != nil {
		t.Fatalf("watchlist.New: %v", err)
	}
	return store
}

func groupsOf(t *testing.T, store *Store) []string {
	t.Helper()
	groups, err := store.Groups()
	if err != nil {
		t.Fatalf("Groups: %v", err)
	}
	return groups
}

func TestGroupsExistOnTheirOwn(t *testing.T) {
	store := newStore(t)

	if got := groupsOf(t, store); len(got) != 1 || got[0] != "default" {
		t.Fatalf("the groups of an empty watchlist are %v, want [default]", got)
	}

	if err := store.AddGroup("核心"); err != nil {
		t.Fatalf("AddGroup: %v", err)
	}
	if err := store.Upsert(WatchlistStock{Code: "600519", Name: "贵州茅台", Group: "成长", AddedAt: time.Now()}); err != nil {
		t.Fatalf("Upsert: %v", err)
	}

	// The registered group and the one the row carries are both on the
	// list: default first, the rest by name, so a new group does not
	// shuffle the ones already there.
	want := []string{"default", "成长", "核心"}
	got := groupsOf(t, store)
	if len(got) != len(want) {
		t.Fatalf("the groups are %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("the groups are %v, want %v", got, want)
		}
	}

	// A group that is already there is not made twice.
	if err := store.AddGroup("核心"); err != nil {
		t.Fatalf("AddGroup again: %v", err)
	}
	if got := groupsOf(t, store); len(got) != 3 {
		t.Fatalf("adding an existing group changed the list to %v", got)
	}
	if err := store.AddGroup("  "); err == nil {
		t.Fatal("an empty group name was accepted")
	}
}

func TestRenamingAndDeletingAGroupTakeTheStocksWithThem(t *testing.T) {
	store := newStore(t)
	for _, stock := range []WatchlistStock{
		{Code: "600519", Name: "贵州茅台", Group: "核心", AddedAt: time.Now()},
		{Code: "000001", Name: "平安银行", Group: "核心", AddedAt: time.Now()},
	} {
		if err := store.Upsert(stock); err != nil {
			t.Fatalf("Upsert: %v", err)
		}
	}
	if err := store.RenameGroup("核心", "重点"); err != nil {
		t.Fatalf("RenameGroup: %v", err)
	}
	items, err := store.GetAll()
	if err != nil {
		t.Fatalf("GetAll: %v", err)
	}
	for _, item := range items {
		if item.Group != "重点" {
			t.Fatalf("the rename left %s in %q, want 重点", item.Code, item.Group)
		}
	}
	got := groupsOf(t, store)
	if len(got) != 2 || got[0] != "default" || got[1] != "重点" {
		t.Fatalf("the groups are %v, want [default 重点]", got)
	}

	// A name another group holds merges the two rather than losing one.
	if err := store.Upsert(WatchlistStock{Code: "300750", Name: "宁德时代", Group: "观察", AddedAt: time.Now()}); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	if err := store.RenameGroup("重点", "观察"); err != nil {
		t.Fatalf("RenameGroup: %v", err)
	}
	if got := groupsOf(t, store); len(got) != 2 || got[1] != "观察" {
		t.Fatalf("the merge left the groups at %v, want [default 观察]", got)
	}

	// Deleting a group moves its stocks to default and says how many.
	moved, err := store.DeleteGroup("观察")
	if err != nil {
		t.Fatalf("DeleteGroup: %v", err)
	}
	if moved != 3 {
		t.Fatalf("the delete moved %d stocks, want the three in the group", moved)
	}
	items, err = store.GetAll()
	if err != nil {
		t.Fatalf("GetAll: %v", err)
	}
	for _, item := range items {
		if item.Group != "default" {
			t.Fatalf("the delete left %s in %q, want default", item.Code, item.Group)
		}
	}
	if got := groupsOf(t, store); len(got) != 1 || got[0] != "default" {
		t.Fatalf("the groups are %v, want [default]", got)
	}

	if _, err := store.DeleteGroup("default"); err == nil {
		t.Fatal("the fallback group was deleted")
	}
	if err := store.RenameGroup("", "别的"); err == nil {
		t.Fatal("a group was renamed out of its name")
	}
}
