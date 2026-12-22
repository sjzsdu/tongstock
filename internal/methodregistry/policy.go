package methodregistry

import (
	"fmt"
	"strings"

	"github.com/sjzsdu/tongstock/internal/validation"
)

type ValidationEvidence struct{ Bundle *validation.EvidenceBundle }

func (v ValidationEvidence) RegistryEvidence() EvidenceInput {
	if v.Bundle == nil {
		return EvidenceInput{}
	}
	b := v.Bundle
	hard := false
	for _, x := range b.Blockers {
		if x.Severity == "hard" {
			hard = true
		}
	}
	blockers := make([]GateBlocker, 0, len(b.Blockers))
	for _, x := range b.Blockers {
		// bundle 只带 code/severity/description，没有指标数值：description 是内核
		// 给出的唯一事实，metric/threshold 留空，绝不从描述里反推数值。
		blockers = append(blockers, GateBlocker{Code: x.Code, Severity: x.Severity, Evidence: x.Description})
	}
	sharpe, sortino := b.OosStats.SharpeRatio, b.OosStats.SortinoRatio
	var winRate *float64
	if b.OosStats.TotalTrades > 0 {
		value := b.OosStats.WinRate
		winRate = &value
	}
	return EvidenceInput{ResultHash: b.ResultHash, ComputedHash: b.ComputeResultHash(), SnapshotID: b.SnapshotID, JobHash: b.JobHash, MethodHash: b.MethodHash, StockCode: b.StockCode, Confidence: string(b.Confidence), ConfidenceReason: b.ConfidenceReason, Passable: b.Passable, HasHardBlocker: hard, OOSTrades: b.OosStats.TotalTrades, OOSReturn: b.OosStats.TotalReturn, OOSWinRate: winRate, OOSMaxDrawdown: b.OosStats.MaxDrawdown, SharpeRatio: &sharpe, SortinoRatio: &sortino, UniverseSize: b.UniverseSize, ValidationStart: reservedWindowStart(b.Segments), ValidationEnd: reservedWindowEnd(b.Segments), Blockers: blockers}
}

// reservedWindowStart/End derive the out-of-sample validation window from the
// persisted segments (valid/test preferred, falling back to every segment).
// They are presentation metadata only and are not part of ResultHash.
func reservedWindowSegments(segments []validation.SegmentResult) []validation.SegmentResult {
	var oos []validation.SegmentResult
	for _, s := range segments {
		if s.Segment == "valid" || s.Segment == "test" {
			oos = append(oos, s)
		}
	}
	if len(oos) == 0 {
		return segments
	}
	return oos
}

func reservedWindowStart(segments []validation.SegmentResult) string {
	start := ""
	for _, s := range reservedWindowSegments(segments) {
		if s.Start != "" && (start == "" || s.Start < start) {
			start = s.Start
		}
	}
	return start
}

func reservedWindowEnd(segments []validation.SegmentResult) string {
	end := ""
	for _, s := range reservedWindowSegments(segments) {
		if s.End != "" && s.End > end {
			end = s.End
		}
	}
	return end
}

type Policy struct{}

func (Policy) Initial(methodExecutable bool, universe string, e EvidenceInput) (Status, string) {
	if !methodExecutable {
		return StatusRejected, "compiled method is not executable"
	}
	if e.ResultHash == "" {
		return StatusCandidate, "awaiting real validation evidence"
	}
	if e.ResultHash != e.ComputedHash {
		return StatusRejected, "validation evidence integrity mismatch"
	}
	if e.SnapshotID == "" || e.JobHash == "" {
		return StatusRejected, "validation evidence lacks immutable snapshot or job"
	}
	if strings.HasPrefix(universe, "single:") && strings.TrimPrefix(universe, "single:") != e.StockCode {
		return StatusRejected, "validation stock does not match single-stock method scope"
	}
	if e.HasHardBlocker || !e.Passable {
		reason := "validation promotion gate rejected method"
		if e.ConfidenceReason != "" {
			reason += ": " + e.ConfidenceReason
		}
		return StatusRejected, reason
	}
	if e.Confidence != "moderate" && e.Confidence != "strong" {
		reason := "validation confidence below moderate"
		if e.ConfidenceReason != "" {
			reason += ": " + e.ConfidenceReason
		}
		return StatusRejected, reason
	}
	if !strings.HasPrefix(universe, "single:") && e.StockCode != "" {
		return StatusCandidate, "single-stock evidence cannot verify a broader method scope"
	}
	return StatusVerified, "machine validation policy passed"
}

// Restore 算出「重新启用」一个已停用方法之后它应该是什么状态。
//
// 红线：状态由证据决定，不由人说的话决定。启用只是把方法放回候选池，
// 能不能参与今日选股仍由它当前保存的证据说话：
//   - 没有证据 → 验证中（candidate）：等一次真实验证；
//   - 证据未通过门槛、有硬阻塞或置信度不足 → 未通过验证（rejected）；
//   - 证据仍然可用 → 在用（verified）。
//
// 人工操作因此永远不能把一个没过门槛的方法写成「在用」。
func (Policy) Restore(ev *EvidenceSummary) (Status, string) {
	if ev == nil {
		return StatusCandidate, "尚无验证证据：启用后需重跑验证才能参与选股"
	}
	if !ev.Passable {
		return StatusRejected, "证据未通过验证门槛：启用后需重跑验证才能参与选股"
	}
	for _, b := range ev.Blockers {
		if b.Severity == "hard" {
			return StatusRejected, "证据存在硬阻塞 " + b.Code + "：启用后需重跑验证才能参与选股"
		}
	}
	if ev.Confidence != "moderate" && ev.Confidence != "strong" {
		return StatusRejected, "证据置信度低于 moderate：启用后需重跑验证才能参与选股"
	}
	return StatusVerified, "证据仍然有效：恢复为在用"
}

func (Policy) Health(current Status, h HealthState) (Status, string) {
	if current == StatusRetired || current == StatusRejected {
		return current, "terminal state unchanged"
	}
	if h.ConsecutiveSevere >= 3 {
		return StatusRetired, "three consecutive severe forward-health failures"
	}
	if h.CriticalAlerts > 0 || h.Drift || h.Decay || h.ExecutionDeviation || h.Score < 60 {
		return StatusDegraded, "forward health policy degraded method"
	}
	if h.ForwardSamples >= 20 && h.Score >= 75 {
		return StatusObserving, "forward evidence healthy"
	}
	return current, "insufficient forward evidence for state change"
}

func validateRegistration(r Registration) error {
	if strings.TrimSpace(r.FamilyID) == "" || strings.TrimSpace(r.VariantID) == "" {
		return fmt.Errorf("family_id and variant_id are required")
	}
	if r.Method == nil {
		return fmt.Errorf("compiled method is required")
	}
	if r.Method.ContentHash == "" {
		return fmt.Errorf("compiled method hash is required")
	}
	return nil
}
