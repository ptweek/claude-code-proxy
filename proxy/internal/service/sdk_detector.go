package service

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"github.com/seifghazi/claude-code-monitor/internal/model"
)

// SDKDetectionResult contains metadata extracted from an incoming request
type SDKDetectionResult struct {
	SdkSource      string   // "claude-code" | "agent-sdk-python" | "agent-sdk-typescript"
	SubagentType   string   // extracted from Task tool input
	AgentSessionID string   // from x-agent-session-id header
	ToolNames      []string // tool names found in tool_use blocks and tool definitions
}

// SDKDetector detects whether a request originates from Claude Code or the Agent SDK
type SDKDetector struct {
	logger *log.Logger
}

// NewSDKDetector creates a new SDK detector
func NewSDKDetector(logger *log.Logger) *SDKDetector {
	return &SDKDetector{logger: logger}
}

// DetectSDK analyzes headers and request body to determine SDK source and extract metadata
func (d *SDKDetector) DetectSDK(headers http.Header, req *model.AnthropicRequest) *SDKDetectionResult {
	result := &SDKDetectionResult{
		SdkSource: "claude-code",
	}

	// 1. Check explicit x-sdk-source header (highest priority)
	if sdkSource := headers.Get("x-sdk-source"); sdkSource != "" {
		result.SdkSource = sdkSource
	} else {
		// 2. Check User-Agent patterns
		result.SdkSource = d.detectFromUserAgent(headers.Get("User-Agent"))
	}

	// 3. Extract agent session ID from header
	if sessionID := headers.Get("x-agent-session-id"); sessionID != "" {
		result.AgentSessionID = sessionID
	}

	// 4. Scan tool definitions for SDK indicators
	d.scanToolDefinitions(req, result)

	// 5. Scan message content blocks for tool_use blocks
	d.scanMessageContent(req, result)

	// If we found Task tool or MCP tools but source is still claude-code,
	// upgrade detection based on tool patterns
	if result.SdkSource == "claude-code" && result.SubagentType != "" {
		// Task tool with subagent_type suggests Agent SDK, but don't override
		// since Claude Code also has Task tool. Only upgrade if other indicators present.
	}

	return result
}

func (d *SDKDetector) detectFromUserAgent(ua string) string {
	ua = strings.ToLower(ua)

	if strings.Contains(ua, "claude-agent-sdk-python") || strings.Contains(ua, "anthropic-python") {
		return "agent-sdk-python"
	}
	if strings.Contains(ua, "claude-agent-sdk-typescript") || strings.Contains(ua, "anthropic-typescript") || strings.Contains(ua, "anthropic-node") {
		return "agent-sdk-typescript"
	}
	if strings.Contains(ua, "claude-agent-sdk") {
		// Generic agent SDK without language identifier
		return "agent-sdk-python" // default to python for generic
	}

	return "claude-code"
}

func (d *SDKDetector) scanToolDefinitions(req *model.AnthropicRequest, result *SDKDetectionResult) {
	for _, tool := range req.Tools {
		// Collect tool names
		result.ToolNames = append(result.ToolNames, tool.Name)

		// Check for MCP tool patterns
		if strings.HasPrefix(tool.Name, "mcp__") {
			// MCP tools are used by both Claude Code and Agent SDK
		}

		// Check for Task tool definition (Agent SDK pattern)
		if tool.Name == "Task" {
			// The presence of Task tool in definitions is a strong SDK indicator
			// but Claude Code also defines it, so we don't change SdkSource here
		}
	}
}

func (d *SDKDetector) scanMessageContent(req *model.AnthropicRequest, result *SDKDetectionResult) {
	for _, msg := range req.Messages {
		contentBlocks := d.extractContentBlocks(msg.Content)
		for _, block := range contentBlocks {
			blockType, _ := block["type"].(string)

			if blockType == "tool_use" {
				name, _ := block["name"].(string)
				if name != "" {
					result.ToolNames = append(result.ToolNames, name)
				}

				// Extract subagent_type from Task tool invocations
				if name == "Task" {
					d.extractTaskToolInfo(block, result)
				}
			}
		}
	}

	// Deduplicate tool names
	result.ToolNames = deduplicateStrings(result.ToolNames)
}

func (d *SDKDetector) extractTaskToolInfo(block map[string]interface{}, result *SDKDetectionResult) {
	// The Task tool input can be either already-parsed or a JSON string
	input, ok := block["input"]
	if !ok {
		return
	}

	var inputMap map[string]interface{}

	switch v := input.(type) {
	case map[string]interface{}:
		inputMap = v
	case json.RawMessage:
		json.Unmarshal(v, &inputMap)
	case string:
		json.Unmarshal([]byte(v), &inputMap)
	default:
		// Try JSON marshal/unmarshal for other types
		data, err := json.Marshal(v)
		if err != nil {
			return
		}
		json.Unmarshal(data, &inputMap)
	}

	if inputMap == nil {
		return
	}

	// Extract subagent_type from various possible field names
	for _, field := range []string{"subagent_type", "subagentType", "task_type"} {
		if val, ok := inputMap[field].(string); ok && val != "" {
			result.SubagentType = val
			return
		}
	}
}

func (d *SDKDetector) extractContentBlocks(content interface{}) []map[string]interface{} {
	switch v := content.(type) {
	case []interface{}:
		var blocks []map[string]interface{}
		for _, item := range v {
			if block, ok := item.(map[string]interface{}); ok {
				blocks = append(blocks, block)
			}
		}
		return blocks
	case []map[string]interface{}:
		return v
	default:
		return nil
	}
}

func deduplicateStrings(items []string) []string {
	seen := make(map[string]bool)
	var result []string
	for _, item := range items {
		if !seen[item] {
			seen[item] = true
			result = append(result, item)
		}
	}
	return result
}
