package selection

import (
	"math"
	"testing"

	"github.com/sjzsdu/tongstock/internal/methodregistry"
)

// methodWithWin 造一个只有证据、用于纯评分计算的方法。
func methodWithWin(win float64, trades int) *methodregistry.Method {
	w := win
	return &methodregistry.Method{ID: "m", CurrentVersion: 1, Versions: []methodregistry.MethodVersion{{
		Version: 1,
		Evidence: &methodregistry.EvidenceSummary{
			Confidence: "moderate", Passable: true, OOSTrades: trades, OOSWinRate: &w, OOSMaxDrawdown: -0.02,
		},
	}}}
}

// TestWinRateDrivesEvidenceBase 锁定「得分能区分方法好坏」。
//
// 这是 v5 存在的理由：v4 的基分固定在 0.55，胜率 49.2% 的方法和胜率
// 69.2% 的方法得分一模一样，页面上的「得分」一栏毫无信息量。
func TestWinRateDrivesEvidenceBase(t *testing.T) {
	low := methodScoreExplanation(methodWithWin(0.4916, 596), map[string]float64{"amount": 1})
	high := methodScoreExplanation(methodWithWin(0.6923, 52), map[string]float64{"amount": 1})
	if high.Score <= low.Score {
		t.Fatalf("胜率 69.2%% 的方法得分 %v，应高于胜率 49.2%% 的方法得分 %v", high.Score, low.Score)
	}
	if high.EvidenceBase <= low.EvidenceBase {
		t.Fatalf("证据基分没有体现胜率差异: %v vs %v", high.EvidenceBase, low.EvidenceBase)
	}
}

// TestShrinkWinRatePullsTowardCoinFlip 锁定收缩方向：小样本往 50% 拉，
// 大样本几乎不动。
func TestShrinkWinRatePullsTowardCoinFlip(t *testing.T) {
	small := shrinkWinRate(1.0, 10)
	if small >= 0.75 {
		t.Fatalf("10 笔全中收缩后应明显低于 1.0，实际 %v", small)
	}
	if small <= 0.5 {
		t.Fatalf("收缩不应越过 50%%: %v", small)
	}
	big := shrinkWinRate(0.6923, 520)
	if math.Abs(big-0.6923) > 0.02 {
		t.Fatalf("520 笔样本的胜率几乎不该被收缩，实际 %v", big)
	}
	if shrinkWinRate(0.4, 520) >= 0.5 {
		t.Fatalf("低胜率同样应向 50%% 收缩: %v", shrinkWinRate(0.4, 520))
	}
}

// TestSmallSampleGetsPenalty 锁定样本量扣分：低于 30 笔，基分额外扣 0.06。
func TestSmallSampleGetsPenalty(t *testing.T) {
	small := methodScoreExplanation(methodWithWin(1.0, 10), map[string]float64{"amount": 1})
	if small.SamplePenalty != 0.06 {
		t.Fatalf("样本量扣分 = %v, want 0.06", small.SamplePenalty)
	}
	if small.Score >= 0.65 {
		t.Fatalf("小样本高胜率的得分 %v 应低于 buy 门槛", small.Score)
	}
	ok := methodScoreExplanation(methodWithWin(0.6923, 52), map[string]float64{"amount": 1})
	if ok.SamplePenalty != 0 {
		t.Fatalf("52 笔样本不该被扣分，实际 %v", ok.SamplePenalty)
	}
}
