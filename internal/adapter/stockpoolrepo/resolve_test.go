package stockpoolrepo

import (
	"encoding/json"
	"testing"

	"github.com/sjzsdu/tongstock/pkg/stockinfo"
	"github.com/sjzsdu/tongstock/pkg/stockpool"
)

// TestFilterInfosMatchesEveryCondition checks the filter semantics the pool
// detail view reads: each condition of a pool must hold, an empty list keeps
// every stock, and the same pool matches a different list once the master
// figures change.
func TestFilterInfosMatchesEveryCondition(t *testing.T) {
	infos := []stockinfo.StockInfo{
		{Code: "600001", Name: "甲", Exchange: "sh", Price: 10, ChangePct: 1.5, MarketCap: 800, StFlag: 0},
		{Code: "000002", Name: "乙", Exchange: "sz", Price: 4, ChangePct: -1, MarketCap: 60, StFlag: 1},
		{Code: "830003", Name: "丙", Exchange: "bj", Price: 30, ChangePct: 0, MarketCap: 200, StFlag: 0},
	}
	raw := func(s string) json.RawMessage { return json.RawMessage(s) }
	filters := []stockpool.StockPoolFilter{
		{Field: "marketCap", Operator: "gt", Value: raw("100")},
		{Field: "exchange", Operator: "in", Value: raw(`["sh","bj"]`)},
		{Field: "excludeST", Operator: "eq", Value: raw("true")},
	}
	if got := codes(FilterInfos(infos, filters)); len(got) != 2 || got[0] != "600001" || got[1] != "830003" {
		t.Fatalf("FilterInfos = %v, want [600001 830003]", got)
	}
	if got := len(FilterInfos(infos, nil)); got != 3 {
		t.Fatalf("no conditions matched %d stocks, want all 3", got)
	}

	// The pool is dynamic: once the master marks 600001 ST, it leaves the
	// same pool without the pool changing.
	infos[0].StFlag = 1
	if got := codes(FilterInfos(infos, filters)); len(got) != 1 || got[0] != "830003" {
		t.Fatalf("after the master changed, FilterInfos = %v, want [830003]", got)
	}
}

func codes(infos []stockinfo.StockInfo) []string {
	out := make([]string, 0, len(infos))
	for _, info := range infos {
		out = append(out, info.Code)
	}
	return out
}
