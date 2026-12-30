package desktop

import (
	"testing"
	"time"
)

// TestTheSessionsPanelListsTheConversations: the panel beside the
// conversation says which conversations there are, when each was last
// used and how much was said in it, so that the reader finds one
// without opening every one of them.
func TestTheSessionsPanelListsTheConversations(t *testing.T) {
	ai := &fakeAI{
		avail: true,
		sessions: []AISessionView{
			{
				ID: "session-1", Title: "自选股风险", UpdatedAt: time.Now().Add(-2 * time.Hour),
				Messages: []AISessionMessage{
					{ID: "m1", Role: "user", Content: "我的自选股有什么风险"},
					{ID: "m2", Role: "assistant", Content: "三只都在两条产业链上。"},
				},
			},
			{ID: "session-2", Title: "600519 集合竞价解读", UpdatedAt: time.Now().Add(-26 * time.Hour)},
		},
	}
	sh, tt := fullyMountedShellWithAI(t, ai)
	sh.Navigate("/ai")
	settle(tt)

	for _, want := range []string{"历史会话", "自选股风险", "600519 集合竞价解读", "2 条消息", "2 个"} {
		if !tt.HasText(want) {
			t.Fatalf("历史会话面板应写 %q；texts %q", want, tt.Texts())
		}
	}
	if tt.HasText("还没有历史会话") {
		t.Fatalf("有会话时不该是空状态；texts %q", tt.Texts())
	}
}

// TestTheSessionsPanelOpensAConversation: picking a conversation in the
// panel shows that conversation, so that the reader goes back to it.
func TestTheSessionsPanelOpensAConversation(t *testing.T) {
	ai := &fakeAI{
		avail: true,
		sessions: []AISessionView{
			{
				ID: "session-1", Title: "自选股风险",
				Messages: []AISessionMessage{
					{ID: "m1", Role: "user", Content: "我的自选股有什么风险"},
					{ID: "m2", Role: "assistant", Content: "三只都在两条产业链上。"},
				},
			},
		},
	}
	sh, tt := fullyMountedShellWithAI(t, ai)
	sh.Navigate("/ai")
	settle(tt)
	if tt.HasText("三只都在两条产业链上。") {
		t.Fatalf("还没点开时不该有那段话；texts %q", tt.Texts())
	}
	if err := tt.Click("自选股风险"); err != nil {
		t.Fatalf("点不开那个会话: %v", err)
	}
	settle(tt)
	if !tt.HasText("三只都在两条产业链上。") {
		t.Fatalf("点开之后应看到那段话；texts %q", tt.Texts())
	}
}
