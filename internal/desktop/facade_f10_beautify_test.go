package desktop

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sjzsdu/tongstock/internal/llm"
	"github.com/sjzsdu/tongstock/pkg/config"
	"github.com/sjzsdu/tongstock/pkg/f10beautify"
	"github.com/sjzsdu/tongstock/pkg/storage"
)

// TestTheModelIsAskedWithTheColumnAndTheAnswerIsChecked is the whole way
// round: the model is asked about the column itself, and what it answers
// is checked against the column before it is kept.
func TestTheModelIsAskedWithTheColumnAndTheAnswerIsChecked(t *testing.T) {
	answer := `{
		"summary": "最新财报每股收益 1.3514 元。",
		"metrics": [{"section": 1, "row": "每股收益", "column": 1, "label": "每股收益"}]
	}`
	provider := llm.NewFakeProvider("fake")
	provider.QueueComplete(llm.Response{Text: answer}, nil)
	facade := &Facade{llmProvider: provider, cfg: config.DefaultConfig()}

	content := CompanyContentView{Text: f10BeautifyTestBlock, Sections: f10BeautifyTestSections()}
	result, err := facade.beautifyColumn(context.Background(), "600519", "公司概况", content)
	if err != nil {
		t.Fatalf("the plan of the column: %v", err)
	}
	view := result.View
	if len(view.Metrics) != 1 || view.Metrics[0].Value != "1.3514" {
		t.Errorf("the metric is not the cell of the column: %+v", view.Metrics)
	}
	if view.Block != "公司概况" {
		t.Errorf("the plan does not name its column: %q", view.Block)
	}
	if result.SourceHash != f10SourceHash(f10BeautifyTestBlock) {
		t.Errorf("the plan does not say which column it was made from: %q", result.SourceHash)
	}
	request, ok := provider.LastRequest()
	if !ok {
		t.Fatal("the model was not asked")
	}
	if len(request.Messages) != 2 {
		t.Fatalf("the model got %d messages, want the rules and the column", len(request.Messages))
	}
	if !strings.Contains(request.Messages[1].Content, "每股收益") ||
		!strings.Contains(request.Messages[1].Content, "600519") {
		t.Errorf("the column does not reach the model: %q", request.Messages[1].Content)
	}
}

// TestTheModelCannotAddAFigureToTheColumn is what the check is for: a
// figure the column does not hold does not reach the page.
func TestTheModelCannotAddAFigureToTheColumn(t *testing.T) {
	answer := `{
		"summary": "每股收益 1.3514 元，同比增长 35%。",
		"metrics": [{"section": 1, "row": "编出来的指标", "column": 1, "label": "编出来的"}]
	}`
	provider := llm.NewFakeProvider("fake")
	provider.QueueComplete(llm.Response{Text: answer}, nil)
	facade := &Facade{llmProvider: provider, cfg: config.DefaultConfig()}

	content := CompanyContentView{Text: f10BeautifyTestBlock, Sections: f10BeautifyTestSections()}
	result, err := facade.beautifyColumn(context.Background(), "600519", "公司概况", content)
	if err != nil {
		t.Fatalf("the plan of the column: %v", err)
	}
	view := result.View
	if strings.Contains(view.Summary, "35%") {
		t.Errorf("the summary holds a figure the column does not: %q", view.Summary)
	}
	for _, metric := range view.Metrics {
		if metric.Label == "编出来的" || metric.Value == "编出来的" {
			t.Errorf("a figure the column does not hold reached the page: %+v", metric)
		}
	}
	if len(view.Warnings) == 0 {
		t.Error("what was dropped is not reported")
	}
}

// TestTheBeautificationNeedsAModel is what the button says when the model
// is not there: why the column cannot be beautified.
func TestTheBeautificationNeedsAModel(t *testing.T) {
	facade := &Facade{cfg: config.DefaultConfig()}
	if _, err := facade.aiProvider(); err == nil {
		t.Fatal("the beautification must not run without a model")
	} else if !strings.Contains(err.Error(), "AI") {
		t.Errorf("the reason does not name the AI: %v", err)
	}
}

// TestTheBeautificationIsKeptAndReadBack is what keeping the plan means:
// the plan is on the disk, it comes back after the app is closed, and it
// says which column it was made from — so that a column which has changed
// since can be told from one which has not.
func TestTheBeautificationIsKeptAndReadBack(t *testing.T) {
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
	answer := `{
		"summary": "最新财报每股收益 1.3514 元。",
		"metrics": [{"section": 1, "row": "每股收益", "column": 1, "label": "每股收益"}]
	}`
	provider := llm.NewFakeProvider("fake")
	provider.QueueComplete(llm.Response{Text: answer}, nil)
	facade := &Facade{llmProvider: provider, cfg: config.DefaultConfig(), f10beauty: store}

	content := CompanyContentView{Text: f10BeautifyTestBlock, Sections: f10BeautifyTestSections()}
	result, err := facade.F10Beautify(context.Background(), "600519", "公司概况", content)
	if err != nil {
		t.Fatalf("the plan of the column: %v", err)
	}
	if len(result.View.Metrics) != 1 {
		t.Fatalf("the plan of the column: %+v", result.View)
	}

	saved, err := facade.F10BeautifySaved("600519", "公司概况")
	if err != nil {
		t.Fatalf("reading the kept plan: %v", err)
	}
	if !saved.Saved {
		t.Fatal("the plan was not kept")
	}
	if len(saved.Result.View.Metrics) != 1 || saved.Result.View.Metrics[0].Value != "1.3514" {
		t.Errorf("the kept plan is not the one which was made: %+v", saved.Result.View)
	}
	if saved.Result.SourceHash != f10SourceHash(f10BeautifyTestBlock) {
		t.Errorf("the kept plan does not say which column it was made from: %q", saved.Result.SourceHash)
	}
	if saved.Stale(f10SourceHash(f10BeautifyTestBlock)) {
		t.Error("the plan is out of date although the column did not change")
	}
	if !saved.Stale(f10SourceHash("公司又发了一次财报")) {
		t.Error("the plan is not out of date after the column changed")
	}
}
