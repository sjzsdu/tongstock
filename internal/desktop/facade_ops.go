package desktop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/adapter/automationrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/marketsnapshotrepo"
	"github.com/sjzsdu/tongstock/internal/marketsnapshot"
	"github.com/sjzsdu/tongstock/internal/quality"
	"github.com/sjzsdu/tongstock/internal/reconcile"
)

// ActionResult is what a one-shot action says when it ends.
type ActionResult struct {
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Detail  string `json:"detail,omitempty"`
}

// RunAutomation runs the daily closed loop (selection → position decision →
// reminders) on the newest frozen ready snapshot, the CLI's
// `automation run`.
func (f *Facade) RunAutomation(ctx context.Context) (ActionResult, error) {
	if f.background == nil || f.background.Automation == nil {
		return ActionResult{}, fmt.Errorf("后台任务服务未启动")
	}
	id, err := f.latestFrozenReady()
	if err != nil {
		return ActionResult{}, err
	}
	job, err := f.background.Automation.Run(ctx, id)
	if err != nil {
		return ActionResult{}, fmt.Errorf("运行每日闭环失败: %w", err)
	}
	return ActionResult{
		Title:   "每日闭环完成",
		Summary: fmt.Sprintf("任务 %s 状态 %s（快照 %s）", job.ID, job.Status, job.SnapshotID),
		Detail:  fmt.Sprintf("选股 %s · 持仓 %s", orDash(job.SelectionRunID), orDash(job.PositionRunID)),
	}, nil
}

// UnlockAutomation releases a stuck automation job lock, the CLI's
// `automation unlock`.
func (f *Facade) UnlockAutomation(ctx context.Context, snapshotID string) (ActionResult, error) {
	snapshotID = strings.TrimSpace(snapshotID)
	if snapshotID == "" {
		return ActionResult{}, fmt.Errorf("请输入快照 ID")
	}
	repo, err := automationrepo.New(f.engine.Storage)
	if err != nil {
		return ActionResult{}, err
	}
	unlocked, err := repo.Unlock(ctx, snapshotID)
	if err != nil {
		return ActionResult{}, fmt.Errorf("解锁失败: %w", err)
	}
	if !unlocked {
		return ActionResult{Title: "无需解锁", Summary: "快照 " + snapshotID + " 没有 running 中的任务锁"}, nil
	}
	return ActionResult{Title: "已解锁", Summary: "快照 " + snapshotID + " 的任务锁已释放，可重新运行"}, nil
}

// ReconcileAsOf compares the frozen snapshot path with the as-of read path
// for one trading day, the CLI's `reconcile asof`. It writes nothing.
func (f *Facade) ReconcileAsOf(ctx context.Context, date string) (ActionResult, error) {
	date = strings.TrimSpace(date)
	if date == "" {
		return ActionResult{}, fmt.Errorf("请输入交易日 YYYY-MM-DD")
	}
	report, err := reconcile.Run(ctx, reconcile.Deps{
		Store: f.engine.Storage, Snapshots: f.snapshots, Methods: f.methodRepo,
		Universe:   marketsnapshotrepo.NewSQLiteUniverseProvider(f.engine.Storage),
		StoredRuns: f.selectionRepo,
	}, date)
	if err != nil {
		return ActionResult{}, fmt.Errorf("对账失败: %w", err)
	}
	if report.NoSnapshot {
		return ActionResult{Title: "无可对账快照", Summary: report.Reason}, nil
	}
	status := "一致"
	if !report.Consistent {
		status = "有差异"
	}
	diffs := report.DiffSummary()
	detail := strings.Join(diffs, "；")
	if detail == "" {
		detail = "四项比对全部一致"
	}
	return ActionResult{
		Title:   "对账完成",
		Summary: fmt.Sprintf("对账日 %s：%s（快照 %s / as-of %s）", report.TradeDate, status, report.SnapshotID, report.AsOfPath),
		Detail:  detail,
	}, nil
}

// GateRow is one quality gate or acceptance check.
type GateRow struct {
	Name    string  `json:"name"`
	Status  string  `json:"status"`
	Score   float64 `json:"score"`
	Message string  `json:"message"`
}

// QualityGates returns the configured gates, which is what
// `tongstock quality status` prints.
func QualityGates() []GateRow {
	cfg := quality.DefaultUnifiedGateConfig()
	gates := []GateRow{
		{Name: "数据质量门", Status: enabledText(cfg.EnableDataQuality)},
		{Name: "回测黄金集门", Status: enabledText(cfg.EnableBacktestGolden)},
		{Name: "范式阶段门", Status: enabledText(cfg.EnableParadigmStage)},
		{Name: "AI 评测门", Status: enabledText(cfg.EnableAIEvaluation)},
		{Name: "前向监控门", Status: enabledText(cfg.EnableForwardMonitoring)},
		{Name: "恢复就绪门", Status: enabledText(cfg.EnableRecoveryReadiness)},
	}
	return gates
}

func enabledText(on bool) string {
	if on {
		return "启用"
	}
	return "停用"
}

// QualityVerify evaluates the data-quality and backtest gates, the CLI's
// `quality verify`. The other gates are turned off so the desktop can answer
// quickly without running the whole gate.
func (f *Facade) QualityVerify(ctx context.Context) ([]GateRow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cfg := quality.DefaultUnifiedGateConfig()
	cfg.EnableParadigmStage = false
	cfg.EnableAIEvaluation = false
	cfg.EnableForwardMonitoring = false
	cfg.EnableRecoveryReadiness = false
	gate := quality.NewUnifiedQualityGate(cfg)
	report := gate.Evaluate(quality.EvaluateOptions{
		SourceID:   fmt.Sprintf("desktop-verify-%d", time.Now().Unix()),
		SourceType: "system",
		RunID:      fmt.Sprintf("desktop-run-%d", time.Now().UnixNano()),
		AsOfDate:   time.Now(),
		HasBackup:  true,
		CanDegrade: true,
	})
	out := make([]GateRow, 0, len(report.Gates))
	for _, item := range report.Gates {
		out = append(out, GateRow{
			Name: item.Name, Status: string(item.Status),
			Score: item.Score, Message: item.Message,
		})
	}
	return out, nil
}

// AcceptanceRow is one line of the acceptance report.
type AcceptanceRow struct {
	Check  string `json:"check"`
	Value  string `json:"value"`
	Status string `json:"status"`
}

// Acceptance verifies the lineage of the formal database, the CLI's
// `acceptance verify`, but as rows so the page can show what is missing
// instead of failing on the first gap.
func (f *Facade) Acceptance(ctx context.Context) ([]AcceptanceRow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	db := f.engine.Storage.DB()
	var snapshotID string
	_ = db.QueryRow(`SELECT snapshot_id FROM automation_job_run WHERE status='completed' ORDER BY started_at_ns DESC LIMIT 1`).Scan(&snapshotID)
	out := make([]AcceptanceRow, 0, 8)
	add := func(check, value string, ok bool) {
		status := "缺"
		if ok {
			status = "有"
		}
		out = append(out, AcceptanceRow{Check: check, Value: value, Status: status})
	}
	var snapshot *marketsnapshot.MarketSnapshot
	if snapshotID != "" {
		snapshot, _ = f.snapshots.LoadMarketSnapshot(snapshotID, true)
	}
	if snapshot == nil {
		add("市场快照", "没有 frozen + ready 的市场快照", false)
	} else {
		hash, _ := marketsnapshot.ComputeContentHash(snapshot)
		add("市场快照", fmt.Sprintf("%s（%s）", snapshot.ID, snapshot.SnapshotDate), hash == snapshot.ContentHash)
		var features int
		_ = db.QueryRow(`SELECT COUNT(*) FROM feature_snapshot WHERE market_snapshot_id = ?`, snapshot.ID).Scan(&features)
		add("特征快照", fmt.Sprintf("%d 个", features), features > 0)
	}
	var discovery, named, evidence, methods, eligible int
	_ = db.QueryRow(`SELECT COUNT(*) FROM discovery_research_trace`).Scan(&discovery)
	_ = db.QueryRow(`SELECT COUNT(*) FROM method_research_artifact`).Scan(&named)
	_ = db.QueryRow(`SELECT COUNT(*) FROM validation_evidence_artifact`).Scan(&evidence)
	_ = db.QueryRow(`SELECT COUNT(*) FROM investment_method_registry`).Scan(&methods)
	_ = db.QueryRow(`SELECT COUNT(*) FROM investment_method_registry WHERE status IN ('verified','observing')`).Scan(&eligible)
	add("发现研究", fmt.Sprintf("%d 条", discovery), discovery > 0)
	add("命名研究", fmt.Sprintf("%d 条", named), named > 0)
	add("验证证据", fmt.Sprintf("%d 条", evidence), evidence > 0)
	add("注册方法", fmt.Sprintf("%d 个（可信 %d）", methods, eligible), methods > 0)
	var selectionRun string
	var candidates int
	_ = db.QueryRow(`SELECT run_id,candidate_count FROM daily_selection_run ORDER BY created_at_ns DESC LIMIT 1`).Scan(&selectionRun, &candidates)
	add("选股运行", fmt.Sprintf("%s（候选 %d）", orDash(selectionRun), candidates), selectionRun != "")
	var positionRun string
	_ = db.QueryRow(`SELECT run_id FROM position_decision_run ORDER BY created_at_ns DESC LIMIT 1`).Scan(&positionRun)
	add("持仓决策", orDash(positionRun), positionRun != "")
	var jobStatus string
	_ = db.QueryRow(`SELECT status FROM automation_job_run ORDER BY started_at_ns DESC LIMIT 1`).Scan(&jobStatus)
	add("自动任务", orDash(jobStatus), jobStatus == "completed")
	return out, nil
}

// FuturesSnapshot is the read model of the snapshot freeze action's result.
type SnapshotResult struct {
	ID       string `json:"id"`
	Date     string `json:"date"`
	Status   string `json:"status"`
	Frozen   bool   `json:"frozen"`
	Coverage string `json:"coverage"`
	Note     string `json:"note"`
}
