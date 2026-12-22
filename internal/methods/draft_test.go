package methods

import (
	"strings"
	"testing"
)

// draftFloat / draftInt 是测试用的指针构造helper。
func draftFloat(v float64) *float64 { return &v }
func draftInt(v int) *int           { return &v }

// draftIndicator / draftCompare / draftConstant 组装规则树。
func draftIndicator(name string) *Expr {
	return &Expr{Type: NodeIndicator, Indicator: name}
}

func draftCompare(op CmpOp, left, right *Expr) *Expr {
	return &Expr{Type: NodeCompare, Op: op, Left: left, Right: right}
}

func draftConstant(v float64) *Expr {
	return &Expr{Type: NodeConstant, Value: draftFloat(v)}
}

// validDraft 返回一份完整且合法的向导草稿。
func validDraft() Draft {
	return Draft{
		Name:                  "均线多头 + RSI 过滤",
		Description:           "收盘站上 20 日均线且 RSI(14) 未过热时买入，跌破 10 日均线离场。",
		SourceKind:            "structured",
		Universe:              "universe_usable",
		BoardFilter:           []string{"主板"},
		MarketCapMin:          draftFloat(50),
		MarketCapMax:          draftFloat(500),
		AvgSharesPerHolderMin: draftFloat(1000),
		AvgSharesPerHolderMax: draftFloat(100000),
		AvgTurnoverMin:        draftFloat(1),
		AvgTurnoverMax:        draftFloat(20),
		ExcludeST:             true,
		MarketState:           []string{"trend_up"},
		MaxPositions:          5,
		Entry: &Expr{Type: NodeAnd, Children: []*Expr{
			draftCompare(CmpGT, draftIndicator("close"), draftIndicator("ma20")),
			draftCompare(CmpLT, draftIndicator("rsi14"), draftConstant(70)),
		}},
		Exit:           draftCompare(CmpLT, draftIndicator("close"), draftIndicator("ma10")),
		PositionMode:   "pct_equity",
		PositionPct:    draftFloat(0.1),
		HoldingMinDays: 3,
		HoldingMaxDays: 20,
		StopLossPct:    draftFloat(-0.08),
		TakeProfitPct:  draftFloat(0.25),
		Outcome: OutcomeRule{
			HorizonDays:     20,
			TargetReturnPct: draftFloat(0.2),
			PriceBasis:      "close",
			Success:         "close_gte_target",
		},
	}
}

// hasErrorDiag 返回第一条 error 级诊断。
func hasErrorDiag(diags []Diagnostic) (Diagnostic, bool) {
	for _, d := range diags {
		if d.Level == "error" {
			return d, true
		}
	}
	return Diagnostic{}, false
}

func hasDiagCode(diags []Diagnostic, code string) (Diagnostic, bool) {
	for _, d := range diags {
		if d.Code == code {
			return d, true
		}
	}
	return Diagnostic{}, false
}

func TestDraftValidateAcceptsValidDraft(t *testing.T) {
	diags := validDraft().Validate()
	if d, ok := hasErrorDiag(diags); ok {
		t.Fatalf("valid draft must not produce error diagnostics, got %+v", d)
	}
}

func TestDraftToCandidateCompilesAndIsExecutable(t *testing.T) {
	d := validDraft()
	candidate, err := d.ToCandidate()
	if err != nil {
		t.Fatalf("ToCandidate: %v", err)
	}
	// Scope 字段必须落到 Candidate 的平铺字段上。
	if candidate.Universe != d.Universe {
		t.Errorf("universe = %q, want %q", candidate.Universe, d.Universe)
	}
	if candidate.MarketCapMin == nil || *candidate.MarketCapMin != *d.MarketCapMin {
		t.Errorf("market cap min not carried over: %+v", candidate.MarketCapMin)
	}
	if candidate.AvgTurnoverMax == nil || *candidate.AvgTurnoverMax != *d.AvgTurnoverMax {
		t.Errorf("avg turnover max not carried over: %+v", candidate.AvgTurnoverMax)
	}
	if !candidate.ExcludeST {
		t.Error("exclude_st not carried over")
	}
	if candidate.MaxPositions != d.MaxPositions {
		t.Errorf("max_positions = %d, want %d", candidate.MaxPositions, d.MaxPositions)
	}
	if candidate.PositionMode != "pct_equity" || candidate.PositionPct == nil {
		t.Errorf("position not carried over: %+v", candidate)
	}
	if candidate.Outcome == nil || candidate.Outcome.HorizonDays != d.Outcome.HorizonDays {
		t.Errorf("outcome not carried over: %+v", candidate.Outcome)
	}

	method, diags, err := Compile(candidate)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if d, ok := hasErrorDiag(diags); ok {
		t.Fatalf("compiled method must not carry error diagnostics, got %+v", d)
	}
	if !method.IsExecutable() {
		t.Fatalf("compiled method must be executable, diagnostics=%+v", method.Diagnostics)
	}
	if method.ContentHash == "" {
		t.Fatal("compiled method must carry a content hash")
	}
}

func TestDraftValidateReportsFormErrors(t *testing.T) {
	cases := []struct {
		name     string
		mutate   func(*Draft)
		wantCode string
	}{
		{
			name:     "缺名称",
			mutate:   func(d *Draft) { d.Name = "  " },
			wantCode: "NAME_EMPTY",
		},
		{
			name:     "名称超长",
			mutate:   func(d *Draft) { d.Name = strings.Repeat("好", 41) },
			wantCode: "NAME_TOO_LONG",
		},
		{
			name:     "缺股票池",
			mutate:   func(d *Draft) { d.Universe = "" },
			wantCode: "UNIVERSE_EMPTY",
		},
		{
			name:     "空入场规则",
			mutate:   func(d *Draft) { d.Entry = nil },
			wantCode: "ENTRY_MISSING",
		},
		{
			name: "未知指标",
			mutate: func(d *Draft) {
				d.Entry = &Expr{Type: NodeAnd, Children: []*Expr{
					draftCompare(CmpGT, draftIndicator("foo"), draftConstant(1)),
				}}
			},
			wantCode: "INDICATOR_UNKNOWN",
		},
		{
			name:     "指标缺周期",
			mutate:   func(d *Draft) { d.Entry = draftCompare(CmpGT, draftIndicator("ma"), draftConstant(1)) },
			wantCode: "INDICATOR_PARAM_MISSING",
		},
		{
			name:     "仓位比例越界",
			mutate:   func(d *Draft) { d.PositionPct = draftFloat(1.5) },
			wantCode: "POSITION_PCT_RANGE",
		},
		{
			name:     "仓位比例缺失",
			mutate:   func(d *Draft) { d.PositionPct = nil },
			wantCode: "POSITION_PCT_MISSING",
		},
		{
			name:     "固定手数非法",
			mutate:   func(d *Draft) { d.PositionMode = "fixed_lots"; d.PositionLots = draftInt(0) },
			wantCode: "POSITION_LOTS_RANGE",
		},
		{
			name:     "持有期颠倒",
			mutate:   func(d *Draft) { d.HoldingMinDays = 30; d.HoldingMaxDays = 10 },
			wantCode: "HOLDING_RANGE",
		},
		{
			name:     "止损为正",
			mutate:   func(d *Draft) { d.StopLossPct = draftFloat(0.05) },
			wantCode: "STOP_LOSS_SIGN",
		},
		{
			name:     "止盈为负",
			mutate:   func(d *Draft) { d.TakeProfitPct = draftFloat(-0.2) },
			wantCode: "TAKE_PROFIT_SIGN",
		},
		{
			name:     "市值区间颠倒",
			mutate:   func(d *Draft) { d.MarketCapMin = draftFloat(500); d.MarketCapMax = draftFloat(50) },
			wantCode: "MARKET_CAP_RANGE",
		},
		{
			name:     "户均持股区间颠倒",
			mutate:   func(d *Draft) { d.AvgSharesPerHolderMin = draftFloat(2000); d.AvgSharesPerHolderMax = draftFloat(1000) },
			wantCode: "SHARES_PER_HOLDER_RANGE",
		},
		{
			name:     "换手率区间颠倒",
			mutate:   func(d *Draft) { d.AvgTurnoverMin = draftFloat(30); d.AvgTurnoverMax = draftFloat(3) },
			wantCode: "AVG_TURNOVER_RANGE",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := validDraft()
			tc.mutate(&d)
			diags := d.Validate()
			found, ok := hasDiagCode(diags, tc.wantCode)
			if !ok {
				t.Fatalf("want diagnostic %s, got %+v", tc.wantCode, diags)
			}
			if found.Level != "error" {
				t.Errorf("diagnostic %s level = %q, want error", tc.wantCode, found.Level)
			}
			if strings.TrimSpace(found.Path) == "" {
				t.Errorf("diagnostic %s must carry a locatable path", tc.wantCode)
			}
			if _, ok := hasErrorDiag(diags); !ok {
				t.Errorf("expected an error level diagnostic, got %+v", diags)
			}
		})
	}
}

func TestDraftValidateUnknownIndicatorPathIsLocatable(t *testing.T) {
	d := validDraft()
	d.Entry = &Expr{Type: NodeAnd, Children: []*Expr{
		draftCompare(CmpGT, draftIndicator("close"), draftIndicator("foo")),
	}}
	found, ok := hasDiagCode(d.Validate(), "INDICATOR_UNKNOWN")
	if !ok {
		t.Fatal("want INDICATOR_UNKNOWN diagnostic")
	}
	if found.Path != "entry_rule.children[0].right.indicator" {
		t.Errorf("path = %q, want entry_rule.children[0].right.indicator", found.Path)
	}
	if !strings.Contains(found.Detail, "可选") {
		t.Errorf("detail must point at the supported indicators, got %q", found.Detail)
	}
}

func TestDraftValidateFlagsAmbiguousRules(t *testing.T) {
	d := validDraft()
	d.Entry = &Expr{Type: NodeAnd, Children: []*Expr{
		{Type: NodeAmbiguous, AmbiguousSource: "entry_rule", AmbiguousReasons: []string{"无法判断是突破还是回踩"}},
		draftCompare(CmpGT, draftIndicator("close"), draftIndicator("ma20")),
	}}
	diags := d.Validate()
	found, ok := hasDiagCode(diags, "AMBIGUOUS_NODE")
	if !ok {
		t.Fatalf("want AMBIGUOUS_NODE diagnostic, got %+v", diags)
	}
	if found.Level != "ambiguous" {
		t.Errorf("level = %q, want ambiguous", found.Level)
	}
	if found.Path != "entry_rule.children[0]" {
		t.Errorf("path = %q, want entry_rule.children[0]", found.Path)
	}
}

func TestCandidateFromCompiledRoundTripKeepsContentHash(t *testing.T) {
	candidate, err := validDraft().ToCandidate()
	if err != nil {
		t.Fatalf("ToCandidate: %v", err)
	}
	first, diags, err := Compile(candidate)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if d, ok := hasErrorDiag(diags); ok {
		t.Fatalf("compile error: %+v", d)
	}

	rebuilt, err := CandidateFromCompiled(first)
	if err != nil {
		t.Fatalf("CandidateFromCompiled: %v", err)
	}
	second, _, err := Compile(rebuilt)
	if err != nil {
		t.Fatalf("re-Compile: %v", err)
	}
	if first.ContentHash != second.ContentHash {
		t.Fatalf("round trip changed content hash: %s -> %s", first.ContentHash, second.ContentHash)
	}
	if !second.IsExecutable() {
		t.Fatalf("round tripped method must stay executable, diagnostics=%+v", second.Diagnostics)
	}
}

func TestCandidateFromCompiledCarriesScopeAndRules(t *testing.T) {
	candidate, err := validDraft().ToCandidate()
	if err != nil {
		t.Fatalf("ToCandidate: %v", err)
	}
	compiled, _, err := Compile(candidate)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	rebuilt, err := CandidateFromCompiled(compiled)
	if err != nil {
		t.Fatalf("CandidateFromCompiled: %v", err)
	}
	if rebuilt.Universe != compiled.Scope.Universe {
		t.Errorf("universe = %q, want %q", rebuilt.Universe, compiled.Scope.Universe)
	}
	if len(rebuilt.BoardFilter) != len(compiled.Scope.BoardFilter) {
		t.Errorf("board filter = %v, want %v", rebuilt.BoardFilter, compiled.Scope.BoardFilter)
	}
	if rebuilt.MaxPositions != compiled.Scope.MaxPositions {
		t.Errorf("max positions = %d, want %d", rebuilt.MaxPositions, compiled.Scope.MaxPositions)
	}
	if rebuilt.PositionMode != compiled.Position.Mode {
		t.Errorf("position mode = %q, want %q", rebuilt.PositionMode, compiled.Position.Mode)
	}
	if rebuilt.PositionPct == nil || compiled.Position.PctEquity == nil || *rebuilt.PositionPct != *compiled.Position.PctEquity {
		t.Errorf("position pct = %v, want %v", rebuilt.PositionPct, compiled.Position.PctEquity)
	}
	if rebuilt.HoldingMaxDays != compiled.Holding.MaxDays || rebuilt.HoldingMinDays != compiled.Holding.MinDays {
		t.Errorf("holding days = %d/%d, want %d/%d",
			rebuilt.HoldingMinDays, rebuilt.HoldingMaxDays, compiled.Holding.MinDays, compiled.Holding.MaxDays)
	}
	if rebuilt.StopLossPct == nil || compiled.Holding.StopLoss == nil || *rebuilt.StopLossPct != *compiled.Holding.StopLoss {
		t.Errorf("stop loss = %v, want %v", rebuilt.StopLossPct, compiled.Holding.StopLoss)
	}
	if rebuilt.Outcome == nil || rebuilt.Outcome.PriceBasis != compiled.Outcome.PriceBasis {
		t.Errorf("outcome = %+v, want %+v", rebuilt.Outcome, compiled.Outcome)
	}
	if rebuilt.Entry == nil || rebuilt.Exit == nil {
		t.Fatalf("entry/exit rules must be carried over")
	}
}

func TestCandidateFromCompiledRejectsLossyConversion(t *testing.T) {
	if _, err := CandidateFromCompiled(nil); err == nil {
		t.Fatal("nil compiled method must be rejected")
	}

	// outcome 与 holding.outcome 不一致时无法无损还原，必须显式报错。
	method := &CompiledMethod{
		Name:     "不一致的方法",
		Scope:    Scope{Universe: "universe_all"},
		Position: PosRule{Mode: "pct_equity", PctEquity: draftFloat(0.1)},
		Holding:  HoldingRule{MaxDays: 10},
		Outcome:  OutcomeRule{HorizonDays: 10, PriceBasis: "close"},
	}
	if _, err := CandidateFromCompiled(method); err == nil {
		t.Fatal("divergent outcome must be rejected instead of silently dropped")
	}
}

func TestDraftToCandidateRejectsMissingEntry(t *testing.T) {
	d := validDraft()
	d.Entry = nil
	if _, err := d.ToCandidate(); err == nil {
		t.Fatal("a draft without entry rule must not become a candidate")
	}
}
