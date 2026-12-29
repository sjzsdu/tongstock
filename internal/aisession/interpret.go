package aisession

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/llm"
)

// Interpretation is what the assistant said about something the user is
// looking at: the text of the reading, and the model that made it.
type Interpretation struct {
	// Text is the reading itself.
	Text string
	// Model is the model that made it.
	Model string
	// CreatedAt is when the reading was made.
	CreatedAt time.Time
	// SessionID is the conversation the reading was kept in, "" when it
	// was not kept: the user can go on asking about the same data.
	SessionID string
}

// Interpret asks the model to read something and say what it means.
//
// The subject is what the user is looking at — the auction of a stock, its
// financial figures — given as the words the model reads. The instruction
// is what the reader wants to know; when it is empty, the assistant asks
// the general question.
//
// The reading is a single answer: no tools are offered, because the
// subject is already in hand and the model is being asked to explain it,
// not to act.
func (m *Manager) Interpret(ctx context.Context, subject, instruction string) (Interpretation, error) {
	if m == nil {
		return Interpretation{}, errors.New("AI 助手未初始化")
	}
	if m.Provider == nil {
		return Interpretation{}, errors.New("AI 助手未初始化：模型不可用")
	}
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return Interpretation{}, errors.New("没有可解读的内容")
	}
	instruction = strings.TrimSpace(instruction)
	if instruction == "" {
		instruction = "这份数据说明了什么？重点说结论和风险，不要罗列数字。"
	}
	if ctx == nil {
		ctx = context.Background()
	}

	model := m.Model
	req := llm.Request{
		Model: model,
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: interpretationSystemPrompt(m.Agent)},
			{Role: llm.RoleUser, Content: instruction + "\n\n以下是数据：\n" + subject},
		},
	}
	resp, err := m.Provider.Complete(ctx, req)
	if err != nil {
		return Interpretation{}, err
	}
	text := strings.TrimSpace(resp.Text)
	if text == "" {
		return Interpretation{}, errors.New("模型没有返回内容")
	}
	return Interpretation{
		Text:      text,
		Model:     model,
		CreatedAt: time.Now(),
	}, nil
}

// KeepReading saves a reading as a conversation, so that the user can go
// on asking about the same data.
//
// The conversation holds the question and the data that were read, and the
// reading itself: a follow-up question therefore has the data in front of
// the model, instead of only what the user remembers to repeat.
func (m *Manager) KeepReading(ctx context.Context, title, subject, instruction string, reading Interpretation) (string, error) {
	if m == nil || m.Store == nil {
		return "", fmt.Errorf("AI 助手未初始化：会话存储不可用")
	}
	subject = strings.TrimSpace(subject)
	instruction = strings.TrimSpace(instruction)
	if instruction == "" {
		instruction = "这份数据说明了什么？重点说结论和风险，不要罗列数字。"
	}
	now := time.Now()
	session := Session{
		ID:    m.newID("session"),
		Title: strings.TrimSpace(title),
		Agent: m.Agent,
		Model: m.Model,
		Messages: []Message{
			{
				ID:        newMessageID(),
				Role:      RoleUser,
				Content:   instruction + "\n\n以下是数据：\n" + subject,
				CreatedAt: now,
			},
			{
				ID:        newMessageID(),
				Role:      RoleAssistant,
				Content:   reading.Text,
				CreatedAt: now,
			},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if session.Title == "" {
		session.Title = "AI 解读"
	}
	if session.Model == "" {
		session.Model = reading.Model
	}
	if err := m.Store.Save(ctx, session); err != nil {
		return "", err
	}
	return session.ID, nil
}

// interpretationSystemPrompt is what the model reads about the job it is
// doing: it is explaining something the user is looking at, not acting.
func interpretationSystemPrompt(agent string) string {
	prompt := "你是 TongStock 的 AI 助手，正在帮用户读懂他眼前的行情数据。\n" +
		"用户给你的是他正在看的数据本身。请用中文解读它：\n" +
		"- 先给结论：这份数据说明了什么，用户最该注意哪一点。\n" +
		"- 再讲依据：引用数据里的关键数字，说明它们为什么重要。\n" +
		"- 不要罗列全部数字，不要重复数据本身，不要编造数据里没有的东西。\n" +
		"- 数据不足时明说缺什么，不要猜。\n" +
		"- 回答控制在 5 段以内，每段一个要点。"
	if agent != "" {
		prompt += "\n当前使用的智能体是 " + agent + "。"
	}
	return prompt
}

// interpretError says what went wrong with a reading, in the words the
// page shows.
func interpretError(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("AI 解读失败：%s", err.Error())
}
