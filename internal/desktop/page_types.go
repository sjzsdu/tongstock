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

// SortKind is how the values of a column compare when a table sorts by it:
// as the text they are written, as numbers, or as dates.
type SortKind string

const (
	// SortText compares the values as they are written.
	SortText SortKind = "text"
	// SortNumber compares the values as numbers: the percent sign of a
	// change and the thousands separator of a price are ignored.
	SortNumber SortKind = "number"
	// SortDate compares the values as dates, YYYY-MM-DD.
	SortDate SortKind = "date"
)

// PageColumn describes one visible column of a native list page.
type PageColumn struct {
	Key   string
	Label string
}

// SortKind is how the values of the column compare when the table sorts by
// it. The kind of every column is kept in one table (desk_table.go), so
// that the pages and the read models that name a column agree on how it
// sorts without each of them saying it again.
func (c PageColumn) SortKind() SortKind { return columnSortKind(c.Key) }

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
	// Groups is the list of groups a page's rows fall into when the read
	// model has one — 自选股 groups, which exist on their own and so are
	// listed even where no row stands. Pages without groups leave it nil.
	Groups []string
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
