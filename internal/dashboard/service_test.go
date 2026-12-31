package dashboard

import (
	"context"
	"fmt"
	"testing"

	"github.com/sjzsdu/tongstock/internal/selection"
)

func actionKinds(actions []Action) []string {
	out := make([]string, 0, len(actions))
	for _, a := range actions {
		out = append(out, a.Kind)
	}
	return out
}

func hasAction(actions []Action, kind string) bool {
	for _, a := range actions {
		if a.Kind == kind {
			return true
		}
	}
	return false
}

// 空榜分诊必须按真实原因给出不同的原因码与下一步，否则首屏会退化成
// 一句「暂无数据」，用户无法判断是自己没同步还是方法没过门槛。
func TestDecideEmptyStateTriage(t *testing.T) {
	fresh := DataStatus{Fresh: true, LatestSnapshotID: "snap-1", Detail: "快照覆盖 98.0%，数据已就绪"}

	cases := []struct {
		name       string
		data       DataStatus
		methods    MethodStatus
		sel        *SelectionStatus
		wantReason string
		wantAction string
	}{
		{
			name:       "行情未同步优先于方法问题",
			data:       DataStatus{Fresh: false, Detail: "还没有任何市场快照"},
			methods:    MethodStatus{Total: 3, Rejected: 3},
			sel:        nil,
			wantReason: ReasonDataNotSynced,
			wantAction: ActionSync,
		},
		{
			name:       "有方法但全部未通过验证",
			data:       fresh,
			methods:    MethodStatus{Total: 3, Rejected: 3},
			sel:        nil,
			wantReason: ReasonNoVerifiedMethods,
			wantAction: ActionSeedMethods,
		},
		{
			name:       "方法库为空也算未通过验证",
			data:       fresh,
			methods:    MethodStatus{},
			sel:        nil,
			wantReason: ReasonNoVerifiedMethods,
			wantAction: ActionSeedMethods,
		},
		{
			name:       "方法与数据就绪但未跑选股",
			data:       fresh,
			methods:    MethodStatus{Total: 1, Verified: 1},
			sel:        nil,
			wantReason: ReasonSelectionNotRun,
			wantAction: ActionRunSelection,
		},
		{
			name:       "已扫描但没有候选是正常结果",
			data:       fresh,
			methods:    MethodStatus{Total: 1, Verified: 1},
			sel:        &SelectionStatus{SnapshotDate: "2026-04-24", ScannedStocks: 300, EligibleMethods: 1},
			wantReason: ReasonNoCandidates,
			wantAction: ActionViewExclusions,
		},
		{
			name:       "有候选则不再展示空状态",
			data:       fresh,
			methods:    MethodStatus{Total: 1, Verified: 1},
			sel:        &SelectionStatus{SnapshotDate: "2026-04-24", ScannedStocks: 300, CandidateCount: 2},
			wantReason: ReasonHasCandidates,
			wantAction: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := decideEmptyState(tc.data, tc.methods, tc.sel)
			if got.Reason != tc.wantReason {
				t.Fatalf("reason = %q, want %q (message=%q)", got.Reason, tc.wantReason, got.Message)
			}
			if got.Title == "" || got.Message == "" {
				t.Fatalf("empty state must explain why: %+v", got)
			}
			if tc.wantAction == "" {
				if len(got.Actions) != 0 {
					t.Fatalf("has_candidates should not offer actions, got %v", actionKinds(got.Actions))
				}
				return
			}
			if !hasAction(got.Actions, tc.wantAction) {
				t.Fatalf("actions = %v, want to contain %q", actionKinds(got.Actions), tc.wantAction)
			}
			// 每个空状态必须恰好有一个主行动，避免用户无从下手。
			primary := 0
			for _, a := range got.Actions {
				if a.Primary {
					primary++
				}
			}
			if primary != 1 {
				t.Fatalf("want exactly one primary action, got %d: %v", primary, actionKinds(got.Actions))
			}
		})
	}
}

// 未通过验证时的文案必须带上真实计数，不能让用户以为是系统故障。
func TestDecideEmptyStateReportsRejectedCount(t *testing.T) {
	got := decideEmptyState(
		DataStatus{Fresh: true, LatestSnapshotID: "snap-1"},
		MethodStatus{Total: 3, Rejected: 3},
		nil,
	)
	want := "方法库里有 3 个方法，但没有一个通过验证门槛（其中 3 个被拒绝）。"
	if got.Message != want {
		t.Fatalf("message = %q, want %q", got.Message, want)
	}
}

func TestBuildHealthBlocksWhenNoDataAndNoMethods(t *testing.T) {
	health := buildHealth(
		DataStatus{Detail: "还没有任何市场快照"},
		MethodStatus{},
		nil,
		PositionStatus{},
	)
	if health.Overall != "blocked" {
		t.Fatalf("overall = %q, want blocked", health.Overall)
	}
	if len(health.Signals) != 4 {
		t.Fatalf("want 4 signals (data/methods/candidates/positions), got %d", len(health.Signals))
	}
	byKey := map[string]Signal{}
	for _, s := range health.Signals {
		byKey[s.Key] = s
	}
	if byKey["data"].Status != "blocked" {
		t.Fatalf("data signal = %+v, want blocked", byKey["data"])
	}
	if byKey["methods"].Status != "blocked" {
		t.Fatalf("methods signal = %+v, want blocked", byKey["methods"])
	}
	if byKey["candidates"].Status != "attention" {
		t.Fatalf("candidates signal = %+v, want attention", byKey["candidates"])
	}
}

// 数据新鲜但没有可用方法（无验证、无观察）时，系统确实无法产出候选，
// 因此整体判定为 blocked；一旦有方法在观察期，则降级为 attention。
func TestBuildHealthMethodSignalSeverity(t *testing.T) {
	data := DataStatus{Fresh: true, LatestSnapshotID: "snap-1", LatestSnapshotDate: "2026-04-24", Detail: "ok"}

	blocked := buildHealth(data, MethodStatus{Total: 3, Rejected: 3}, nil, PositionStatus{})
	if blocked.Overall != "blocked" {
		t.Fatalf("overall = %q, want blocked", blocked.Overall)
	}

	attention := buildHealth(data, MethodStatus{Total: 3, Observing: 1, Rejected: 2}, nil, PositionStatus{})
	if attention.Overall != "attention" {
		t.Fatalf("overall = %q, want attention", attention.Overall)
	}
}

func TestBuildWorkLogGroupsExclusions(t *testing.T) {
	sel := &SelectionStatus{
		SnapshotDate:     "2026-04-24",
		ScannedStocks:    300,
		EligibleMethods:  0,
		CandidateCount:   0,
		ExclusionCounts:  map[string]int{"insufficient_data": 12, "method_not_eligible": 288},
		SampleExclusions: nil,
	}
	log := buildWorkLog(sel, MethodStatus{Total: 3, Rejected: 3})
	if !log.Available {
		t.Fatal("work log should be available when a run exists")
	}
	byKey := map[string]WorkLogLine{}
	for _, l := range log.Lines {
		byKey[l.Key] = l
	}
	if got := byKey["insufficient"].Value; got != 12 {
		t.Fatalf("insufficient = %d, want 12", got)
	}
	if got := byKey["method_gated"].Value; got != 288 {
		t.Fatalf("method_gated = %d, want 288", got)
	}
	if got := byKey["scanned"].Value; got != 300 {
		t.Fatalf("scanned = %d, want 300", got)
	}
}

func TestBuildWorkLogUnavailableWithoutRun(t *testing.T) {
	if log := buildWorkLog(nil, MethodStatus{}); log.Available {
		t.Fatal("work log must be unavailable when no selection run exists")
	}
}

// 首屏那块概览必须说清楚今天是什么状态、下一步做什么，而且每一种原因给不同
// 的语气：坏了就是坏了，没有候选却不是故障。
func TestBuildBrief(t *testing.T) {
	cases := []struct {
		name      string
		data      DataStatus
		sel       *SelectionStatus
		empty     EmptyState
		wantTone  string
		wantTitle string
	}{
		{
			name: "有候选时给出今天的候选",
			data: DataStatus{Fresh: true, LatestSnapshotID: "snap-1"},
			sel: &SelectionStatus{SnapshotDate: "2026-12-16", CandidateCount: 2, BuyCount: 1,
				ScannedStocks: 5200, EligibleMethods: 5},
			empty:     EmptyState{Reason: ReasonHasCandidates, Title: "今日候选 2 个"},
			wantTone:  BriefOK,
			wantTitle: "今天有 2 个候选，其中 1 个可买入",
		},
		{
			name:      "行情未就绪是阻塞",
			data:      DataStatus{Fresh: false, Detail: "库里没有快照"},
			sel:       nil,
			empty:     EmptyState{Reason: ReasonDataNotSynced, Title: "行情数据尚未就绪", Message: "库里没有快照"},
			wantTone:  BriefBlocked,
			wantTitle: "行情数据未就绪",
		},
		{
			name:      "没有通过验证的方法是注意",
			data:      DataStatus{Fresh: true, LatestSnapshotID: "snap-1"},
			sel:       nil,
			empty:     EmptyState{Reason: ReasonNoVerifiedMethods, Title: "还没有通过验证的方法", Message: "方法库是空的"},
			wantTone:  BriefAttention,
			wantTitle: "还没有通过验证的方法",
		},
		{
			name:      "已扫描没有候选是正常结果",
			data:      DataStatus{Fresh: true, LatestSnapshotID: "snap-1"},
			sel:       &SelectionStatus{SnapshotDate: "2026-12-16", CandidateCount: 0, ScannedStocks: 5200, EligibleMethods: 5},
			empty:     EmptyState{Reason: ReasonNoCandidates, Title: "已扫描，但没有方法通过证据门槛", Message: "这是正常结果"},
			wantTone:  BriefNeutral,
			wantTitle: "已扫描，但没有方法通过证据门槛",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := buildBrief(tc.data, tc.sel, tc.empty)
			if got.Tone != tc.wantTone {
				t.Fatalf("tone = %q, want %q", got.Tone, tc.wantTone)
			}
			if got.Title != tc.wantTitle {
				t.Fatalf("title = %q, want %q", got.Title, tc.wantTitle)
			}
			if got.Detail == "" {
				t.Fatal("the brief must say why")
			}
		})
	}
}

// 概览带上的下一步就是空榜分诊算出的那一步：桌面端照着做，不另编一套。
func TestBuildBriefKeepsTheNextStepOfTheEmptyState(t *testing.T) {
	empty := EmptyState{
		Reason:  ReasonDataNotSynced,
		Title:   "行情数据尚未就绪",
		Message: "库里没有快照",
		Actions: []Action{{Kind: ActionSync, Label: "现在同步行情", Primary: true}},
	}
	got := buildBrief(DataStatus{}, nil, empty)
	if len(got.Actions) != 1 || got.Actions[0].Kind != ActionSync || !got.Actions[0].Primary {
		t.Fatalf("the brief lost the next step: %+v", got.Actions)
	}
}

type fixedSelectionReader struct{ runs []*selection.Run }

func (r fixedSelectionReader) List(context.Context, string, string, int) ([]*selection.Run, error) {
	return r.runs, nil
}

// 今日候选的读模型必须返回全部候选，不能悄悄截成 20 条：标题用的
// CandidateCount 是总数，表里少行会让同一块卡片自相矛盾，分页交给界面。
func TestSelectionStatusReturnsAllCandidates(t *testing.T) {
	cands := make([]selection.Candidate, 25)
	for i := range cands {
		cands[i] = selection.Candidate{Code: fmt.Sprintf("%06d", i+1), Rank: i + 1}
	}
	svc := &Service{deps: Deps{Selections: fixedSelectionReader{runs: []*selection.Run{{
		ID: "run-1", SnapshotID: "snap-1", CandidateCount: len(cands), Candidates: cands,
	}}}}}
	st, err := svc.selectionStatus(context.Background(), "snap-1")
	if err != nil {
		t.Fatal(err)
	}
	if st == nil {
		t.Fatal("selection status is nil")
	}
	if len(st.Candidates) != len(cands) {
		t.Fatalf("candidates = %d, want %d", len(st.Candidates), len(cands))
	}
	if last := st.Candidates[len(st.Candidates)-1].Code; last != "000025" {
		t.Fatalf("last candidate = %q, want 000025", last)
	}
}
