package desktop

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/adapter/automationrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/marketsnapshotrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/qualityscope"
	"github.com/sjzsdu/tongstock/internal/automation"
	"github.com/sjzsdu/tongstock/internal/core"
	"github.com/sjzsdu/tongstock/internal/marketsnapshot"
	"github.com/sjzsdu/tongstock/internal/methodregistry"
	"github.com/sjzsdu/tongstock/internal/paradigmalert"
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
// reminders) on the newest daily bar, preparing that day's data first, the
// CLI's `automation run`.
func (f *Facade) RunAutomation(ctx context.Context) (ActionResult, error) {
	if f.background == nil || f.background.Automation == nil {
		return ActionResult{}, fmt.Errorf("后台任务服务未启动")
	}
	id, err := f.prepareRunSnapshot(ctx)
	if err != nil {
		return ActionResult{}, err
	}
	var job *automation.Job
	if err := f.withWriteLock(ctx, func() error {
		var inner error
		job, inner = f.background.Automation.Run(ctx, id)
		return inner
	}); err != nil {
		return ActionResult{}, fmt.Errorf("运行每日闭环失败: %w", err)
	}
	return ActionResult{
		Title:   "每日闭环完成",
		Summary: fmt.Sprintf("任务 %s 状态 %s（快照 %s）", job.ID, deskJobStatusLabel(job.Status), job.SnapshotID),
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
	unlocked, err := withWriteLockResult(f, ctx, func(ctx context.Context) (bool, error) {
		return repo.Unlock(ctx, snapshotID)
	})
	if err != nil {
		return ActionResult{}, fmt.Errorf("解锁失败: %w", err)
	}
	if !unlocked {
		return ActionResult{Title: "无需解锁", Summary: "快照 " + snapshotID + " 没有运行中的任务锁"}, nil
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

// qualityVerifyMaxCodes is how many stocks one quick verification reads.
// The market holds more than five thousand of them; a few hundred keep the
// button fast while still covering the market evenly.
const qualityVerifyMaxCodes = 200

// qualityVerifyLookbackDays is the size of the checked window, in trading
// days: about three months of daily bars.
const qualityVerifyLookbackDays = 60

// QualityVerify runs the data-quality gate and the backtest-golden gate
// against the real data of the local database, the CLI's `quality verify`.
// The other gates are turned off so the desktop can answer quickly.
func (f *Facade) QualityVerify(ctx context.Context) ([]GateRow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if f == nil || f.engine == nil || f.engine.Storage == nil {
		return nil, fmt.Errorf("内核不可用")
	}
	result, err := qualityscope.Verify(ctx, f.engine.Storage.DB(), qualityscope.Options{
		MaxCodes:      qualityVerifyMaxCodes,
		LookbackDays:  qualityVerifyLookbackDays,
		PriorityCodes: f.qualityPriorityCodes(),
	})
	if err != nil {
		return nil, err
	}
	if result.Scope.Empty() {
		return []GateRow{{
			Name:    "数据质量门",
			Status:  "blocked",
			Score:   0,
			Message: "本地库里没有日线数据，先在「今日决策」页同步日线后再来验证",
		}}, nil
	}
	out := make([]GateRow, 0, len(result.Report.Gates))
	for _, item := range result.Report.Gates {
		row := GateRow{
			Name: item.Name, Status: string(item.Status),
			Score: item.Score, Message: item.Message,
		}
		if item.Type == quality.GateDataQuality {
			row.Message = qualityScopeMessage(result.Scope, result.Breakdown, item.Message)
		}
		out = append(out, row)
	}
	return out, nil
}

// qualityScopeMessage says what the data-quality gate looked at, so that the
// page answers "这次查了什么" and not only "通过".
func qualityScopeMessage(scope *qualityscope.Scope, breakdown qualityscope.Breakdown, verdict string) string {
	scopeText := fmt.Sprintf("抽查 %d 只 / 全市场 %d 只；窗口 %s ~ %s（%d 个交易日）",
		breakdown.Checked, scope.TotalCodes, scope.StartDate, scope.LatestDate, scope.CalendarDays)
	message := fmt.Sprintf("%s（%s）", verdict, scopeText)
	if len(breakdown.Critical) > 0 {
		shown := breakdown.Critical
		if len(shown) > 3 {
			shown = shown[:3]
		}
		message += "；严重问题：" + strings.Join(shown, "、")
		if len(breakdown.Critical) > len(shown) {
			message += fmt.Sprintf("（另有 %d 项）", len(breakdown.Critical)-len(shown))
		}
		if breakdown.PipelineClean {
			message += "；缺口都在全市场正常交易的交易日上，多为个股停牌，数据链本身没断"
		}
	} else if len(breakdown.MissingDays) > 0 {
		message += fmt.Sprintf("；%d 只股票缺交易日（多为停牌）", len(breakdown.MissingDays))
	}
	if behind := staleBehind(scope.StaleCodes, 2); len(behind) > 0 {
		message += "；日线落后的股票：" + strings.Join(behind, "、")
	}
	if len(breakdown.MarketGapDays) > 0 {
		message += "；全市场在 " + strings.Join(breakdown.MarketGapDays, "、") + " 缺数据"
	}
	return message
}

// staleBehind names the stocks whose bars are more than one trading day
// behind the market: the ones a broken sync leaves behind.
func staleBehind(stale map[string]int, minimum int) []string {
	out := make([]string, 0, len(stale))
	for code, days := range stale {
		if days >= minimum {
			out = append(out, fmt.Sprintf("%s（%d 个交易日）", code, days))
		}
	}
	sort.Strings(out)
	return out
}

// qualityPriorityCodes are the stocks the user watches: they are checked
// first, whatever the sample of the market is.
func (f *Facade) qualityPriorityCodes() []string {
	if f == nil || f.watchlist == nil {
		return nil
	}
	items, err := f.watchlist.GetAll()
	if err != nil {
		return nil
	}
	codes := make([]string, 0, len(items))
	for _, item := range items {
		if code := strings.TrimSpace(item.Code); code != "" {
			codes = append(codes, code)
		}
	}
	return codes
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
	add("自动任务", orDash(deskJobStatusLabel(jobStatus)), jobStatus == "completed")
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

// DiagnosticsView is what the 运维 page's diagnosis section shows: the
// watermarks of the data, the counts of what the user keeps, the paradigm
// alerts and the state of the background tasks.
type DiagnosticsView struct {
	LatestKlineDate  string     `json:"latest_kline_date"`
	SnapshotID       string     `json:"snapshot_id"`
	SnapshotStatus   string     `json:"snapshot_status"`
	SnapshotCoverage string     `json:"snapshot_coverage"`
	MethodCount      int        `json:"method_count"`
	WatchlistCount   int        `json:"watchlist_count"`
	PoolCount        int        `json:"pool_count"`
	Alerts           []AlertRow `json:"alerts"`
	Tasks            []TaskRow  `json:"tasks"`
}

// AlertRow is one paradigm alert: when it was seen, what it is about and
// what it says.
type AlertRow struct {
	Time      string `json:"time"`
	Title     string `json:"title"`
	Detail    string `json:"detail"`
	Severity  string `json:"severity"`
	StockCode string `json:"stock_code"`
}

// TaskRow is one background task: the scheduler or the task the user starts
// by hand, with what it is doing now and what it did the last time.
type TaskRow struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Running   bool   `json:"running"`
	StartedAt string `json:"started_at"`
	LastEnded string `json:"last_ended"`
	LastError string `json:"last_error"`
}

// backgroundSchedulers are the four schedulers the desktop starts on boot.
// The diagnosis always lists them, so that one that did not start shows.
var backgroundSchedulers = []string{"observation", "automation", "method-health", "paradigm-alert"}

// Diagnostics collects what the 运维 page says about the state of the
// system: the data watermarks, the counts of what the user keeps, the
// paradigm alerts and the background tasks. A part that cannot be read
// leaves its field empty instead of failing the whole diagnosis.
func (f *Facade) Diagnostics(ctx context.Context) (DiagnosticsView, error) {
	view := DiagnosticsView{}
	if f == nil || f.engine == nil {
		return view, fmt.Errorf("内核不可用")
	}
	// The watermarks: the newest day of bars and the newest snapshot.
	if f.today != nil {
		if today, err := f.today.Today(ctx); err == nil && today != nil {
			view.LatestKlineDate = today.Data.LatestKlineDate
			view.SnapshotID = today.Data.LatestSnapshotID
			view.SnapshotStatus = today.Data.SnapshotStatus
			view.MethodCount = today.Methods.Total
		}
	}
	// The coverage of the newest snapshot.
	if rows, err := f.MarketSnapshots(ctx, ""); err == nil && len(rows) > 0 {
		view.SnapshotCoverage = fmt.Sprintf("%.2f%%", rows[0].Coverage)
		if view.SnapshotID == "" {
			view.SnapshotID = rows[0].ID
		}
		if view.SnapshotStatus == "" {
			view.SnapshotStatus = rows[0].Status
		}
	}
	// What the user keeps.
	if items, err := f.watchlist.GetAll(); err == nil {
		view.WatchlistCount = len(items)
	}
	if items, err := f.pools.GetAll(); err == nil {
		view.PoolCount = len(items)
	}
	if f.methodRepo != nil && view.MethodCount == 0 {
		if methods, err := f.methodRepo.Query(ctx, methodregistry.Query{Limit: 500}); err == nil {
			view.MethodCount = len(methods)
		}
	}
	// The paradigm alerts.
	alerts, scanned := f.ParadigmAlerts()
	view.Alerts = paradigmAlertRows(alerts, scanned)
	// The background tasks.
	view.Tasks = f.backgroundTaskRows()
	return view, nil
}

// paradigmAlertRows are the paradigm alerts as the page shows them: the
// time of the scan, a title that says what the alert is about, and the
// condition it fired on.
func paradigmAlertRows(alerts []paradigmalert.Alert, scanned time.Time) []AlertRow {
	rows := make([]AlertRow, 0, len(alerts))
	for _, alert := range alerts {
		rows = append(rows, AlertRow{
			Time:      paradigmAlertTime(scanned),
			Title:     paradigmAlertTitle(alert),
			Detail:    alert.Condition,
			Severity:  alert.Severity,
			StockCode: alert.StockCode,
		})
	}
	return rows
}

// paradigmAlertTime is when the scan that found the alerts ran.
func paradigmAlertTime(scanned time.Time) string {
	if scanned.IsZero() {
		return ""
	}
	return scanned.Format(dateTimeLayout)
}

// paradigmAlertTitle says what the alert is about: the paradigm, the stock
// and the side it fires on.
func paradigmAlertTitle(alert paradigmalert.Alert) string {
	name := strings.TrimSpace(alert.StockName)
	if name == "" {
		name = alert.StockCode
	}
	parts := make([]string, 0, 3)
	if id := strings.TrimSpace(alert.ParadigmID); id != "" {
		parts = append(parts, "范式 "+id)
	}
	if name != "" {
		parts = append(parts, name)
	}
	if side := strings.TrimSpace(alert.Side); side != "" {
		parts = append(parts, deskSideLabel(side))
	}
	if len(parts) == 0 {
		return "范式告警"
	}
	return strings.Join(parts, " ")
}

// backgroundTaskRows are the background tasks the kernel knows: the four
// schedulers the desktop starts, and the tasks the user starts by hand.
func (f *Facade) backgroundTaskRows() []TaskRow {
	statuses := map[string]core.TaskStatus{}
	if f.engine != nil && f.engine.Tasks != nil {
		for _, status := range f.engine.Tasks.Status() {
			statuses[status.Name] = status
		}
	}
	rows := make([]TaskRow, 0, len(statuses)+len(backgroundSchedulers))
	for _, name := range backgroundSchedulers {
		rows = append(rows, taskRow(statuses[name], name, "调度器"))
	}
	others := make([]string, 0, len(statuses))
	for name := range statuses {
		if !slices.Contains(backgroundSchedulers, name) {
			others = append(others, name)
		}
	}
	sort.Strings(others)
	for _, name := range others {
		rows = append(rows, taskRow(statuses[name], name, "手动任务"))
	}
	return rows
}

// taskRow is one background task as the page shows it.
func taskRow(status core.TaskStatus, name, kind string) TaskRow {
	row := TaskRow{
		Name: name, Kind: kind, Running: status.Running,
		LastError: status.LastError,
	}
	if !status.StartedAt.IsZero() {
		row.StartedAt = status.StartedAt.Format(dateTimeLayout)
	}
	if !status.LastEndedAt.IsZero() {
		row.LastEnded = status.LastEndedAt.Format(dateTimeLayout)
	}
	return row
}
