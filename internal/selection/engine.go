package selection

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/factorlab"
	"github.com/sjzsdu/tongstock/internal/marketsnapshot"
	"github.com/sjzsdu/tongstock/internal/methodregistry"
	"github.com/sjzsdu/tongstock/internal/methods"
	"github.com/sjzsdu/tongstock/internal/universe"
)

type Engine struct {
	snapshots SnapshotRepository
	methods   MethodRepository
	runs      Repository
	now       func() time.Time
	// factorPicks 因子通道产出源（可选）：注入后 Run 会把最近落库的因子 TopN
	// 名单转成 watch 级候选（见 factor_channel.go）。
	factorPicks FactorPickSource
	// ensurer（可选）：未显式指定 feature_snapshot_id 时，先保证有一个覆盖
	// 最新特征集的快照可用（旧快照缺 gap_pct 等特征时就地重建）。
	ensurer FeatureEnsurer
	// poolNamer（可选）：MethodPool 展示名称补全（code→name）。快照持久化
	// 不携带 name，重载后 UniverseMember.Name 为空。
	poolNamer func(codes []string) map[string]string
	// pools（可选）：按方法声明的股票池解析成分股。注入后，方法声明了哪个
	// 池就只在那个池里选；没有它时行为与从前一致（在整个快照宇宙里选）。
	pools universe.Resolver
}

func NewEngine(s SnapshotRepository, m MethodRepository, r Repository) (*Engine, error) {
	if s == nil || m == nil || r == nil {
		return nil, fmt.Errorf("selection snapshots, methods and run repositories are required")
	}
	return &Engine{snapshots: s, methods: m, runs: r, now: func() time.Time { return time.Now().UTC() }}, nil
}

// SetPools 注入股票池解析器（可选）。注入后，方法声明了哪个池，它就只在
// 那个池里选股；方法没声明、或声明的池不在目录里时，行为与从前一致。
func (e *Engine) SetPools(p universe.Resolver) { e.pools = p }

func (e *Engine) Run(ctx context.Context, req Request) (*Run, error) {
	if strings.TrimSpace(req.MarketSnapshotID) == "" {
		return nil, fmt.Errorf("market_snapshot_id is required")
	}
	market, err := e.snapshots.LoadMarketSnapshot(req.MarketSnapshotID, true)
	if err != nil {
		return nil, err
	}
	if !market.IsReady() {
		return nil, fmt.Errorf("market snapshot %s is not frozen and ready", market.ID)
	}
	feature, err := e.resolveFeature(ctx, req, market)
	if err != nil {
		return nil, err
	}
	if feature.MarketSnapshotID != market.ID || feature.Status != marketsnapshot.StatusReady || !feature.LeakChecked || feature.SnapshotDate != market.SnapshotDate {
		return nil, fmt.Errorf("feature snapshot %s is not ready, leak-checked and bound to market snapshot %s", feature.ID, market.ID)
	}
	computed, err := marketsnapshot.ComputeFeatureContentHash(feature)
	if err != nil || computed != feature.ContentHash {
		return nil, fmt.Errorf("feature snapshot %s content hash mismatch", feature.ID)
	}

	// 因子通道：在算 run hash 之前读最近落库名单（名单身份参与幂等哈希：
	// 名单更新必须产出新 run，不能用旧缓存的因子候选）。
	factorPick, factorPickErr := e.resolveFactorPick(ctx, normalizeRequestedIDs(req.MethodIDs))

	allMethods, err := e.methods.Query(ctx, methodregistry.Query{IDs: req.MethodIDs, Limit: 10000})
	if err != nil {
		return nil, err
	}
	sort.Slice(allMethods, func(i, j int) bool { return allMethods[i].ID < allMethods[j].ID })
	requested := normalizeRequestedIDs(req.MethodIDs)
	runHash := computeRunHash(market, feature, allMethods, requested, factorPick)
	if previous, getErr := e.runs.Get(ctx, "hash:"+runHash, ""); getErr == nil {
		return previous, nil
	}

	run := &Run{ID: "selection-" + runHash[:16], RunHash: runHash, EngineVersion: EngineVersion, SnapshotID: market.ID, FeatureSnapshotID: feature.ID, SnapshotDate: market.SnapshotDate, Status: "completed", ScannedStocks: len(feature.Values), ActionCounts: map[string]int{ActionBuy: 0, ActionWatch: 0, ActionAvoid: 0, ActionInsufficientData: 0}, BuyCapPerMethod: BuyCapPerMethod, BuyCountByMethod: map[string]int{}, Candidates: []Candidate{}, Exclusions: []Exclusion{}, RequestedMethodIDs: requested, CreatedAt: e.now()}
	if len(requested) > 0 {
		found := map[string]bool{}
		for _, m := range allMethods {
			found[m.ID] = true
		}
		for _, id := range requested {
			if !found[id] {
				run.Exclusions = append(run.Exclusions, Exclusion{MethodID: id, ReasonCode: "method_not_found", Detail: "requested method id does not exist in the registry"})
			}
		}
	}
	codes := selectedCodes(market, feature)
	eligible := make([]*methodregistry.Method, 0)
	// pools 是每个方法今天能选的股票集合（按方法声明的池）；poolIDs 是方法
	// 声明的池 ID，写进排除原因里让人看懂。
	pools := map[string]map[string]bool{}
	poolIDs := map[string]string{}
	for _, m := range allMethods {
		reason := eligibilityReason(m, market)
		if reason != "" {
			run.Exclusions = append(run.Exclusions, Exclusion{MethodID: m.ID, ReasonCode: reason, Detail: eligibilityDetail(m, reason)})
			continue
		}
		// 股票池：方法声明了哪个池，今天就只在那个池里选。池与今天的快照
		// 没有交集时，这个方法今天选不出东西，如实排除，不让它白占名额。
		poolID, members, resolved, err := e.resolveMethodPool(ctx, m, market.SnapshotDate, codes)
		if err != nil {
			run.Exclusions = append(run.Exclusions, Exclusion{MethodID: m.ID, ReasonCode: "method_universe_unresolved", Detail: err.Error()})
			continue
		}
		if resolved {
			if len(members) == 0 {
				run.Exclusions = append(run.Exclusions, Exclusion{MethodID: m.ID, ReasonCode: "method_universe_empty", Detail: fmt.Sprintf("股票池 %s 在今天的快照里没有成分股", poolID)})
				continue
			}
			pools[m.ID] = members
			poolIDs[m.ID] = poolID
		}
		eligible = append(eligible, m)
	}
	run.EligibleMethods = len(eligible)
	run.EligibleMethodIDs = make([]string, 0, len(eligible))
	for _, m := range eligible {
		run.EligibleMethodIDs = append(run.EligibleMethodIDs, m.ID)
	}

	byCode := make(map[string][]Trigger)
	methodByID := make(map[string]*methodregistry.Method)
	for _, m := range eligible {
		methodByID[m.ID] = m
		v := currentVersion(m)
		if v == nil || v.Method == nil {
			continue
		}
		if hasTemporal(v.Method.EntryRule) {
			run.Exclusions = append(run.Exclusions, Exclusion{MethodID: m.ID, ReasonCode: "historical_features_unavailable", Detail: "cross/in_window requires immutable historical feature snapshots"})
			continue
		}
		// 池外的股票不参与这个方法。一条方法级排除说明有多少只在池外，
		// 不逐只记录 —— 逐只记会把运行记录撑成几十万条。
		if members, ok := pools[m.ID]; ok {
			outside := len(codes) - len(members)
			if outside > 0 {
				run.Exclusions = append(run.Exclusions, Exclusion{MethodID: m.ID, ReasonCode: "method_universe_pool", Detail: fmt.Sprintf("股票池 %s：%d 只股票在池外，本方法只在池内选", poolIDs[m.ID], outside)})
			}
		}
		for _, code := range codes {
			if members, ok := pools[m.ID]; ok && !members[code] {
				continue
			}
			values := feature.Values[code]
			inScope, scopeReason, scopeDetail := ResolveScope(v.Method, market, code, values)
			if !inScope {
				run.Exclusions = append(run.Exclusions, Exclusion{MethodID: m.ID, Code: code, ReasonCode: scopeReason, Detail: scopeDetail})
				continue
			}
			// Fail closed on every indicator the rules reference, including
			// builtin ones: the engine executes against a frozen single-day
			// feature snapshot, so an unmaterialized indicator (e.g. gap_pct
			// on a pre-existing snapshot) can never match and previously
			// failed silently with zero candidates and zero exclusions.
			deps := v.Method.Scope.FeatureDeps
			if refs := methods.ReferencedIndicators(v.Method.EntryRule, v.Method.ExitRule, v.Method.InvalidRule); len(refs) > 0 {
				deps = append(append([]string{}, deps...), refs...)
			}
			missing := missingFeatures(deps, values)
			if len(missing) > 0 {
				run.Exclusions = append(run.Exclusions, Exclusion{MethodID: m.ID, Code: code, ReasonCode: "insufficient_data", Detail: "missing features: " + strings.Join(missing, ",")})
				continue
			}
			compiled := withResolvedRanks(v.Method, code, feature.Values)
			bar := barFromFeatures(code, market.SnapshotDate, values)
			result, execErr := compiled.Entry(bar, []methods.Bar{bar})
			if execErr != nil {
				run.Exclusions = append(run.Exclusions, Exclusion{MethodID: m.ID, Code: code, ReasonCode: "execution_failed", Detail: execErr.Error()})
				continue
			}
			if !result.Matched {
				continue
			}
			if compiled.InvalidRule != nil {
				invalid := *compiled
				invalid.EntryRule = compiled.InvalidRule
				if ir, _ := invalid.Entry(bar, []methods.Bar{bar}); ir != nil && ir.Matched {
					run.Exclusions = append(run.Exclusions, Exclusion{MethodID: m.ID, Code: code, ReasonCode: "invalidation_matched", Detail: "method invalidation rule matched current facts"})
					continue
				}
			}
			facts := make([]TriggerFact, 0, len(result.Trace))
			for _, fact := range result.Trace {
				facts = append(facts, TriggerFact{Path: fact.Path, Rule: fact.Expr, Passed: fact.Passed, Detail: fact.Detail})
			}
			byCode[code] = append(byCode[code], Trigger{MethodID: m.ID, MethodVersionID: v.ID, MethodName: m.Name, FamilyID: m.FamilyID, Evidence: v.Evidence, Facts: facts, Score: methodScore(m, values)})
		}
	}

	for code, triggers := range byCode {
		sort.Slice(triggers, func(i, j int) bool {
			if triggers[i].Score == triggers[j].Score {
				return triggers[i].MethodID < triggers[j].MethodID
			}
			return triggers[i].Score > triggers[j].Score
		})
		triggers = dedupeFamilies(triggers)
		primary := methodByID[triggers[0].MethodID]
		v := currentVersion(primary)
		exit := exitPlan(v.Method)
		score := aggregateScore(triggers)
		action := ActionWatch
		risks := []string{"方法来自历史统计证据，不保证未来收益"}
		if score >= 0.65 && exit.Complete {
			action = ActionBuy
		}
		if !exit.Complete {
			risks = append(risks, "退出计划不完整，仅可观察")
		}
		candidate := Candidate{Code: code, Action: action, Score: score, DataDate: market.SnapshotDate, SnapshotID: market.ID, FeatureSnapshotID: feature.ID, Triggers: triggers, PositionCapPct: positionCap(v.Method), BuyWindow: buyWindow(primary), Exit: exit, Invalidations: append([]string{}, primary.Invalidations...), Risks: risks}
		candidate.ReferencePrice = ReferencePriceFromFeature(feature, code)
		candidate.ScoreExplanation = candidateScoreExplanation(triggers, methodByID, feature.Values[code], exit)
		candidate.Explanation = explain(candidate)
		run.Candidates = append(run.Candidates, candidate)
	}
	// 因子通道候选：watch-only、staleness 门控、贡献分解透出（见 factor_channel.go）。
	e.appendFactorCandidates(run, factorPick, factorPickErr)
	// 每个方法最多贡献 BuyCapPerMethod 个 buy 候选：在聚合打分之后做纯输出过滤，
	// Score 不受影响（见 buycap.go）。
	applyPerMethodBuyCap(run)
	sort.Slice(run.Candidates, func(i, j int) bool {
		if run.Candidates[i].Score == run.Candidates[j].Score {
			return run.Candidates[i].Code < run.Candidates[j].Code
		}
		return run.Candidates[i].Score > run.Candidates[j].Score
	})
	for i := range run.Candidates {
		run.Candidates[i].Rank = i + 1
		run.ActionCounts[run.Candidates[i].Action]++
		if run.Candidates[i].Action == ActionBuy {
			run.BuyCount++
		}
	}
	run.CandidateCount = len(run.Candidates)
	for _, exclusion := range run.Exclusions {
		if exclusion.ReasonCode == "insufficient_data" || exclusion.ReasonCode == "historical_features_unavailable" || exclusion.ReasonCode == "market_state_unavailable" {
			run.ActionCounts[ActionInsufficientData]++
		}
		if exclusion.ReasonCode == "invalidation_matched" {
			run.ActionCounts[ActionAvoid]++
		}
	}
	sort.SliceStable(run.Exclusions, func(i, j int) bool {
		a, b := run.Exclusions[i], run.Exclusions[j]
		if a.MethodID != b.MethodID {
			return a.MethodID < b.MethodID
		}
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		return a.ReasonCode < b.ReasonCode
	})
	if err := e.runs.Save(ctx, run); err != nil {
		return nil, err
	}
	return run, nil
}

// SetFeatureEnsurer 注入特征快照「复用或重建」器（可选）。
func (e *Engine) SetFeatureEnsurer(ensurer FeatureEnsurer) { e.ensurer = ensurer }

// SetPoolNamer 注入股票池展示名称补全器（可选）。
func (e *Engine) SetPoolNamer(namer func(codes []string) map[string]string) { e.poolNamer = namer }

// resolveFeature 选择本次运行使用的特征快照：显式指定优先；否则先走
// ensurer（复用覆盖最新特征集的快照，缺失则就地物化）；未装配 ensurer
// 时回退到 pickFeature 的覆盖优先选取。
func (e *Engine) resolveFeature(ctx context.Context, req Request, market *marketsnapshot.MarketSnapshot) (*marketsnapshot.FeatureSnapshot, error) {
	if strings.TrimSpace(req.FeatureSnapshotID) != "" {
		return e.snapshots.LoadFeatureSnapshot(req.FeatureSnapshotID, true)
	}
	if e.ensurer != nil {
		return e.ensurer.EnsureFeatureSnapshot(ctx, market)
	}
	return e.pickFeature(market.ID)
}

func (e *Engine) pickFeature(marketID string) (*marketsnapshot.FeatureSnapshot, error) {
	items, err := e.snapshots.ListFeatureSnapshots(marketID)
	if err != nil {
		return nil, err
	}
	// 优先覆盖全量默认 DSL 特征集的快照：升级前物化的旧快照可能 built_at
	// 更晚（最新优先会选中它），而它缺 gap_pct/return1，会让引用这些特征的
	// 方法整批 insufficient_data。
	required := marketsnapshot.FeatureNames(marketsnapshot.DefaultDslFeatures())
	fallback := ""
	for _, item := range items {
		if item == nil || item.Status != marketsnapshot.StatusReady || !item.LeakChecked {
			continue
		}
		if len(item.MissingFeatures(required)) == 0 {
			return e.snapshots.LoadFeatureSnapshot(item.ID, true)
		}
		if fallback == "" {
			fallback = item.ID
		}
	}
	if fallback != "" {
		return e.snapshots.LoadFeatureSnapshot(fallback, true)
	}
	return nil, fmt.Errorf("no ready leak-checked feature snapshot for %s", marketID)
}

func eligibilityReason(m *methodregistry.Method, market *marketsnapshot.MarketSnapshot) string {
	if m.Status != methodregistry.StatusVerified && m.Status != methodregistry.StatusObserving {
		return "method_not_eligible"
	}
	if m.Status == methodregistry.StatusDegraded {
		return "method_degraded"
	}
	v := currentVersion(m)
	if v == nil || v.Method == nil || !v.Method.IsExecutable() {
		return "method_not_executable"
	}
	if v.Evidence == nil || !v.Evidence.Passable || (v.Evidence.Confidence != "moderate" && v.Evidence.Confidence != "strong") {
		return "evidence_insufficient"
	}
	// 胜率下限：样本外胜率不优于抛硬币的方法不参与今天的选股。
	//
	// 为什么这道门必须有：置信等级只区分「样本外有效」与「硬门槛未过」，
	// 而「超额收益不足」「成本吞噬毛收益」是 soft blocker —— 方法仍是
	// verified，照旧每天贡献一屏候选，但它的边际已被基准与成本吃掉。
	// 没有胜率证据按 fail-closed 处理：无法证明它优于抛硬币，就不拿它选股。
	if v.Evidence.OOSWinRate == nil {
		return "evidence_win_rate_missing"
	}
	if *v.Evidence.OOSWinRate < MinOOSWinRate {
		return "evidence_win_rate_below_floor"
	}
	// Universe is a legacy label. Structured scope is resolved per member below;
	// do not reject a method merely because the current snapshot has a different
	// name (for example, a generated 30--100bn market-cap scope).
	if len(v.Method.Scope.MarketState) > 0 {
		return "market_state_unavailable"
	}
	return ""
}
func eligibilityDetail(m *methodregistry.Method, reason string) string {
	base := fmt.Sprintf("method %s status=%s excluded: %s", m.ID, m.Status, reason)
	v := currentVersion(m)
	if v == nil || v.Evidence == nil {
		return base
	}
	switch reason {
	case "evidence_win_rate_below_floor":
		if v.Evidence.OOSWinRate != nil {
			return fmt.Sprintf("%s: 样本外胜率 %.1f%% 低于下限 %.1f%%（样本外 %d 笔）",
				base, *v.Evidence.OOSWinRate*100, MinOOSWinRate*100, v.Evidence.OOSTrades)
		}
	case "evidence_win_rate_missing":
		return base + ": 证据里没有样本外胜率，无法证明它优于抛硬币"
	}
	return base
}
func currentVersion(m *methodregistry.Method) *methodregistry.MethodVersion {
	if m == nil || len(m.Versions) == 0 {
		return nil
	}
	for i := range m.Versions {
		if m.Versions[i].Version == m.CurrentVersion {
			return &m.Versions[i]
		}
	}
	return &m.Versions[len(m.Versions)-1]
}
func selectedCodes(m *marketsnapshot.MarketSnapshot, f *marketsnapshot.FeatureSnapshot) []string {
	allowed := map[string]bool{}
	for _, x := range m.UniverseMembers {
		if x.Selected {
			allowed[x.Code] = true
		}
	}
	out := []string{}
	for code := range f.Values {
		if len(allowed) == 0 || allowed[code] {
			out = append(out, code)
		}
	}
	sort.Strings(out)
	return out
}
func missingFeatures(deps []string, v map[string]float64) []string {
	var out []string
	for _, d := range deps {
		if _, ok := v[d]; !ok {
			out = append(out, d)
		}
	}
	sort.Strings(out)
	return out
}
func barFromFeatures(_ string, date string, v map[string]float64) methods.Bar {
	return methods.Bar{Date: date, Open: v["open"], High: v["high"], Low: v["low"], Close: v["close"], Volume: v["volume"], Amount: v["amount"], Indicators: v}
}
func hasTemporal(x *methods.Expr) bool {
	if x == nil {
		return false
	}
	if x.Type == methods.NodeCross || x.Type == methods.NodeInWindow {
		return true
	}
	if hasTemporal(x.Left) || hasTemporal(x.Right) {
		return true
	}
	for _, c := range x.Children {
		if hasTemporal(c) {
			return true
		}
	}
	return false
}
func withResolvedRanks(m *methods.CompiledMethod, code string, all map[string]map[string]float64) *methods.CompiledMethod {
	raw, _ := json.Marshal(m)
	var out methods.CompiledMethod
	_ = json.Unmarshal(raw, &out)
	out.EntryRule = resolveSnapshotValues(out.EntryRule, code, all)
	out.InvalidRule = resolveSnapshotValues(out.InvalidRule, code, all)
	return &out
}
func resolveSnapshotValues(x *methods.Expr, code string, all map[string]map[string]float64) *methods.Expr {
	if x == nil {
		return nil
	}
	if x.Type == methods.NodeIndicator {
		if value, ok := all[code][x.Indicator]; ok {
			return &methods.Expr{Type: methods.NodeConstant, Value: &value}
		}
		return x
	}
	if x.Type == methods.NodeRank {
		value, ok := all[code][x.RankBy]
		vals := []float64{}
		for _, m := range all {
			if v, yes := m[x.RankBy]; yes {
				vals = append(vals, v)
			}
		}
		sort.Float64s(vals)
		passed := false
		if ok && len(vals) > 0 {
			idx := sort.SearchFloat64s(vals, value)
			p := float64(idx+1) / float64(len(vals))
			if x.RankSide == "top" {
				passed = p >= 1-x.RankPct
			} else {
				passed = p <= x.RankPct
			}
		}
		one, zero := 1.0, 0.0
		left := &methods.Expr{Type: methods.NodeConstant, Value: &zero}
		if passed {
			left.Value = &one
		}
		return &methods.Expr{Type: methods.NodeCompare, Left: left, Right: &methods.Expr{Type: methods.NodeConstant, Value: &one}, Op: methods.CmpEQ}
	}
	x.Left = resolveSnapshotValues(x.Left, code, all)
	x.Right = resolveSnapshotValues(x.Right, code, all)
	for i := range x.Children {
		x.Children[i] = resolveSnapshotValues(x.Children[i], code, all)
	}
	return x
}
func methodScore(m *methodregistry.Method, v map[string]float64) float64 {
	return methodScoreExplanation(m, v).Score
}
func methodScoreExplanation(m *methodregistry.Method, v map[string]float64) MethodScoreExplanation {
	detail := MethodScoreExplanation{MethodID: m.ID, EvidenceBase: .55, WinRateFloor: MinOOSWinRate}
	cv := currentVersion(m)
	if cv == nil {
		detail.BeforeHealth = .55
		detail.Score = .55
		return detail
	}
	ev := cv.Evidence
	if ev == nil {
		ev = &methodregistry.EvidenceSummary{}
	}
	if ev.Confidence == "strong" {
		detail.EvidenceBase = .72
	}
	// 证据基分由样本外胜率决定：50%（抛硬币）对应 0.55，每高出 10 个百分点
	// +0.10。基分固定在 0.55 时，胜率 49% 与 69% 的方法得分完全一样，
	// 「得分」这一栏对方法好坏毫无信息量。
	//
	// 胜率先按样本量向 50% 收缩再折算：小样本的胜率估计不确定性大，不能按
	// 点估计给分。
	if ev.OOSWinRate != nil {
		win := *ev.OOSWinRate
		adj := shrinkWinRate(win, ev.OOSTrades)
		detail.WinRate = &win
		detail.AdjustedWinRate = &adj
		if base := clamp(.55+(adj-.5), .3, .9); base > detail.EvidenceBase {
			detail.EvidenceBase = base
		}
		if ev.OOSTrades < MinWinRateSamples {
			detail.SamplePenalty = .06
		}
	}
	if ev.OOSTrades >= 100 {
		detail.SampleBonus = .04
	}
	if ev.OOSMaxDrawdown < -.2 {
		detail.DrawdownPenalty = .08
	}
	if amount, ok := v["amount"]; !ok || amount <= 0 {
		detail.MissingAmountPenalty = .08
	}
	detail.BeforeHealth = detail.EvidenceBase + detail.SampleBonus - detail.SamplePenalty - detail.DrawdownPenalty - detail.MissingAmountPenalty
	score := detail.BeforeHealth
	if m.Health != nil {
		health := clamp(m.Health.Score, 0, 1)
		detail.HealthScore = &health
		score = .75*score + .25*health
	}
	detail.Score = round(clamp(score, 0, 1))
	return detail
}

// shrinkWinRate 把样本外胜率按样本量向 50%（抛硬币）收缩：先验是
// WinRateShrinkPrior 笔 50% 的样本，按笔数加权平均。
//
// 收缩后的胜率才用来定证据基分。没有这一步，「10 笔全中」会拿到和
// 「500 笔赢 350 笔」同等的信任度。
func shrinkWinRate(win float64, trades int) float64 {
	if trades <= 0 {
		return win
	}
	n := float64(trades)
	adj := (win*n + .5*WinRateShrinkPrior) / (n + WinRateShrinkPrior)
	return clamp(adj, 0, 1)
}
func candidateScoreExplanation(triggers []Trigger, items map[string]*methodregistry.Method, values map[string]float64, exit ExitPlan) *ScoreExplanation {
	detail := &ScoreExplanation{AggregateCap: .9, BuyThreshold: .65, ExitComplete: exit.Complete, BuyCapPerMethod: BuyCapPerMethod, ExtraTriggerBonuses: []float64{}}
	for i, t := range triggers {
		if m := items[t.MethodID]; m != nil {
			detail.Methods = append(detail.Methods, methodScoreExplanation(m, values))
		}
		if i == 0 {
			detail.PrimaryScore = t.Score
		} else {
			detail.ExtraTriggerBonuses = append(detail.ExtraTriggerBonuses, math.Min(.03, t.Score*.04))
		}
	}
	return detail
}
func dedupeFamilies(in []Trigger) []Trigger {
	seen := map[string]bool{}
	out := []Trigger{}
	for _, t := range in {
		if seen[t.FamilyID] {
			continue
		}
		seen[t.FamilyID] = true
		out = append(out, t)
	}
	return out
}
func aggregateScore(t []Trigger) float64 {
	if len(t) == 0 {
		return 0
	}
	score := t[0].Score
	for i := 1; i < len(t); i++ {
		score += math.Min(.03, t[i].Score*.04)
	}
	return round(clamp(score, 0, .9))
}
func exitPlan(m *methods.CompiledMethod) ExitPlan {
	x := ExitPlan{MaxHoldingDays: m.Holding.MaxDays, StopLossPct: m.Holding.StopLoss, TakeProfitPct: m.Holding.TakeProfit, HasRule: m.ExitRule != nil}
	x.Complete = x.StopLossPct != nil && x.MaxHoldingDays > 0 && (x.TakeProfitPct != nil || x.HasRule)
	return x
}
func positionCap(m *methods.CompiledMethod) float64 {
	if m.Position.PctEquity != nil {
		return round(math.Min(*m.Position.PctEquity, .1))
	}
	return .05
}
func buyWindow(m *methodregistry.Method) string {
	if strings.Contains(strings.ToLower(m.TriggerFrequency), "overnight") {
		return "下一交易日开盘，若失效条件未触发"
	}
	return "下一交易日集合竞价后至开盘30分钟，禁止追涨"
}
func explain(c Candidate) string {
	return fmt.Sprintf("%s 在 %s 的冻结数据上触发 %d 个独立方法族；确定性评分 %.2f，结论为 %s。", c.Code, c.DataDate, len(c.Triggers), c.Score, c.Action)
}

// computeRunHash 用当前 EngineVersion 计算本次 run 的幂等哈希。
func computeRunHash(m *marketsnapshot.MarketSnapshot, f *marketsnapshot.FeatureSnapshot, items []*methodregistry.Method, requested []string, factorPick *factorlab.PickRun) string {
	return runHashForVersion(EngineVersion, m, f, items, requested, factorPick)
}

// runHashForVersion 把 engineVersion 作为第一个哈希输入：EngineVersion 参与
// 缓存身份，输出语义一变就 bump 版本，旧记录留在自己的 run_hash 下（可审计、
// 不被覆盖），相同输入的新一次请求算出新哈希因而必然重算。
//
// 之所以把版本放进哈希而不是「命中 run_hash 后再比对 engine_version」：run_id
// 由 run_hash 派生，仓库又是 INSERT OR IGNORE 落库，命中后才发现版本不符只能
// 重算而无法覆盖旧行——那样每次请求都会重算、且永远写不进库。
func runHashForVersion(version string, m *marketsnapshot.MarketSnapshot, f *marketsnapshot.FeatureSnapshot, items []*methodregistry.Method, requested []string, factorPick *factorlab.PickRun) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s\x00%s\x00%s\x00%s\x00%s", version, m.ID, m.ContentHash, f.ID, f.ContentHash)
	for _, id := range requested {
		fmt.Fprintf(h, "\x00requested:%s", id)
	}
	if factorPick != nil {
		fmt.Fprintf(h, "\x00factor-pick:%s:%d", factorPick.RunID, factorPick.UpdatedAt)
	}
	for _, x := range items {
		v := currentVersion(x)
		if v != nil {
			fmt.Fprintf(h, "\x00%s:%s:%s", x.ID, x.Status, v.ID)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// normalizeRequestedIDs 去空白、去重并排序用户指定的方法 ID。
func normalizeRequestedIDs(values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}
func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
func round(v float64) float64 { return math.Round(v*10000) / 10000 }
