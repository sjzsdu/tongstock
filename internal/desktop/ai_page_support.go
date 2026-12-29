package desktop

// The small helpers the AI assistant's page needs: how two lists of
// messages, calls or sessions are the same, so that the page only redraws
// what actually changed.

import (
	"reflect"
)

// aiMessagesEqual says whether two lists of messages are the same. The
// page holds the conversation in a signal, and a signal only wakes the
// page when what it holds really changed.
func aiMessagesEqual(a, b []aiMessage) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Role != b[i].Role || a[i].Content != b[i].Content {
			return false
		}
		if !reflect.DeepEqual(a[i].Calls, b[i].Calls) {
			return false
		}
	}
	return true
}

// aiCallsEqual says whether two lists of tool calls are the same.
func aiCallsEqual(a, b []aiCallState) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Call != b[i].Call {
			return false
		}
		if a[i].Pending != b[i].Pending {
			return false
		}
	}
	return true
}

// aiSessionsEqual says whether two lists of conversations are the same.
func aiSessionsEqual(a, b []AISessionView) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Title != b[i].Title || a[i].UpdatedAt != b[i].UpdatedAt {
			return false
		}
	}
	return true
}
