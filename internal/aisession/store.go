package aisession

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// Store keeps the conversations of the assistant.
//
// The store is the caller's: this package defines what it needs and the
// caller supplies it — a SQLite table, a file, a memory in a test. The
// interface is small on purpose, so that storing a session is a matter of
// writing one document and reading it back.
type Store interface {
	// Save writes the session and everything in it.
	Save(ctx context.Context, session Session) error
	// Load reads one session by its id.
	Load(ctx context.Context, id string) (Session, error)
	// List returns the sessions, newest first.
	List(ctx context.Context) ([]Session, error)
	// Delete removes one session.
	Delete(ctx context.Context, id string) error
}

// ErrNotFound reports that a session does not exist.
var ErrNotFound = fmt.Errorf("session not found")

// MemoryStore keeps the sessions in memory. It is what a test uses and
// what a caller that does not want to persist anything uses.
type MemoryStore struct {
	mu       sync.RWMutex
	sessions map[string]Session
}

// NewMemoryStore makes an empty in-memory store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{sessions: map[string]Session{}}
}

// Save writes the session and everything in it.
func (m *MemoryStore) Save(_ context.Context, session Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	stored := cloneSession(session)
	if stored.UpdatedAt.IsZero() {
		stored.UpdatedAt = time.Now()
	}
	m.sessions[stored.ID] = stored
	return nil
}

// Load reads one session by its id.
func (m *MemoryStore) Load(_ context.Context, id string) (Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	session, ok := m.sessions[strings.TrimSpace(id)]
	if !ok {
		return Session{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return cloneSession(session), nil
}

// List returns the sessions, newest first.
func (m *MemoryStore) List(_ context.Context) ([]Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Session, 0, len(m.sessions))
	for _, session := range m.sessions {
		out = append(out, cloneSession(session))
	}
	sortSessions(out)
	return out, nil
}

// Delete removes one session.
func (m *MemoryStore) Delete(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, strings.TrimSpace(id))
	return nil
}

// cloneSession copies a session and its messages, so that a caller cannot
// change what the store holds.
func cloneSession(session Session) Session {
	out := session
	out.Messages = make([]Message, len(session.Messages))
	copy(out.Messages, session.Messages)
	for i := range out.Messages {
		calls := out.Messages[i].ToolCalls
		if len(calls) == 0 {
			continue
		}
		out.Messages[i].ToolCalls = make([]ToolCall, len(calls))
		copy(out.Messages[i].ToolCalls, calls)
	}
	return out
}

// sortSessions puts the newest session first, and sessions with the same
// time in a stable order by their id.
func sortSessions(sessions []Session) {
	sort.SliceStable(sessions, func(i, j int) bool {
		if !sessions[i].UpdatedAt.Equal(sessions[j].UpdatedAt) {
			return sessions[i].UpdatedAt.After(sessions[j].UpdatedAt)
		}
		return sessions[i].ID < sessions[j].ID
	})
}

// document is how a session is kept in one place: the session itself and
// the messages, as JSON. It is what a store writes and reads back.
type document struct {
	Session
	Messages []Message `json:"messages"`
}

// encodeSession turns a session into the document a store keeps.
func EncodeSession(session Session) ([]byte, error) {
	return json.Marshal(document{
		Session:  session,
		Messages: session.Messages,
	})
}

// decodeSession reads a session back from a document.
func DecodeSession(raw []byte) (Session, error) {
	var doc document
	if err := json.Unmarshal(raw, &doc); err != nil {
		return Session{}, fmt.Errorf("read session failed: %w", err)
	}
	session := doc.Session
	if len(doc.Messages) > 0 {
		session.Messages = doc.Messages
	}
	return session, nil
}
