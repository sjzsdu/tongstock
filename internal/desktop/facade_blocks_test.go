package desktop

import (
	"math"
	"testing"

	"github.com/sjzsdu/tongstock/pkg/stockinfo"
)

// TestSummarizeBlockCountsAndAggregates checks that one block's members are
// counted into advance/decline/flat/no-quote buckets, its caps are summed,
// the average change counts only quoted members, and the leader is the top
// gainer.
func TestSummarizeBlockCountsAndAggregates(t *testing.T) {
	infos := map[string]stockinfo.StockInfo{
		"600001": {Code: "600001", Name: "甲", Price: 10, ChangePct: 3.2, MarketCap: 200, TotalMarketCap: 250, Exchange: "sh"},
		"600002": {Code: "600002", Name: "乙", Price: 20, ChangePct: -1.5, MarketCap: 80, Exchange: "sz"},
		"600003": {Code: "600003", Name: "丙", Price: 15, ChangePct: 0, MarketCap: 10, Exchange: "bj"},
		"600004": {Code: "600004", Name: "丁", Price: 0, ChangePct: 0, MarketCap: 0},
	}
	codes := []string{"600001", "600002", "600003", "600004", "600999"} // 600999 主数据缺失

	s := summarizeBlock("测试板块", "block_zs.dat", codes, infos)

	if s.Count != 5 {
		t.Errorf("Count = %d, want 5", s.Count)
	}
	if s.Up != 1 || s.Down != 1 || s.Flat != 1 || s.NoQuote != 2 {
		t.Errorf("buckets = up %d down %d flat %d noquote %d, want 1/1/1/2",
			s.Up, s.Down, s.Flat, s.NoQuote)
	}
	if want := 290.0; math.Abs(s.LiuCap-want) > 1e-9 {
		t.Errorf("LiuCap = %.2f, want %.2f", s.LiuCap, want)
	}
	if want := 250.0; math.Abs(s.TotalCap-want) > 1e-9 {
		t.Errorf("TotalCap = %.2f, want %.2f", s.TotalCap, want)
	}
	// 平均涨跌只计有行情的三只：(3.2 - 1.5 + 0) / 3。
	if want := (3.2 - 1.5) / 3; math.Abs(s.AvgChange-want) > 1e-9 {
		t.Errorf("AvgChange = %.4f, want %.4f", s.AvgChange, want)
	}
	if s.LeaderCode != "600001" || s.LeaderName != "甲" {
		t.Errorf("leader = %s %s, want 600001 甲", s.LeaderCode, s.LeaderName)
	}
}

// TestSummarizeBlockEmptyMaster checks a block whose codes the master does
// not hold: every member counts as no-quote, caps stay zero, no leader.
func TestSummarizeBlockEmptyMaster(t *testing.T) {
	s := summarizeBlock("空板块", "block_gn.dat", []string{"000001"}, nil)
	if s.Count != 1 || s.NoQuote != 1 {
		t.Errorf("count/noquote = %d/%d, want 1/1", s.Count, s.NoQuote)
	}
	if s.LiuCap != 0 || s.TotalCap != 0 || s.LeaderCode != "" {
		t.Errorf("empty master should keep zero caps and no leader: %+v", s)
	}
}
