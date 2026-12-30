// Package aisession is the domain of TongStock's AI assistant: the
// conversations the user has with it, and the tools it may call to act in
// the app on the user's behalf.
//
// The package owns three things and nothing else:
//
//   - the conversation model: a session, its messages, and the tool calls
//     that happened inside it;
//   - the tool catalog: what the assistant may do, described in the terms
//     the model reads;
//   - the agent loop: ask the model, run the tools it asks for, feed the
//     results back, repeat until it answers.
//
// The package holds no storage and no UI. A session is persisted by a
// Store the caller injects, and the tools are carried by an Executor the
// caller injects, so the same assistant runs in the desktop app, in the
// CLI, or in a test without any of them.
//
// Unlike internal/ai_tools — which is deliberately read-only and exists
// for the research agents — the tools here may write. They are the
// everyday actions of the app: adding a stock to the watchlist, adding one
// to the daily review, creating a stock pool. Every write goes through the
// caller's Executor, which owns the app's write lock; the assistant never
// touches storage itself.
package aisession

import (
	"time"
)

// Role is who wrote a message.
type Role string

const (
	// RoleUser is what the user typed.
	RoleUser Role = "user"
	// RoleAssistant is what the model answered.
	RoleAssistant Role = "assistant"
	// RoleTool is the result of one tool call. It is a message of the
	// conversation, because the model reads it as one.
	RoleTool Role = "tool"
)

// ToolStatus is how a tool call ended.
type ToolStatus string

const (
	// ToolStatusRunning is the call the model asked for and the assistant
	// has not answered yet.
	ToolStatusRunning ToolStatus = "running"
	// ToolStatusDone is the call that succeeded.
	ToolStatusDone ToolStatus = "done"
	// ToolStatusFailed is the call that failed; the reason is in the
	// result.
	ToolStatusFailed ToolStatus = "failed"
	// ToolStatusRejected is the call the user refused to let happen.
	ToolStatusRejected ToolStatus = "rejected"
	// ToolStatusNeedsConfirm is the call that waits for the user's word
	// before it runs.
	ToolStatusNeedsConfirm ToolStatus = "needs_confirm"
)

// Message is one turn of a conversation.
type Message struct {
	// ID identifies the message inside its session.
	ID string `json:"id"`
	// Role is who wrote it.
	Role Role `json:"role"`
	// Content is the text of the message: what the user typed, what the
	// model answered, or what the tool returned.
	Content string `json:"content"`
	// Images are the pictures the user gave with this message: the paths
	// of the files they were saved in, so that a conversation opened
	// again still shows them and the model still sees them.
	Images []string `json:"images,omitempty"`
	// ToolCalls are the tool calls the assistant made inside this
	// message. They are set on the assistant's messages only.
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`
	// CreatedAt is when the message was written.
	CreatedAt time.Time `json:"created_at"`
}

// ToolCall is one call the assistant made, and what came of it.
type ToolCall struct {
	// ID is the call's own identifier: the model's id, or one this
	// package gave it.
	ID string `json:"id"`
	// Name is the tool that was called.
	Name string `json:"name"`
	// Arguments are the raw JSON the model sent.
	Arguments string `json:"arguments,omitempty"`
	// Status is how the call ended.
	Status ToolStatus `json:"status"`
	// Result is what the tool returned: a short, human-readable sentence.
	Result string `json:"result,omitempty"`
	// Error is why the call failed, "" when it did not.
	Error string `json:"error,omitempty"`
	// Title is the short name of the action the user sees, e.g.
	// "加入自选股".
	Title string `json:"title,omitempty"`
	// Detail describes the action in the user's terms, e.g.
	// "600519 贵州茅台 → 自选股 / 核心池".
	Detail string `json:"detail,omitempty"`
	// StartedAt is when the call began.
	StartedAt time.Time `json:"started_at"`
	// FinishedAt is when it ended.
	FinishedAt time.Time `json:"finished_at,omitempty"`
}

// Session is one conversation with the assistant.
type Session struct {
	// ID identifies the session.
	ID string `json:"id"`
	// Title is the name the session shows, taken from the first thing the
	// user said.
	Title string `json:"title"`
	// Agent is the agent definition that serves the session.
	Agent string `json:"agent,omitempty"`
	// Model is the model that answered last.
	Model string `json:"model,omitempty"`
	// Messages are the turns of the conversation, oldest first.
	Messages []Message `json:"messages,omitempty"`
	// CreatedAt is when the session began.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is when it last changed.
	UpdatedAt time.Time `json:"updated_at"`
}

// LastUserMessage returns the text of the last message the user wrote, ""
// when there is none.
func (s Session) LastUserMessage() string {
	for i := len(s.Messages) - 1; i >= 0; i-- {
		if s.Messages[i].Role == RoleUser {
			return s.Messages[i].Content
		}
	}
	return ""
}

// titleFrom derives a session's title from what the user said first: the
// first line, trimmed to a length a sidebar entry can hold.
func titleFrom(text string) string {
	title := ""
	for _, r := range text {
		if r == '\n' || r == '\r' {
			break
		}
		title += string(r)
	}
	title = trimSpace(title)
	const max = 24
	runes := []rune(title)
	if len(runes) > max {
		return string(runes[:max]) + "…"
	}
	return title
}

// trimSpace removes the spaces at both ends of a string.
func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && isSpace(s[start]) {
		start++
	}
	for end > start && isSpace(s[end-1]) {
		end--
	}
	return s[start:end]
}

// isSpace reports whether a byte is a space. Only ASCII spaces are
// trimmed: a Chinese ideographic space is part of the text.
func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}
