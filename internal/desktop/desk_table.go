package desktop

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// narrowHiddenColumns is the column each list page drops in a narrow
// window, where the sidebar folds (desktop-shell states.md).
var narrowHiddenColumns = map[string]string{
	PageMethods:   "updated",
	PageSelection: "date",
	PageWatchlist: "added",
	PageBlocks:    "desc",
	PageBlockList: "ud",
	PageUniverse:  "updated",
	PageTopics:    "sources",
	PageMarket:    "universe",
}

// narrowHiddenColumn is the key of the column the page hides in a narrow
// window, "" when it hides none.
func narrowHiddenColumn(pageID string) string {
	return narrowHiddenColumns[pageID]
}

// PageBlocksMembers is the read model id of the members of one block: its
// rows drill down to the stock of the member, as the rows of a list page do.
const PageBlocksMembers = "blocks-members"

// PagePoolMembers is the read model id of the member table of one stock
// pool in its detail view: its rows drill down to the stock of the member.
const PagePoolMembers = "pool-members"

// PageBlockList is the read model id of the block list page itself. It is
// separate from PageBlocks (the stock pool) so the two tables' column
// preferences do not share one id.
const PageBlockList = "block-list"

// drillCellKey is the cell of a row that names the stock its click drills
// into: the method row carries its ID, the signal and watchlist rows the
// stock code (desktop-shell spec §3). The rows of 股票池 have
// no stock behind them and do not drill down.
func drillCellKey(pageID string) string {
	switch pageID {
	case PageMethods:
		return "id"
	case PageSelection, PageWatchlist, PageUniverse, PageTopics, PageBlocksMembers, PagePoolMembers:
		return "code"
	default:
		return ""
	}
}

// listColumnSpec is how one column of a list table lays out in both the
// header row and the data rows: the fixed width it takes, and whether its
// text is long enough that it truncates with the whole text on hover
// (desktop-shell states.md 超长文本列).
type listColumnSpec struct {
	width int
	long  bool
}

// listColumnSpecs are the fixed widths the pages share. A column outside
// this table takes listDefaultColumnWidth, so a read model that adds one
// still lines its header up with its rows.
var listColumnSpecs = map[string]listColumnSpec{
	"rank":        {width: 56},
	"code":        {width: 88},
	"action":      {width: 88},
	"op":          {width: 150},
	"actions":     {width: 216},
	"score":       {width: 80},
	"signals":     {width: 180, long: true},
	"err":         {width: 200, long: true},
	"version":     {width: 64},
	"health":      {width: 80},
	"side":        {width: 64},
	"status":      {width: 96},
	"reliability": {width: 104},
	"filters":     {width: 72},
	"group":       {width: 120},
	"updated":     {width: 110},
	"date":        {width: 110},
	"added":       {width: 110},
	"id":          {width: 140, long: true},
	"name":        {width: 200, long: true},
	"note":        {width: 220, long: true},
	"desc":        {width: 240, long: true},
	"reason":      {width: 220, long: true},
	"exit":        {width: 220, long: true},
	"window":      {width: 190, long: true},
	"buy_window":  {width: 320, long: true},
	"trades":      {width: 96},
	"winrate":     {width: 80},
	"return":      {width: 96},
	"drawdown":    {width: 88},
	"sharpe":      {width: 72},
	"close":       {width: 90},
	"ma5":         {width: 84},
	"ma10":        {width: 84},
	"ma20":        {width: 84},
	"ma60":        {width: 84},
	"dif":         {width: 84},
	"dea":         {width: 84},
	"macd":        {width: 84},
	"k":           {width: 70},
	"d":           {width: 70},
	"j":           {width: 70},
	"rsi6":        {width: 70},
	"price":       {width: 96},
	"change":      {width: 96},
	"qty":         {width: 72},
	"cost":        {width: 96},
	"pnl":         {width: 96},
	"pct":         {width: 88},
	"amount":      {width: 136},
	"cap":         {width: 136},
	"exchange":    {width: 88},
	"turnover":    {width: 88},
	"mentions":    {width: 80},
	"hot":         {width: 80},
	"coverage":    {width: 96},
	"ready":       {width: 96},
	"frozen":      {width: 72},
	"scan":        {width: 88},
	"block":       {width: 128},
	"type":        {width: 80},
	"count":       {width: 96},
	"liu":         {width: 120},
	"total":       {width: 120},
	"avg":         {width: 96},
	"ud":          {width: 96},
	"leader":      {width: 160, long: true},
	// example shares room the other columns leave (width 0 is a flex
	// column in mygo's table), so the block table fills its card and the
	// sample codes are no longer squeezed into a narrow, folded cell.
	// long gives the whole value on hover when a window is too narrow.
	"example":   {width: 0, long: true},
	"sources":   {width: 128},
	"universe":  {width: 128},
	"category":  {width: 96},
	"fenhong":   {width: 112},
	"song":      {width: 120},
	"peigu":     {width: 112},
	"time":      {width: 104},
	"match":     {width: 96},
	"unmatched": {width: 96},
	"key":       {width: 160},
	"value":     {width: 240, long: true},
	"check":     {width: 180},
	"message":   {width: 240, long: true},
	// viewed_at is when the user viewed a stock: 个股浏览历史's own column.
	"viewed_at": {width: 136},
	// 每日复盘的数字列：加入价与最新价、后续各日涨跌与最大涨跌。
	"added_price": {width: 96},
	"latest":      {width: 96},
	"latest_pct":  {width: 96},
	"today_pct":   {width: 96},
	"maxgain":     {width: 96},
	"maxdd":       {width: 96},
}

// listDefaultColumnWidth is the width of a column the read model adds that
// listColumnSpecs does not name.
const listDefaultColumnWidth = 120

func listColumnSpecOf(key string) listColumnSpec {
	if spec, ok := listColumnSpecs[key]; ok {
		return spec
	}
	return listColumnSpec{width: listDefaultColumnWidth}
}

// columnSortKinds is how the values of each column compare when the table
// sorts by it: the columns of numbers and of dates compare as such, the
// others as text.
var columnSortKinds = map[string]SortKind{
	"rank":        SortNumber,
	"trades":      SortNumber,
	"winrate":     SortNumber,
	"return":      SortNumber,
	"drawdown":    SortNumber,
	"sharpe":      SortNumber,
	"score":       SortNumber,
	"health":      SortNumber,
	"filters":     SortNumber,
	"version":     SortNumber,
	"count":       SortNumber,
	"liu":         SortNumber,
	"total":       SortNumber,
	"avg":         SortNumber,
	"price":       SortNumber,
	"change":      SortNumber,
	"amount":      SortNumber,
	"cap":         SortNumber,
	"qty":         SortNumber,
	"cost":        SortNumber,
	"pnl":         SortNumber,
	"pct":         SortNumber,
	"turnover":    SortNumber,
	"mentions":    SortNumber,
	"hot":         SortNumber,
	"coverage":    SortNumber,
	"match":       SortNumber,
	"unmatched":   SortNumber,
	"ma5":         SortNumber,
	"ma10":        SortNumber,
	"ma20":        SortNumber,
	"ma60":        SortNumber,
	"dif":         SortNumber,
	"dea":         SortNumber,
	"macd":        SortNumber,
	"k":           SortNumber,
	"d":           SortNumber,
	"j":           SortNumber,
	"rsi6":        SortNumber,
	"fenhong":     SortNumber,
	"song":        SortNumber,
	"peigu":       SortNumber,
	"date":        SortDate,
	"updated":     SortDate,
	"added":       SortDate,
	"viewed_at":   SortDate,
	"added_price": SortNumber,
	"latest":      SortNumber,
	"latest_pct":  SortNumber,
	"today_pct":   SortNumber,
	"maxgain":     SortNumber,
	"maxdd":       SortNumber,
}

// columnSortKind is how the values of the column of the given key compare
// when the table sorts by it.
func columnSortKind(key string) SortKind {
	if kind, ok := columnSortKinds[key]; ok {
		return kind
	}
	// 每日复盘的第 N 日列（d1、d3、d20…）都是百分比数字。
	if isForwardDayColumn(key) {
		return SortNumber
	}
	return SortText
}

// deskRow is one row of a desk table: the record and the key that names
// it, which stays with it as the rows are sorted.
type deskRow struct {
	row PageRow
	key string
}

// deskRows are the rows of a table, in the order the user sorted them.
func deskRows(rows []PageRow, orders []ui.SortOrder) []deskRow {
	out := make([]deskRow, len(rows))
	used := make(map[string]int, len(rows))
	for i, r := range rows {
		base := deskRowKey(r)
		key := base
		switch {
		case base == "":
			key = fmt.Sprintf("row:%d", i)
		case used[base] > 0:
			key = fmt.Sprintf("%s#%d", base, used[base])
		}
		used[base]++
		out[i] = deskRow{row: r, key: key}
	}
	sortDeskRows(out, orders)
	return out
}

// deskTableRows are the rows of a table with the keys its selection uses.
// A page that gives RowKey gets those keys on every row: the watchlist is
// keyed by code, so a row chosen before filtering is still the same row
// after the filter hides it.
func deskTableRows(opts DeskTableOptions, orders []ui.SortOrder) []deskRow {
	rows := deskRows(opts.Rows(), orders)
	if opts.RowKey == nil {
		return rows
	}
	for i := range rows {
		if key := opts.RowKey(rows[i].row); key != "" {
			rows[i].key = key
		}
	}
	return rows
}

// deskRowKey names a row by what says which row it is: the block and the
// code of a member, the code, the ID, the date, the rank or the name. A
// row that says none of them is named by its place, so that every key of
// the table is unique.
func deskRowKey(row PageRow) string {
	if block := row.Cells["block"]; block != "" {
		return "block:" + block + "/" + row.Cells["code"]
	}
	for _, key := range []string{"code", "id", "date", "rank", "name", "check"} {
		if value := row.Cells[key]; value != "" {
			return key + ":" + value
		}
	}
	return ""
}

// sortDeskRows sorts the rows as the table's order says: by the columns it
// names, the first first, each descending when it says so.
func sortDeskRows(rows []deskRow, orders []ui.SortOrder) {
	if len(orders) == 0 {
		return
	}
	sort.SliceStable(rows, func(i, j int) bool {
		for _, o := range orders {
			c := compareCell(rows[i].row.Cells[o.Column], rows[j].row.Cells[o.Column], columnSortKind(o.Column))
			if c == 0 {
				continue
			}
			if o.Descending {
				return c > 0
			}
			return c < 0
		}
		return false
	})
}

// compareCell compares two cell values as the column's kind says: as
// numbers, as dates or as text.
func compareCell(a, b string, kind SortKind) int {
	switch kind {
	case SortNumber:
		return compareNumber(a, b)
	case SortDate:
		return compareDate(a, b)
	default:
		return strings.Compare(a, b)
	}
}

// compareNumber compares two cell values as numbers: the percent signs and
// the thousands separators of a price are ignored, and a value that is not
// a number sorts after the ones that are.
func compareNumber(a, b string) int {
	na, oka := numberOf(a)
	nb, okb := numberOf(b)
	switch {
	case oka && okb:
		switch {
		case na < nb:
			return -1
		case na > nb:
			return 1
		default:
			return 0
		}
	case oka:
		return -1
	case okb:
		return 1
	default:
		return strings.Compare(a, b)
	}
}

// numberOf is the number a cell value starts with, and whether it is one.
// A '#' before it, as a rank has, is not part of the number.
func numberOf(text string) (float64, bool) {
	return parseCellNumber(text)
}

// parseCellNumber reads the number a cell value starts with: a sign, a
// decimal with thousands separators, and an optional 万 or 亿 after it.
// A trailing '%' is a unit, not a multiplier; the rest of the text — the
// "元" of "1.2 万元", for instance — is ignored.
func parseCellNumber(text string) (float64, bool) {
	s := strings.TrimSpace(text)
	s = strings.TrimPrefix(s, "#")
	i := 0
	if i < len(s) && (s[i] == '-' || s[i] == '+') {
		i++
	}
	digits := false
	for i < len(s) {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			digits = true
		case c == '.' && digits:
		case c == ',':
		default:
			goto done
		}
		i++
	}
done:
	if !digits {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(s[:i], ",", ""), 64)
	if err != nil {
		return 0, false
	}
	switch rest := strings.TrimSpace(s[i:]); {
	case strings.HasPrefix(rest, "万"):
		v *= 1e4
	case strings.HasPrefix(rest, "亿"):
		v *= 1e8
	}
	return v, true
}

// compareDate compares two cell values as dates: the day of a date, the
// minute of a date with one, and the text itself when it is neither.
func compareDate(a, b string) int {
	ta, oka := dateOf(a)
	tb, okb := dateOf(b)
	switch {
	case oka && okb:
		switch {
		case ta.Before(tb):
			return -1
		case ta.After(tb):
			return 1
		default:
			return 0
		}
	case oka:
		return -1
	case okb:
		return 1
	default:
		return strings.Compare(a, b)
	}
}

// dateOf is the date a cell value is, and whether it is one.
func dateOf(text string) (time.Time, bool) {
	s := strings.TrimSpace(text)
	for _, layout := range []string{dateLayout, dateTimeLayout} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// DeskTableOptions are the parts of a table of the desktop: what it shows
// and what a click on it does.
type DeskTableOptions struct {
	// PageID is the read model the table shows: the narrow window hides
	// the column that page hides.
	PageID string
	// Columns are the columns of the table, in order.
	Columns []PageColumn
	// Rows are the rows of the table, read when it shows.
	Rows func() []PageRow
	// OnActivate is what opens a row of the table.
	OnActivate func(PageRow)
	// OnChosen is what the page does with the row the user chose: it is
	// called with the row when one row is chosen.
	OnChosen func(PageRow)
	// DrillKey is the column that names the stock a row opens: the code
	// of a stock, as the page drills down to it. Empty when the rows of
	// the page have no stock behind them.
	DrillKey string
	// Chosen are the rows the user chose; a nil one lets the table keep
	// its own.
	Chosen *ui.Set[string]
	// RowKey names a row for the selection, when the page wants a key
	// other than the default one. The watchlist uses the code, so that
	// a chosen row stays chosen when the filter hides it.
	RowKey func(PageRow) string
	// Cell makes the content of a cell, when the page has one of its own.
	Cell func(row PageRow, col PageColumn)
	// FillHeight makes the table take the rest of the column.
	FillHeight bool
	// EmptyTitle and EmptyHint say what the table shows when it is empty:
	// the hint is read when the table shows that it is empty.
	EmptyTitle string
	EmptyHint  func() string
}

// DeskTable renders the table of a page: the columns the user sorts,
// resizes and pins, the rows of a read model, and the line that counts
// them. The rows scroll in both directions inside the card, and the table
// keeps its place when the data changes.
//
// The columns sort as their kind says — as numbers, as dates or as text —
// and a click in a row of a page that drills down opens the stock it
// names.
// The rows the user chose are in Chosen, which the page may read to act
// on them; a nil Chosen lets the table keep its own.
func DeskTable(opts DeskTableOptions) {
	chosen := opts.Chosen
	if chosen == nil {
		chosen = ui.NewSet[string]()
	}
	sortBy := ui.NewSignalFunc[[]ui.SortOrder](nil, slices.Equal)
	drill := opts.DrillKey
	if drill == "" {
		drill = drillCellKey(opts.PageID)
	}
	emptyTitle := opts.EmptyTitle
	if emptyTitle == "" {
		emptyTitle = "没有数据"
	}

	card := ui.Column().Style(shellCardStyle)
	if opts.FillHeight {
		card = card.Style(style.Grow(1), style.MinHeight(0))
	}
	card.Children(func() {
		if opts.OnChosen != nil {
			// The row the user chose is the one the set holds; the
			// page is told of it when it changes.
			ui.WatchFunc(func() []string { return chosen.Keys() }, func(keys, _ []string) {
				if len(keys) != 1 {
					return
				}
				for _, r := range deskTableRows(opts, nil) {
					if r.key == keys[0] {
						opts.OnChosen(r.row)
						return
					}
				}
			}, slices.Equal)
		}
		ui.Show(func() bool { return len(opts.Rows()) > 0 }, func() {
			// The table is made anew when its columns change: the narrow
			// window drops one of them.
			ui.DynamicOn(
				func() string { return deskColumnKeys(listVisibleColumns(opts.PageID, opts.Columns)) },
				func(key string) {
					visible := deskColumnsByKey(opts.Columns, key)
					ui.Table(
						func() []deskRow { return deskTableRows(opts, sortBy.Get()) },
						func(r deskRow) string { return r.key },
						deskTableColumns(opts.PageID, visible),
						func(r deskRow, col int) { deskCellOf(opts, r, visible[col], drill) },
					).
						SortBy(sortBy).
						SelectMany(chosen).
						KeepOffset(true).
						ScrollbarAxes(true, true)
				},
			)
		})
		ui.Show(func() bool { return len(opts.Rows()) == 0 }, func() {
			hint := ""
			if opts.EmptyHint != nil {
				hint = opts.EmptyHint()
			}
			EmptyState(emptyTitle, hint, nil)
		})
		ui.Text(func() string { return fmt.Sprintf("共 %d 行", len(opts.Rows())) }).Style(shellMutedText)
	})
}

// deskCellOf is the content of one cell: the page's own, when it has one,
// and the value of the column otherwise.
func deskCellOf(opts DeskTableOptions, r deskRow, col PageColumn, drill string) {
	if opts.Cell != nil {
		opts.Cell(r.row, col)
		return
	}
	deskCell(r, col, drill, opts.OnActivate)
}

// rowKey keys a row by the cell that names it: the block of a membership
// row, then the code, the ID or the date the page shows.
func rowKey(row PageRow) string { return deskRowKey(row) }

// openStock opens the detail page of the stock with the code: it is where
// the rows that name a stock go.
func openStock(navigate func(string), code string) {
	if navigate == nil || code == "" {
		return
	}
	navigate(shell.StockPath(code))
}

// deskTableOf is the table of a page whose columns come with its data:
// the columns are read where the table is made, so that the table waits
// for the data to land instead of losing itself.
func deskTableOf(data *ui.Async[PageData], opts DeskTableOptions) {
	ui.Show(func() bool { return len(data.Get().Columns) > 0 }, func() {
		opts.Columns = data.Get().Columns
		DeskTable(opts)
	})
}

// narrowHiddenColumnKeys are the columns the page drops in a narrow
// window. 自选股 drops the figures beside the operation column too, so the
// edit and delete buttons on the right stay reachable without a sideways
// scroll.
func narrowHiddenColumnKeys(pageID string) []string {
	if pageID == PageWatchlist {
		return []string{"added", "amount", "cap"}
	}
	if key := narrowHiddenColumn(pageID); key != "" {
		return []string{key}
	}
	return nil
}

// listVisibleColumns drops the columns the page hides in a narrow window
// (desktop-shell states.md) and keeps the rest in order: the rule the
// tables of the desktop share.
func listVisibleColumns(pageID string, cols []PageColumn) []PageColumn {
	hidden := narrowHiddenColumnKeys(pageID)
	if len(hidden) == 0 || windowWidth() >= shell.NarrowWidth {
		return cols
	}
	drop := make(map[string]bool, len(hidden))
	for _, key := range hidden {
		drop[key] = true
	}
	out := make([]PageColumn, 0, len(cols))
	for _, c := range cols {
		if !drop[c.Key] {
			out = append(out, c)
		}
	}
	return out
}

// deskColumnKeys is the key of a set of columns: their keys in order, so
// that the table is made anew when the window hides one of them.
func deskColumnKeys(cols []PageColumn) string {
	keys := make([]string, len(cols))
	for i, c := range cols {
		keys[i] = c.Key
	}
	return strings.Join(keys, "\x00")
}

// deskColumnsByKey are the columns the key names, in the order of the key.
func deskColumnsByKey(cols []PageColumn, key string) []PageColumn {
	if key == "" {
		return nil
	}
	byKey := make(map[string]PageColumn, len(cols))
	for _, c := range cols {
		byKey[c.Key] = c
	}
	out := make([]PageColumn, 0, len(cols))
	for _, k := range strings.Split(key, "\x00") {
		if c, ok := byKey[k]; ok {
			out = append(out, c)
		}
	}
	return out
}

// stockNameColumnWidth is the width of a column that holds a stock's short
// name: four Hanzi are the usual length, with room for an ST prefix and the
// column header.
const stockNameColumnWidth = 96

// watchlistColumnWidths are the widths the 自选股 table uses so that all
// ten of its columns — including the operation column on the right — fit in
// a normal window without a horizontal scroll.
var watchlistColumnWidths = map[string]int{
	"group":  100,
	"note":   160,
	"amount": 120,
	"cap":    120,
	"added":  100,
	"op":     130,
}

// deskTableColumns are the columns of the table as the table wants them:
// the width the pages share, the numbers to the right, and the first
// column pinned so that it stays while the others scroll.
func deskTableColumns(pageID string, cols []PageColumn) []ui.TableColumn {
	hasCode := false
	for _, c := range cols {
		if c.Key == "code" {
			hasCode = true
			break
		}
	}
	out := make([]ui.TableColumn, len(cols))
	for i, c := range cols {
		width := listColumnSpecOf(c.Key).width
		if c.Key == "name" && hasCode {
			// 名称 / 简称 beside 代码 is always a stock's short name, not a
			// longer title such as a method, pool or task name.
			width = stockNameColumnWidth
		}
		if pageID == PageWatchlist {
			if w, ok := watchlistColumnWidths[c.Key]; ok {
				width = w
			}
		}
		out[i] = ui.TableColumn{
			Title:    c.Label,
			ID:       c.Key,
			Width:    float32(width),
			MinWidth: 48,
			Sortable: true,
			Frozen:   i == 0,
			Align:    deskColumnAlign(c),
		}
	}
	return out
}

// deskColumnAlign is where the content of a column sits: the numbers to
// the right, the rest to the left.
func deskColumnAlign(c PageColumn) style.Alignment {
	if c.SortKind() == SortNumber {
		return style.End
	}
	return style.Start
}

// deskCell renders one cell of the table: the value of the column, and —
// when the page drills down to a stock — a click that opens the row. A
// click anywhere in the row opens it, as the row did before the table
// took its place. A long text keeps its whole value on hover, as
// states.md asks.
func deskCell(r deskRow, col PageColumn, drill string, onActivate func(PageRow)) ui.Element {
	value := r.row.Cells[col.Key]
	cell := ui.Text(value)
	if drill != "" && onActivate != nil {
		if r.row.Cells[drill] != "" {
			cell.OnClick(func() { onActivate(r.row) })
			cell.Style(style.Cursor(style.CursorPointer))
		}
	}
	if listColumnSpecOf(col.Key).long {
		// A long value keeps to one line and is cut with an ellipsis: the
		// rows of the table are as high as the table's, so a value that
		// wrapped would spill out of its row and over the line below it.
		// The whole value shows on hover, as states.md asks.
		if value != "" {
			cell.Tooltip(value)
		}
		cell.Style(style.MinWidth(0), style.SingleLine(true))
	}
	cell.Style(deskCellStyle(col.Key, value))
	return cell
}

// directionColumnKeys are the columns whose value says in which direction
// the market moved: they are written in the colour of the movement.
var directionColumnKeys = map[string]bool{
	"change":     true,
	"pnl":        true,
	"pct":        true,
	"latest_pct": true,
	"today_pct":  true,
	"maxgain":    true,
	"maxdd":      true,
}

// isForwardDayColumn reports whether the key names one of the daily review's
// forward-day columns (d1, d3, d20 …).
func isForwardDayColumn(key string) bool {
	if len(key) <= 1 || key[0] != 'd' {
		return false
	}
	_, err := strconv.Atoi(key[1:])
	return err == nil
}

// isDirectionColumn reports whether the column is a move against the added
// price, written in the colour of its direction: the latest change, the
// highest gain, the largest drawdown and the forward-day columns.
func isDirectionColumn(key string) bool {
	return directionColumnKeys[key] || isForwardDayColumn(key)
}

// deskCellStyle is the style of one cell: the face of the code and the ID
// columns, the colour a change is written in — red when it rose, green
// when it fell, as the Chinese market reads it — and the monospaced face
// of the numbers, which keep their place in a column.
func deskCellStyle(key, value string) style.Attr {
	s := style.Of(
		style.FontSize(shell.FontBody),
		style.TextColor(shell.Text),
	)
	switch {
	case key == "id" || key == "code":
		s = style.Of(
			style.FontSize(shell.FontBody),
			style.TextColor(shell.Text),
			style.Font(monoFont),
		)
	case isDirectionColumn(key):
		s = style.Of(
			style.FontSize(shell.FontBody),
			style.TextColor(deskChangeColor(value)),
			style.Font(monoFont),
		)
	case columnSortKind(key) == SortNumber:
		s = style.Of(
			style.FontSize(shell.FontBody),
			style.TextColor(shell.Text),
			style.Font(monoFont),
		)
	}
	return s
}

// deskBadge is a value written in the colour of the state it belongs to:
// a ready snapshot green, a blocked one red.
func deskBadge(value, status string) {
	color := shell.Text
	switch status {
	case "ready":
		color = shell.StatusOK
	case "blocked":
		color = shell.StatusBlocked
	}
	ui.Text(value).Style(style.Of(
		style.FontSize(shell.FontBody),
		style.TextColor(color),
		style.Font(monoFont),
		style.Background(shell.Surface),
		style.Radius(shell.Radius6),
		style.Padding(shell.Space4, shell.Space8),
	))
}

// deskChangeColor is the colour a change is written in: red when it rose,
// green when it fell, as the Chinese market reads it. A value that did not
// move — and a value that is missing — keeps the neutral colour, so that
// a flat or an unknown price is never read as a rise.
func deskChangeColor(value string) style.Color {
	text := strings.TrimSpace(value)
	if text == "" || text == "—" || text == "-" {
		return shell.PriceFlat
	}
	// The number decides the direction: a flat "+0.00%" is neutral, and
	// so is a value the master has not got. Only text that cannot be
	// read as a number falls back to its sign.
	if number, ok := parseCellNumber(text); ok {
		switch {
		case number > 0:
			return shell.PriceUp
		case number < 0:
			return shell.PriceDown
		default:
			return shell.PriceFlat
		}
	}
	if strings.HasPrefix(text, "-") {
		return shell.PriceDown
	}
	if strings.HasPrefix(text, "+") {
		return shell.PriceUp
	}
	return shell.PriceFlat
}

// deskPriceColor is the colour of a 现价: it takes the colour of the row's
// 涨跌幅, so the direction of the move reads at a glance without looking
// across the row. A price that is missing keeps the neutral text colour.
func deskPriceColor(row PageRow) style.Color {
	price := strings.TrimSpace(row.Cells["price"])
	if price == "" || price == "—" || price == "-" {
		return shell.Text
	}
	return deskChangeColor(row.Cells["change"])
}

// deskPriceStyle is the table style of a 现价, in the colour of its move and
// in the monospaced face the other numbers use.
func deskPriceStyle(row PageRow) style.Attr {
	return style.Of(
		style.FontSize(shell.FontBody),
		style.TextColor(deskPriceColor(row)),
		style.Font(monoFont),
	)
}

// pageTable renders a table from a read model the page already holds. It is
// the same table the list pages show, so a page that adds a tool above its
// table still lines up.
func pageTable(columns []PageColumn, rows func() []PageRow, pageID string, navigate func(string)) {
	pageTableWith(false, columns, rows, pageID, navigate)
}

// pageTableFill is pageTable in a card that takes the rest of the column, so
// that a long table scrolls inside the window instead of pushing the page
// past it. The tab panels use it.
func pageTableFill(columns []PageColumn, rows func() []PageRow, pageID string, navigate func(string)) {
	pageTableWith(true, columns, rows, pageID, navigate)
}

func pageTableWith(fill bool, columns []PageColumn, rows func() []PageRow, pageID string, navigate func(string)) {
	activate := func(row PageRow) {
		if navigate == nil {
			return
		}
		key := drillCellKey(pageID)
		if key == "" {
			return
		}
		if code := row.Cells[key]; code != "" {
			navigate(shell.StockPath(code))
		}
	}
	DeskTable(DeskTableOptions{
		PageID:     pageID,
		Columns:    columns,
		Rows:       rows,
		OnActivate: activate,
		FillHeight: fill,
	})
}
