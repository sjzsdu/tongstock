package methodregistry

import "testing"

func gateByName(t *testing.T, gates []GateResult, name string) GateResult {
	t.Helper()
	for _, g := range gates {
		if g.Name == name {
			return g
		}
	}
	t.Fatalf("gate %q missing in %+v", name, gates)
	return GateResult{}
}

func TestGatesShowsFailingEvidence(t *testing.T) {
	sharpe := 0.28
	gates := Gates(&EvidenceSummary{OOSTrades: 6, SharpeRatio: &sharpe, OOSMaxDrawdown: 0.45})
	if len(gates) != len(gateSpecs) {
		t.Fatalf("gate count %d != %d", len(gates), len(gateSpecs))
	}
	if gates[0].Name != "样本外交易" || gates[3].Name != "样本外夏普" {
		t.Fatalf("gate order changed: %+v", gates)
	}
	trades := gateByName(t, gates, "样本外交易")
	if trades.Passed || !trades.Known || trades.Actual != "6 笔" {
		t.Fatalf("unexpected trades gate: %+v", trades)
	}
	sharpeGate := gateByName(t, gates, "样本外夏普")
	if sharpeGate.Passed || !sharpeGate.Known || sharpeGate.Actual != "0.28" {
		t.Fatalf("unexpected sharpe gate: %+v", sharpeGate)
	}
	drawdown := gateByName(t, gates, "样本外最大回撤")
	if drawdown.Passed || !drawdown.Known || drawdown.Actual != "45.0%" {
		t.Fatalf("unexpected drawdown gate: %+v", drawdown)
	}
}

func TestGatesAllPassEvidence(t *testing.T) {
	sharpe := 1.15
	gates := Gates(&EvidenceSummary{OOSTrades: 120, SharpeRatio: &sharpe, OOSMaxDrawdown: 0.12})
	for _, g := range gates {
		if g.Known && !g.Passed {
			t.Fatalf("gate %q should pass: %+v", g.Name, g)
		}
	}
	for _, name := range []string{"样本外交易", "样本外夏普", "样本外最大回撤"} {
		g := gateByName(t, gates, name)
		if !g.Known || !g.Passed {
			t.Fatalf("gate %q should be known and passed: %+v", name, g)
		}
	}
}

func TestGatesNilEvidence(t *testing.T) {
	gates := Gates(nil)
	if len(gates) != 0 {
		t.Fatalf("expected empty gates for nil evidence, got %+v", gates)
	}
}

func TestGatesMissingSharpeStaysUnknown(t *testing.T) {
	gates := Gates(&EvidenceSummary{OOSTrades: 120})
	g := gateByName(t, gates, "样本外夏普")
	if g.Known {
		t.Fatalf("missing sharpe must stay unknown: %+v", g)
	}
	if g.Actual != "未知" {
		t.Fatalf("unexpected actual for unknown gate: %+v", g)
	}
	if g.Passed {
		t.Fatalf("unknown gate must not be judged as passed: %+v", g)
	}
}

// 内核把回撤写成负数的旧记录不能因此判成通过。
func TestGatesNegativeDrawdownFails(t *testing.T) {
	sharpe := 1.0
	gates := Gates(&EvidenceSummary{OOSTrades: 120, SharpeRatio: &sharpe, OOSMaxDrawdown: -0.45})
	g := gateByName(t, gates, "样本外最大回撤")
	if g.Passed || g.Actual != "45.0%" {
		t.Fatalf("negative drawdown must fail with absolute magnitude: %+v", g)
	}
}

// 内核给出 hard blocker 时，对应门槛行必须显示未通过。
func TestGatesHardBlockerFailsMatchingGate(t *testing.T) {
	sharpe := 1.0
	gates := Gates(&EvidenceSummary{
		OOSTrades: 120, SharpeRatio: &sharpe, OOSMaxDrawdown: 0.10,
		Blockers: []GateBlocker{{Code: "ss-trades-abc123", Severity: "hard", Evidence: "交易次数过少: 仅 6 笔交易"}},
	})
	g := gateByName(t, gates, "硬门槛交易")
	if g.Passed || !g.Known {
		t.Fatalf("blocked gate must be failed and known: %+v", g)
	}
	if g.Actual != "交易次数过少: 仅 6 笔交易" {
		t.Fatalf("unexpected blocked gate actual: %+v", g)
	}
}

// 内核没给出 blocker 的门槛没有实际值，只能写未知，不能因为「没被拦」就显示通过。
func TestGatesWithoutBlockerStaysUnknown(t *testing.T) {
	sharpe := 1.0
	gates := Gates(&EvidenceSummary{OOSTrades: 120, SharpeRatio: &sharpe, OOSMaxDrawdown: 0.10})
	g := gateByName(t, gates, "成本占比")
	if g.Known || g.Passed || g.Actual != "未知" {
		t.Fatalf("unexpected cost gate: %+v", g)
	}
}
