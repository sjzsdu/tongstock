package methodseed

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/adapter/validationrepo"
	"github.com/sjzsdu/tongstock/internal/methodregistry"
	"github.com/sjzsdu/tongstock/internal/methods"
	"github.com/sjzsdu/tongstock/internal/paradigm"
	"github.com/sjzsdu/tongstock/internal/universe"
	"github.com/sjzsdu/tongstock/internal/validation"
)

// KlineTypeDaily 与 validationrepo.KlineTypeDaily 一致（通达信 A 股日线）。
const KlineTypeDaily uint8 = 9

// SnapshotStore 负责创建/读取不可变冻结快照。实现见 paradigm.DatasetSnapshotStore。
type SnapshotStore interface {
	CreateKlineSnapshot(snapshot *paradigm.DatasetSnapshot, ktype uint8) error
	GetByID(id string) (*paradigm.DatasetSnapshot, error)
	VerifyContent(snapshotID string) error
}

// EvidenceSink 持久化验证制品（可选）。缺失时只注册方法、不落证据制品。
type EvidenceSink interface {
	Save(ctx context.Context, bundle *validation.EvidenceBundle) error
}

// UniverseResolver 从冻结快照解析真实代码列表（可选）。
type UniverseResolver interface {
	ResolveUniverse(ctx context.Context, snapshotID string, minBars, maxCodes int) ([]string, int, error)
}

// PoolResolver 按股票池解析验证用的成分股（可选）。
//
// 它让「方法声明了哪个池」在验证时真的生效：方法在自己的池上回测，
// 而不是所有方法都摊在整个市场上。没有它时，服务退回默认池。
type PoolResolver interface {
	Resolve(ctx context.Context, poolID, date string, pitSafe bool) ([]string, error)
}

// Deps 是内置示例方法载入的装配依赖。
type Deps struct {
	Registry  *methodregistry.Registry
	Snapshots SnapshotStore
	Bars      validation.BarProvider
	Benchmark validation.BenchmarkProvider
	Evidence  EvidenceSink
	Universe  UniverseResolver
	// Pools 按方法声明的股票池解析成分股；没有它时所有方法都在默认池上验证。
	Pools PoolResolver
}

// Service 编排「编译 → 真实回测 → 注册」。
type Service struct {
	deps Deps
	now  func() time.Time
}

// NewService 构造内置示例方法服务。
func NewService(deps Deps) (*Service, error) {
	if deps.Registry == nil {
		return nil, fmt.Errorf("methodseed requires a method registry")
	}
	if deps.Snapshots == nil || deps.Bars == nil {
		return nil, fmt.Errorf("methodseed requires snapshot store and bar provider")
	}
	return &Service{deps: deps, now: func() time.Time { return time.Now().UTC() }}, nil
}

// Run 载入内置示例方法：逐个编译、在冻结真实数据上做全池回测、按真实结果注册到方法库。
// 任何方法是否可信完全由验证工厂决定；未过门槛的方法如实标注，绝不硬编码为 verified。
func (s *Service) Run(ctx context.Context, opts Options) (*Result, error) {
	snapshot, defaultUniverse, skippedUniverse, err := s.resolveInput(ctx, opts)
	if err != nil {
		return nil, err
	}

	seeds := filterSeeds(opts.Keys)
	if opts.OnlyCandidates {
		// 只重验指定候选：内置种子一个都不跑。
		seeds = nil
	}
	// 自定义候选与内置种子同管线验证；family 用名称 slug 保证重复运行去重。
	for _, c := range opts.Candidates {
		if c == nil {
			continue
		}
		seeds = append(seeds, methods.SeedCandidate{
			Key:       "custom-" + slugify(c.Name),
			Rationale: "自定义候选方法验证",
			Candidate: c,
		})
	}
	for _, rv := range opts.Revalidations {
		if rv.Candidate == nil {
			continue
		}
		seeds = append(seeds, methods.SeedCandidate{
			Key:       "custom-" + slugify(rv.Candidate.Name),
			Rationale: "重跑验证：用当前真实数据重新验证这个方法",
			Candidate: rv.Candidate,
			Family:    rv.FamilyID,
		})
	}
	res := &Result{
		SnapshotID:   snapshot.ID,
		UniverseSize: len(defaultUniverse) + skippedUniverse,
		DateStart:    snapshot.DateRange.Start,
		DateEnd:      snapshot.DateRange.End,
		Outcomes:     make([]Outcome, 0, len(seeds)),
		FinishedAt:   s.now(),
	}
	if len(seeds) == 0 {
		return res, fmt.Errorf("no seed method matched keys %v", opts.Keys)
	}

	for _, seed := range seeds {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		outcome := s.loadOne(ctx, seed, snapshot, defaultUniverse, opts)
		res.Outcomes = append(res.Outcomes, outcome)
		if outcome.MethodID != "" {
			res.Registered++
		}
		if outcome.Status == string(methodregistry.StatusVerified) {
			res.Verified++
		}
	}
	res.FinishedAt = s.now()
	return res, nil
}

// resolveInput 确定数据源与验证股票池。
// 项目红线：数据永远读活表真实全量，不冻结/不使用快照。SnapshotID 参数仅作
// 兼容保留并被忽略；数据源身份固定为 validationrepo.LiveSnapshotID。
func (s *Service) resolveInput(ctx context.Context, opts Options) (*paradigm.DatasetSnapshot, []string, int, error) {
	snapshot, err := s.deps.Snapshots.GetByID(validationrepo.LiveSnapshotID)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("resolve live data source: %w", err)
	}
	defaultUniverse, skipped, err := s.resolveUniverse(ctx, "", opts)
	if err != nil {
		return nil, nil, 0, err
	}
	return snapshot, defaultUniverse, skipped, nil
}

func (s *Service) resolveUniverse(ctx context.Context, snapshotID string, opts Options) ([]string, int, error) {
	if len(opts.Universe) > 0 {
		return dedupeCodes(opts.Universe), 0, nil
	}
	if s.deps.Universe == nil {
		return nil, 0, fmt.Errorf("no explicit universe and no universe resolver configured")
	}
	// MaxCodes<=0 表示不设上限：使用快照内全部合格股票。
	codes, skipped, err := s.deps.Universe.ResolveUniverse(ctx, snapshotID, minValidationBars, opts.MaxCodes)
	if err != nil {
		return nil, 0, fmt.Errorf("resolve snapshot universe: %w", err)
	}
	if len(codes) == 0 {
		return nil, 0, fmt.Errorf("snapshot %s has no code with enough real bars", snapshotID)
	}
	return codes, skipped, nil
}

// minValidationBars 是验证要求的最少日线根数：不足这个根数的股票没有
// 足够的可交易历史，不进任何方法的验证池。
const minValidationBars = 30

// loadOne 编译、验证并注册单个种子方法。
//
// defaultUniverse 是默认池（活表里所有日线够长的股票）；方法自己声明了
// 股票池时，回测改在它自己的池上跑。
func (s *Service) loadOne(ctx context.Context, seed methods.SeedCandidate, snapshot *paradigm.DatasetSnapshot, defaultUniverse []string, opts Options) Outcome {
	out := Outcome{Key: seed.Key}
	if seed.Candidate == nil {
		out.Status = "invalid"
		out.Error = "seed candidate is nil"
		return out
	}
	out.Name = seed.Candidate.Name

	compiled, diags, err := methods.Compile(seed.Candidate)
	if err != nil {
		out.Status = "invalid"
		out.Error = fmt.Sprintf("compile: %v", err)
		return out
	}
	if compiled == nil || !compiled.IsExecutable() {
		out.Status = "invalid"
		out.Error = "compiled method is not executable: " + diagnosticsSummary(diags)
		return out
	}
	out.MethodHash = compiled.ContentHash

	// 同 family + methodHash 已登记过、且那次登记的证据仍然可用时才跳过：
	// 种子方法内容是确定性的，重复载入只会原样重跑回测并再写一条 register
	// 审计事件，污染证据链。
	//
	// 但被拒绝、证据不足或压根没有证据的方法必须还能用新数据重验：一旦跳过，
	// 它就永远停在 rejected，再没有机会翻案。放行后 Register 会追加新版本，
	// 由 policy.Initial 按当前标准重算状态。
	familyID := familyIDOf(seed, opts)
	if existing, err := s.deps.Registry.Cards(ctx, methodregistry.Query{FamilyID: familyID, Limit: 50}); err == nil && !opts.ForceRevalidate {
		for _, card := range existing {
			if card.VariantID == compiled.ContentHash && registeredWithUsableEvidence(card) {
				out.Status = "skipped_registered"
				out.MethodID = card.ID
				out.Error = "同内容方法已登记过（family+hash 相同且证据仍可用），跳过重复载入"
				return out
			}
		}
	}

	// 股票池：这个方法在哪些股票上被验证。方法声明了哪个池，就用哪个池；
	// 没声明（或池不在目录里）用默认池。调用方显式给了代码列表时以它为准。
	codes, skipped, poolNote, err := s.resolveSeedUniverse(ctx, compiled, snapshot, defaultUniverse, opts)
	if err != nil {
		out.Status = "failed"
		out.Error = err.Error()
		return out
	}
	out.Universe = poolIDOf(compiled)
	out.UniverseSize = len(codes)
	switch {
	case poolNote != "":
		out.Note = poolNote
	case skipped > 0:
		out.Note = fmt.Sprintf("股票池 %s 里有 %d 只股票日线不足 %d 根，没有参与验证", out.Universe, skipped, minValidationBars)
	}

	job := validation.ValidationJob{
		MethodHash:      compiled.ContentHash,
		MethodName:      compiled.Name,
		SnapshotID:      snapshot.ID,
		Universe:        codes,
		DateStart:       snapshot.DateRange.Start,
		DateEnd:         snapshot.DateRange.End,
		SplitType:       opts.SplitType,
		DiscoveryTrials: opts.DiscoveryTrials,
	}
	// LiveSource 同时实现 StockFactsProvider；冻结快照源没有股票级事实，
	// 方法 scope 要求市值/户均时验证会 fail closed（诚实拒绝，不静默放行）。
	var facts validation.StockFactsProvider
	if fp, ok := s.deps.Bars.(validation.StockFactsProvider); ok {
		facts = fp
	}
	factory, err := validation.NewFactory(validation.FactoryDeps{
		Method: compiled, Bars: s.deps.Bars, Benchmark: s.deps.Benchmark, Facts: facts,
	})
	if err != nil {
		out.Status = "failed"
		out.Error = err.Error()
		return out
	}
	bundle, err := factory.Run(ctx, job)
	if err != nil {
		out.Status = "failed"
		out.Error = fmt.Sprintf("validation: %v", err)
		return out
	}
	if s.deps.Evidence != nil {
		if saveErr := s.deps.Evidence.Save(ctx, bundle); saveErr != nil {
			out.Status = "failed"
			out.Error = fmt.Sprintf("persist evidence: %v", saveErr)
			return out
		}
	}
	out.Confidence = string(bundle.Confidence)
	out.Passable = bundle.Passable
	out.OOSTrades = bundle.OosStats.TotalTrades
	out.OOSReturn = bundle.OosStats.TotalReturn
	out.OOSMaxDrawdown = bundle.OosStats.MaxDrawdown
	out.ResultHash = bundle.ResultHash
	for _, b := range bundle.Blockers {
		out.Blockers = append(out.Blockers, b.Code)
	}

	m, err := s.deps.Registry.Register(ctx, methodregistry.Registration{
		FamilyID:         familyID,
		VariantID:        compiled.ContentHash,
		Name:             "[内置] " + compiled.Name,
		ValidationJobID:  bundle.JobHash,
		Market:           "A",
		TriggerFrequency: "daily",
		EntrySummary:     seed.Rationale,
		ExitSummary:      exitSummary(compiled),
		Method:           compiled,
		Evidence:         methodregistry.ValidationEvidence{Bundle: bundle},
	})
	if err != nil {
		out.Status = "failed"
		out.Error = fmt.Sprintf("register: %v", err)
		return out
	}
	out.MethodID = m.ID
	out.Status = string(m.Status)
	return out
}

// registeredWithUsableEvidence 判断一次登记的证据是否还能直接复用。
//
// 语义与 methodautomation.Orchestrator.registeredWithUsableEvidence 一致：
// 只有证据存在且 passable 才算可用；证据缺失、rejected、insufficient 都必须
// 重新验证，否则被拒的方法永远没有翻案机会。这里不 import 那个包（避免
// methodautomation ↔ methodseed ↔ methodregistry 的循环依赖），差别是本函数
// 只看单张卡片，由调用方在同 family 内按 variantID 比对。
func registeredWithUsableEvidence(card methodregistry.Card) bool {
	return card.Evidence != nil && card.Evidence.Passable
}

// familyIDOf 是这个种子注册时使用的 family：内置种子是 "seed-"+key，
// 自定义候选的 key 是 "custom-"+名称 slug，所以它的 family 是
// "seed-custom-"+名称 slug。调用方给了 family 时用它自己的（重跑一个已
// 存在的方法就传它原来的 family），这样重验会落在同一个方法上追加版本，
// 而不是新建一个方法。
func familyIDOf(seed methods.SeedCandidate, opts Options) string {
	if family := strings.TrimSpace(seed.Family); family != "" {
		return family
	}
	if strings.HasPrefix(seed.Key, "custom-") {
		if family := strings.TrimSpace(opts.CandidateFamily); family != "" {
			return family
		}
	}
	return "seed-" + seed.Key
}

func filterSeeds(keys []string) []methods.SeedCandidate {
	all := methods.SeedCandidates()
	if len(keys) == 0 {
		return all
	}
	want := map[string]bool{}
	for _, k := range keys {
		want[strings.TrimSpace(k)] = true
	}
	out := make([]methods.SeedCandidate, 0, len(all))
	for _, s := range all {
		if want[s.Key] {
			out = append(out, s)
		}
	}
	return out
}

// slugify 把方法名转成稳定 key：保留字母数字与中文，其余折叠为 '-'。
func slugify(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r > 127:
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

func dedupeCodes(codes []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(codes))
	for _, c := range codes {
		c = strings.TrimSpace(c)
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

func diagnosticsSummary(diags []methods.Diagnostic) string {
	parts := make([]string, 0, len(diags))
	for _, d := range diags {
		if d.Level == "error" || d.Level == "ambiguous" {
			parts = append(parts, d.Code)
		}
	}
	if len(parts) == 0 {
		return "no diagnostics"
	}
	return strings.Join(parts, ",")
}

func exitSummary(m *methods.CompiledMethod) string {
	return methods.ExitSummary(m)
}

// poolIDOf 是这个方法声明的股票池；没声明就是默认池。
func poolIDOf(compiled *methods.CompiledMethod) string {
	if compiled == nil {
		return universe.DefaultPoolID
	}
	if id := strings.TrimSpace(compiled.Scope.Universe); id != "" {
		return id
	}
	return universe.DefaultPoolID
}

// resolveSeedUniverse 决定这个方法在哪些股票上被验证。
//
// 口径（按优先级）：
//  1. 调用方显式给了代码列表（CLI 的 --universe）→ 用它，它压过一切；
//  2. 方法声明了目录里有的池 → 解析那个池的成分股。历史回测只用时点安全的
//     条件（板块/交易所/ST/可交易性），市值、价格这类当天的值不进回测；
//  3. 方法没声明池，或声明的池不在目录里 → 用默认池，并把这个事实写进
//     Outcome.Note，页面上如实显示。
//
// 池里的股票还要有足够的日线：默认池那份列表已经按最少根数过滤过，取交集
// 就是「在这个池里、且历史够长」的股票。
func (s *Service) resolveSeedUniverse(ctx context.Context, compiled *methods.CompiledMethod,
	snapshot *paradigm.DatasetSnapshot, defaultUniverse []string, opts Options) ([]string, int, string, error) {
	if len(opts.Universe) > 0 {
		return dedupeCodes(opts.Universe), 0, "调用方指定了股票池", nil
	}
	poolID := poolIDOf(compiled)
	if poolID == universe.DefaultPoolID || s.deps.Pools == nil {
		note := ""
		if s.deps.Pools == nil {
			note = "当前内核不解析股票池，验证在默认池（全市场可交易）上跑"
		}
		return defaultUniverse, 0, note, nil
	}
	if !universe.IsKnown(poolID) {
		return defaultUniverse, 0, "股票池 " + poolID + " 不在目录里，验证在默认池（全市场可交易）上跑", nil
	}
	date := snapshot.DateRange.End
	codes, err := s.deps.Pools.Resolve(ctx, poolID, date, true)
	if err != nil {
		return nil, 0, "", fmt.Errorf("解析股票池 %s 失败: %w", poolID, err)
	}
	enough := make(map[string]bool, len(defaultUniverse))
	for _, code := range defaultUniverse {
		enough[code] = true
	}
	out := make([]string, 0, len(codes))
	skipped := 0
	for _, code := range codes {
		if enough[code] {
			out = append(out, code)
			continue
		}
		skipped++
	}
	if len(out) == 0 {
		return nil, 0, "", fmt.Errorf("股票池 %s 在验证窗口里没有足够日线（至少 %d 根）的股票", poolID, minValidationBars)
	}
	return out, skipped, "", nil
}
