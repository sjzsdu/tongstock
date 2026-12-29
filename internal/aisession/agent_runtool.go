package aisession

import (
	"context"
	"fmt"
	"time"
)

// runTool runs one tool call and says how it went.
//
// A call that removes something asks first: the call is announced as
// waiting, the approver is asked, and only an approval lets it run. The
// announcement happens before the approval, so the user sees what is
// being asked while the assistant waits for the answer.
func (a *Agent) runTool(ctx context.Context, call ToolCall, emit func(Event)) ToolCall {
	call.Status = ToolStatusRunning
	call.StartedAt = time.Now()
	if call.Title == "" {
		call.Title = call.Name
	}

	tool, ok := a.Catalog.Get(call.Name)
	if !ok {
		return a.failTool(call, fmt.Sprintf("没有名为 %s 的工具", call.Name), emit)
	}
	call.Title = tool.Title

	args, err := decodeArgs(call.Arguments)
	if err != nil {
		return a.failTool(call, "工具参数不是合法的 JSON："+err.Error(), emit)
	}

	if tool.Permission == PermDestructive {
		// The call waits: the user is told what is about to happen
		// before it happens.
		call.Status = ToolStatusNeedsConfirm
		call.Detail = toolDetail(tool, args)
		if emit != nil {
			emit(Event{Kind: EventToolStart, Call: call})
		}
		approved, err := a.approved(ctx, call)
		if err != nil {
			return a.failTool(call, err.Error(), emit)
		}
		if !approved {
			call.Status = ToolStatusRejected
			call.Result = "用户没有确认这个操作，已跳过。"
			call.FinishedAt = time.Now()
			if emit != nil {
				emit(Event{Kind: EventToolDone, Call: call})
			}
			return call
		}
		call.Status = ToolStatusRunning
	} else if call.Detail == "" {
		call.Detail = toolDetail(tool, args)
	}
	if emit != nil {
		emit(Event{Kind: EventToolStart, Call: call})
	}

	out, err := tool.Handler(Context{Ctx: ctx, SessionID: a.Session.ID, Args: args}, args)
	call.FinishedAt = time.Now()
	if err != nil {
		return a.failTool(call, err.Error(), emit)
	}
	call.Status = ToolStatusDone
	call.Result = out.Summary
	if emit != nil {
		emit(Event{Kind: EventToolDone, Call: call})
	}
	return call
}

// failTool ends a call that could not run, saying why.
func (a *Agent) failTool(call ToolCall, reason string, emit func(Event)) ToolCall {
	call.Status = ToolStatusFailed
	call.Error = reason
	call.FinishedAt = time.Now()
	if emit != nil {
		emit(Event{Kind: EventToolDone, Call: call})
	}
	return call
}
