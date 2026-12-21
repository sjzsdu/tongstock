package f10beautify_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/pkg/f10beautify"
	"github.com/sjzsdu/tongstock/pkg/storage"
)

func newTestStore(t *testing.T) *f10beautify.Store {
	t.Helper()
	db, err := storage.New(storage.Config{Driver: "sqlite3", DSN: filepath.Join(t.TempDir(), "beautify.db")})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	store, err := f10beautify.New(db)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

// TestTheBeautificationIsKept is what the reader wants: the plan of a column
// is still there after the app is closed and opened again.
func TestTheBeautificationIsKept(t *testing.T) {
	store := newTestStore(t)
	rec := f10beautify.Record{
		Code: "600519", Block: "公司概况", SourceHash: "0123456789abcdef",
		Plan: `{"summary":"这是摘要"}`, Model: "test-model",
		CreatedAt: time.Now().Truncate(time.Second),
	}
	if err := store.Save(rec); err != nil {
		t.Fatalf("keeping the beautification: %v", err)
	}
	got, ok, err := store.Get("600519", "公司概况")
	if err != nil {
		t.Fatalf("reading the beautification: %v", err)
	}
	if !ok {
		t.Fatal("the beautification was not kept")
	}
	if got.Plan != rec.Plan {
		t.Errorf("the plan is not the one kept: %q", got.Plan)
	}
	if got.SourceHash != rec.SourceHash {
		t.Errorf("the fingerprint of the column is not the one kept: %q", got.SourceHash)
	}
	if got.Model != rec.Model {
		t.Errorf("the model is not the one kept: %q", got.Model)
	}
	if !got.CreatedAt.Equal(rec.CreatedAt) {
		t.Errorf("the time is not the one kept: %v", got.CreatedAt)
	}
}

// TestTheBeautificationOfOneColumnIsReplaced is what a second beautification
// does: the newer plan takes the place of the older one.
func TestTheBeautificationOfOneColumnIsReplaced(t *testing.T) {
	store := newTestStore(t)
	if err := store.Save(f10beautify.Record{
		Code: "600519", Block: "公司概况", SourceHash: "old", Plan: `{"summary":"旧的"}`,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(f10beautify.Record{
		Code: "600519", Block: "公司概况", SourceHash: "new", Plan: `{"summary":"新的"}`,
	}); err != nil {
		t.Fatal(err)
	}
	got, ok, err := store.Get("600519", "公司概况")
	if err != nil || !ok {
		t.Fatalf("reading the beautification: %v", err)
	}
	if got.SourceHash != "new" {
		t.Errorf("the older plan was not replaced: %q", got.SourceHash)
	}
	if _, ok, err := store.Get("600519", "股东研究"); err != nil {
		t.Fatal(err)
	} else if ok {
		t.Error("the beautification of another column turned up here")
	}
}

// TestTheBeautificationOfAnotherStockIsNotThere is the other side of the
// key: a plan belongs to one stock and one column.
func TestTheBeautificationOfAnotherStockIsNotThere(t *testing.T) {
	store := newTestStore(t)
	if err := store.Save(f10beautify.Record{
		Code: "600519", Block: "公司概况", SourceHash: "abc", Plan: `{"summary":"茅台"}`,
	}); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.Get("000001", "公司概况"); err != nil {
		t.Fatal(err)
	} else if ok {
		t.Error("the beautification of another stock turned up here")
	}
}

// TestTheBeautificationIsDropped is that a column can be cleaned up.
func TestTheBeautificationIsDropped(t *testing.T) {
	store := newTestStore(t)
	if err := store.Save(f10beautify.Record{
		Code: "600519", Block: "公司概况", SourceHash: "abc", Plan: `{"summary":"茅台"}`,
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete("600519", "公司概况"); err != nil {
		t.Fatalf("dropping the beautification: %v", err)
	}
	if _, ok, err := store.Get("600519", "公司概况"); err != nil {
		t.Fatal(err)
	} else if ok {
		t.Error("the beautification is still there after it was dropped")
	}
}
