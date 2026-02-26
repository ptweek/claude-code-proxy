package service

import (
	"sync"
	"time"
)

// SessionTracker maintains in-memory state to link parent and child requests
// within Agent SDK sessions. When a response contains a Task tool_use block,
// the current request is registered as a pending parent. The next request
// arriving on the same session is linked as a child.
type SessionTracker struct {
	mu       sync.Mutex
	sessions map[string]*sessionState // agentSessionID -> state
}

type sessionState struct {
	LastRequestID  string
	PendingParents map[string]pendingParent // subagentType -> parent info
	LastActivity   time.Time
}

type pendingParent struct {
	RequestID string
	CreatedAt time.Time
}

// NewSessionTracker creates a new session tracker and starts background cleanup
func NewSessionTracker() *SessionTracker {
	st := &SessionTracker{
		sessions: make(map[string]*sessionState),
	}

	// Periodic cleanup of stale sessions (older than 1 hour)
	go func() {
		ticker := time.NewTicker(10 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			st.cleanup()
		}
	}()

	return st
}

// RegisterRequest records that a request was made in a session.
// Returns the parent request ID if this request matches a pending parent.
func (st *SessionTracker) RegisterRequest(agentSessionID, requestID, subagentType string) string {
	if agentSessionID == "" {
		return ""
	}

	st.mu.Lock()
	defer st.mu.Unlock()

	state, exists := st.sessions[agentSessionID]
	if !exists {
		state = &sessionState{
			PendingParents: make(map[string]pendingParent),
		}
		st.sessions[agentSessionID] = state
	}

	state.LastRequestID = requestID
	state.LastActivity = time.Now()

	// Check if this request matches a pending parent's expected child
	var parentRequestID string
	if subagentType != "" {
		if parent, ok := state.PendingParents[subagentType]; ok {
			parentRequestID = parent.RequestID
			delete(state.PendingParents, subagentType)
		}
	}

	return parentRequestID
}

// RegisterPendingParent records that the given request spawned a subagent
// via the Task tool, so the next request with the matching subagent type
// should be linked as a child.
func (st *SessionTracker) RegisterPendingParent(agentSessionID, requestID, subagentType string) {
	if agentSessionID == "" || subagentType == "" {
		return
	}

	st.mu.Lock()
	defer st.mu.Unlock()

	state, exists := st.sessions[agentSessionID]
	if !exists {
		state = &sessionState{
			PendingParents: make(map[string]pendingParent),
		}
		st.sessions[agentSessionID] = state
	}

	state.PendingParents[subagentType] = pendingParent{
		RequestID: requestID,
		CreatedAt: time.Now(),
	}
	state.LastActivity = time.Now()
}

func (st *SessionTracker) cleanup() {
	st.mu.Lock()
	defer st.mu.Unlock()

	cutoff := time.Now().Add(-1 * time.Hour)
	for id, state := range st.sessions {
		if state.LastActivity.Before(cutoff) {
			delete(st.sessions, id)
		}
	}
}
