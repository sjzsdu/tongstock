package desktop

// The AI research workbench's façade: the same agent service and
// methodresearch pipeline the CLI's `tongstock method research` runs, moved
// behind one cancellable background task. It carries no business logic of its
// own: evidence verification, conflict detection and rule compilation all stay
// in internal/methodresearch, and this file only assembles them, reports the
// stages it observed and hands the verified result to the view.

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/sjzsdu/tongstock/internal/adapter/methodresearchai"
	"github.com/sjzsdu/tongstock/internal/adapter/methodresearchrepo"
	"github.com/sjzsdu/tongstock/internal/agentservice"
	"github.com/sjzsdu/tongstock/internal/methodresearch"
)

// lockedResearchRepo saves the research result under the same exclusive
// lock as the CLI writers, so that a research run never collides with a
// write of the CLI.
type lockedResearchRepo struct {
	inner  methodresearch.Repository
	facade *Facade
}

// Save writes the result under the write lock.
func (r lockedResearchRepo) Save(ctx context.Context, result *methodresearch.ResearchResult) error {
	return r.facade.withWriteLock(ctx, func() error {
		return r.inner.Save(ctx, result)
	})
}

const (
	// researchTaskName is the TaskRunner key of the one research run, so
	// that a cancel can reach it.
	researchTaskName = "desktop-research"
	// researchAgentID is the embedded agent definition the CLI's
	// `method research` uses; the same one serves the desktop.
	researchAgentID = "method-source-researcher"
	// researchDefaultSession keeps desktop runs on their own session,
	// apart from the chat transcript.
	researchDefaultSession = "method-source-research"
	// defaultResearchTimeout bounds a run whose agent.timeout is unset.
	// The per-request provider timeout still applies on top of it.
	defaultResearchTimeout = 12 * time.Minute
	// researchModelTimeout is the time one model call of a run may take.
	// A run asks the model for a whole draft, which takes longer than a
	// chat answer gets.
	researchModelTimeout = 150 * time.Second
	// researchHistoryLimit is how many history rows the workbench lists.
	researchHistoryLimit = 200
)

// The stages a run reports. They are the steps the workbench shows while it
// waits, and each line it reports after the run names the counts it actually
// observed, never an estimate.
const (
	ResearchStagePrepare   = "准备"
	ResearchStageRetrieve  = "检索来源"
	ResearchStageFetch     = "抓取正文"
	ResearchStageCompose   = "编写声明"
	ResearchStageVerify    = "核验引用"
	ResearchStageConflicts = "拆分冲突"
	ResearchStageCompile   = "编译变体"
	ResearchStageEnqueue   = "入队验证"
	ResearchStageDone      = "完成"
	ResearchStageCanceled  = "已取消"
	ResearchStageFailed    = "失败"
)

// The status labels the workbench's badge shows. They are the four states the
// page renders, in the words of the user; source_complete and friends stay
// the domain's own words.
const (
	ResearchStatusComplete     = "已完成"
	ResearchStatusConflict     = "有冲突"
	ResearchStatusInsufficient = "证据不足"
	ResearchStatusFailed       = "失败"
)

// ResearchConfig is what the page reads to decide whether a run may start. It
// carries the environment variable's name and whether it is set, never its
// value.
type ResearchConfig struct {
	// Available says whether a run may start: the capability is enabled and
	// the API key the config names is set.
	Available bool
	// Reason is why a run may not start, "" when it may.
	Reason string
	// Provider, Model and Timeout are the resolved configuration a run uses.
	Provider string
	Model    string
	Timeout  string
	// APIKeyEnv is the name of the variable holding the key, and KeyPresent
	// whether it holds a value.
	APIKeyEnv  string
	KeyPresent bool
	// Offline reports the kernel's cache-only fallback: research needs the
	// network even when the cache has quotes.
	Offline bool
}

// ResearchInput is one research request as the form submits it. Model
// overrides the configured model for this run only.
type ResearchInput struct {
	Kind      methodresearch.InputKind
	Value     string
	StockCode string
	Model     string
}

// ResearchProgress is one update of a running research task. The last update
// of a run has Done set; a successful one carries the verified Result.
type ResearchProgress struct {
	Stage   string
	Message string
	Elapsed time.Duration
	Done    bool
	// Canceled marks a run the user (or the app) stopped.
	Canceled bool
	// Err is the failure text of a failed run, "" otherwise.
	Err    string
	Result *methodresearch.ResearchResult
}

// ResearchSummary is one row of the history list, without the full result.
type ResearchSummary struct {
	ID         string
	Status     string
	MethodName string
	FamilyID   string
	CreatedAt  time.Time
}

// researchGate serialises research runs. The desktop app holds one Facade per
// process and the page disables its start button while a run is going; this
// gate is the second line of defence against a double submit, and it also
// holds the cancel handle of the run.
var researchGate struct {
	sync.Mutex
	running bool
	cancel  context.CancelFunc
}

// ResearchConfig resolves what a run would use and whether it may start.
func (f *Facade) ResearchConfig() ResearchConfig {
	out := ResearchConfig{}
	if f == nil || f.cfg == nil {
		out.Reason = "配置不可用：无法读取 agent 配置"
		return out
	}
	agent := f.cfg.Agent
	out.Provider = strings.TrimSpace(agent.Provider)
	out.Model = strings.TrimSpace(agent.Model)
	out.APIKeyEnv = strings.TrimSpace(agent.APIKeyEnv)
	out.Offline = f.offline
	timeout, err := agent.ParseTimeout()
	if err != nil {
		out.Timeout = strings.TrimSpace(agent.Timeout)
		out.Reason = err.Error()
		return out
	}
	if timeout <= 0 {
		timeout = defaultResearchTimeout
	}
	out.Timeout = timeout.String()
	if out.APIKeyEnv != "" {
		if value, ok := os.LookupEnv(out.APIKeyEnv); ok && strings.TrimSpace(value) != "" {
			out.KeyPresent = true
		}
	}
	switch {
	case !agent.Enabled:
		out.Reason = "AI 研究未启用：请先配置 agent.enabled=true"
	case out.Model == "":
		out.Reason = "尚未配置模型：请先配置 agent.model"
	case out.APIKeyEnv == "":
		out.Reason = "尚未配置模型密钥：请先配置 agent.api_key_env"
	case !out.KeyPresent:
		out.Reason = fmt.Sprintf("需要先配置模型：环境变量 %s 未设置或为空", out.APIKeyEnv)
	}
	out.Available = out.Reason == ""
	return out
}

// RunResearch starts the research pipeline on the kernel TaskRunner and
// returns the channel its progress arrives on. The channel is closed when the
// run ends. A run already in progress refuses to start a second one, and so
// does a kernel whose runner has been shut down: nothing would ever be written
// to the channel, so the gate is released and the reason is returned instead.
func (f *Facade) RunResearch(ctx context.Context, in ResearchInput) (<-chan ResearchProgress, error) {
	if f == nil || f.engine == nil || f.engine.Tasks == nil {
		return nil, fmt.Errorf("研究工作台不可用：内核未初始化，请联网后重启桌面端")
	}
	cfg := f.ResearchConfig()
	if !cfg.Available {
		return nil, errors.New(cfg.Reason)
	}
	in.Value = strings.TrimSpace(in.Value)
	in.StockCode = strings.TrimSpace(in.StockCode)
	in.Model = strings.TrimSpace(in.Model)
	if in.Value == "" {
		return nil, fmt.Errorf("请输入要研究的方法名称、URL 或文本描述")
	}
	switch in.Kind {
	case methodresearch.InputName, methodresearch.InputURL, methodresearch.InputText:
	default:
		return nil, fmt.Errorf("不支持的输入类型 %q", in.Kind)
	}
	timeout := defaultResearchTimeout
	if parsed, err := f.cfg.Agent.ParseTimeout(); err == nil && parsed > 0 {
		timeout = parsed
	}

	researchGate.Lock()
	if researchGate.running {
		researchGate.Unlock()
		return nil, fmt.Errorf("已有研究在运行：请等待完成或先取消")
	}
	researchGate.running = true
	researchGate.cancel = nil
	researchGate.Unlock()

	progress := make(chan ResearchProgress, 16)
	accepted := f.engine.Tasks.TryRun(ctx, researchTaskName, func(taskCtx context.Context) error {
		// However the run ends, the channel closes and the gate opens: a
		// page waiting on the channel is never left in the running state.
		defer close(progress)
		defer func() {
			researchGate.Lock()
			researchGate.running = false
			researchGate.cancel = nil
			researchGate.Unlock()
		}()
		// The run's context derives from the task's, so the kernel's
		// shutdown (and the caller's own cancellation) stops it; the handle
		// below is what CancelResearch pulls.
		runCtx, cancel := context.WithCancel(taskCtx)
		defer cancel()
		researchGate.Lock()
		researchGate.cancel = cancel
		researchGate.Unlock()

		runCtx, cancelTimeout := context.WithTimeout(runCtx, timeout)
		defer cancelTimeout()
		f.runResearch(runCtx, in, cfg, progress)
		return nil
	})
	if !accepted {
		// The kernel's runner is closed, so no run will ever report on the
		// channel: close it, release the gate and say why nothing started.
		close(progress)
		researchGate.Lock()
		researchGate.running = false
		researchGate.cancel = nil
		researchGate.Unlock()
		return nil, fmt.Errorf("研究工作台不可用：内核已关闭，请重启桌面端后再试")
	}
	return progress, nil
}

// CancelResearch stops the running research task, if any.
func (f *Facade) CancelResearch() {
	researchGate.Lock()
	cancel := researchGate.cancel
	researchGate.Unlock()
	if cancel != nil {
		cancel()
	}
	if f != nil && f.engine != nil && f.engine.Tasks != nil {
		f.engine.Tasks.Cancel(researchTaskName)
	}
}

// runResearch assembles the same pipeline as the CLI and reports each stage.
// Everything that decides the result — evidence checks, conflicts,
// compilation, the validation handoff — is methodresearch's, not this file's.
func (f *Facade) runResearch(ctx context.Context, in ResearchInput, cfg ResearchConfig, out chan<- ResearchProgress) {
	started := time.Now()
	emit := func(p ResearchProgress) {
		p.Elapsed = time.Since(started)
		select {
		case out <- p:
		case <-ctx.Done():
		}
	}
	fail := func(err error) {
		emit(ResearchProgress{Stage: ResearchStageFailed, Message: "研究失败：" + err.Error(), Err: err.Error(), Done: true})
	}

	emit(ResearchProgress{Stage: ResearchStagePrepare, Message: fmt.Sprintf("检查配置与输入（模型 %s，超时 %s）", fallbackResearchModel(in.Model, cfg.Model), cfg.Timeout)})

	svc, err := agentservice.Open(f.cfg.Agent, agentservice.Options{})
	if err != nil {
		fail(err)
		return
	}
	defer svc.Close()
	agent, ok := svc.Resolve(researchAgentID)
	if !ok {
		fail(fmt.Errorf("内置研究 agent %q 不存在", researchAgentID))
		return
	}
	model := fallbackResearchModel(in.Model, f.cfg.Agent.Model)
	session := strings.TrimSpace(f.cfg.Agent.Session)
	if session == "" {
		session = researchDefaultSession
	}
	provider, err := methodresearchai.New(svc.Process, agent.ID, model, session, svc.Definitions())
	if err != nil {
		fail(err)
		return
	}
	provider.SetTimeout(researchModelTimeout)
	// The provider says where the run is while it works: the page shows
	// the step the run is at, not a spinner that says nothing.
	provider.SetReporter(func(stage, message string) {
		emit(ResearchProgress{Stage: researchStageLabel(stage), Message: message})
	})
	repo, err := methodresearchrepo.New(f.engine.Storage)
	if err != nil {
		fail(err)
		return
	}
	researcher, err := methodresearch.New(provider, lockedResearchRepo{inner: repo, facade: f})
	if err != nil {
		fail(err)
		return
	}

	emit(ResearchProgress{Stage: ResearchStageRetrieve, Message: "AI 正在检索来源并抓取正文，最长等待 " + cfg.Timeout})
	result, err := researcher.Run(ctx, methodresearch.ResearchInput{Kind: in.Kind, Value: in.Value, StockCode: in.StockCode})
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
			emit(ResearchProgress{Stage: ResearchStageFailed, Message: "研究超时：超过 " + cfg.Timeout, Err: "timeout", Done: true})
			return
		}
		if ctx.Err() != nil || errors.Is(err, context.Canceled) {
			emit(ResearchProgress{Stage: ResearchStageCanceled, Message: "研究已取消", Canceled: true, Done: true})
			return
		}
		fail(err)
		return
	}

	// Each line below reports what the verified result actually contains.
	executable := 0
	for _, report := range result.Compilations {
		if report.Executable {
			executable++
		}
	}
	emit(ResearchProgress{Stage: ResearchStageVerify, Message: fmt.Sprintf("来源 %d 条、引用 %d 条；拒绝 %d 项无据证据", len(result.Sources), len(result.Citations), len(result.RejectionReasons))})
	emit(ResearchProgress{Stage: ResearchStageConflicts, Message: fmt.Sprintf("来源冲突 %d 处", len(result.Conflicts))})
	emit(ResearchProgress{Stage: ResearchStageCompile, Message: fmt.Sprintf("编译变体 %d 个，可执行 %d 个", len(result.Compilations), executable)})
	emit(ResearchProgress{Stage: ResearchStageEnqueue, Message: fmt.Sprintf("验收入队 %d 个任务", len(result.ValidationJobs))})
	emit(ResearchProgress{Stage: ResearchStageDone, Message: "完成：" + ResearchStatusLabel(result.Status), Elapsed: time.Since(started), Done: true, Result: result})
}

// ListResearch returns the newest saved research results first.
func (f *Facade) ListResearch(ctx context.Context) ([]ResearchSummary, error) {
	if f == nil || f.engine == nil || f.engine.Storage == nil {
		return nil, fmt.Errorf("研究工作台不可用：本地库未打开")
	}
	repo, err := methodresearchrepo.New(f.engine.Storage)
	if err != nil {
		return nil, fmt.Errorf("初始化研究历史读取器失败: %w", err)
	}
	rows, err := repo.List(ctx, researchHistoryLimit)
	if err != nil {
		return nil, fmt.Errorf("读取研究历史失败: %w", err)
	}
	out := make([]ResearchSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, ResearchSummary{
			ID: row.ID, Status: ResearchStatusLabel(row.Status), MethodName: row.MethodName,
			FamilyID: row.FamilyID, CreatedAt: row.CreatedAt,
		})
	}
	return out, nil
}

// ResearchDetail reads one saved result and re-checks its hash, so a tampered
// or truncated row surfaces as an error instead of a page of made-up evidence.
func (f *Facade) ResearchDetail(ctx context.Context, id string) (*methodresearch.ResearchResult, error) {
	if f == nil || f.engine == nil || f.engine.Storage == nil {
		return nil, fmt.Errorf("研究工作台不可用：本地库未打开")
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, fmt.Errorf("缺少研究 ID")
	}
	repo, err := methodresearchrepo.New(f.engine.Storage)
	if err != nil {
		return nil, fmt.Errorf("初始化研究读取器失败: %w", err)
	}
	result, err := repo.Get(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("读取研究结果失败: %w", err)
	}
	return result, nil
}

// OpenResearchSource opens one cited source in the system browser. Only
// http(s) URLs are opened, so a result cannot hand the shell a file:// or
// scheme URL.
func (f *Facade) OpenResearchSource(rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("来源地址不是可打开的 http(s) 链接")
	}
	return mygo.Shell.OpenExternal(u.String())
}

// researchStageLabel maps a domain stage to the words the page shows.
func researchStageLabel(stage string) string {
	switch stage {
	case methodresearch.StagePropose:
		return ResearchStageRetrieve
	case methodresearch.StageFetch:
		return ResearchStageFetch
	case methodresearch.StageCompose:
		return ResearchStageCompose
	case methodresearch.StageVerify:
		return ResearchStageVerify
	case methodresearch.StageConflicts:
		return ResearchStageConflicts
	case methodresearch.StageCompile:
		return ResearchStageCompile
	case methodresearch.StageEnqueue:
		return ResearchStageEnqueue
	default:
		return stage
	}
}

// ResearchStatusLabel maps a domain status to the badge the page shows.
func ResearchStatusLabel(status methodresearch.Status) string {
	switch status {
	case methodresearch.StatusComplete:
		return ResearchStatusComplete
	case methodresearch.StatusConflict:
		return ResearchStatusConflict
	case methodresearch.StatusInsufficient:
		return ResearchStatusInsufficient
	default:
		return ResearchStatusFailed
	}
}

func fallbackResearchModel(override, configured string) string {
	if model := strings.TrimSpace(override); model != "" {
		return model
	}
	if model := strings.TrimSpace(configured); model != "" {
		return model
	}
	return "未配置"
}

var (
	_ ResearchService = (*Facade)(nil)
	_ ResearchOpener  = (*Facade)(nil)
)
