package aisession

import (
	"fmt"
	"sync"
	"time"
)

// messageCounter makes the ids of the messages unique inside the process.
var messageCounter struct {
	sync.Mutex
	n int
}

// newMessageID makes the id of one message.
func newMessageID() string {
	messageCounter.Lock()
	messageCounter.n++
	n := messageCounter.n
	messageCounter.Unlock()
	return fmt.Sprintf("msg-%d-%d", time.Now().UnixNano(), n)
}
