package desktop

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/aisession"
)

// fakeAI is the AI assistant's替身 for the tests that mount the page: it
// answers with an empty conversation and refuses to act, so the page
// renders its empty state.
type fakeAI struct {
	sessions []AISessionView
	sent     []string
	// sentImages are the pictures each turn was given.
	sentImages [][]string
	events     []AIEvent
	avail      bool
}

func (f *fakeAI) AIConfig() AIConfig {
	out := AIConfig{Available: f.avail, Model: "fake-model"}
	if !f.avail {
		out.Reason = "AI 助手未启用：请在「配置」里开启 Agent"
	}
	return out
}

func (f *fakeAI) AISessions(context.Context) ([]AISessionView, error) {
	return f.sessions, nil
}

func (f *fakeAI) AISession(_ context.Context, id string) (AISessionView, error) {
	for _, session := range f.sessions {
		if session.ID == id {
			return session, nil
		}
	}
	return AISessionView{}, aisession.ErrNotFound
}

func (f *fakeAI) AIStartSession(context.Context, string) (AISessionView, error) {
	session := AISessionView{ID: "session-1", Title: "新会话", UpdatedAt: time.Now()}
	f.sessions = append(f.sessions, session)
	return session, nil
}

func (f *fakeAI) AIDeleteSession(_ context.Context, id string) error {
	out := f.sessions[:0]
	for _, session := range f.sessions {
		if session.ID != id {
			out = append(out, session)
		}
	}
	f.sessions = out
	return nil
}

func (f *fakeAI) AISend(_ context.Context, id, text string, images []string) (<-chan AIEvent, error) {
	f.sent = append(f.sent, text)
	f.sentImages = append(f.sentImages, images)
	ch := make(chan AIEvent, len(f.events)+1)
	answer := ""
	for _, event := range f.events {
		if event.Kind == AIEventText {
			answer = event.Text
		}
		ch <- event
	}
	// The turn ends with the answer the model gave, as the real agent
	// does: the answer is the last thing it said.
	if answer == "" {
		answer = "好的。"
	}
	ch <- AIEvent{Kind: AIEventDone, Text: answer}
	close(ch)
	return ch, nil
}

func (f *fakeAI) AIAvailable() bool { return f.avail }

// TestTheAssistantPageOpensStraightToTheInput: the page puts nothing
// between the reader and the task. The head already says what the
// assistant does, and the input says what to write: a card that repeats
// both only takes the room the conversation needs.
func TestTheAssistantPageOpensStraightToTheInput(t *testing.T) {
	sh, tt := fullyMountedShellWithAI(t, &fakeAI{avail: true})
	sh.Navigate("/ai")
	settle(tt)
	if tt.HasText("页面内容尚未接入。") {
		t.Fatal("AI 助手页应是真实页面，不是占位页")
	}
	if tt.HasText("让 AI 替你动手") {
		t.Fatalf("AI 助手页不该有一大块空状态；texts %q", tt.Texts())
	}
	if err := tt.Focus("AI 助手的输入框"); err != nil {
		t.Fatalf("AI 助手页应有输入框: %v", err)
	}
}

// TestTheAssistantPageSaysWhenTheModelIsNotReady: without a model the
// page says so instead of failing silently.
func TestTheAssistantPageSaysWhenTheModelIsNotReady(t *testing.T) {
	sh, tt := fullyMountedShellWithAI(t, &fakeAI{avail: false})
	sh.Navigate("/ai")
	settle(tt)
	if !tt.HasText("AI 助手暂不可用") {
		t.Fatalf("AI 助手页应说明为什么不能用；texts %q", tt.Texts())
	}
}

// TestTheAssistantPageShowsWhatTheAssistantDid: the work the assistant
// did is shown as a card, not only as a sentence.
func TestTheAssistantPageShowsWhatTheAssistantDid(t *testing.T) {
	ai := &fakeAI{
		avail: true,
		events: []AIEvent{
			{
				Kind: AIEventTool,
				Call: AISessionCall{
					ID: "call-1", Name: "add_watchlist", Title: "加入自选股",
					Detail: "600519", Status: string(aisession.ToolStatusDone),
					Result: "已把 600519 贵州茅台 加入自选股（分组 核心池）",
				},
			},
		},
	}
	sh, tt := fullyMountedShellWithAI(t, ai)
	sh.Navigate("/ai")
	settle(tt)
	aiTypeAndSend(t, tt, "把贵州茅台加入自选股")
	if !tt.HasText("加入自选股") {
		t.Fatalf("AI 助手页应显示工具卡片；texts %q", tt.Texts())
	}
	if !tt.HasText("已完成") {
		t.Fatalf("工具卡片应说明状态；texts %q", tt.Texts())
	}
	if !tt.HasText("已把 600519 贵州茅台 加入自选股") {
		t.Fatalf("工具卡片应说明结果；texts %q", tt.Texts())
	}
}

// TestTheAssistantPageAsksBeforeADestructiveCall: a call that removes
// something waits for the user's word, shown as a button.
func TestTheAssistantPageAsksBeforeADestructiveCall(t *testing.T) {
	ai := &fakeAI{
		avail: true,
		events: []AIEvent{
			{
				Kind: AIEventConfirm,
				Call: AISessionCall{
					ID: "call-2", Name: "remove_watchlist", Title: "移出自选股",
					Detail: "600519", Status: string(aisession.ToolStatusNeedsConfirm),
				},
			},
		},
	}
	sh, tt := fullyMountedShellWithAI(t, ai)
	sh.Navigate("/ai")
	settle(tt)
	aiTypeAndSend(t, tt, "把贵州茅台移出自选股")
	if !tt.HasText("确认执行") {
		t.Fatalf("破坏性操作应等待用户确认；texts %q", tt.Texts())
	}
	if !tt.HasText("待确认") {
		t.Fatalf("工具卡片应说明在等确认；texts %q", tt.Texts())
	}
}

// aiTypeAndSend writes in the assistant's input and sends it, the way
// the user does.
func aiTypeAndSend(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	if err := tt.Focus("AI 助手的输入框"); err != nil {
		t.Fatalf("AI 助手页没有输入框: %v", err)
	}
	tt.Type(text)
	if err := tt.Click("发送"); err != nil {
		t.Fatalf("点击发送失败: %v", err)
	}
	settle(tt)
}

// TestTheAssistantPageOpensTheConversationTheRouteNames: a reading the
// reader wants to go on asking about opens its own conversation.
func TestTheAssistantPageOpensTheConversationTheRouteNames(t *testing.T) {
	ai := &fakeAI{
		avail: true,
		sessions: []AISessionView{{
			ID:    "session-1",
			Title: "解读 · 600519 集合竞价",
			Messages: []AISessionMessage{
				{Role: "user", Content: "这次集合竞价说明什么？"},
				{Role: "assistant", Content: "这次竞价买盘明显更主动。"},
			},
		}},
	}
	sh, tt := fullyMountedShellWithAI(t, ai)
	sh.Navigate("/ai/session/session-1")
	settle(tt)
	if !tt.HasText("这次竞价买盘明显更主动。") {
		t.Fatalf("AI 助手页应打开路由指定的会话；texts %q", tt.Texts())
	}
	if !tt.HasText("解读 · 600519 集合竞价") {
		t.Fatalf("会话列表里应有这次解读；texts %q", tt.Texts())
	}
}

// TestTheAssistantPageSendsTheTaskOnEnter: the reader writes a task and
// presses Enter, and the task goes to the assistant.
//
// The input area takes Enter for a new line of its own, so the page has
// to take it first: otherwise the reader waits for an answer that was
// never asked for.
func TestTheAssistantPageSendsTheTaskOnEnter(t *testing.T) {
	ai := &fakeAI{
		avail: true,
		events: []AIEvent{
			{Kind: AIEventText, Text: "已经加好了。"},
		},
	}
	sh, tt := fullyMountedShellWithAI(t, ai)
	sh.Navigate("/ai")
	settle(tt)
	if err := tt.Focus("AI 助手的输入框"); err != nil {
		t.Fatalf("AI 助手页没有输入框: %v", err)
	}
	tt.Type("把贵州茅台加入自选股")
	tt.Key(0, ui.KeyEnter)
	settle(tt)
	if !tt.HasText("已经加好了。") {
		t.Fatalf("回车应把任务发出去并收到回答；texts %q", tt.Texts())
	}
}

// TestTheAssistantPageShowsTheWorkOfAConversationItOpens: a conversation
// that is opened again shows the work the assistant did in it, not only
// its words.
func TestTheAssistantPageShowsTheWorkOfAConversationItOpens(t *testing.T) {
	ai := &fakeAI{
		avail: true,
		sessions: []AISessionView{{
			ID:    "session-1",
			Title: "加入自选股",
			Messages: []AISessionMessage{
				{Role: "user", Content: "把贵州茅台加入自选股"},
				{
					Role:    "assistant",
					Content: "已经加好了。",
					Calls: []AISessionCall{{
						ID: "call-1", Name: "add_watchlist", Title: "加入自选股",
						Detail: "600519 贵州茅台 → 自选股 / 核心池",
						Status: string(aisession.ToolStatusDone),
						Result: "已把 600519 贵州茅台 加入自选股（分组 核心池）",
					}},
				},
			},
		}},
	}
	sh, tt := fullyMountedShellWithAI(t, ai)
	sh.Navigate("/ai/session/session-1")
	settle(tt)
	if !tt.HasText("已把 600519 贵州茅台 加入自选股") {
		t.Fatalf("重开的会话应显示助手做过的事；texts %q", tt.Texts())
	}
	if !tt.HasText("已完成") {
		t.Fatalf("重开的会话应显示工具卡片的状态；texts %q", tt.Texts())
	}
}
