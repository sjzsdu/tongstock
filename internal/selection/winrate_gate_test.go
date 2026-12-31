package selection_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/sjzsdu/tongstock/internal/methodregistry"
	"github.com/sjzsdu/tongstock/internal/selection"
)

// 本文件锁定「胜率门槛 + 胜率驱动得分」这条约定。
//
// 背景：selection-v4 的证据基分固定在 0.55，样本量只值 +0.04。结果是
// 所有候选得分一模一样（0.59）、action 全是 watch —— 17 次历史运行里
// buy_count 一次都没超过 0。得分这一栏对方法好坏毫无信息量，而胜率明明
// 就在证据里（EvidenceSummary.OOSWinRate）却没人用。
//
// 更糟的是验证层已经算出了「超额收益不足」「成本吞噬 100% 毛收益」，
// 但它们只是 soft blocker：方法仍是 verified，照旧每天贡献一屏候选。
// v5 起，胜率不优于抛硬币的方法不参与选股。

// winEvidence 造一份带指定胜率的证据。
func winEvidence(confidence string, winRate float64, trades int) *methodregistry.EvidenceSummary {
	w := winRate
	return &methodregistry.EvidenceSummary{
		ResultHash:     fmt.Sprintf("ev-win-%d-%d", int(winRate*1000), trades),
		SnapshotID:     "validation-win",
		Confidence:     confidence,
		Passable:       true,
		OOSTrades:      trades,
		OOSWinRate:     &w,
		OOSMaxDrawdown: -0.02,
	}
}

// testWinRate 是测试夹具统一的样本外胜率。准入门槛要求样本外胜率不低于 50%
// （selection.MinOOSWinRate），所以每个夹具方法都得带一个胜率，否则它
// 会在资格检查阶段被挡下来，测试就测不到别的东西了。
func testWinRate() *float64 {
	w := 0.60
	return &w
}

func hasExclusion(run *selection.Run, reason string) bool {
	for _, e := range run.Exclusions {
		if e.ReasonCode == reason {
			return true
		}
	}
	return false
}

// TestWinRateBelowFloorProducesNoCandidate 锁定「胜率低于门槛 → 不进候选」。
//
// 用的是真实方法「距20日低点单条件」的数字：胜率 47.1%、样本外 569 笔、
// 超额 -2.7%、成本吞噬 100% 毛收益。它过去每天贡献一屏候选。
func TestWinRateBelowFloorProducesNoCandidate(t *testing.T) {
	codes := seqCodes("420", 3)
	env := newCapEnv(t, capFixture{
		codes:    codes,
		methods:  []capMethodSpec{{id: "m-low", family: "fam-low", signal: "sig_low", evidence: winEvidence("moderate", 0.4710, 569)}},
		triggers: map[string][]string{"m-low": codes},
	})
	featureID := env.addFeatureSnapshot(codes)
	run := env.run(featureID)

	if len(run.Candidates) != 0 {
		t.Fatalf("胜率 47.1%% 的方法不该产生候选，实际 %d 个: %v", len(run.Candidates), capCodes(run))
	}
	if run.EligibleMethods != 0 {
		t.Fatalf("eligible_methods = %d, want 0", run.EligibleMethods)
	}
	if !hasExclusion(run, "evidence_win_rate_below_floor") {
		t.Fatalf("缺少胜率门槛排除记录: %+v", run.Exclusions)
	}
}

// TestMissingWinRateExcludesMethod 锁定 fail-closed：没有胜率证据 = 无法证明
// 它优于抛硬币，就不拿它选股。
func TestMissingWinRateExcludesMethod(t *testing.T) {
	codes := seqCodes("430", 2)
	ev := winEvidence("moderate", 0.60, 120)
	ev.OOSWinRate = nil
	env := newCapEnv(t, capFixture{
		codes:    codes,
		methods:  []capMethodSpec{{id: "m-none", family: "fam-none", signal: "sig_none", evidence: ev}},
		triggers: map[string][]string{"m-none": codes},
	})
	featureID := env.addFeatureSnapshot(codes)
	run := env.run(featureID)

	if len(run.Candidates) != 0 {
		t.Fatalf("没有胜率证据的方法不该产生候选，实际 %d 个: %v", len(run.Candidates), capCodes(run))
	}
	if !hasExclusion(run, "evidence_win_rate_missing") {
		t.Fatalf("缺少 evidence_win_rate_missing 排除记录: %+v", run.Exclusions)
	}
}

// TestHigherWinRateMethodReachesBuy 锁定「有真实优势的方法能拿到 buy」。
//
// 用的是真实方法「低波动超跌反转」的数字：胜率 69.23%、样本外 52 笔。
// 它过去因为基分固定在 0.55 而永远只能拿 0.59 → watch。
func TestHigherWinRateMethodReachesBuy(t *testing.T) {
	codes := seqCodes("440", 2)
	env := newCapEnv(t, capFixture{
		codes:    codes,
		methods:  []capMethodSpec{{id: "m-good", family: "fam-good", signal: "sig_good", evidence: winEvidence("moderate", 0.6923, 52)}},
		triggers: map[string][]string{"m-good": codes},
	})
	featureID := env.addFeatureSnapshot(codes)
	run := env.run(featureID)

	if len(run.Candidates) == 0 {
		t.Fatal("胜率 69.2%% 的方法应产生候选")
	}
	c := capCandidate(t, run, codes[0])
	if c.Action != selection.ActionBuy {
		t.Fatalf("胜率 69.2%% 的方法应给出 buy，实际 %s（score %v）", c.Action, c.Score)
	}
	se := c.ScoreExplanation
	if se == nil || len(se.Methods) == 0 {
		t.Fatalf("候选缺少得分解释: %+v", se)
	}
	m := se.Methods[0]
	if m.WinRate == nil || math.Abs(*m.WinRate-0.6923) > 1e-9 {
		t.Fatalf("得分解释里没有原胜率: %+v", m)
	}
	if m.AdjustedWinRate == nil || *m.AdjustedWinRate >= *m.WinRate {
		t.Fatalf("小样本的胜率应向 50%% 收缩: %+v", m)
	}
	if m.WinRateFloor != selection.MinOOSWinRate {
		t.Fatalf("得分解释里的胜率下限 = %v, want %v", m.WinRateFloor, selection.MinOOSWinRate)
	}
}

// TestTinySampleDoesNotBuy 锁定「10 笔全中也不该直接买」：样本太少时胜率
// 估计的不确定性大于它与门槛的差距，收缩 + 样本量扣分必须把它压回观察。
func TestTinySampleDoesNotBuy(t *testing.T) {
	codes := seqCodes("450", 1)
	env := newCapEnv(t, capFixture{
		codes:    codes,
		methods:  []capMethodSpec{{id: "m-tiny", family: "fam-tiny", signal: "sig_tiny", evidence: winEvidence("moderate", 1.0, 10)}},
		triggers: map[string][]string{"m-tiny": codes},
	})
	featureID := env.addFeatureSnapshot(codes)
	run := env.run(featureID)

	c := capCandidate(t, run, codes[0])
	if c.Action == selection.ActionBuy {
		t.Fatalf("10 笔全中不该直接给 buy（score %v）", c.Score)
	}
	if c.Score >= 0.65 {
		t.Fatalf("10 笔全中的得分 %v 应低于 buy 门槛 0.65", c.Score)
	}
}
