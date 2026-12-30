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

// aiAttachmentsEqual says whether two lists of pictures are the same: the
// page holds them in a signal, and a signal only wakes the page when what
// it holds really changed.
func aiAttachmentsEqual(a, b []aiAttachment) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Path != b[i].Path {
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
