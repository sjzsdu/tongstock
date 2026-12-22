package methodregistry

import (
	"strings"
	"testing"
)

func TestGateAdviceGivesConcreteActions(t *testing.T) {
	sharpe := 0.28
	advice := GateAdvice(Gates(&EvidenceSummary{OOSTrades: 6, SharpeRatio: &sharpe, OOSMaxDrawdown: 0.45}))
	if len(advice) == 0 {
		t.Fatal("expected advice for failed gates")
	}
	if len(advice) > 3 {
		t.Fatalf("too many advice: %+v", advice)
	}
	joined := strings.Join(advice, " ")
	for _, banned := range []string{"门槛", "阈值"} {
		if strings.Contains(joined, banned) {
			t.Fatalf("advice must not talk about relaxing the bar: %q", joined)
		}
	}
	if !strings.Contains(joined, "持有期") && !strings.Contains(joined, "股票池") {
		t.Fatalf("advice must be actionable: %q", joined)
	}
	if !strings.Contains(joined, "0.28") {
		t.Fatalf("advice must quote the actual value: %q", joined)
	}
}

func TestGateAdviceEmptyWhenAllPass(t *testing.T) {
	sharpe := 1.15
	advice := GateAdvice(Gates(&EvidenceSummary{OOSTrades: 120, SharpeRatio: &sharpe, OOSMaxDrawdown: 0.12}))
	if len(advice) != 0 {
		t.Fatalf("expected no advice for passing evidence, got %+v", advice)
	}
}

// 实际值未知的门槛不能产生建议：定位不了问题就别猜。
func TestGateAdviceIgnoresUnknownGates(t *testing.T) {
	advice := GateAdvice([]GateResult{{Name: "成本占比", Threshold: "≤ 30%", Actual: "未知", Known: false}})
	if len(advice) != 0 {
		t.Fatalf("expected no advice for unknown gate, got %+v", advice)
	}
}
