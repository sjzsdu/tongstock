package desktop

// The AI reading panel of a tab.
//
// The reader is looking at numbers they may not know how to read: the
// path of an auction, a set of financial figures. The panel gives them
// one button — 解读这一页 — and the assistant answers about exactly what
// is on the page.
//
// The panel is reusable: every tab hands it the words of what it shows,
// and it does the rest. It never guesses: when the tab has nothing to
// read, the button says so instead of asking the model about nothing.
//
// Every reading opens a conversation of its own, so that the reader can
// go on asking about the same data instead of starting over.

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// aiReading is what one reading says: the text, and how it ended.
type aiReading struct {
	// status is "running" while the model works, "done" when it
	// answered, "failed" when it could not.
	status string
	// text is the reading itself.
	text string
	// errText is why it could not be made.
	errText string
	// model is the model that made it.
	model string
	// sessionID is the conversation the reading was kept in, "" when it
	// was not kept.
	sessionID string
}

// aiReadState is the state of one reading.
//
// The reading is read by the page's thread and written by the goroutine
// it runs on, so the value keeps a lock of its own: the page never sees
// a half-written reading.
//
// The revision is what wakes the page. Only the page's own thread
// writes it, because the page's graph belongs to that thread.
type aiReadState struct {
	mu    sync.Mutex
	value aiReading

	// rev wakes the page when the reading changes.
	rev *ui.Signal[int]
	// post hands the end of a reading to the page's own thread. It is
	// nil when there is no page to hand it to.
	post func(func())
}

// newAIReadState makes the state of one reading.
//
// The window's context is taken while the page is made: the work the
// reading starts later posts back to it, so the page is only ever
// touched by its own thread.
func newAIReadState() *aiReadState {
	state := &aiReadState{rev: ui.NewSignal(0)}
	if c := currentContext(); c != nil {
		state.post = func(fn func()) { c.Post(fn) }
	}
	return state
}

// snapshot reads the reading as one whole: the page shows a reading either
// complete or not at all.
func (s *aiReadState) snapshot() aiReading {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.value
}

// set writes the reading as one whole.
func (s *aiReadState) set(value aiReading) {
	s.mu.Lock()
	s.value = value
	s.mu.Unlock()
}

// wake tells the page the reading changed. It runs on the page's own
// thread, where the graph it belongs to lives.
func (s *aiReadState) wake() {
	s.rev.Update(func(n int) int { return n + 1 })
}

// statusOf reads the status of the reading and subscribes the page to
// it: a reading may end long after the page was drawn.
func (s *aiReadState) statusOf() string {
	s.rev.Get()
	return s.snapshot().status
}

// textOf reads the reading itself and subscribes the page to it.
func (s *aiReadState) textOf() string {
	s.rev.Get()
	return s.snapshot().text
}

// errOf reads why the reading could not be made.
func (s *aiReadState) errOf() string {
	s.rev.Get()
	return s.snapshot().errText
}

// modelOf reads which model made the reading.
func (s *aiReadState) modelOf() string {
	s.rev.Get()
	return s.snapshot().model
}

// sessionOf reads which conversation the reading was kept in.
func (s *aiReadState) sessionOf() string {
	s.rev.Get()
	return s.snapshot().sessionID
}

// finish ends the reading: the answer and the failure both land on the
// page's own thread.
func (s *aiReadState) finish(value aiReading) {
	if s.post == nil {
		// No page to wake: the value still lands, under the lock.
		s.set(value)
		return
	}
	s.post(func() {
		s.set(value)
		s.wake()
	})
}

// aiReadStates keeps the reading of every tab: each tab keeps its own,
// so that reading one does not disturb another.
type aiReadStates struct {
	mu    sync.Mutex
	reads map[string]*aiReadState
}

// of returns the state of one tab's reading: the same one every time.
func (a *aiReadStates) of(tab string) *aiReadState {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.reads == nil {
		a.reads = map[string]*aiReadState{}
	}
	state, ok := a.reads[tab]
	if !ok {
		state = newAIReadState()
		a.reads[tab] = state
	}
	return state
}

// aiReadSubject is what a tab hands the panel: the words of what the tab
// shows. An empty subject means the tab has nothing to read.
type aiReadSubject func() string

// aiReadInstruction is what the reader wants to know about it.
type aiReadInstruction func() string

// aiReadRequest is what one tab or page hands the panel.
type aiReadRequest struct {
	// Tab is the name of the tab: each tab keeps its own reading.
	Tab string
	// Label is the text of the button.
	Label string
	// Title is the name of the conversation the reading opens. It is
	// read when the reading starts: a page that shows a different day
	// names the conversation after that day.
	Title func() string
	// Navigate goes to another page of the app: the panel offers to open
	// the conversation of the reading in the AI 助手.
	Navigate func(string)
	// Subject is the words of what the tab shows.
	Subject aiReadSubject
	// Instruction is the question the reading answers.
	Instruction aiReadInstruction
}

// aiInterpretButton draws the button that starts a reading, and the
// reading itself when it is there.
//
// The button is only drawn when the tab has something to read and the
// assistant is able to read it: a button that cannot work is worse than
// no button.
func aiInterpretButton(svc AIInterpretService, req aiReadRequest, states *aiReadStates) {
	if svc == nil {
		return
	}
	state := states.of(req.Tab)
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(8))).Children(func() {
		if why := aiInterpretUnavailable(svc); why != "" {
			// Without a model the button could only fail: the page says
			// why instead of offering it.
			ui.Text(why).Style(shellMutedText)
			return
		}
		ui.Row().Style(style.Of(
			style.Width(style.Fill), style.Gap(shell.Space8),
			style.Align(style.Center), style.Wrap(true),
			// The button sits at the right edge: the page's scroll bar
			// lives there, so it keeps a little room.
			style.PaddingRight(8),
		)).Children(func() {
			ui.Text("看不懂这页？让 AI 解读给你看").Style(shellMutedText)
			ui.Spacer()
			ui.Button(req.Label).
				Disabled(func() bool {
					return state.statusOf() == "running" || strings.TrimSpace(req.Subject()) == ""
				}).
				OnClick(func() { startAIRead(svc, req, state) })
		})
		ui.Show(func() bool {
			return state.statusOf() == "running"
		}, func() {
			ui.Text("AI 正在解读…").Style(shellMutedText)
		})
		ui.Show(func() bool {
			return state.statusOf() == "failed"
		}, func() {
			ui.Text(func() string { return state.errOf() }).Style(shellErrorText)
		})
		ui.Show(func() bool {
			return state.statusOf() == "done"
		}, func() {
			aiReadCard(state, req)
		})
	})
}

// aiReadCard is the reading itself: the assistant's answer, in a card of
// its own so that it reads as the assistant speaking and not as more
// numbers.
func aiReadCard(state *aiReadState, req aiReadRequest) {
	ui.Column().Style(style.Of(
		style.Width(style.Fill),
		style.Background(shell.Surface),
		style.BorderColor(shell.Primary),
		style.BorderWidth(1),
		style.Radius(shell.Radius10),
		style.Padding(14),
		style.Gap(10),
	)).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
			ui.Text("AI 解读").Style(style.Of(
				style.FontSize(shell.FontSizeSection),
				style.FontWeight(style.Bold),
				style.TextColor(shell.Primary),
			))
			ui.Spacer()
			ui.Show(func() bool {
				return state.modelOf() != ""
			}, func() {
				ui.Text(func() string { return state.modelOf() }).Style(shellMutedText)
			})
		})
		// The reading is Markdown, as the assistant writes it. It is read
		// in a scroll of its own: a long answer must not push the page's
		// own content out of the window, nor take the room the page
		// scrolls in.
		ui.ScrollView().Style(style.Of(
			style.Width(style.Fill),
			style.MaxHeight(aiReadMaxHeight),
		)).Children(func() {
			markdownView(state.textOf())
		})
		// The reading is a conversation: the reader may want to ask more
		// about the same data.
		ui.Show(func() bool {
			return state.sessionOf() != "" && req.Navigate != nil
		}, func() {
			ui.Row().Style(style.Of(style.Gap(8), style.Align(style.Center))).Children(func() {
				ui.Button("在 AI 助手里继续问 →").OnClick(func() {
					req.Navigate(shell.AISessionPath(state.sessionOf()))
				})
			})
		})
	})
}

// The room a reading may take on the page.
//
// A reading is a wall of words: the assistant says everything it has to
// say about the tab. Left to itself it grows as long as it likes, and a
// column that grows without a bound squeezes the page's own scrolling
// out of the window — the reader then has no page left to read. So the
// reading is given a room of its own and scrolls inside it, and the page
// keeps the rest.
const (
	// aiReadHeightShare is the part of the window one reading may take:
	// the rest belongs to the page's own content.
	aiReadHeightShare = 0.3
	// aiReadHeightCeiling keeps a tall window from giving the reading
	// more than it needs, and aiReadHeightFloor keeps it readable in a
	// short one.
	aiReadHeightCeiling = 280
	aiReadHeightFloor   = 150
)

// aiReadMaxHeight is the room the reading may take on the page.
//
// It follows the window: a short window leaves the reading less of it,
// so that the page's own content keeps enough room to scroll.
func aiReadMaxHeight() float32 {
	limit := aiReadHeightShare * windowHeight()
	if limit > aiReadHeightCeiling {
		limit = aiReadHeightCeiling
	}
	if limit < aiReadHeightFloor {
		limit = aiReadHeightFloor
	}
	return limit
}

// windowHeight is the height of the window the page shows in, 0 when
// there is no window to ask.
func windowHeight() float32 {
	c := currentContext()
	if c == nil {
		return 0
	}
	return c.Size().Get().Height
}

// startAIRead asks the model to read what the tab shows.
//
// The reading runs on its own goroutine and wakes the page when it ends:
// the reader sees the tab's own data while the assistant works.
func startAIRead(svc AIInterpretService, req aiReadRequest, state *aiReadState) {
	if state.snapshot().status == "running" {
		return
	}
	text := strings.TrimSpace(req.Subject())
	if text == "" {
		return
	}
	state.set(aiReading{status: "running", model: state.snapshot().model})
	state.wake()

	ask := ""
	if req.Instruction != nil {
		ask = req.Instruction()
	}
	title := ""
	if req.Title != nil {
		title = req.Title()
	}
	go func() {
		out, err := svc.AIInterpret(context.Background(), title, text, ask)
		if err != nil {
			state.finish(aiReading{status: "failed", errText: fmt.Sprintf("AI 解读失败：%s", err.Error())})
			return
		}
		state.finish(aiReading{
			status:    "done",
			text:      out.Text,
			model:     out.Model,
			sessionID: out.SessionID,
		})
	}()
}

// aiReadSessionTitle is the name of the conversation a reading opens:
// the stock it is about, and the tab it came from.
func aiReadSessionTitle(code, tab string) string {
	code = strings.TrimSpace(code)
	tab = strings.TrimSpace(tab)
	switch {
	case code == "" && tab == "":
		return "AI 解读"
	case code == "":
		return "解读 · " + tab
	case tab == "":
		return "解读 · " + code
	}
	return "解读 · " + code + " " + tab
}

// aiInterpretUnavailable says why the reading is not there, when the
// assistant cannot read: the model is not configured.
func aiInterpretUnavailable(svc AIInterpretService) string {
	if svc == nil {
		return ""
	}
	aiCheck, ok := svc.(aiConfigChecker)
	if !ok {
		return ""
	}
	cfg := aiCheck.AIConfig()
	if cfg.Available {
		return ""
	}
	return "AI 解读暂不可用：" + cfg.Reason
}

// aiConfigChecker is what the assistant's readiness looks like from the
// page.
type aiConfigChecker interface {
	AIConfig() AIConfig
}
