package desktop

// The AI assistant's session management: what the user may do with the
// conversations, and how one turn of a conversation runs.
//
// A turn runs on its own goroutine and reports what happens as it
// happens: the text as the model writes it, the tool calls as they start
// and end. The page follows that channel, so the user sees the work
// rather than a spinner.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/sjzsdu/tongstock/internal/aisession"
	"github.com/sjzsdu/tongstock/pkg/storage"
)

// aiSessionTimeout bounds one turn of a conversation.
const aiSessionTimeout = 3 * time.Minute

// aiManager builds the manager of the sessions: the catalog of the
// tools, the model and the store.
func (f *Facade) aiManager() (*aisession.Manager, error) {
	if f == nil || f.cfg == nil {
		return nil, errors.New("AI 助手未初始化：配置不可用")
	}
	provider, err := f.aiProvider()
	if err != nil {
		return nil, err
	}
	store := f.aiStore()
	manager := aisession.NewManager(store, f.aiToolCatalog(), provider)
	// The pictures the user gave are read from the app's own folder,
	// so that the model sees what the user attached.
	manager.ImageLoader = readAttachment
	manager.Model = strings.TrimSpace(f.cfg.Agent.Model)
	manager.Agent = strings.TrimSpace(f.cfg.Agent.Defaults.Chat)
	if manager.Agent == "" {
		manager.Agent = strings.TrimSpace(f.cfg.Agent.Agent)
	}
	manager.Approver = f.aiApprover()
	return manager, nil
}

// aiStore is where the conversations are kept. The table that holds them
// is the one the chat transcripts already use; the assistant's sessions
// carry the agent's name in it.
func (f *Facade) aiStore() aisession.Store {
	if f != nil && f.aiSessionOverride != nil {
		return f.aiSessionOverride
	}
	if f == nil || f.engine == nil || f.engine.Storage == nil {
		return aisession.NewMemoryStore()
	}
	return &aiSessionStore{storage: f.engine.Storage}
}

// aiApprover decides the destructive calls. The assistant asks for the
// user's word through the page, which shows the call and waits for an
// answer; without a page to ask, the call is refused.
func (f *Facade) aiApprover() aisession.Approver {
	return func(ctx context.Context, call aisession.ToolCall) (bool, error) {
		approver := f.aiApproverHolder.get()
		if approver == nil {
			return false, nil
		}
		return approver.ApproveAICall(ctx, call)
	}
}

// aiCallApprover is what the page implements to let the user answer a
// destructive call.
type aiCallApprover interface {
	ApproveAICall(ctx context.Context, call aisession.ToolCall) (bool, error)
}

// aiPending is the page's approver, set when the assistant page is
// mounted.
type aiPendingHolder struct {
	mu    sync.RWMutex
	value aiCallApprover
}

func (h *aiPendingHolder) set(value aiCallApprover) {
	h.mu.Lock()
	h.value = value
	h.mu.Unlock()
}

// get returns the approver the page set, nil when there is none.
func (h *aiPendingHolder) get() aiCallApprover {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.value
}

// AIConfig says whether the assistant may run and what it would use.
func (f *Facade) AIConfig() AIConfig {
	out := AIConfig{}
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
		timeout = aiSessionTimeout
	}
	out.Timeout = timeout.String()
	if out.APIKeyEnv != "" {
		if value, ok := os.LookupEnv(out.APIKeyEnv); ok && strings.TrimSpace(value) != "" {
			out.KeyPresent = true
		}
	}
	switch {
	case !agent.Enabled:
		out.Reason = "AI 助手未启用：请在「配置」里开启 Agent"
	case out.Model == "":
		out.Reason = "尚未配置模型：请在「配置」里填写模型名"
	case out.APIKeyEnv == "":
		out.Reason = "尚未配置模型密钥：请在「配置」里填写 API Key 环境变量名"
	case !out.KeyPresent:
		out.Reason = fmt.Sprintf("需要先配置模型：环境变量 %s 未设置或为空", out.APIKeyEnv)
	}
	out.Available = out.Reason == ""
	return out
}

// AIAvailable says whether the assistant may act on the user's data.
func (f *Facade) AIAvailable() bool {
	return f.AIConfig().Available
}

// AISessions returns the conversations, newest first.
func (f *Facade) AISessions(ctx context.Context) ([]AISessionView, error) {
	manager, err := f.aiManager()
	if err != nil {
		return nil, err
	}
	sessions, err := manager.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AISessionView, 0, len(sessions))
	for _, session := range sessions {
		out = append(out, aiSessionView(session))
	}
	return out, nil
}

// AISession reads one conversation back.
func (f *Facade) AISession(ctx context.Context, id string) (AISessionView, error) {
	manager, err := f.aiManager()
	if err != nil {
		return AISessionView{}, err
	}
	session, err := manager.Load(ctx, id)
	if err != nil {
		return AISessionView{}, err
	}
	return aiSessionView(session), nil
}

// AIStartSession makes a new conversation.
func (f *Facade) AIStartSession(ctx context.Context, title string) (AISessionView, error) {
	manager, err := f.aiManager()
	if err != nil {
		return AISessionView{}, err
	}
	session, err := manager.Session(ctx, title)
	if err != nil {
		return AISessionView{}, err
	}
	return aiSessionView(session), nil
}

// AIDeleteSession removes a conversation.
func (f *Facade) AIDeleteSession(ctx context.Context, id string) error {
	manager, err := f.aiManager()
	if err != nil {
		return err
	}
	return manager.Delete(ctx, id)
}

// AISend runs one turn of a conversation.
//
// The channel it returns carries what happens as it happens, and closes
// when the turn ends. A turn that cannot start says why in an error
// event and closes the channel right away.
func (f *Facade) AISend(ctx context.Context, id, text string, images []string) (<-chan AIEvent, error) {
	manager, err := f.aiManager()
	if err != nil {
		return nil, err
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errors.New("请先输入内容")
	}
	session, err := manager.Load(ctx, id)
	if err != nil {
		return nil, err
	}
	events := make(chan AIEvent, 64)
	go func() {
		defer close(events)
		turnCtx, cancel := context.WithTimeout(ctx, aiSessionTimeout)
		defer cancel()

		emit := func(event aisession.Event) {
			out := AIEvent{}
			switch event.Kind {
			case aisession.EventText:
				out.Kind = AIEventText
				out.Text = event.Text
			case aisession.EventToolStart, aisession.EventToolDone:
				out.Kind = AIEventTool
				out.Call = aiSessionCall(event.Call)
				if event.Call.Status == aisession.ToolStatusNeedsConfirm {
					out.Kind = AIEventConfirm
				}
			case aisession.EventDone:
				out.Kind = AIEventDone
				out.Text = event.Text
			case aisession.EventError:
				out.Kind = AIEventErr
				if event.Err != nil {
					out.Err = event.Err.Error()
				}
			default:
				return
			}
			select {
			case events <- out:
			case <-turnCtx.Done():
			}
		}
		result, err := manager.Turn(turnCtx, session, text, emit, images...)
		if err != nil {
			select {
			case events <- AIEvent{Kind: AIEventErr, Err: err.Error()}:
			default:
			}
			return
		}
		select {
		case events <- AIEvent{Kind: AIEventDone, Text: result.Text}:
		default:
		}
	}()
	return events, nil
}

// aiSessionView turns a session into what the page shows.
func aiSessionView(session aisession.Session) AISessionView {
	out := AISessionView{
		ID:        session.ID,
		Title:     session.Title,
		Agent:     session.Agent,
		Model:     session.Model,
		CreatedAt: session.CreatedAt,
		UpdatedAt: session.UpdatedAt,
	}
	for _, message := range session.Messages {
		converted := AISessionMessage{
			ID:      message.ID,
			Role:    string(message.Role),
			Content: message.Content,
			Images:  message.Images,
		}
		for _, call := range message.ToolCalls {
			converted.Calls = append(converted.Calls, aiSessionCall(call))
		}
		out.Messages = append(out.Messages, converted)
	}
	return out
}

// aiSessionCall turns a tool call into what the page shows.
func aiSessionCall(call aisession.ToolCall) AISessionCall {
	return AISessionCall{
		ID:     call.ID,
		Name:   call.Name,
		Title:  call.Title,
		Detail: call.Detail,
		Status: string(call.Status),
		Result: call.Result,
		Error:  call.Error,
	}
}

// aiSessionStore keeps the conversations in the app's own database. The
// table is the one the chat transcripts use; the assistant's sessions
// carry their agent's name in the agent column.
type aiSessionStore struct {
	storage *storage.Storage
}

// Save writes the session and everything in it.
func (s *aiSessionStore) Save(ctx context.Context, session aisession.Session) error {
	if s == nil || s.storage == nil {
		return errors.New("会话存储不可用")
	}
	raw, err := aisession.EncodeSession(session)
	if err != nil {
		return err
	}
	_, err = s.storage.DB().ExecContext(ctx, `
INSERT INTO chat_sessions(id, stock_code, agent, updated_at, data)
VALUES(?,?,?,?,?)
ON CONFLICT(id) DO UPDATE SET agent=excluded.agent, updated_at=excluded.updated_at, data=excluded.data`,
		session.ID, "", session.Agent, session.UpdatedAt.Unix(), string(raw))
	if err != nil {
		return fmt.Errorf("保存会话失败: %w", err)
	}
	return nil
}

// Load reads one session back.
func (s *aiSessionStore) Load(ctx context.Context, id string) (aisession.Session, error) {
	if s == nil || s.storage == nil {
		return aisession.Session{}, errors.New("会话存储不可用")
	}
	var raw string
	err := s.storage.DB().QueryRowContext(ctx,
		`SELECT data FROM chat_sessions WHERE id = ?`, id).Scan(&raw)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return aisession.Session{}, fmt.Errorf("%w: %s", aisession.ErrNotFound, id)
		}
		return aisession.Session{}, fmt.Errorf("读取会话失败: %w", err)
	}
	return aisession.DecodeSession([]byte(raw))
}

// List returns the sessions, newest first.
func (s *aiSessionStore) List(ctx context.Context) ([]aisession.Session, error) {
	if s == nil || s.storage == nil {
		return nil, errors.New("会话存储不可用")
	}
	rows, err := s.storage.DB().QueryContext(ctx,
		`SELECT data FROM chat_sessions WHERE agent LIKE 'assistant%' OR stock_code = '' ORDER BY updated_at DESC`)
	if err != nil {
		return nil, fmt.Errorf("读取会话列表失败: %w", err)
	}
	defer rows.Close()
	out := make([]aisession.Session, 0)
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, fmt.Errorf("读取会话列表失败: %w", err)
		}
		session, err := aisession.DecodeSession([]byte(raw))
		if err != nil {
			continue
		}
		out = append(out, session)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("读取会话列表失败: %w", err)
	}
	return out, nil
}

// Delete removes one session.
func (s *aiSessionStore) Delete(ctx context.Context, id string) error {
	if s == nil || s.storage == nil {
		return errors.New("会话存储不可用")
	}
	if _, err := s.storage.DB().ExecContext(ctx, `DELETE FROM chat_sessions WHERE id = ?`, id); err != nil {
		return fmt.Errorf("删除会话失败: %w", err)
	}
	return nil
}

// aiLogError records a failure of the assistant that the user cannot act
// on: it must not break the page.
func aiLogError(what string, err error) {
	if err != nil {
		log.Printf("AI 助手%s失败：%v", what, err)
	}
}
