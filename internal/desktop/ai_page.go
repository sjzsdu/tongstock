package desktop

// The AI assistant's page: a conversation with the assistant, in which
// it acts in the app on the user's behalf.
//
// The page is a chat, but it is not a plain chat: what the assistant does
// is shown as a card — the action it took, the stock it touched, the
// result it got — so the user can see the work instead of taking the
// assistant's word for it. A call that removes something waits for the
// user's word here, as a card with a button.

import (
	"context"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/aisession"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// MountAIPages mounts the AI 助手 page.
func MountAIPages(sh *shell.Shell, svc any) {
	ai, ok := svc.(AIService)
	if !ok {
		return
	}
	sh.Register(shell.RouteAI, AIPage(ai))
	sh.Register(shell.RouteAISession, AIPage(ai))
}

// aiMessage is one line of the conversation as the page draws it.
type aiMessage struct {
	Role    string
	Content string
	Calls   []AISessionCall
}

// aiCallState is one tool call as the page draws it.
type aiCallState struct {
	Call    AISessionCall
	Pending bool
}

// aiApprover is the page's half of the destructive-call handshake: the
// assistant asks, the page shows a card and waits for the user's word.
type aiApprover struct {
	mu      sync.Mutex
	pending map[string]chan bool
}

func newAIApprover() *aiApprover {
	return &aiApprover{pending: map[string]chan bool{}}
}

// ApproveAICall shows the call and waits for the user's answer.
func (a *aiApprover) ApproveAICall(ctx context.Context, call aisession.ToolCall) (bool, error) {
	answer := make(chan bool, 1)
	a.mu.Lock()
	a.pending[call.ID] = answer
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.pending, call.ID)
		a.mu.Unlock()
	}()
	select {
	case ok := <-answer:
		return ok, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

// Answer gives the user's word to a call that waits for it.
func (a *aiApprover) Answer(id string, approved bool) bool {
	a.mu.Lock()
	answer, ok := a.pending[id]
	a.mu.Unlock()
	if !ok {
		return false
	}
	select {
	case answer <- approved:
		return true
	default:
		return false
	}
}

// pendingCount is how many calls wait for the user's word.
func (a *aiApprover) pendingCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.pending)
}

// AIPage is the AI 助手 page. The route may name the conversation to
// open: a reading the user wants to go on asking about opens it this way.
func AIPage(svc AIService) shell.Page {
	return func(sessionID string) {
		approver := newAIApprover()
		registerAIApprover(svc, approver)

		revision := ui.NewSignal(0)
		messages := ui.NewSignalFunc([]aiMessage{}, aiMessagesEqual)
		calls := ui.NewSignalFunc([]aiCallState{}, aiCallsEqual)
		streaming := ui.NewSignal("")
		busy := ui.NewSignal(false)
		input := ui.NewSignal("")
		currentID := ui.NewSignal("")
		sessions := ui.NewSignalFunc([]AISessionView{}, aiSessionsEqual)
		pendingID := ui.NewSignal("")
		status := ui.NewSignal("")

		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }
		// The window's context is taken while the page is made: the
		// work the page starts later posts back to it.
		c := currentContext()
		post := func(fn func()) {
			if c == nil {
				fn()
				return
			}
			c.Post(fn)
		}

		// loadSessions reads the list of conversations into the page.
		loadSessions := func() {
			go func() {
				list, err := svc.AISessions(context.Background())
				if err != nil {
					post(func() { status.Set(err.Error()) })
					return
				}
				post(func() {
					sessions.Set(list)
					status.Set("")
				})
			}()
		}

		// openSession reads one conversation into the page.
		openSession := func(id string) {
			if strings.TrimSpace(id) == "" {
				return
			}
			go func() {
				session, err := svc.AISession(context.Background(), id)
				if err != nil {
					post(func() { status.Set(err.Error()) })
					return
				}
				post(func() {
					currentID.Set(session.ID)
					messages.Set(aiMessagesOf(session))
					calls.Set(nil)
					streaming.Set("")
					pendingID.Set("")
				})
			}()
		}

		// newSession makes a conversation and opens it.
		newSession := func() {
			go func() {
				session, err := svc.AIStartSession(context.Background(), "")
				if err != nil {
					post(func() { status.Set(err.Error()) })
					return
				}
				post(func() {
					currentID.Set(session.ID)
					messages.Set(nil)
					calls.Set(nil)
					streaming.Set("")
					pendingID.Set("")
					loadSessions()
				})
			}()
		}

		// deleteSession removes a conversation.
		deleteSession := func(id string) {
			go func() {
				if err := svc.AIDeleteSession(context.Background(), id); err != nil {
					post(func() { status.Set(err.Error()) })
					return
				}
				post(func() {
					if currentID.Peek() == id {
						currentID.Set("")
						messages.Set(nil)
					}
					loadSessions()
				})
			}()
		}

		// send runs one turn of the conversation and follows it.
		var send func()
		send = func() {
			text := strings.TrimSpace(input.Peek())
			if text == "" {
				return
			}
			id := strings.TrimSpace(currentID.Peek())
			if id == "" {
				go func() {
					session, err := svc.AIStartSession(context.Background(), "")
					if err != nil {
						post(func() { status.Set(err.Error()) })
						return
					}
					post(func() {
						currentID.Set(session.ID)
						post(func() { send() })
					})
				}()
				return
			}
			if busy.Peek() {
				return
			}
			busy.Set(true)
			streaming.Set("")
			// The user's own message shows right away; the assistant's
			// answer follows as it arrives.
			messages.Update(func(list []aiMessage) []aiMessage {
				return append(list, aiMessage{Role: "user", Content: text})
			})
			input.Set("")
			go func() {
				events, err := svc.AISend(context.Background(), id, text)
				if err != nil {
					post(func() {
						busy.Set(false)
						status.Set(err.Error())
					})
					return
				}
				for event := range events {
					event := event
					post(func() {
						switch event.Kind {
						case AIEventText:
							streaming.Set(event.Text)
						case AIEventTool, AIEventConfirm:
							applyAICall(calls, event.Call)
							if event.Kind == AIEventConfirm {
								pendingID.Set(event.Call.ID)
							}
							if event.Call.Status == string(aisession.ToolStatusDone) ||
								event.Call.Status == string(aisession.ToolStatusFailed) ||
								event.Call.Status == string(aisession.ToolStatusRejected) {
								pendingID.Set("")
							}
						case AIEventErr:
							status.Set(event.Err)
							streaming.Set("")
						case AIEventDone:
							streaming.Set("")
						}
					})
				}
				post(func() {
					busy.Set(false)
					refresh()
					loadSessions()
				})
			}()
		}

		// answerCall gives the user's word to a call that waits for it.
		answerCall := func(id string, approved bool) {
			if !approver.Answer(id, approved) {
				return
			}
			pendingID.Set("")
			calls.Update(func(list []aiCallState) []aiCallState {
				out := make([]aiCallState, 0, len(list))
				for _, item := range list {
					if item.Call.ID == id {
						item.Pending = false
						if approved {
							item.Call.Status = string(aisession.ToolStatusRunning)
						} else {
							item.Call.Status = string(aisession.ToolStatusRejected)
							item.Call.Result = "你拒绝了这次操作，已跳过。"
						}
					}
					out = append(out, item)
				}
				return out
			})
		}

		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			PageHeader("AI 助手", func() string {
				return "用一句话让它替你动手：加入自选、加入今日复盘、创建股票池"
			}, func() {
				ui.Button("新会话").Disabled(func() bool { return busy.Get() }).OnClick(newSession)
			})
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(16), style.Align(style.Start), style.Grow(1), style.MinHeight(0))).Children(func() {
				// The conversation.
				ui.Column().Style(style.Of(style.Grow(1), style.Width(style.Fill), style.MinHeight(0), style.Gap(12))).Children(func() {
					aiStatusBanner(svc, status)
					ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))).Children(func() {
						ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(12))).Children(func() {
							aiEmptyState(svc, currentID, newSession)
							ui.For(func() []aiMessage { return messages.Get() },
								func(m aiMessage) string { return m.Role + "-" + m.Content },
								func(m aiMessage) {
									aiMessageBubble(m)
								})
							ui.For(func() []aiCallState { return calls.Get() },
								func(c aiCallState) string { return c.Call.ID },
								func(c aiCallState) {
									aiCallCard(c, answerCall)
								})
							ui.Show(func() bool { return streaming.Get() != "" }, func() {
								ui.Text(func() string { return streaming.Get() }).Style(shellBodyText)
							})
						})
					})
					aiComposer(input, busy, send)
				})
				// The list of conversations.
				ui.Column().Style(style.Of(style.Width(240), style.NoShrink(true), style.Gap(8))).Children(func() {
					SectionCard("历史会话", "会话保存在本地，关掉软件也在。", func() {
						ui.Show(func() bool { return len(sessions.Get()) == 0 }, func() {
							ui.Text("还没有历史会话").Style(shellMutedText)
						})
						ui.For(func() []AISessionView { return sessions.Get() },
							func(s AISessionView) string { return s.ID },
							func(s AISessionView) {
								ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(4), style.Align(style.Center))).Children(func() {
									selected := func() bool { return currentID.Get() == s.ID }
									label := s.Title
									if strings.TrimSpace(label) == "" {
										label = "未命名会话"
									}
									ui.Column().Style(style.Of(style.Gap(2), style.Grow(1))).Children(func() {
										ui.Text(label).
											Style(style.Of(
												style.FontSize(shell.FontSizeBody),
												style.TextColor(func() style.Color {
													if selected() {
														return shell.Primary
													}
													return shell.TextMuted
												}),
												style.Cursor(style.CursorPointer),
											)).
											OnClick(func() { openSession(s.ID) })
										ui.Text(func() string { return aiSessionAge(s) }).Style(style.Of(
											style.FontSize(shell.FontSizeMuted),
											style.TextColor(shell.TextMuted),
										))
									})
									ui.Button("删").Label("删除会话 " + label).OnClick(func() { deleteSession(s.ID) })
								})
							})
					})
				})
			})
		})
		// The conversations are read as the page opens, and the route may
		// name the one to open: a reading the user wants to go on asking
		// about opens it this way.
		loadSessions()
		if id := strings.TrimSpace(sessionID); id != "" {
			openSession(id)
		}
	}
}

// applyAICall records a tool call in the page: a call that starts shows
// as running, and the call that ends replaces it.
func applyAICall(signal *ui.Signal[[]aiCallState], call AISessionCall) {
	signal.Update(func(list []aiCallState) []aiCallState {
		out := make([]aiCallState, 0, len(list)+1)
		found := false
		for _, item := range list {
			if item.Call.ID == call.ID {
				item.Call = call
				// A call that stops waiting for the user
				// no longer waits: it ran, or it’s refused.
				if call.Status != string(aisession.ToolStatusNeedsConfirm) {
					item.Pending = false
				}
				found = true
			}
			out = append(out, item)
		}
		if !found {
			out = append(out, aiCallState{Call: call, Pending: call.Status == string(aisession.ToolStatusNeedsConfirm)})
		}
		return out
	})
}

// aiMessagesOf turns a session into the lines the page draws.
func aiMessagesOf(session AISessionView) []aiMessage {
	out := make([]aiMessage, 0, len(session.Messages))
	for _, message := range session.Messages {
		if message.Role == "tool" {
			continue
		}
		if message.Role == "assistant" && strings.TrimSpace(message.Content) == "" && len(message.Calls) == 0 {
			continue
		}
		out = append(out, aiMessage{
			Role:    message.Role,
			Content: message.Content,
			Calls:   message.Calls,
		})
	}
	return out
}

// aiMessageBubble draws one message of the conversation.
func aiMessageBubble(message aiMessage) {
	isUser := message.Role == "user"
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Align(func() style.Alignment {
			if isUser {
				return style.End
			}
			return style.Start
		}()),
	)).Children(func() {
		ui.Column().Style(style.Of(
			style.MaxWidth(620),
			style.Padding(12, 14),
			style.Gap(6),
			style.Radius(shell.Radius12),
			style.Background(func() style.Color {
				if isUser {
					return style.Hex("#17304f")
				}
				return shell.Surface
			}),
			style.BorderColor(shell.Border),
			style.BorderWidth(1),
		)).Children(func() {
			ui.Text(func() string {
				if isUser {
					return "我"
				}
				return "AI 助手"
			}).Style(style.Of(
				style.FontSize(shell.FontSizeMuted),
				style.FontWeight(style.Bold),
				style.TextColor(func() style.Color {
					if isUser {
						return style.Hex("#9dc4ff")
					}
					return shell.Primary
				}),
			))
			ui.Text(message.Content).Style(style.Of(
				style.FontSize(shell.FontSizeBody),
				style.TextColor(shell.Text),
			))
		})
	})
}

// aiCallCard draws one tool call: what the assistant did, and what came
// of it. A call that removes something waits here for the user's word.
func aiCallCard(item aiCallState, answer func(string, bool)) {
	ui.Column().Style(style.Of(
		style.Width(style.Fill),
		style.Padding(12),
		style.Gap(6),
		style.Radius(shell.Radius10),
		style.Background(shell.Surface),
		style.BorderColor(func() style.Color {
			switch item.Call.Status {
			case string(aisession.ToolStatusFailed):
				return shell.StatusBlocked
			case string(aisession.ToolStatusDone):
				return style.Hex("#1f6f43")
			default:
				return shell.Border
			}
		}()),
		style.BorderWidth(1),
	)).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
			ui.Text(func() string {
				if item.Call.Title != "" {
					return item.Call.Title
				}
				return item.Call.Name
			}).Style(shellSectionTitle)
			ui.Spacer()
			ui.Badge(func() string { return aiCallStatusText(item.Call.Status) }).Style(style.Of(
				style.FontSize(shell.FontSizeMuted),
				style.TextColor(func() style.Color {
					switch item.Call.Status {
					case string(aisession.ToolStatusFailed):
						return shell.StatusBlocked
					case string(aisession.ToolStatusDone):
						return shell.StatusOK
					default:
						return shell.TextMuted
					}
				}),
			))
		})
		if detail := strings.TrimSpace(item.Call.Detail); detail != "" {
			ui.Text(detail).Style(shellMutedText)
		}
		if result := strings.TrimSpace(item.Call.Result); result != "" {
			ui.Text(result).Style(shellBodyText)
		}
		if errText := strings.TrimSpace(item.Call.Error); errText != "" {
			ui.Text(errText).Style(shellErrorText)
		}
		ui.Show(func() bool { return item.Pending }, func() {
			ui.Row().Style(style.Of(style.Gap(8), style.Align(style.Center))).Children(func() {
				ui.Text("这个操作会改动你已有的数据，确认后助手才会执行。").Style(shellMutedText)
				ui.Button("取消").OnClick(func() { answer(item.Call.ID, false) })
				ui.PrimaryButton("确认执行").OnClick(func() { answer(item.Call.ID, true) })
			})
		})
	})
}

// aiCallStatusText is what the badge of a call says.
func aiCallStatusText(status string) string {
	switch status {
	case string(aisession.ToolStatusRunning):
		return "执行中"
	case string(aisession.ToolStatusDone):
		return "已完成"
	case string(aisession.ToolStatusFailed):
		return "失败"
	case string(aisession.ToolStatusRejected):
		return "已跳过"
	case string(aisession.ToolStatusNeedsConfirm):
		return "待确认"
	default:
		return status
	}
}

// aiEmptyState is what the page shows before the first message: what the
// assistant can do, and a button that starts the conversation.
func aiEmptyState(svc AIService, currentID *ui.Signal[string], newSession func()) {
	ui.Show(func() bool { return currentID.Get() == "" }, func() {
		SectionCard("让 AI 替你动手", "它会用软件里真实的功能去做事，做完在对话里告诉你结果。", func() {
			ui.For(func() []string {
				return []string{
					"把 600519 贵州茅台加入自选股，放到「核心池」",
					"把今天选出来的票都加入今日复盘",
					"创建一个股票池：流通市值大于 50 亿、排除 ST",
					"我的自选股现在有哪些？",
				}
			}, func(text string) string { return text }, func(text string) {
				ui.Text("· " + text).Style(shellBodyText)
			})
			ui.Button("开始新会话").OnClick(newSession)
		})
	})
}

// aiStatusBanner says why the assistant may not run, when it may not.
func aiStatusBanner(svc AIService, status *ui.Signal[string]) {
	config := svc.AIConfig()
	ui.Show(func() bool { return !config.Available }, func() {
		StatusBanner("attention", func() string {
			return "AI 助手暂不可用：" + config.Reason
		})
	})
	ui.Show(func() bool { return status.Get() != "" }, func() {
		StatusBanner("blocked", func() string { return status.Get() })
	})
}

// aiComposer is the input of the conversation: what the user writes and
// the button that sends it.
func aiComposer(input *ui.Signal[string], busy *ui.Signal[bool], send func()) {
	ui.Column().Style(style.Of(
		style.Width(style.Fill),
		style.Padding(12),
		style.Gap(8),
		style.Radius(shell.Radius10),
		style.Background(shell.Surface),
		style.BorderColor(shell.Border),
		style.BorderWidth(1),
	)).Children(func() {
		ui.TextArea(input).
			Placeholder("告诉助手你想做什么，例如：把 600519 加入今日复盘").
			Lines(1, 4).
			OnSubmit(send).
			Label("AI 助手的输入框")
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
			ui.Text("Enter 发送 · Shift+Enter 换行").Style(shellMutedText)
			ui.Spacer()
			ui.PrimaryButton("发送").Disabled(func() bool { return busy.Get() }).OnClick(send)
		})
	})
}

// aiSessionAge says when the session was last used, in the words a
// reader scans a list with.
func aiSessionAge(session AISessionView) string {
	if session.UpdatedAt.IsZero() {
		return ""
	}
	return session.UpdatedAt.Format("01-02 15:04")
}
