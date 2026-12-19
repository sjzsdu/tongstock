package desktop

import "testing"

// TestTheUniversePageShowsADashForAZeroPrice checks that the securities
// master page uses the same rule as the watchlist: a price of zero is a
// missing quote, so neither the price nor the change is invented.
func TestTheUniversePageShowsADashForAZeroPrice(t *testing.T) {
	view := UniverseView{Rows: []UniverseRow{
		{Code: "600519", Name: "贵州茅台", Exchange: "sh", Price: 1688.5, ChangePct: 1.25, MarketCap: 21000.5},
		{Code: "000001", Name: "平安银行", Exchange: "sz", Price: 0, ChangePct: 2.5, MarketCap: 1234},
	}}
	rows := universePageRows(view, "")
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
}
