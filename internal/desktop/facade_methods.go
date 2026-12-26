package desktop

// The service layer of 我的选股方法: the read models the page shows and the
// write paths behind 新增方法 / 重跑验证 / 删除.
//
// The page reads methodregistry.Card, the same card the CLI and the API
// read, so the view never assembles a fact of its own. The write paths go
// through the same compile → backtest → register pipeline the built-in
// methods use, so a method the user writes is validated exactly like one
// the system seeds.

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/sjzsdu/tongstock/internal/methodregistry"
	"github.com/sjzsdu/tongstock/internal/methods"
	"github.com/sjzsdu/tongstock/internal/methodseed"
	"github.com/sjzsdu/tongstock/internal/universe"
)

// MethodLibraryService 是方法库页面与详情页读的数据。
type MethodLibraryService interface {
	MethodLibrary(ctx context.Context) (MethodLibraryView, error)
	MethodDetail(ctx context.Context, id string) (*MethodDetailView, error)
}

// MethodActivator 是方法库的停用/启用。
//
// 停用把方法移出「参与今日选股」的那一组；启用把它放回候选池，放回之后
// 是什么状态由方法库按它当前保存的证据决定。
type MethodActivator interface {
	SetMethodActive(ctx context.Context, id string, active bool) error
}

// MethodPoolService 是方法页读股票池目录的能力：内置池 + 用户自建池，
// 以及默认池（设置页可改）。
type MethodPoolService interface {
	MethodPools(ctx context.Context) ([]MethodPoolOption, error)
	DefaultMethodPool() string
}

// MethodPools 读出方法能选的股票池：内置池 + 用户自建池，每个池带上它
// 当前有多少只成分股（读不到就写「规模未知」，不写 0），以及当前名单的
// 前几只，让用户在向导里就能确认池里装的是什么。
//
// 自建池还要单独报一个「回测规模」：市值、价格、换手率这些条件只有当天
// 的值，拿它们筛历史日期等于未来函数，所以历史回测只保留交易所、板块、
// ST 这类时点安全条件。两个数字不同时，页面必须同时写出来。
func (f *Facade) MethodPools(ctx context.Context) ([]MethodPoolOption, error) {
	out := []MethodPoolOption{}
	defaultID := f.DefaultMethodPool()
	date := f.latestTradeDate(ctx)
	names := f.stockNames()
	for _, p := range universe.Catalog() {
		opt := MethodPoolOption{ID: p.ID, Name: p.Name, Description: p.Description, Default: p.ID == defaultID}
		f.fillPoolOption(ctx, &opt, date, names, false)
		out = append(out, opt)
	}
	if f.pools != nil {
		userPools, err := f.pools.GetAll()
		if err != nil {
			return nil, fmt.Errorf("读取股票池失败: %w", err)
		}
		for _, p := range userPools {
			opt := MethodPoolOption{ID: universe.CustomPrefix + p.ID, Name: p.Name, Description: p.Description, Custom: true}
			f.fillPoolOption(ctx, &opt, date, names, true)
			out = append(out, opt)
		}
	}
	return out, nil
}

// fillPoolOption 给一个池填上规模、名单预览和回测规模。读不出来的字段
// 保持未知，页面写「规模未知」，不写 0。
func (f *Facade) fillPoolOption(ctx context.Context, opt *MethodPoolOption, date string, names map[string]string, custom bool) {
	codes, ok := f.poolCodes(ctx, opt.ID, date, false)
	if ok {
		opt.Size, opt.SizeKnown = len(codes), true
		opt.Preview = poolPreview(codes, names, 8)
	}
	if !custom {
		return
	}
	if backtest, ok := f.poolCodes(ctx, opt.ID, date, true); ok {
		opt.BacktestSize, opt.BacktestSizeKnown = len(backtest), true
	}
}

// poolPreview 是池名单的前几只，写成「代码 名称」，让用户不用离开向导
// 就能看见池里装的是什么股票。
func poolPreview(codes []string, names map[string]string, limit int) []string {
	if limit <= 0 {
		return nil
	}
	out := make([]string, 0, limit)
	for _, code := range codes {
		if len(out) >= limit {
			break
		}
		if name := names[code]; name != "" {
			out = append(out, code+" "+name)
			continue
		}
		out = append(out, code)
	}
	return out
}

// stockNames 是代码到股票名称的映射；读不到就返回空表，页面只写代码。
func (f *Facade) stockNames() map[string]string {
	names := map[string]string{}
	if f.stockinfo == nil {
		return names
	}
	infos, err := f.stockinfo.GetAll()
	if err != nil {
		return names
	}
	for _, info := range infos {
		names[info.Code] = info.Name
	}
	return names
}

// ScreenPoolCodes 把一个股票池解析成最新交易日的成分股代码，供「按代码
// 筛选」按池筛选。当天筛选用完整条件（非历史回测口径）。
func (f *Facade) ScreenPoolCodes(ctx context.Context, poolID string) ([]string, error) {
	poolID = strings.TrimSpace(poolID)
	if poolID == "" {
		return nil, fmt.Errorf("请选择股票池")
	}
	if f.universes == nil {
		return nil, fmt.Errorf("股票池服务不可用")
	}
	date := f.latestTradeDate(ctx)
	if date == "" {
		return nil, fmt.Errorf("还没有本地日线数据，请先同步行情")
	}
	codes, err := f.universes.Resolve(ctx, poolID, date, false)
	if err != nil {
		return nil, err
	}
	return codes, nil
}

// DefaultMethodPool 是不指定股票池时使用的池。设置页可改；没有配置时用
// 内置的默认池（全市场可交易）。
func (f *Facade) DefaultMethodPool() string {
	if cfg := f.editableConfig(); cfg != nil {
		if id := strings.TrimSpace(cfg.Universe.DefaultPool); id != "" && universe.IsKnown(id) {
			return id
		}
	}
	return universe.DefaultPoolID
}

// poolCodes 解析池的成分股；读不出来时第二个返回值是 false，页面上写
// 「规模未知」而不是 0。pitSafe 为 true 时只保留时点安全的条件，那是
// 历史回测真正能用的池。
func (f *Facade) poolCodes(ctx context.Context, poolID, date string, pitSafe bool) ([]string, bool) {
	if f.universes == nil || date == "" {
		return nil, false
	}
	codes, err := f.universes.Resolve(ctx, poolID, date, pitSafe)
	if err != nil {
		return nil, false
	}
	return codes, true
}

// latestTradeDate 是本地最新的交易日：股票池的成分按这一天的状态重建。
func (f *Facade) latestTradeDate(ctx context.Context) string {
	if f.today != nil {
		if t, err := f.today.Today(ctx); err == nil && t != nil {
			return t.Data.LatestKlineDate
		}
	}
	return ""
}

// MethodWriter 是方法库的写入能力：新增、改规则重验、重跑验证和删除。
type MethodWriter interface {
	CreateMethod(ctx context.Context, draft methods.Draft) (<-chan SyncProgress, error)
	UpdateMethodRules(ctx context.Context, id string, draft methods.Draft) (<-chan SyncProgress, error)
	RevalidateMethod(ctx context.Context, id string) (<-chan SyncProgress, error)
	DeleteMethod(ctx context.Context, id string) error
}

// MethodLibrary 读出方法库的两个分区：参与今日选股的，和没通过验证的。
func (f *Facade) MethodLibrary(ctx context.Context) (MethodLibraryView, error) {
	registry, err := methodregistry.New(f.methodRepo)
	if err != nil {
		return MethodLibraryView{}, err
	}
	cards, err := registry.Cards(ctx, methodregistry.Query{Limit: 500})
	if err != nil {
		return MethodLibraryView{}, fmt.Errorf("读取方法库失败: %w", err)
	}
	hits, hitCodes, runDate := f.methodHitsToday(ctx)
	view := MethodLibraryView{Note: methodLibraryNote, DataDate: runDate}
	for _, card := range cards {
		summary := methodSummaryFromCard(card)
		summary.HitsToday = hits[card.ID]
		switch methodregistry.Status(summary.Status) {
		case methodregistry.StatusVerified, methodregistry.StatusObserving, methodregistry.StatusDegraded:
			view.Active = append(view.Active, summary)
		default:
			view.Experiments = append(view.Experiments, summary)
		}
		view.Counts.Total++
		switch methodregistry.Status(summary.Status) {
		case methodregistry.StatusVerified:
			view.Counts.InUse++
		case methodregistry.StatusObserving:
			view.Counts.Observing++
		case methodregistry.StatusDegraded:
			view.Counts.Degraded++
		case methodregistry.StatusRejected:
			view.Counts.Failed++
		case methodregistry.StatusDraft:
			view.Counts.Draft++
		case methodregistry.StatusRetired:
			view.Counts.Retired++
		}
		if view.DataDate == "" && summary.Evidence.WindowEnd != "" {
			view.DataDate = summary.Evidence.WindowEnd
		}
	}
	sortMethodSummaries(view.Active)
	sortMethodSummaries(view.Experiments)
	switch {
	case len(cards) == 0:
		view.EmptyReason = "还没有你的选股方法。写清楚规则，系统会在真实全市场日线上验证它能不能用。"
	case len(view.Active) == 0:
		view.EmptyReason = fmt.Sprintf("%d 个实验都登记在库里，但没有一个通过机器验证门槛 —— 所以今天选不出票。", len(view.Experiments))
	}
	_ = hitCodes
	return view, nil
}

// MethodDetail 读出一个方法的全部事实：规则、证据、版本、审计和今日命中。
func (f *Facade) MethodDetail(ctx context.Context, id string) (*MethodDetailView, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, fmt.Errorf("缺少方法 ID")
	}
	registry, err := methodregistry.New(f.methodRepo)
	if err != nil {
		return nil, err
	}
	m, err := registry.Get(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("读取方法失败: %w", err)
	}
	card, err := registry.Card(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("读取方法卡失败: %w", err)
	}
	audit, err := registry.Audit(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("读取审计失败: %w", err)
	}
	hits, hitCodes, dataDate := f.methodHitsToday(ctx)
	detail := &MethodDetailView{
		MethodSummary: methodSummaryFromCard(card),
		Rules:         card.Rules,
		Invalidations: card.Invalidations,
		Audit:         audit,
		TodayHits:     hitCodes[id],
		DataDate:      dataDate,
	}
	detail.HitsToday = hits[id]
	for _, v := range m.Versions {
		detail.Versions = append(detail.Versions, MethodVersionView{
			Version:   v.Version,
			CreatedAt: pageDate(v.CreatedAt),
			Verdict:   methodVersionVerdict(v.Evidence),
			Reason:    methodVersionReason(v.Evidence),
		})
	}
	return detail, nil
}

// CreateMethod 校验并验证一个用户写的方法，通过验证门槛就进方法库。
func (f *Facade) CreateMethod(ctx context.Context, draft methods.Draft) (<-chan SyncProgress, error) {
	candidate, err := draft.ToCandidate()
	if err != nil {
		return nil, err
	}
	if errs := draft.Validate(); methodDraftHasError(errs) {
		return nil, fmt.Errorf("方法还有 %d 处没填好，请按提示改完再验证", methodDraftErrorCount(errs))
	}
	compiled, diags, err := methods.Compile(candidate)
	if err != nil {
		return nil, fmt.Errorf("编译方法失败: %w", err)
	}
	if compiled == nil || !compiled.IsExecutable() {
		return nil, fmt.Errorf("规则还不可执行：%s", methodDiagSummary(diags))
	}
	// OnlyCandidates：新增一个方法只验这一个方法，不顺手把 15 个内置
	// 种子再跑一遍。
	return f.seedMethodsTask("desktop-create-method", methodseed.Options{
		Candidates:     []*methods.Candidate{candidate},
		OnlyCandidates: true,
	})
}

// UpdateMethodRules 用新规则改一个方法：存为新版本并重新验证。
func (f *Facade) UpdateMethodRules(ctx context.Context, id string, draft methods.Draft) (<-chan SyncProgress, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, fmt.Errorf("缺少方法 ID")
	}
	registry, err := methodregistry.New(f.methodRepo)
	if err != nil {
		return nil, err
	}
	m, err := registry.Get(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("读取方法失败: %w", err)
	}
	candidate, err := draft.ToCandidate()
	if err != nil {
		return nil, err
	}
	if errs := draft.Validate(); methodDraftHasError(errs) {
		return nil, fmt.Errorf("方法还有 %d 处没填好，请按提示改完再验证", methodDraftErrorCount(errs))
	}
	// ForceRevalidate：改规则就是重验，必须真的重跑，不能被幂等闸门
	// 当成「同内容已登记」跳过。
	return f.seedMethodsTask("desktop-update-method", methodseed.Options{
		Revalidations:   []methodseed.Revalidation{{FamilyID: m.FamilyID, Candidate: candidate}},
		OnlyCandidates:  true,
		ForceRevalidate: true,
	})
}

// RevalidateMethod 用当前真实数据重跑一个方法的验证，产出新版本证据。
func (f *Facade) RevalidateMethod(ctx context.Context, id string) (<-chan SyncProgress, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, fmt.Errorf("缺少方法 ID")
	}
	registry, err := methodregistry.New(f.methodRepo)
	if err != nil {
		return nil, err
	}
	m, err := registry.Get(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("读取方法失败: %w", err)
	}
	compiled := methodLatestCompiled(m)
	if compiled == nil {
		return nil, fmt.Errorf("这个方法没有可执行的规则，无法重验")
	}
	candidate, err := methods.CandidateFromCompiled(compiled)
	if err != nil {
		return nil, fmt.Errorf("还原方法规则失败: %w", err)
	}
	// ForceRevalidate：重跑验证必须真的重跑 —— 证据要按当前数据重算，
	// 方法要在原方法上追加一个版本。幂等闸门在这里必须让路。
	return f.seedMethodsTask("desktop-revalidate-method", methodseed.Options{
		Revalidations:   []methodseed.Revalidation{{FamilyID: m.FamilyID, Candidate: candidate}},
		OnlyCandidates:  true,
		ForceRevalidate: true,
	})
}

// SetMethodActive 停用或重新启用一个方法。
//
// 停用：方法离开「参与今日选股」的那一组。启用：它回到候选池，状态由
// 方法库按它当前保存的证据决定 —— 没过门槛的方法启用之后仍然没过门槛，
// 人不能绕过验证把它写成「在用」。
func (f *Facade) SetMethodActive(ctx context.Context, id string, active bool) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("缺少方法 ID")
	}
	registry, err := methodregistry.New(f.methodRepo)
	if err != nil {
		return err
	}
	reason := "用户在桌面端停用方法"
	if active {
		reason = "用户在桌面端重新启用方法"
	}
	return f.withWriteLock(ctx, func() error {
		_, err := registry.SetMethodActive(ctx, id, active, reason, "desktop")
		return err
	})
}

// RevalidateAllMethods 用当前真实数据重跑方法库里每个方法的验证。
//
// 它是「数据更新后自动重验」开关背后真正做的事。每个方法带着自己的
// family 重验：重验落在同一个方法上追加一个版本，不会新建方法。
func (f *Facade) RevalidateAllMethods(ctx context.Context) (<-chan SyncProgress, error) {
	if f.engine.Tasks == nil {
		return nil, fmt.Errorf("任务调度不可用")
	}
	registry, err := methodregistry.New(f.methodRepo)
	if err != nil {
		return nil, err
	}
	cards, err := registry.Cards(ctx, methodregistry.Query{Limit: 500})
	if err != nil {
		return nil, fmt.Errorf("读取方法库失败: %w", err)
	}
	revalidations := make([]methodseed.Revalidation, 0, len(cards))
	for _, card := range cards {
		m, err := registry.Get(ctx, card.ID)
		if err != nil {
			continue
		}
		compiled := methodLatestCompiled(m)
		if compiled == nil {
			continue
		}
		candidate, err := methods.CandidateFromCompiled(compiled)
		if err != nil {
			continue
		}
		revalidations = append(revalidations, methodseed.Revalidation{FamilyID: m.FamilyID, Candidate: candidate})
	}
	if len(revalidations) == 0 {
		return nil, fmt.Errorf("方法库里没有可以重验的方法")
	}
	return f.seedMethodsTask("desktop-revalidate-all", methodseed.Options{
		Revalidations:   revalidations,
		OnlyCandidates:  true,
		ForceRevalidate: true,
	})
}

// AutoRevalidateMethodsEnabled 是「数据更新后自动重验」这个开关现在的
// 样子。它读配置文件：在设置页改了不用重启桌面端。
func (f *Facade) AutoRevalidateMethodsEnabled() bool {
	if cfg := f.editableConfig(); cfg != nil {
		return cfg.Sync.AutoRevalidateMethods
	}
	return false
}

// AutoRevalidateMethodsIfEnabled 在开关打开时重跑所有方法的验证：数据换了，
// 方法的证据也该按新数据重算。开关关着时它什么都不做。
func (f *Facade) AutoRevalidateMethodsIfEnabled() error {
	if !f.AutoRevalidateMethodsEnabled() {
		return nil
	}
	progress, err := f.RevalidateAllMethods(context.Background())
	if err != nil {
		return err
	}
	// 进度没人看，但通道必须被排空，否则任务会卡在发送进度上。
	go func() {
		for range progress {
		}
	}()
	return nil
}

// methodLatestCompiled 是方法最新的编译产物，没有就返回 nil。
func methodLatestCompiled(m *methodregistry.Method) *methods.CompiledMethod {
	if m == nil {
		return nil
	}
	for i := len(m.Versions) - 1; i >= 0; i-- {
		if m.Versions[i].Method != nil {
			return m.Versions[i].Method
		}
	}
	return nil
}

// methodHitsToday 是今天每个方法选出了多少只股票，以及最后一次选股的数据日期。
func (f *Facade) methodHitsToday(ctx context.Context) (map[string]int, map[string][]MethodHit, string) {
	hits := map[string]int{}
	byMethod := map[string][]MethodHit{}
	if f.selectionRepo == nil {
		return hits, byMethod, ""
	}
	runs, err := f.selectionRepo.List(ctx, "", "", 1)
	if err != nil || len(runs) == 0 || runs[0] == nil {
		return hits, byMethod, ""
	}
	run := runs[0]
	for _, c := range run.Candidates {
		for _, t := range c.Triggers {
			hits[t.MethodID]++
			byMethod[t.MethodID] = append(byMethod[t.MethodID], MethodHit{Code: c.Code, Action: c.Action, Rank: c.Rank})
		}
	}
	return hits, byMethod, run.SnapshotDate
}

// sortMethodSummaries 排一个分区：在用的状态在前，同状态按更新时间倒序。
func sortMethodSummaries(items []MethodSummary) {
	order := map[string]int{
		string(methodregistry.StatusVerified):  0,
		string(methodregistry.StatusObserving): 1,
		string(methodregistry.StatusDegraded):  2,
		string(methodregistry.StatusCandidate): 3,
		string(methodregistry.StatusDraft):     4,
		string(methodregistry.StatusRejected):  5,
		string(methodregistry.StatusRetired):   6,
	}
	sort.SliceStable(items, func(i, j int) bool {
		oi, oj := order[items[i].Status], order[items[j].Status]
		if oi != oj {
			return oi < oj
		}
		return items[i].UpdatedAt > items[j].UpdatedAt
	})
}

// methodVersionVerdict 是某个版本当时的验证结论。
func methodVersionVerdict(ev *methodregistry.EvidenceSummary) string {
	if ev == nil {
		return "未验证"
	}
	switch ev.Confidence {
	case "strong":
		return "证据充分"
	case "moderate":
		return "证据中等"
	case "weak":
		return "证据偏弱"
	case "insufficient":
		return "数据不足"
	case "rejected":
		return "验证未通过"
	}
	if ev.Passable {
		return "通过门槛"
	}
	return "未通过验证"
}

// methodVersionReason 是某个版本未通过时的那句原因。
func methodVersionReason(ev *methodregistry.EvidenceSummary) string {
	if ev == nil || strings.TrimSpace(ev.ConfidenceReason) == "" {
		return ""
	}
	return deskMethodConfidenceReason(ev.ConfidenceReason)
}

// methodDraftHasError 判断草稿里有没有挡住验证的错误。
func methodDraftHasError(diags []methods.Diagnostic) bool {
	for _, d := range diags {
		if d.Level == "error" {
			return true
		}
	}
	return false
}

// methodDraftErrorCount 是草稿里错误的条数。
func methodDraftErrorCount(diags []methods.Diagnostic) int {
	count := 0
	for _, d := range diags {
		if d.Level == "error" {
			count++
		}
	}
	return count
}
