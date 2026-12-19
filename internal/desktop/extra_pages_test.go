package desktop

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// fakeWatchlist records what the writable watchlist page sends, and returns
// the list the page renders.
type fakeWatchlist struct {
	*fakePages
	added   []watchlist.WatchlistStock
	removed []string
	notes   map[string]string
	groups  map[string]string
}

func newFakeWatchlist() *fakeWatchlist {
	return &fakeWatchlist{fakePages: &fakePages{page: watchlistPage()}, notes: map[string]string{}, groups: map[string]string{}}
}

func (f *fakeWatchlist) AddWatchlist(code, name, group, note string) (watchlist.WatchlistStock, error) {
	stock := watchlist.WatchlistStock{Code: code, Name: name, Group: group, Note: note}
	f.added = append(f.added, stock)
	return stock, nil
}

func (f *fakeWatchlist) RemoveWatchlist(code string) error {
	f.removed = append(f.removed, code)
	return nil
}

func (f *fakeWatchlist) UpdateWatchlistNote(code, note string) error {
	f.notes[code] = note
	return nil
}

func (f *fakeWatchlist) UpdateWatchlistGroup(code, group string) error {
	f.groups[code] = group
	return nil
}

// TestTheWatchlistPageWritesThroughTheFacade types a code and adds it, then
// removes it: the page calls the facade, it never writes storage itself.
func TestTheWatchlistPageWritesThroughTheFacade(t *testing.T) {
	svc := newFakeWatchlist()
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Focus("代码"); err != nil {
		t.Fatal(err)
	}
	tt.Type("sh600519")
	if err := tt.Click("添加"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(svc.added) != 1 || svc.added[0].Code != "sh600519" {
		t.Fatalf("the page sent %+v, want the typed code", svc.added)
	}
	if !tt.HasText("已添加 sh600519") {
		t.Fatalf("the page does not report the add; texts %q", tt.Texts())
	}

	if err := tt.Focus("代码"); err != nil {
		t.Fatal(err)
	}
	tt.Type("600519")
	if err := tt.Click("移除"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(svc.removed) != 1 || svc.removed[0] != "600519" {
		t.Fatalf("the page removed %+v, want 600519", svc.removed)
	}
}
