package aisession

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/sjzsdu/tongstock/internal/llm"
)

// Manager owns the sessions of the assistant: it makes them, loads them,
// saves them, and runs the turns of one of them.
type Manager struct {
	// Store keeps the conversations.
	Store Store
	// Catalog holds the tools the assistant may call.
	Catalog *Catalog
	// Provider is the model the assistant asks.
	Provider llm.Provider
	// Approver decides the destructive calls.
	Approver Approver
	// Model is the model to ask. Empty uses the provider's own default.
	Model string
	// Agent is the agent definition that serves the sessions.
	Agent string
	// ImageLoader reads the bytes of a picture a message carries, so that
	// the model sees what the user gave it.
	ImageLoader func(path string) (llm.Image, error)

	mu      sync.Mutex
	counter int
}

// NewManager makes a manager over a store, a catalog and a provider.
func NewManager(store Store, catalog *Catalog, provider llm.Provider) *Manager {
	return &Manager{Store: store, Catalog: catalog, Provider: provider}
}

// Session makes a new session and keeps it.
func (m *Manager) Session(ctx context.Context, title string) (Session, error) {
	if m == nil || m.Store == nil {
		return Session{}, fmt.Errorf("AI 助手未初始化：会话存储不可用")
	}
	now := time.Now()
	session := Session{
		ID:        m.newID("session"),
		Title:     strings.TrimSpace(title),
		Agent:     m.Agent,
		Model:     m.Model,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if session.Title == "" {
		session.Title = "新会话"
	}
	if err := m.Store.Save(ctx, session); err != nil {
		return Session{}, err
	}
	return session, nil
}

// Load reads one session back.
func (m *Manager) Load(ctx context.Context, id string) (Session, error) {
	if m == nil || m.Store == nil {
		return Session{}, fmt.Errorf("AI 助手未初始化：会话存储不可用")
	}
	return m.Store.Load(ctx, id)
}

// List returns the sessions, newest first.
func (m *Manager) List(ctx context.Context) ([]Session, error) {
	if m == nil || m.Store == nil {
		return nil, fmt.Errorf("AI 助手未初始化：会话存储不可用")
	}
	return m.Store.List(ctx)
}

// Delete removes one session.
func (m *Manager) Delete(ctx context.Context, id string) error {
	if m == nil || m.Store == nil {
		return fmt.Errorf("AI 助手未初始化：会话存储不可用")
	}
	return m.Store.Delete(ctx, id)
}

// Turn runs one turn of a session and keeps what it produced.
//
// The session's title follows its first message, so a list of sessions
// reads as a list of what the user asked. The turn's messages are written
// back to the store before the turn returns, so a session that is closed
// and opened again still holds the conversation.
func (m *Manager) Turn(ctx context.Context, session Session, userText string, emit func(Event), images ...string) (TurnResult, error) {
	if m == nil {
		return TurnResult{}, fmt.Errorf("AI 助手未初始化")
	}
	if m.Provider == nil {
		return TurnResult{}, fmt.Errorf("AI 助手未初始化：模型不可用")
	}
	userText = strings.TrimSpace(userText)
	if userText == "" {
		return TurnResult{}, fmt.Errorf("请先输入内容")
	}
	agent := &Agent{
		Provider:    m.Provider,
		Catalog:     m.Catalog,
		Approver:    m.Approver,
		Model:       m.Model,
		Session:     session,
		ImageLoader: m.ImageLoader,
	}
	result, err := agent.Run(ctx, userText, emit, images...)
	if err != nil {
		return result, err
	}

	updated := session
	updated.Messages = append(append([]Message{}, session.Messages...), result.Messages...)
	updated.UpdatedAt = time.Now()
	if len(session.Messages) == 0 {
		updated.Title = titleFrom(userText)
	}
	if m.Model != "" {
		updated.Model = m.Model
	}
	if m.Agent != "" {
		updated.Agent = m.Agent
	}
	if m.Store != nil {
		if saveErr := m.Store.Save(ctx, updated); saveErr != nil {
			return result, saveErr
		}
	}
	return result, nil
}

// newID makes an identifier for a session. It is unique inside the
// process: the id carries the clock and a counter.
func (m *Manager) newID(prefix string) string {
	m.mu.Lock()
	m.counter++
	count := m.counter
	m.mu.Unlock()
	return fmt.Sprintf("%s-%d-%d", prefix, time.Now().UnixNano(), count)
}
