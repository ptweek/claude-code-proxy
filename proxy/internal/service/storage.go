package service

import (
	"github.com/seifghazi/claude-code-monitor/internal/config"
	"github.com/seifghazi/claude-code-monitor/internal/model"
)

// AgentSession represents a group of requests from a single Agent SDK session
type AgentSession struct {
	AgentSessionID string  `json:"agentSessionId"`
	SdkSource      string  `json:"sdkSource"`
	RequestCount   int     `json:"requestCount"`
	TotalCostUsd   float64 `json:"totalCostUsd"`
	StartTime      string  `json:"startTime"`
	EndTime        string  `json:"endTime"`
}

// SessionTreeNode is a node in the agent→subagent request tree
type SessionTreeNode struct {
	Request  *model.RequestLog `json:"request"`
	Children []*SessionTreeNode `json:"children"`
}

// SessionTree represents the full tree of requests for an agent session
type SessionTree struct {
	SessionID string             `json:"sessionId"`
	Roots     []*SessionTreeNode `json:"roots"`
}

type StorageService interface {
	SaveRequest(request *model.RequestLog) (string, error)
	GetRequests(page, limit int) ([]model.RequestLog, int, error)
	ClearRequests() (int, error)
	UpdateRequestWithGrading(requestID string, grade *model.PromptGrade) error
	UpdateRequestWithResponse(request *model.RequestLog) error
	EnsureDirectoryExists() error
	GetRequestByShortID(shortID string) (*model.RequestLog, string, error)
	GetConfig() *config.StorageConfig
	GetAllRequests(modelFilter string) ([]*model.RequestLog, error)
	GetAllRequestsFiltered(modelFilter, sdkSourceFilter, subagentTypeFilter, agentSessionFilter string) ([]*model.RequestLog, error)
	GetSessions(page, limit int) ([]AgentSession, int, error)
	GetSessionTree(agentSessionID string) (*SessionTree, error)
}
