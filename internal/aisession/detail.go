package aisession

import (
	"fmt"
	"strings"
)

// toolDetail is the one line that tells the user what a call is about,
// in the terms the call's own arguments use: the code, the name, the
// group. It is what the card in the conversation shows above the result.
func toolDetail(tool Tool, args map[string]any) string {
	parts := make([]string, 0, 3)
	for _, key := range []string{"code", "pool", "group", "date", "query", "name"} {
		value := strings.TrimSpace(argString(args, key))
		if value == "" {
			continue
		}
		switch key {
		case "code":
			parts = append(parts, value)
		case "pool":
			parts = append(parts, "股票池 "+value)
		case "group":
			parts = append(parts, "分组 "+value)
		case "date":
			parts = append(parts, value)
		case "query":
			parts = append(parts, "查找 "+value)
		case "name":
			parts = append(parts, value)
		}
		if len(parts) >= 2 {
			break
		}
	}
	if len(parts) == 0 {
		return tool.Title
	}
	return strings.Join(parts, " · ")
}

// toolCallSummary says what a call was, in one sentence: the title and
// what it was about.
func toolCallSummary(call ToolCall) string {
	detail := strings.TrimSpace(call.Detail)
	if detail == "" {
		return call.Title
	}
	return fmt.Sprintf("%s（%s）", call.Title, detail)
}
