package task

import (
	"context"
	"sync"
	"time"
)

// State task state (separated from App as an independent singleton)
type State struct {
	mu         sync.Mutex
	running    bool
	stopCh     chan struct{}
	cancelFunc context.CancelFunc // force cancel all HTTP requests
	total      int
	completed  int
	success    int
	failed     int
	results    []map[string]interface{}
	startTime  time.Time
	logs       []string
	logsMu     sync.Mutex
}

var Manager = &State{
	logs: make([]string, 0),
}

// AppendLog appends a log entry, keeping at most 500 entries
func (s *State) AppendLog(msg string) {
	s.logsMu.Lock()
	defer s.logsMu.Unlock()
	s.logs = append(s.logs, msg)
	if len(s.logs) > 500 {
		s.logs = s.logs[len(s.logs)-500:]
	}
}

// GetLogs returns a copy of all current log entries
func (s *State) GetLogs() []string {
	s.logsMu.Lock()
	defer s.logsMu.Unlock()
	logs := make([]string, len(s.logs))
	copy(logs, s.logs)
	return logs
}

// GetStatus returns current concurrency state (structure matches previous GetStatus() map)
func (s *State) GetStatus() map[string]interface{} {
	s.mu.Lock()
	defer s.mu.Unlock()

	elapsed := 0.0
	if s.running && !s.startTime.IsZero() {
		elapsed = time.Since(s.startTime).Seconds()
	}

	return map[string]interface{}{
		"running":   s.running,
		"total":     s.total,
		"completed": s.completed,
		"success":   s.success,
		"failed":    s.failed,
		"elapsed":   elapsed,
	}
}
