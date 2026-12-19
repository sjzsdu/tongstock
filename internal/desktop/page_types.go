package desktop

import (
	"context"
	"time"
)

// Page identifiers used by the native UI. Each one maps to a read model built
// from the same domain repositories/services the CLI and the old Web UI use;
// the view never reads storage or computes business results itself.
const (
	PageMethods   = "methods"
	PageWatchlist = "watchlist"
	PageParadigms = "paradigms"
	PageSelection = "selection"
	PageBlocks    = "blocks"
	PageSettings  = "settings"
)

// PageColumn describes one visible column of a native list page.
type PageColumn struct {
	Key   string
	Label string
}

// PageRow is one record. Cells are keyed by PageColumn.Key.
type PageRow struct {
	Cells map[string]string
}

// PageData is the transport-neutral read model behind a migrated Web page.
// It carries the columns, rows, the data date, a status badge and an explicit
// note so empty/degraded states are rendered instead of silently shown as 0.
type PageData struct {
	Title    string
	Columns  []PageColumn
	Rows     []PageRow
	DataDate string
	Status   string
	Note     string
}

// PageService is the view-facing contract for migrated pages and charts.
// *Facade implements it; headless tests use an in-memory fake.
type PageService interface {
	Page(ctx context.Context, id string) (PageData, error)
	DailyKlines(ctx context.Context, code string) (KlineSeries, error)
}

func pageRow(cells map[string]string) PageRow { return PageRow{Cells: cells} }

func pageDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(dateLayout)
}
