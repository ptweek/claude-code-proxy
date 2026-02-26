package service

import (
	"log"
	"net/http"
	"os"
	"testing"

	"github.com/seifghazi/claude-code-monitor/internal/model"
)

func TestSDKDetector_DetectFromUserAgent(t *testing.T) {
	logger := log.New(os.Stdout, "test: ", log.LstdFlags)
	detector := NewSDKDetector(logger)

	tests := []struct {
		name           string
		userAgent      string
		expectedSource string
	}{
		{
			name:           "Python SDK user agent",
			userAgent:      "anthropic-python/0.30.0",
			expectedSource: "agent-sdk-python",
		},
		{
			name:           "TypeScript SDK user agent",
			userAgent:      "anthropic-typescript/0.30.0",
			expectedSource: "agent-sdk-typescript",
		},
		{
			name:           "Node SDK user agent",
			userAgent:      "anthropic-node/0.30.0",
			expectedSource: "agent-sdk-typescript",
		},
		{
			name:           "Claude Code user agent",
			userAgent:      "claude-code/1.0.0",
			expectedSource: "claude-code",
		},
		{
			name:           "Unknown user agent",
			userAgent:      "Mozilla/5.0",
			expectedSource: "claude-code",
		},
		{
			name:           "Empty user agent",
			userAgent:      "",
			expectedSource: "claude-code",
		},
		{
			name:           "Generic agent SDK",
			userAgent:      "claude-agent-sdk/1.0",
			expectedSource: "agent-sdk-python",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			headers := http.Header{}
			headers.Set("User-Agent", tt.userAgent)

			result := detector.DetectSDK(headers, &model.AnthropicRequest{})
			if result.SdkSource != tt.expectedSource {
				t.Errorf("DetectSDK() SdkSource = %q, want %q", result.SdkSource, tt.expectedSource)
			}
		})
	}
}

func TestSDKDetector_ExplicitHeader(t *testing.T) {
	logger := log.New(os.Stdout, "test: ", log.LstdFlags)
	detector := NewSDKDetector(logger)

	headers := http.Header{}
	headers.Set("x-sdk-source", "agent-sdk-typescript")
	headers.Set("User-Agent", "anthropic-python/0.30.0") // should be overridden

	result := detector.DetectSDK(headers, &model.AnthropicRequest{})
	if result.SdkSource != "agent-sdk-typescript" {
		t.Errorf("x-sdk-source header should override User-Agent detection, got %q", result.SdkSource)
	}
}

func TestSDKDetector_AgentSessionID(t *testing.T) {
	logger := log.New(os.Stdout, "test: ", log.LstdFlags)
	detector := NewSDKDetector(logger)

	headers := http.Header{}
	headers.Set("x-agent-session-id", "test-session-123")

	result := detector.DetectSDK(headers, &model.AnthropicRequest{})
	if result.AgentSessionID != "test-session-123" {
		t.Errorf("AgentSessionID = %q, want %q", result.AgentSessionID, "test-session-123")
	}
}

func TestSDKDetector_ToolDefinitionScanning(t *testing.T) {
	logger := log.New(os.Stdout, "test: ", log.LstdFlags)
	detector := NewSDKDetector(logger)

	req := &model.AnthropicRequest{
		Tools: []model.Tool{
			{Name: "Read", Description: "Read a file"},
			{Name: "Task", Description: "Launch a subagent"},
			{Name: "mcp__github__create_issue", Description: "Create a GitHub issue"},
			{Name: "Bash", Description: "Run a command"},
		},
	}

	result := detector.DetectSDK(http.Header{}, req)

	// Should collect all tool names
	if len(result.ToolNames) < 4 {
		t.Errorf("Expected at least 4 tool names, got %d", len(result.ToolNames))
	}

	// Check that tool names include expected values
	toolNameSet := make(map[string]bool)
	for _, name := range result.ToolNames {
		toolNameSet[name] = true
	}

	for _, expected := range []string{"Read", "Task", "mcp__github__create_issue", "Bash"} {
		if !toolNameSet[expected] {
			t.Errorf("Expected tool name %q in results", expected)
		}
	}
}

func TestSDKDetector_TaskToolExtraction(t *testing.T) {
	logger := log.New(os.Stdout, "test: ", log.LstdFlags)
	detector := NewSDKDetector(logger)

	req := &model.AnthropicRequest{
		Messages: []model.AnthropicMessage{
			{
				Role: "assistant",
				Content: []interface{}{
					map[string]interface{}{
						"type": "tool_use",
						"name": "Task",
						"id":   "toolu_123",
						"input": map[string]interface{}{
							"description":   "Review the code",
							"prompt":        "Review this code for bugs",
							"subagent_type": "code-reviewer",
						},
					},
				},
			},
		},
	}

	result := detector.DetectSDK(http.Header{}, req)
	if result.SubagentType != "code-reviewer" {
		t.Errorf("SubagentType = %q, want %q", result.SubagentType, "code-reviewer")
	}
}

func TestSDKDetector_DefaultsToClaudeCode(t *testing.T) {
	logger := log.New(os.Stdout, "test: ", log.LstdFlags)
	detector := NewSDKDetector(logger)

	result := detector.DetectSDK(http.Header{}, &model.AnthropicRequest{})
	if result.SdkSource != "claude-code" {
		t.Errorf("Default SdkSource = %q, want %q", result.SdkSource, "claude-code")
	}
	if result.SubagentType != "" {
		t.Errorf("Default SubagentType should be empty, got %q", result.SubagentType)
	}
	if result.AgentSessionID != "" {
		t.Errorf("Default AgentSessionID should be empty, got %q", result.AgentSessionID)
	}
}
