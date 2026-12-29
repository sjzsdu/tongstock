package aisession

import "github.com/sjzsdu/tongstock/internal/llm"

// fromLLMToolCalls turns the tool calls the provider reported into the
// domain's own: the provider's shape is the transport, this one is what
// the conversation keeps.
func fromLLMToolCalls(calls []llm.ToolCall) []ToolCall {
	if len(calls) == 0 {
		return nil
	}
	out := make([]ToolCall, 0, len(calls))
	for _, call := range calls {
		converted := ToolCall{
			ID:        call.ID,
			Name:      call.Name,
			Arguments: string(call.Arguments),
			Status:    ToolStatusRunning,
		}
		if converted.ID == "" {
			converted.ID = newMessageID()
		}
		out = append(out, converted)
	}
	return out
}
