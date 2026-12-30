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
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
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
	// Images are the pictures the user gave with this message, as the
	// paths they were saved in.
	Images []string
	Calls  []AISessionCall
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
		streaming := ui.NewSignal("")
		busy := ui.NewSignal(false)
		input := ui.NewSignal("")
		currentID := ui.NewSignal("")
		sessions := ui.NewSignalFunc([]AISessionView{}, aiSessionsEqual)
		pendingID := ui.NewSignal("")
		status := ui.NewSignal("")
		// The pictures the user gave with the message that is being
		// written.
		attachments := ui.NewSignalFunc([]aiAttachment{}, aiAttachmentsEqual)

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

		// attach keeps a picture the user gave with the message: it is
		// saved under the app's folder and shown as a thumbnail.
		attach := func(data []byte, name string) {
			item, err := newAIAttachment(data, name)
			if err != nil {
				post(func() { status.Set(err.Error()) })
				return
			}
			post(func() {
				attachments.Update(func(list []aiAttachment) []aiAttachment {
					return append(list, item)
				})
			})
		}

		// pasteImage takes a picture from the clipboard: the user copied
		// a screenshot and pasted it into the conversation.
		pasteImage := func() bool {
			if c == nil {
				return false
			}
			data := c.Clipboard().Data(transfer.PNG)
			if len(data.Formats()) == 0 {
				return false
			}
			bytes, err := data.Read(transfer.PNG)
			if err != nil || len(bytes) == 0 {
				return false
			}
			attach(bytes, "剪贴板.png")
			return true
		}

		// dropFiles takes the pictures the user dragged onto the page.
		dropFiles := func(files []string) {
			for _, file := range files {
				if !isImageFile(file) {
					continue
				}
				data, err := os.ReadFile(file)
				if err != nil {
					continue
				}
				attach(data, filepath.Base(file))
			}
		}

		// removeAttachment takes one picture back off the message.
		removeAttachment := func(path string) {
			attachments.Update(func(list []aiAttachment) []aiAttachment {
				out := make([]aiAttachment, 0, len(list))
				for _, item := range list {
					if item.Path != path {
						out = append(out, item)
					}
				}
				return out
			})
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

		// pending is what the assistant has said in this answer: it is
		// shown as it comes, and it joins the conversation when the turn
		// moves on. Without that, the words vanish with the stream and
		// the reader is left with a question that was never answered.
		pending := ""
		// flushPending puts what the assistant said into the
		// conversation, so that the words stay on the page.
		flushPending := func() {
			text := strings.TrimSpace(pending)
			pending = ""
			streaming.Set("")
			if text == "" {
				return
			}
			messages.Update(func(list []aiMessage) []aiMessage {
				return append(list, aiMessage{Role: "assistant", Content: text})
			})
		}

		// send runs one turn of the conversation and follows it.
		var send func()
		send = func() {
			text := strings.TrimSpace(input.Peek())
			images := attachmentPaths(attachments.Peek())
			if text == "" && len(images) == 0 {
				return
			}
			if text == "" {
				// A picture without words is a question of its own: what is
				// in it, and how does that stock look now.
				text = aiImageQuestion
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
				return append(list, aiMessage{Role: "user", Content: text, Images: images})
			})
			input.Set("")
			attachments.Set(nil)
			go func() {
				events, err := svc.AISend(context.Background(), id, text, images)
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
							pending += event.Text
						case AIEventTool, AIEventConfirm:
							// The assistant said something before it
							// acted: those words belong to the
							// conversation too.
							flushPending()
							applyAICall(messages, event.Call)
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
							flushPending()
						case AIEventDone:
							// The turn is over: its answer joins the
							// conversation and stays on the page.
							if answer := strings.TrimSpace(event.Text); answer != "" {
								pending = answer
							}
							flushPending()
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
			messages.Update(func(list []aiMessage) []aiMessage {
				out := make([]aiMessage, len(list))
				copy(out, list)
				for i := range out {
					for j := range out[i].Calls {
						if out[i].Calls[j].ID != id {
							continue
						}
						if approved {
							out[i].Calls[j].Status = string(aisession.ToolStatusRunning)
						} else {
							out[i].Calls[j].Status = string(aisession.ToolStatusRejected)
							out[i].Calls[j].Result = "你拒绝了这次操作，已跳过。"
						}
					}
				}
				return out
			})
		}

		// The pictures the user dragged onto the page are given to the
		// assistant with the message.
		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).OnFileDrop(dropFiles).Children(func() {
			PageHeader("AI 助手", func() string {
				return "用一句话让它替你动手：加入自选、加入今日复盘、创建股票池"
			}, func() {
				ui.Button("新会话").Disabled(func() bool { return busy.Get() }).OnClick(newSession)
			})
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(16), style.Align(style.Start), style.Grow(1), style.MinHeight(0))).Children(func() {
				// The conversation.
				// The column fills the window: the conversation takes
				// the room above, and the input stays at the bottom.
				ui.Column().Style(style.Of(
					style.Grow(1), style.Width(style.Fill), style.Height(style.Fill),
					style.MinHeight(0), style.Gap(12),
				)).Children(func() {
					aiStatusBanner(svc, status)
					ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))).Children(func() {
						ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(12))).Children(func() {
							ui.For(func() []aiMessage { return messages.Get() },
								func(m aiMessage) string { return m.Role + "-" + m.Content },
								func(m aiMessage) {
									aiMessageBubble(m)
									// The work the assistant did belongs to the
									// words that asked for it, so the page
									// shows them in the order they happened.
									ui.For(func() []AISessionCall { return m.Calls },
										func(c AISessionCall) string { return c.ID },
										func(c AISessionCall) {
											aiCallCard(c, pendingID, answerCall)
										})
								})
							ui.Show(func() bool { return streaming.Get() != "" }, func() {
								markdownView(streaming.Get())
							})
						})
					})
					aiComposer(input, busy, send, attachments, pasteImage, removeAttachment)
				})
				// The list of conversations.
				aiSessionsPanel(sessions, currentID, openSession, deleteSession)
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

// applyAICall records a tool call in the conversation: a call that starts
// shows as running, and the call that ends replaces it.
//
// The call belongs to the assistant's message that asked for it, so the
// page shows the words and the work in the order they happened, and a
// conversation that is opened again shows its work too.
func applyAICall(messages *ui.Signal[[]aiMessage], call AISessionCall) {
	messages.Update(func(list []aiMessage) []aiMessage {
		out := make([]aiMessage, len(list))
		copy(out, list)
		for i := range out {
			for j := range out[i].Calls {
				if out[i].Calls[j].ID != call.ID {
					continue
				}
				calls := make([]AISessionCall, len(out[i].Calls))
				copy(calls, out[i].Calls)
				calls[j] = call
				out[i].Calls = calls
				return out
			}
		}
		// A call nobody asked for in words still belongs to the
		// assistant: it gets a message of its own.
		if len(out) == 0 || out[len(out)-1].Role != "assistant" {
			out = append(out, aiMessage{Role: "assistant"})
		}
		last := len(out) - 1
		calls := make([]AISessionCall, 0, len(out[last].Calls)+1)
		calls = append(calls, out[last].Calls...)
		out[last].Calls = append(calls, call)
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
			Images:  message.Images,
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
			// The pictures the user gave are shown as pictures: the model
			// was shown them, so the reader is shown them too.
			if len(message.Images) > 0 {
				ui.Row().Style(style.Of(
					style.Width(style.Fill),
					style.Gap(6),
					style.Align(style.Start),
					style.Wrap(true),
				)).Children(func() {
					ui.For(func() []string { return message.Images },
						func(path string) string { return path },
						func(path string) {
							aiImageThumb(path, 140)
						})
				})
			}
			// The words of a message are Markdown: the assistant
			// writes them that way, so they are drawn that way too.
			markdownView(message.Content)
		})
	})
}

// aiCallCard draws one tool call: what the assistant did, and what came
// of it. A call that removes something waits here for the user's word.
func aiCallCard(call AISessionCall, pending *ui.Signal[string], answer func(string, bool)) {
	ui.Column().Style(style.Of(
		style.Width(style.Fill),
		style.Padding(12),
		style.Gap(6),
		style.Radius(shell.Radius10),
		style.Background(shell.Surface),
		style.BorderColor(func() style.Color {
			switch call.Status {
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
				if call.Title != "" {
					return call.Title
				}
				return call.Name
			}).Style(shellSectionTitle)
			ui.Spacer()
			ui.Badge(func() string { return aiCallStatusText(call.Status) }).Style(style.Of(
				style.FontSize(shell.FontSizeMuted),
				style.TextColor(func() style.Color {
					switch call.Status {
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
		if detail := strings.TrimSpace(call.Detail); detail != "" {
			ui.Text(detail).Style(shellMutedText)
		}
		if result := strings.TrimSpace(call.Result); result != "" {
			ui.Text(result).Style(shellBodyText)
		}
		if errText := strings.TrimSpace(call.Error); errText != "" {
			ui.Text(errText).Style(shellErrorText)
		}
		ui.Show(func() bool { return pending.Get() == call.ID }, func() {
			ui.Row().Style(style.Of(style.Gap(8), style.Align(style.Center))).Children(func() {
				ui.Text("这个操作会改动你已有的数据，确认后助手才会执行。").Style(shellMutedText)
				ui.Button("取消").OnClick(func() { answer(call.ID, false) })
				ui.PrimaryButton("确认执行").OnClick(func() { answer(call.ID, true) })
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

// aiComposer is the input of the conversation: what the user writes, the
// pictures they give with it, and the button that sends it.
func aiComposer(input *ui.Signal[string], busy *ui.Signal[bool], send func(), attachments *ui.Signal[[]aiAttachment], paste func() bool, remove func(string)) {
	ui.Column().Style(style.Of(
		style.Width(style.Fill),
		style.Padding(12),
		style.Gap(8),
		style.Radius(shell.Radius10),
		style.Background(shell.Surface),
		style.BorderColor(shell.Border),
		style.BorderWidth(1),
	)).Children(func() {
		// The pictures the user gave, before the words: they are part of
		// the message that is being written.
		ui.Show(func() bool { return len(attachments.Get()) > 0 }, func() {
			ui.Text("图片要模型能看图才读得出里面的股票：可在「配置」里换成看图模型（如 qwen3-vl-plus）").Style(shellMutedText)
			ui.Row().Style(style.Of(
				style.Width(style.Fill),
				style.Gap(8),
				style.Align(style.Center),
				style.Wrap(true),
			)).Children(func() {
				ui.For(func() []aiAttachment { return attachments.Get() },
					func(a aiAttachment) string { return a.Path },
					func(a aiAttachment) {
						ui.Row().Style(style.Of(style.Gap(4), style.Align(style.Center))).Children(func() {
							ui.Image(func() ui.ImageSource { return a.Source }).Style(style.Of(
								style.Width(56),
								style.Height(56),
								style.Radius(shell.Radius8),
								style.BorderColor(shell.Border),
								style.BorderWidth(1),
							))
							ui.Button("✕").Label("去掉图片 " + a.Name).OnClick(func() { remove(a.Path) })
						})
					})
			})
		})
		ui.TextArea(input).
			Placeholder("告诉助手你想做什么，例如：把 600519 加入今日复盘").
			Lines(1, 4).
			// Enter sends, Shift+Enter keeps writing. The area would
			// otherwise take Enter for a new line, and the task would
			// never be sent: the reader would only see the cursor move
			// to the next line. Cmd+Enter sends too, as the area does.
			OnTextKey(func(key ui.TextKey) bool {
				if key.Key != ui.KeyEnter || key.Mods&ui.Shift != 0 {
					return false
				}
				send()
				return true
			}).
			OnSubmit(send).
			// A paste of a picture is a picture the user gives the
			// assistant; a paste of words is words, and is inserted
			// as it is.
			OnPaste(func(text string) bool {
				if strings.TrimSpace(text) != "" {
					return false
				}
				return paste()
			}).
			Label("AI 助手的输入框")
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
			ui.Text("Enter 发送 · Shift+Enter 换行").Style(shellMutedText)
			ui.Spacer()
			ui.PrimaryButton("发送").Disabled(func() bool { return busy.Get() }).OnClick(send)
		})
	})
}
