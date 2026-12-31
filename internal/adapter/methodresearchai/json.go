package methodresearchai

// Reading JSON out of a model's answer. The answer is text first and JSON
// second: it may carry a sentence of explanation, it may wrap the object in
// a code fence, and it may stop in the middle. These helpers find the
// value that is there, and say so when there is none.

import (
	"fmt"
	"regexp"
	"strings"
)

var fenceRe = regexp.MustCompile("(?s)```[a-zA-Z0-9_+-]*\n?(.*?)```")

// extractJSONObject returns the first complete JSON object of an answer.
func extractJSONObject(s string) string { return extractJSONValue(s, '{', '}') }

// extractJSONArray returns the first complete JSON array of an answer.
func extractJSONArray(s string) string { return extractJSONValue(s, '[', ']') }

// extractJSONValue finds a balanced JSON value of the given kind. A fenced
// block wins over the rest of the text: a model that fences its answer
// usually means that answer, and the words around it are commentary.
func extractJSONValue(s string, open, close byte) string {
	if body := fencedBlock(s); body != "" {
		if value := scanJSON(body, open, close); value != "" {
			return value
		}
	}
	return scanJSON(s, open, close)
}

// fencedBlock is the content of the first code fence that holds JSON.
func fencedBlock(s string) string {
	for _, match := range fenceRe.FindAllStringSubmatch(s, -1) {
		body := strings.TrimSpace(match[1])
		if strings.HasPrefix(body, "{") || strings.HasPrefix(body, "[") {
			return body
		}
	}
	return ""
}

// scanJSON returns the balanced value that starts at the first opening
// bracket of its kind. Braces inside strings do not count.
func scanJSON(s string, open, close byte) string {
	start := strings.IndexByte(s, open)
	if start < 0 {
		return ""
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(s); i++ {
		ch := s[i]
		if inString {
			switch {
			case escaped:
				escaped = false
			case ch == 0x5C:
				escaped = true
			case ch == '"':
				inString = false
			}
			continue
		}
		switch ch {
		case '"':
			inString = true
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return s[start : i+1]
			}
		}
	}
	return ""
}

// explainEmptyJSON says why an answer could not be read, in words a reader
// can act on.
func explainEmptyJSON(text string) string {
	trimmed := strings.TrimSpace(text)
	switch {
	case trimmed == "":
		return "模型没有返回任何内容"
	case len(trimmed) > 800:
		return fmt.Sprintf("模型返回了 %d 个字符，但里面没有完整的 JSON 对象（可能被截断）", len([]rune(trimmed)))
	default:
		return "模型返回了文字，但没有 JSON 对象"
	}
}
