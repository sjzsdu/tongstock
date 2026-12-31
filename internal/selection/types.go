// Package selection turns trusted methods and immutable market data into
// deterministic, auditable daily buy candidates. It never asks an LLM to
// create scores or fill missing facts.
package selection

import (
	"context"
	"errors"
	"time"

	"github.com/sjzsdu/tongstock/internal/marketsnapshot"
	"github.com/sjzsdu/tongstock/internal/methodregistry"
)

var ErrNotFound = errors.New("daily selection run not found")

const (
	// selection-v2: the scope resolver no longer rejects methods on the legacy
	// universe label, so cached v1 runs (full universe_mismatch exclusions)
	// must never be re-served from the run cache.
	// selection-v3: the missing-features gate now covers every AST-referenced
	// indicator (including builtins like gap_pct); cached v2 runs could hold
	// silent all-miss results with zero exclusions.
	// selection-v4: one method can contribute at most BuyCapPerMethod buy
	// candidates per run; cached v3 runs were produced without that cap and
	// would be re-served for identical inputs, silently ignoring the limit.
	// selection-v5: 方法准入新增样本外胜率下限，证据基分改由胜率决定。
	// v4 的得分是在固定 0.55 基分下算出来的，语义已变，必须重算。
	//
	// This constant is an input of the run idempotency hash (see
	// runHashForVersion), so bumping it is what retires old cached runs:
	// a v3 record is stored under a different run_hash and can never be hit
	// again. Do not remove it from the hash input.
	EngineVersion          = "selection-v5"
	ActionBuy              = "buy"
	ActionWatch            = "watch"
	ActionAvoid            = "avoid"
	ActionInsufficientData = "insufficient_data"

	// MinOOSWinRate 是方法进入当日候选的样本外胜率下限。胜率不优于抛硬币
	// （50%）的方法不产生候选：它要么根本没有边际，要么边际已被交易成本吃掉
	// —— 验证层把后者标成 soft blocker（成本吞噬、超额不足），方法仍是
	// verified，照旧每天贡献一屏「观察」。这道门把它们挡在候选之外。
	//
	// 它只决定「方法今天是否参与选股」，不修改任何已落库的证据，也不改变
	// 方法在方法库里的状态。
	MinOOSWinRate = 0.50
	// WinRateShrinkPrior 是胜率收缩的伪计数（笔）：按 WinRateShrinkPrior 笔
	// 50% 的先验把胜率向抛硬币拉。样本越少拉得越狠，避免「52 笔赢了 36 笔」
	// 被当成 69% 的铁律。
	WinRateShrinkPrior = 30
	// MinWinRateSamples 是胜率可被采信的最低样本量（笔）。低于它，证据基分
	// 额外扣分：样本太少时，胜率估计的不确定性大于它与门槛之间的差距。
	MinWinRateSamples = 30
)

type Request struct {
	MarketSnapshotID  string `json:"market_snapshot_id"`
	FeatureSnapshotID string `json:"feature_snapshot_id,omitempty"`
	// MethodIDs 限定本次选股只跑这些方法；nil/空 = 全部 eligible 方法（向后兼容）。
	MethodIDs []string `json:"method_ids,omitempty"`
}

type Trigger struct {
	MethodID        string                          `json:"method_id"`
	MethodVersionID string                          `json:"method_version_id"`
	MethodName      string                          `json:"method_name"`
	FamilyID        string                          `json:"family_id"`
	Evidence        *methodregistry.EvidenceSummary `json:"evidence"`
	Facts           []TriggerFact                   `json:"facts"`
	Score           float64                         `json:"score"`
}

type TriggerFact struct {
	Path   string `json:"path"`
	Rule   string `json:"rule,omitempty"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail,omitempty"`
}

type ExitPlan struct {
	MaxHoldingDays int      `json:"max_holding_days,omitempty"`
	StopLossPct    *float64 `json:"stop_loss_pct,omitempty"`
	TakeProfitPct  *float64 `json:"take_profit_pct,omitempty"`
	HasRule        bool     `json:"has_rule"`
	Complete       bool     `json:"complete"`
}

// ScoreExplanation preserves the inputs used at decision time; absent on old runs.
type MethodScoreExplanation struct {
	MethodID             string   `json:"method_id"`
	EvidenceBase         float64  `json:"evidence_base"`
	SampleBonus          float64  `json:"sample_bonus"`
	SamplePenalty        float64  `json:"sample_penalty,omitempty"`
	DrawdownPenalty      float64  `json:"drawdown_penalty"`
	MissingAmountPenalty float64  `json:"missing_amount_penalty"`
	HealthScore          *float64 `json:"health_score,omitempty"`
	BeforeHealth         float64  `json:"before_health"`
	Score                float64  `json:"score"`
	// WinRate 是方法的样本外胜率；AdjustedWinRate 是按样本量向 50% 收缩后的
	// 胜率，证据基分由它决定。两个字段都是 nil = 该方法没有胜率证据。
	WinRate         *float64 `json:"win_rate,omitempty"`
	AdjustedWinRate *float64 `json:"adjusted_win_rate,omitempty"`
	// WinRateFloor 是本次生效的胜率下限。写进解释里，页面才能复算得分，
	// 而不是只看到一个没有来由的分数。
	WinRateFloor float64 `json:"win_rate_floor,omitempty"`
}
type ScoreExplanation struct {
	Methods             []MethodScoreExplanation `json:"methods"`
	PrimaryScore        float64                  `json:"primary_score"`
	ExtraTriggerBonuses []float64                `json:"extra_trigger_bonuses"`
	AggregateCap        float64                  `json:"aggregate_cap"`
	BuyThreshold        float64                  `json:"buy_threshold"`
	ExitComplete        bool                     `json:"exit_complete"`
	BuyCapPerMethod     int                      `json:"buy_cap_per_method"`
}

// ReferencePrice is the immutable signal-date close, never an execution fill.
type ReferencePrice struct {
	Close             float64 `json:"close"`
	Date              string  `json:"date"`
	PriceAdjustment   string  `json:"price_adjustment"`
	FeatureSnapshotID string  `json:"feature_snapshot_id"`
}

type Candidate struct {
	ReferencePrice    *ReferencePrice   `json:"reference_price,omitempty"`
	ScoreExplanation  *ScoreExplanation `json:"score_explanation,omitempty"`
	Rank              int               `json:"rank"`
	Code              string            `json:"code"`
	Action            string            `json:"action"`
	Score             float64           `json:"score"`
	DataDate          string            `json:"data_date"`
	SnapshotID        string            `json:"snapshot_id"`
	FeatureSnapshotID string            `json:"feature_snapshot_id"`
	Triggers          []Trigger         `json:"triggers"`
	PositionCapPct    float64           `json:"position_cap_pct"`
	BuyWindow         string            `json:"buy_window"`
	Exit              ExitPlan          `json:"exit"`
	Invalidations     []string          `json:"invalidations,omitempty"`
	Risks             []string          `json:"risks,omitempty"`
	// KeptByMethodIDs 记录把它计入各自方法内前 N 名（名额内）的方法 ID。
	// 只有非空时才可能落在 buy；与 TruncatedByMethodIDs 一起让「为什么是 buy」
	// 可复核：同一个候选可能被一个方法保留、被另一个方法截断。
	KeptByMethodIDs []string `json:"kept_by_method_ids,omitempty"`
	// TruncatedByMethodIDs 记录触发了它、却因为方法内名额已满而把它排在外面的
	// 方法 ID（不影响 Score，也不影响其它方法的判定）。
	TruncatedByMethodIDs []string `json:"truncated_by_method_ids,omitempty"`
	// TruncatedFromBuy 表示该候选本已达到 buy 门槛（score + 完整退出计划），
	// 只因所有触发它的方法名额都被更靠前的候选占满而降级为 watch。
	TruncatedFromBuy bool   `json:"truncated_from_buy,omitempty"`
	Explanation      string `json:"explanation"`
}

type Exclusion struct {
	MethodID   string `json:"method_id,omitempty"`
	Code       string `json:"code,omitempty"`
	ReasonCode string `json:"reason_code"`
	Detail     string `json:"detail"`
}

type Run struct {
	ID                string `json:"id"`
	RunHash           string `json:"run_hash"`
	EngineVersion     string `json:"engine_version"`
	SnapshotID        string `json:"snapshot_id"`
	FeatureSnapshotID string `json:"feature_snapshot_id"`
	SnapshotDate      string `json:"snapshot_date"`
	Status            string `json:"status"`
	EligibleMethods   int    `json:"eligible_methods"`
	// EligibleMethodIDs 记录本次通过资格检查、真正参与了扫描的方法 ID。
	// 它让「本次用了哪些方法」可核对：空 = 旧版本的运行没有记录方法名单，
	// 页面只能退回到「命中了候选的方法」。
	EligibleMethodIDs []string `json:"eligible_method_ids,omitempty"`
	ScannedStocks     int      `json:"scanned_stocks"`
	CandidateCount    int      `json:"candidate_count"`
	BuyCount          int      `json:"buy_count"`
	// BuyCapPerMethod 是本次 run 生效的「每个方法最多贡献几个 buy 候选」上限。
	// 旧 run（该字段出现之前）反序列化为 0，历史产物因此保持可读。
	BuyCapPerMethod int `json:"buy_cap_per_method,omitempty"`
	// BuyCountByMethod 是逐方法的名额使用情况：键为方法 ID，值为该方法保住的
	// buy 候选数（每项 ≤ BuyCapPerMethod）。没有 buy 的 run 不带该字段。
	BuyCountByMethod map[string]int `json:"buy_count_by_method,omitempty"`
	// TruncatedFromBuy 统计本次因为方法内名额已满而从 buy 降级为 watch 的候选数。
	TruncatedFromBuy int            `json:"truncated_from_buy,omitempty"`
	ActionCounts     map[string]int `json:"action_counts"`
	Candidates       []Candidate    `json:"candidates"`
	Exclusions       []Exclusion    `json:"exclusions"`
	// RequestedMethodIDs 记录本次请求明确指定的方法（空 = 全量运行），
	// 让「结果与所选方法」在持久化层面可追溯。
	RequestedMethodIDs []string  `json:"requested_method_ids,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
}

type SnapshotRepository interface {
	LoadMarketSnapshot(string, bool) (*marketsnapshot.MarketSnapshot, error)
	LoadFeatureSnapshot(string, bool) (*marketsnapshot.FeatureSnapshot, error)
	ListFeatureSnapshots(string) ([]*marketsnapshot.FeatureSnapshot, error)
}

// FeatureEnsurer 保证给定市场快照存在覆盖最新物化特征集的特征快照：
// 库内只有旧特征集快照（如升级前缺 gap_pct 的 22 特征集）时就地重建，
// 避免方法整批 insufficient_data。由 onboarding/物化器注入（可选）。
type FeatureEnsurer interface {
	EnsureFeatureSnapshot(ctx context.Context, market *marketsnapshot.MarketSnapshot) (*marketsnapshot.FeatureSnapshot, error)
}

type MethodRepository interface {
	Query(context.Context, methodregistry.Query) ([]*methodregistry.Method, error)
}

type Repository interface {
	Save(context.Context, *Run) error
	Get(context.Context, string, string) (*Run, error)
	List(context.Context, string, string, int) ([]*Run, error)
}
