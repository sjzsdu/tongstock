package qualityscope

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/sjzsdu/tongstock/internal/quality"
)

// Result is one quick verification: the gates and the scope they ran on.
type Result struct {
	// Scope is the real data the gates were run against.
	Scope *Scope
	// Report is the gate report. It is nil when the database holds no
	// daily bars at all, because then there is nothing to verify.
	Report *quality.UnifiedQualityReport
	// Breakdown is the per-stock detail of the data-quality check.
	Breakdown Breakdown
}

// Breakdown is what the data-quality check found, per stock.
type Breakdown struct {
	// Checked is how many stocks were checked.
	Checked int
	// MissingDays maps a code to the trading days it lacks.
	MissingDays map[string]int
	// Critical are the serious problems, one line each.
	Critical []string
	// Warnings is how many warnings the check found.
	Warnings int
	// MarketGapDays are the days of the window on which the market itself
	// was short of data.
	MarketGapDays []string
	// PipelineClean says that the data chain itself is intact: every
	// problem found is a stock without bars on a day the market traded,
	// not a day the whole market is short of.
	PipelineClean bool
}

// Verify runs the data-quality gate and the backtest-golden gate against the
// real data of the local database.
//
// The other four gates stay off: they need inputs this check does not have
// (a paradigm score, an AI evaluation, a forward report, a backup file), and
// a gate without its input can only answer "missing input".
func Verify(ctx context.Context, db *sql.DB, opts Options) (*Result, error) {
	scope, err := Collect(ctx, db, opts)
	if err != nil {
		return nil, err
	}
	result := &Result{Scope: scope}
	if scope.Empty() {
		return result, nil
	}
	evalOpts := quality.EvaluateOptions{
		SourceID:     fmt.Sprintf("quality-verify-%d", time.Now().Unix()),
		SourceType:   "system",
		RunID:        fmt.Sprintf("quality-run-%d", time.Now().UnixNano()),
		AsOfDate:     time.Now(),
		KlineData:    scope.KlineData,
		ExpectedDays: scope.ExpectedDays,
		HasBackup:    true,
		CanDegrade:   true,
	}
	// The golden set is the regression net of the backtest engine: it runs
	// the engine on a fixed set of bars and compares the outcome with the
	// recorded baseline.
	runner := quality.NewGoldenBacktestRunner(quality.NewBaselineEngineAdapter(), quality.DefaultGoldenSet().Specs)
	backtest, _ := runner.RunAll(ctx)
	evalOpts.BacktestResults = backtest

	cfg := quality.DefaultUnifiedGateConfig()
	cfg.EnableParadigmStage = false
	cfg.EnableAIEvaluation = false
	cfg.EnableForwardMonitoring = false
	cfg.EnableRecoveryReadiness = false
	gate := quality.NewUnifiedQualityGate(cfg)
	result.Report = gate.Evaluate(evalOpts)
	result.Breakdown = breakDown(scope, evalOpts.AsOfDate)
	return result, nil
}

// breakDown runs the data-quality checker over the scope, so that the page
// can name the stocks that are behind instead of only counting the problems.
func breakDown(scope *Scope, asOf time.Time) Breakdown {
	out := Breakdown{MissingDays: map[string]int{}, PipelineClean: true}
	checker := quality.NewQualityChecker(quality.DefaultQualityGateConfig())
	for _, code := range scope.Codes {
		records := scope.KlineData[code]
		if len(records) == 0 {
			continue
		}
		expected := scope.ExpectedDays[code]
		report := checker.CheckKline(code, records, expected, asOf)
		out.Checked++
		present := make(map[string]bool, len(records))
		for _, record := range records {
			present[record.Date.Format(dateLayout)] = true
		}
		missing := 0
		for _, day := range expected {
			if !present[day.Format(dateLayout)] {
				missing++
			}
		}
		if missing > 0 {
			out.MissingDays[code] = missing
		}
		for _, issue := range report.Issues {
			switch issue.Severity {
			case quality.SeverityCritical:
				if len(out.Critical) < 5 {
					out.Critical = append(out.Critical, criticalLine(code, issue, missing))
				}
				// A missing day and the coverage that follows from it
				// are the story of one stock, not of the data chain.
				if issue.Category != quality.CategoryMissingData &&
					issue.Category != quality.CategoryPoolCoverage {
					out.PipelineClean = false
				}
			case quality.SeverityWarning:
				out.Warnings++
			}
		}
	}
	out.MarketGapDays = scope.ThinDays
	out.PipelineClean = out.PipelineClean && len(out.MarketGapDays) == 0
	return out
}

// criticalLine says what is wrong with one stock, in the words of the page.
func criticalLine(code string, issue quality.QualityIssue, missing int) string {
	switch issue.Category {
	case quality.CategoryMissingData:
		// The day is a trading day of the market, so the market traded and
		// this stock did not: a suspension, or a sync that missed it.
		return fmt.Sprintf("%s 缺 %d 个交易日（当日全市场都有数据，多为停牌）", code, missing)
	case quality.CategoryDuplicate:
		return fmt.Sprintf("%s %s 存在重复记录", code, issue.Date)
	case quality.CategoryAbnormalPrice:
		return fmt.Sprintf("%s %s 价格异常（%s）", code, issue.Date, issue.Actual)
	case quality.CategoryAbnormalVolume:
		return fmt.Sprintf("%s %s 成交量异常", code, issue.Date)
	case quality.CategoryTimeReversal:
		return fmt.Sprintf("%s %s 日期倒序", code, issue.Date)
	case quality.CategoryPoolCoverage:
		return fmt.Sprintf("%s 交易日覆盖率 %s", code, issue.Actual)
	case quality.CategorySourceDegradation:
		return fmt.Sprintf("%s 数据滞后 %s", code, issue.Actual)
	default:
		return fmt.Sprintf("%s %s", code, issue.Description)
	}
}
