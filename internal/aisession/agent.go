package aisession

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/llm"
)

// maxToolRounds bounds how many times the assistant may call tools before
// it has to answer. A model that keeps calling tools without answering is
// stopped here, and the user is told what happened.
const maxToolRounds = 8

// Approver decides whether a destructive call may run.
//
// It is asked only for calls that remove something. A call that waits for
// the user's word gets the answer the user gave: true runs it, false
// refuses it, and an error stops the round.
type Approver func(ctx context.Context, call ToolCall) (bool, error)

// Event is one thing that happens during a turn. The caller watches them
// to keep the interface alive: the text as it arrives, the tool calls as
// they start and end.
type Event struct {
	// Kind is what happened.
	Kind EventKind
	// Text is the text the assistant produced so far.
	Text string
	// Call is the tool call the event is about.
	Call ToolCall
	// Err is why the turn failed, when it did.
	Err error
}

// EventKind says what an event is about.
type EventKind string

const (
	// EventText is a piece of the assistant's answer.
	EventText EventKind = "text"
	// EventToolStart is a tool call that began.
	EventToolStart EventKind = "tool_start"
	// EventToolDone is a tool call that ended.
	EventToolDone EventKind = "tool_done"
	// EventDone is the turn's end.
	EventDone EventKind = "done"
	// EventError is a failure of the turn.
	EventError EventKind = "error"
)

// Agent runs one conversation: it asks the model, runs the tools the
// model asks for, feeds the results back, and repeats until the model
// answers.
//
// The agent owns no state beyond the turn it is running: the conversation
// itself lives in the session, which the store keeps.
type Agent struct {
	// Provider is the model the agent asks.
	Provider llm.Provider
	// Catalog holds the tools the assistant may call.
	Catalog *Catalog
	// Approver decides the destructive calls. When it is nil, a
	// destructive call is refused: the agent never removes anything the
	// user did not agree to.
	Approver Approver
	// Model is the model to ask. Empty uses the provider's own default.
	Model string
	// Session is the conversation the turn belongs to.
	Session Session
	// ImageLoader reads the bytes of a picture a message carries. It is
	// what lets the model see a picture the user gave: without it, the
	// words are read and the pictures are not.
	ImageLoader func(path string) (llm.Image, error)
	// MaxRounds bounds the tool rounds of one turn. Zero keeps the
	// package default.
	MaxRounds int
}

// TurnResult is what one turn of the conversation produced.
type TurnResult struct {
	// Text is the assistant's answer.
	Text string
	// Messages are the messages the turn added to the session.
	Messages []Message
	// Calls are the tool calls the turn made.
	Calls []ToolCall
	// Err is why the turn failed, when it did.
	Err error
}

// Run asks the model about the user's message and runs what it asks for.
//
// The session is not changed: the caller keeps the messages the turn
// produced and saves them. That keeps the caller in charge of when a
// conversation is written, and lets it show the tool calls as they
// happen.
func (a *Agent) Run(ctx context.Context, userText string, emit func(Event), images ...string) (TurnResult, error) {
	result := TurnResult{}
	if a == nil || a.Provider == nil {
		return result, errors.New("AI 助手未初始化：模型不可用")
	}
	if a.Catalog == nil {
		return result, errors.New("AI 助手未初始化：没有可用的工具")
	}
	userText = strings.TrimSpace(userText)
	if userText == "" {
		return result, errors.New("请先输入内容")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	userMessage := Message{
		ID:        newMessageID(),
		Role:      RoleUser,
		Content:   userText,
		Images:    images,
		CreatedAt: time.Now(),
	}
	messages := append([]Message{}, a.Session.Messages...)
	messages = append(messages, userMessage)
	result.Messages = append(result.Messages, userMessage)

	rounds := a.MaxRounds
	if rounds <= 0 {
		rounds = maxToolRounds
	}

	for round := 0; round < rounds; round++ {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		answer, calls, err := a.ask(ctx, messages, emit)
		if err != nil {
			return result, err
		}
		assistantMessage := Message{
			ID:        newMessageID(),
			Role:      RoleAssistant,
			Content:   answer,
			CreatedAt: time.Now(),
		}
		if len(calls) > 0 {
			assistantMessage.ToolCalls = calls
		}
		messages = append(messages, assistantMessage)
		result.Messages = append(result.Messages, assistantMessage)

		if len(calls) == 0 {
			result.Text = answer
			result.Calls = append(result.Calls, calls...)
			if emit != nil {
				emit(Event{Kind: EventDone, Text: answer})
			}
			return result, nil
		}

		toolResults := make([]Message, 0, len(calls))
		for _, call := range calls {
			executed := a.runTool(ctx, call, emit)
			result.Calls = append(result.Calls, executed)
			toolResults = append(toolResults, Message{
				ID:        newMessageID(),
				Role:      RoleTool,
				Content:   toolContent(executed),
				CreatedAt: time.Now(),
				ToolCalls: []ToolCall{executed},
			})
		}
		messages = append(messages, toolResults...)
		result.Messages = append(result.Messages, toolResults...)
	}

	// The model kept asking for tools and never answered. The user gets
	// the tool calls that happened and a plain word about the stop.
	stopped := "助手连续调用工具但没有给出结论，这一轮先停在这里。"
	final := Message{
		ID:        newMessageID(),
		Role:      RoleAssistant,
		Content:   stopped,
		CreatedAt: time.Now(),
	}
	result.Messages = append(result.Messages, final)
	result.Text = stopped
	if emit != nil {
		emit(Event{Kind: EventDone, Text: stopped})
	}
	return result, nil
}

// ask asks the model once and returns what it said and what it wants
// called.
func (a *Agent) ask(ctx context.Context, messages []Message, emit func(Event)) (string, []ToolCall, error) {
	req := llm.Request{
		Messages:  a.llmMessages(messages),
		Model:     a.Model,
		Tools:     a.llmTools(),
		SessionID: a.Session.ID,
	}
	resp, err := a.Provider.Complete(ctx, req)
	if err != nil {
		return "", nil, err
	}
	if resp.Text != "" && emit != nil {
		emit(Event{Kind: EventText, Text: resp.Text})
	}
	return resp.Text, fromLLMToolCalls(resp.ToolCalls), nil
}

// runTool runs one tool call and says how it went.
// approved asks the approver about a destructive call. Without an
// approver the call is refused: the agent removes nothing on its own.
func (a *Agent) approved(ctx context.Context, call ToolCall) (bool, error) {
	if a.Approver == nil {
		return false, nil
	}
	return a.Approver(ctx, call)
}

// llmMessages turns the conversation into the messages the model reads.
func (a *Agent) llmMessages(messages []Message) []llm.Message {
	out := make([]llm.Message, 0, len(messages)+1)
	out = append(out, llm.Message{Role: llm.RoleSystem, Content: systemPrompt(a.Catalog)})
	for _, message := range messages {
		switch message.Role {
		case RoleUser:
			converted := llm.Message{Role: llm.RoleUser, Content: message.Content}
			converted.Images = a.images(message.Images)
			out = append(out, converted)
		case RoleAssistant:
			converted := llm.Message{Role: llm.RoleAssistant, Content: message.Content}
			for _, call := range message.ToolCalls {
				converted.ToolCalls = append(converted.ToolCalls, llm.ToolCall{
					ID:        call.ID,
					Name:      call.Name,
					Arguments: json.RawMessage(call.Arguments),
				})
			}
			out = append(out, converted)
		case RoleTool:
			for _, call := range message.ToolCalls {
				out = append(out, llm.Message{
					Role:       llm.RoleTool,
					Content:    toolContent(call),
					ToolCallID: call.ID,
				})
			}
		}
	}
	return out
}

// images reads the pictures a message carries, so that the model sees
// them with the words. A picture that cannot be read is left out: the
// words are still worth reading.
func (a *Agent) images(paths []string) []llm.Image {
	if a == nil || a.ImageLoader == nil || len(paths) == 0 {
		return nil
	}
	out := make([]llm.Image, 0, len(paths))
	for _, path := range paths {
		image, err := a.ImageLoader(path)
		if err != nil || len(image.Data) == 0 {
			continue
		}
		out = append(out, image)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// llmTools turns the catalog into the tools the model may call.
func (a *Agent) llmTools() []llm.ToolDefinition {
	if a.Catalog == nil {
		return nil
	}
	tools := a.Catalog.List()
	out := make([]llm.ToolDefinition, 0, len(tools))
	for _, tool := range tools {
		out = append(out, llm.ToolDefinition{
			Name:        tool.Name,
			Description: tool.Description,
			Parameters:  tool.Parameters,
		})
	}
	return out
}

// toolContent is what the model reads about a call that ended.
func toolContent(call ToolCall) string {
	switch call.Status {
	case ToolStatusDone:
		if call.Result != "" {
			return call.Result
		}
		return "操作已完成。"
	case ToolStatusRejected:
		return call.Result
	case ToolStatusFailed:
		return "操作失败：" + call.Error
	default:
		return "操作状态：" + string(call.Status)
	}
}

// decodeArgs reads the arguments of a call. An empty argument string is
// an empty object: the model may send nothing for a tool that needs
// nothing.
func decodeArgs(raw string) (map[string]any, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return map[string]any{}, nil
	}
	var args map[string]any
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		return nil, err
	}
	if args == nil {
		args = map[string]any{}
	}
	return args, nil
}
