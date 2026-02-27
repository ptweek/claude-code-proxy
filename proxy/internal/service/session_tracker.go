package service

import (
	"crypto/sha256"
	"fmt"
	"sync"
	"time"
)

// SessionTracker maintains in-memory state to link parent and child requests
// within Agent SDK sessions. When a response contains a Task tool_use block,
// the current request is registered as a pending parent. The next request
// arriving on the same session is linked as a child.
type SessionTracker struct {
	mu           sync.Mutex
	sessions     map[string]*sessionState // agentSessionID -> state
	fingerprints map[string]string        // fingerprint -> agentSessionID (for auto-sessions)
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

// autoSessionWindow is the max time between requests with the same fingerprint
// to be considered part of the same session.
const autoSessionWindow = 30 * time.Minute

// NewSessionTracker creates a new session tracker and starts background cleanup
func NewSessionTracker() *SessionTracker {
	st := &SessionTracker{
		sessions:     make(map[string]*sessionState),
		fingerprints: make(map[string]string),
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

// ResolveAutoSession returns an existing or new session ID for requests that
// have no explicit agent_session_id but were detected as SDK requests.
// It groups requests by fingerprint (system prompt + tool definitions hash)
// within a time window.
func (st *SessionTracker) ResolveAutoSession(fingerprint string) string {
	if fingerprint == "" {
		return ""
	}

	st.mu.Lock()
	defer st.mu.Unlock()

	// Check if we have an active session for this fingerprint
	if sessionID, ok := st.fingerprints[fingerprint]; ok {
		if state, exists := st.sessions[sessionID]; exists {
			if time.Since(state.LastActivity) < autoSessionWindow {
				return sessionID
			}
			// Session expired — remove the mapping
			delete(st.fingerprints, fingerprint)
		} else {
			delete(st.fingerprints, fingerprint)
		}
	}

	// Create a new auto-session ID
	h := sha256.New()
	h.Write([]byte(fingerprint))
	h.Write([]byte(time.Now().Format(time.RFC3339)))
	sessionID := fmt.Sprintf("auto-%x", h.Sum(nil))[:20]

	st.fingerprints[fingerprint] = sessionID
	st.sessions[sessionID] = &sessionState{
		PendingParents: make(map[string]pendingParent),
		LastActivity:   time.Now(),
	}

	return sessionID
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

	// Clean up stale fingerprint mappings
	for fp, sessionID := range st.fingerprints {
		if _, exists := st.sessions[sessionID]; !exists {
			delete(st.fingerprints, fp)
		}
	}
}
