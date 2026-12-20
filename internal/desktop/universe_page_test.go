package desktop

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/pkg/storage"
)

// TestTheUniversePageShowsADashForAZeroPrice checks that the securities
// master page uses the same rule as the watchlist: a price of zero is a
// missing quote, so neither the price nor the change is invented.
func TestTheUniversePageShowsADashForAZeroPrice(t *testing.T) {
	view := UniverseView{Rows: []UniverseRow{
		{Code: "600519", Name: "贵州茅台", Exchange: "sh", Price: 1688.5, ChangePct: 1.25, MarketCap: 21000.5},
		{Code: "000001", Name: "平安银行", Exchange: "sz", Price: 0, ChangePct: 2.5, MarketCap: 1234},
	}}
	rows := universePageRows(view)
	if len(rows) != 2 {
		t.Fatalf("the page built %d rows, want 2", len(rows))
	}
	if rows[0].Cells["price"] != "1688.50" || rows[0].Cells["change"] != "+1.25%" {
		t.Errorf("a valid quote changed: %q / %q", rows[0].Cells["price"], rows[0].Cells["change"])
	}
	if rows[1].Cells["price"] != "—" || rows[1].Cells["change"] != "—" {
		t.Errorf("a zero quote shows %q / %q, want — / —", rows[1].Cells["price"], rows[1].Cells["change"])
	}
	if rows[1].Cells["cap"] != "1234.00" {
		t.Errorf("the market cap was lost: %q", rows[1].Cells["cap"])
	}
	if rows[0].Cells["exchange"] != "上海" {
		t.Errorf("the market of a security shows %q, want 上海", rows[0].Cells["exchange"])
	}
}

// A security the master has no market cap for shows a dash, not a zero.
func TestTheUniversePageShowsADashForAMissingMarketCap(t *testing.T) {
	rows := universePageRows(UniverseView{Rows: []UniverseRow{
		{Code: "830001", Name: "北证测试", Exchange: "bj", Price: 8.8, ChangePct: 0.2},
	}})
	if rows[0].Cells["cap"] != "—" {
		t.Errorf("a missing market cap shows %q, want —", rows[0].Cells["cap"])
	}
	if rows[0].Cells["updated"] != "—" {
		t.Errorf("a missing date shows %q, want —", rows[0].Cells["updated"])
	}
}

// seedUniverseMaster fills the master with 600 Shanghai securities and 3
// Shenzhen ones: more of one market than the list used to hold, so that
// a filter that came after the cut would leave the other market empty.
func seedUniverseMaster(s *storage.Storage) {
	db := s.DB()
	tx, err := db.Begin()
	if err != nil {
		return
	}
	defer tx.Rollback()
	stmt, err := tx.Prepare(`INSERT INTO stockinfo (code, name, exchange, price, change_pct, market_cap, updated_at)
		VALUES (?,?,?,?,?,?,?)`)
	if err != nil {
		return
	}
	defer stmt.Close()
	for i := 0; i < 600; i++ {
		_, _ = stmt.Exec(fmt.Sprintf("60%04d", i), "沪"+strconv.Itoa(i), "sh", 10, 1, 100, 1765800000)
	}
	for i := 0; i < 3; i++ {
		_, _ = stmt.Exec(fmt.Sprintf("00%04d", i), "深"+strconv.Itoa(i), "sz", 10, 1, 100, 1765800000)
	}
	_ = tx.Commit()
}

// The exchange of the filter runs when the master is read: a filter that
// came after the rows were cut left every market but the first one empty.
func TestTheUniverseReadsTheExchangeBeforeItCutsTheList(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedUniverseMaster)

	shenzhen, err := facade.Universe("", "sz")
	if err != nil {
		t.Fatal(err)
	}
	if len(shenzhen.Rows) != 3 {
		t.Fatalf("the master holds 3 Shenzhen securities, the page got %d", len(shenzhen.Rows))
	}
	for _, row := range shenzhen.Rows {
		if row.Exchange != "sz" {
			t.Fatalf("the page got a %s security for the Shenzhen filter", row.Exchange)
		}
	}
	if shenzhen.Exchanges["sh"] != 600 || shenzhen.Exchanges["sz"] != 3 {
		t.Fatalf("the counts of the markets are %v", shenzhen.Exchanges)
	}

	all, err := facade.Universe("", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Rows) != 603 {
		t.Fatalf("the master holds 603 securities, the page got %d", len(all.Rows))
	}

	found, err := facade.Universe("深1", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(found.Rows) != 1 || found.Rows[0].Name != "深1" {
		t.Fatalf("the query kept %d rows, want the one named 深1", len(found.Rows))
	}

	// A market the master does not hold says so, instead of showing an
	// empty table without a word.
	beijing, err := facade.Universe("", "bj")
	if err != nil {
		t.Fatal(err)
	}
	if len(beijing.Rows) != 0 {
		t.Fatalf("the master holds no Beijing security, the page got %d", len(beijing.Rows))
	}
	if !strings.Contains(beijing.Note, "北交所") {
		t.Fatalf("the page does not say that the master has no Beijing security: %q", beijing.Note)
	}
}

// universeMasterFake is the securities master the page reads: it holds
// the securities and says which filter the page asked for.
type universeMasterFake struct {
	mu        sync.Mutex
	queries   []string
	exchanges []string
	rows      []UniverseRow
}

func (f *universeMasterFake) Universe(query, exchange string) (UniverseView, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queries = append(f.queries, query)
	f.exchanges = append(f.exchanges, exchange)
	view := UniverseView{Total: len(f.rows), Exchanges: map[string]int{}}
	for _, row := range f.rows {
		view.Exchanges[row.Exchange]++
		if exchange != "" && row.Exchange != exchange {
			continue
		}
		if query != "" && !strings.Contains(row.Code, query) && !strings.Contains(row.Name, query) {
			continue
		}
		view.Matched++
		view.Rows = append(view.Rows, row)
	}
	return view, nil
}

// asked is the filter the page asked for last.
func (f *universeMasterFake) asked() (string, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.queries) == 0 {
		return "", ""
	}
	return f.queries[len(f.queries)-1], f.exchanges[len(f.exchanges)-1]
}

// The page asks the master for the market the user picks, and for the
// code it types: the filter is the master's work, not the page's.
func TestTheUniversePageAsksTheMasterForTheFilter(t *testing.T) {
	svc := &universeMasterFake{rows: []UniverseRow{
		{Code: "600519", Name: "贵州茅台", Exchange: "sh", Price: 1688.5, ChangePct: 1.25, MarketCap: 21000.5},
		{Code: "000001", Name: "平安银行", Exchange: "sz", Price: 12.3, ChangePct: -0.5, MarketCap: 1234},
		{Code: "830001", Name: "北证测试", Exchange: "bj", Price: 8.8, ChangePct: 0.2, MarketCap: 12},
	}}
	tt := ui.NewTester(func() { UniversePage(svc, nil)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("贵州茅台") {
		t.Fatalf("the page shows no security; texts %q", tt.Texts())
	}
	if !tt.HasText("上海 1") {
		t.Fatalf("the head does not count the markets; texts %q", tt.Texts())
	}

	// Picking a market asks the master for that market alone.
	if err := tt.Click("深圳"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if _, exchange := svc.asked(); exchange != "sz" {
		t.Fatalf("the page asked for %q, want sz", exchange)
	}
	if tt.HasText("贵州茅台") {
		t.Fatalf("the page keeps the securities of another market; texts %q", tt.Texts())
	}
	if !tt.HasText("平安银行") {
		t.Fatalf("the page lost the securities of the market it shows; texts %q", tt.Texts())
	}

	// The search asks the master for what was typed.
	if err := tt.Focus("搜索证券主数据"); err != nil {
		t.Fatal(err)
	}
	tt.Type("000001")
	if err := tt.Click("查询"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	query, exchange := svc.asked()
	if query != "000001" {
		t.Fatalf("the page asked for %q, want 000001", query)
	}
	if exchange != "sz" {
		t.Fatalf("the page asked for %q, want sz", exchange)
	}
}

// The table takes the room the window has and scrolls inside it: a long
// list must not push the page past the window.
func TestTheUniversePageKeepsALongListInsideTheWindow(t *testing.T) {
	rows := make([]UniverseRow, 0, 1000)
	for i := 0; i < 1000; i++ {
		rows = append(rows, UniverseRow{
			Code: fmt.Sprintf("60%04d", i), Name: "证券" + strconv.Itoa(i),
			Exchange: "sh", Price: 10, MarketCap: 100,
		})
	}
	svc := &universeMasterFake{rows: rows}
	tt := ui.NewTester(func() { UniversePage(svc, nil)("") }, 1280, 800)
	settle(tt)

	// The count of the table sits at the end of its card: it is inside
	// the window only when the table scrolls inside the card.
	count, ok := tt.Find("共 1000 行")
	if !ok {
		t.Fatalf("the table does not count its rows; texts %q", tt.Texts())
	}
	if count.Y+count.H > 800 {
		t.Fatalf("the table pushes the page past the window: the count sits at %v", count)
	}
	// A row far down the list is not on the screen: the table scrolls,
	// it does not grow.
	if tt.HasText("证券999") {
		t.Fatalf("the table shows every row at once; it does not scroll")
	}

	// The wheel over the table moves the rows: the list scrolls inside
	// its own card.
	first, ok := tt.Find("600000")
	if !ok {
		t.Fatalf("the table shows no row; texts %q", tt.Texts())
	}
	before := tt.Texts()
	tt.Scroll(first.Center(), 0, 300)
	settle(tt)
	if tt.HasText("600000") {
		t.Fatalf("the table did not scroll: the first row is still on the screen")
	}
	if slices.Equal(before, tt.Texts()) {
		t.Fatalf("the table did not scroll: the screen shows the same rows")
	}
}

// The explanations of the page are tooltips: the card does not spend a
// line of the page on them.
func TestTheUniversePageKeepsItsExplanationsInTooltips(t *testing.T) {
	svc := &universeMasterFake{rows: []UniverseRow{
		{Code: "600519", Name: "贵州茅台", Exchange: "sh", Price: 1688.5, MarketCap: 21000.5},
	}}
	tt := ui.NewTester(func() { UniversePage(svc, nil)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("说明") {
		t.Fatalf("the card of the filter has no mark to ask for its explanation; texts %q", tt.Texts())
	}
	if tt.HasText("按代码或名称过滤；留空显示全部（最多 500 行）。") {
		t.Fatalf("the page still writes the explanation on the page; texts %q", tt.Texts())
	}
}

// The page shows the reason why it shows nothing: an empty table with a
// word about it, not a blank card.
func TestTheUniversePageSaysWhyItShowsNothing(t *testing.T) {
	svc := &universeMasterFake{rows: []UniverseRow{
		{Code: "600519", Name: "贵州茅台", Exchange: "sh", Price: 1688.5},
	}}
	tt := ui.NewTester(func() { UniversePage(svc, nil)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("北交所"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("没有证券") {
		t.Fatalf("the page shows no empty state; texts %q", tt.Texts())
	}
}
