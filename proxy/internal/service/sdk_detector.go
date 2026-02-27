package service

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"

	"github.com/seifghazi/claude-code-monitor/internal/model"
)

// SDKDetectionResult contains metadata extracted from an incoming request
type SDKDetectionResult struct {
	SdkSource      string   // "claude-code" | "agent-sdk-python" | "agent-sdk-typescript"
	SubagentType   string   // extracted from Task tool input
	AgentSessionID string   // from x-agent-session-id header or auto-generated
	ToolNames      []string // tool names found in tool_use blocks and tool definitions
	Fingerprint    string   // request fingerprint for auto-session grouping
}

// SDKDetector detects whether a request originates from Claude Code or the Agent SDK
type SDKDetector struct {
	logger *log.Logger
}

// NewSDKDetector creates a new SDK detector
func NewSDKDetector(logger *log.Logger) *SDKDetector {
	return &SDKDetector{logger: logger}
}

// claudeCodeBuiltinTools is the set of tools that ship with Claude Code.
// Requests containing ONLY these tools are likely from Claude Code itself.
// Requests with tools outside this set are likely from the Agent SDK.
var claudeCodeBuiltinTools = map[string]bool{
	"Read": true, "Write": true, "Edit": true, "MultiEdit": true,
	"Bash": true, "Glob": true, "Grep": true, "WebFetch": true,
	"WebSearch": true, "TodoWrite": true, "Task": true,
	"NotebookEdit": true, "EnterPlanMode": true, "ExitPlanMode": true,
	"AskUserQuestion": true, "EnterWorktree": true, "Skill": true,
	"TaskOutput": true, "TaskStop": true,
}

// claudeCodeSystemPromptMarkers are substrings that appear in the standard
// Claude Code system prompt but would NOT appear in custom SDK system prompts.
var claudeCodeSystemPromptMarkers = []string{
	"You are Claude Code",
	"Anthropic's official CLI",
	"# Doing tasks",
	"# Using your tools",
	"# Tone and style",
	"# Committing changes with git",
	"# Creating pull requests",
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

	// 6. Body-level heuristics: detect SDK from request content
	if result.SdkSource == "claude-code" {
		d.detectFromRequestBody(req, result)
	}

	// 7. Generate fingerprint for auto-session grouping
	result.Fingerprint = d.generateFingerprint(req)

	return result
}

// detectFromRequestBody uses heuristics on the request body to identify SDK sessions.
// The Agent SDK spawns the claude CLI as a subprocess, so the HTTP request comes from
// the CLI — but the system prompt and tool definitions reveal the SDK origin.
func (d *SDKDetector) detectFromRequestBody(req *model.AnthropicRequest, result *SDKDetectionResult) {
	score := 0

	// Heuristic 1: System prompt analysis
	// Claude Code has a massive, distinctive system prompt with known markers.
	// SDK users set custom (usually much shorter) system prompts.
	systemText := d.getSystemPromptText(req)
	if systemText != "" {
		hasClaudeCodeMarker := false
		for _, marker := range claudeCodeSystemPromptMarkers {
			if strings.Contains(systemText, marker) {
				hasClaudeCodeMarker = true
				break
			}
		}
		if !hasClaudeCodeMarker {
			// Custom system prompt — strong SDK signal
			score += 3
		}
	} else if len(req.System) == 0 {
		// No system prompt at all — SDK with empty system prompt
		score += 2
	}

	// Heuristic 2: Tool definitions
	// SDK sessions typically define custom tools not in Claude Code's built-in set.
	if len(req.Tools) > 0 {
		customToolCount := 0
		hasTaskTool := false
		for _, tool := range req.Tools {
			if tool.Name == "Task" {
				hasTaskTool = true
				continue
			}
			// Skip MCP tools (used by both)
			if strings.HasPrefix(tool.Name, "mcp__") {
				continue
			}
			if !claudeCodeBuiltinTools[tool.Name] {
				customToolCount++
			}
		}

		if customToolCount > 0 {
			// Has tools not in Claude Code's built-in set — strong SDK signal
			score += 3
		}

		if hasTaskTool && customToolCount > 0 {
			// Task tool + custom tools — very strong SDK signal
			score += 1
		}

		// Claude Code typically has 15+ built-in tools; SDK sessions have fewer
		builtinCount := 0
		for _, tool := range req.Tools {
			if claudeCodeBuiltinTools[tool.Name] {
				builtinCount++
			}
		}
		if builtinCount < 5 && len(req.Tools) > 0 {
			// Very few built-in tools — likely SDK with a custom tool set
			score += 1
		}
	}

	// Heuristic 3: Subagent type in message content
	// If we extracted a subagent_type from Task tool invocations in the messages,
	// it's very likely an SDK session (Claude Code uses Task too but this means
	// we're seeing a subagent request).
	if result.SubagentType != "" {
		score += 2
	}

	// Score threshold: 3+ points → SDK detected
	if score >= 3 {
		result.SdkSource = "agent-sdk-python" // default; can't distinguish language from body alone
		d.logger.Printf("🔍 SDK detected via heuristics (score=%d): custom system prompt or tools", score)
	}
}

func (d *SDKDetector) getSystemPromptText(req *model.AnthropicRequest) string {
	var parts []string
	for _, sys := range req.System {
		if sys.Text != "" {
			parts = append(parts, sys.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// generateFingerprint creates a hash from system prompt + tool definitions.
// Requests with the same fingerprint within a time window belong to the same session.
func (d *SDKDetector) generateFingerprint(req *model.AnthropicRequest) string {
	h := sha256.New()

	// Include system prompt
	systemText := d.getSystemPromptText(req)
	h.Write([]byte(systemText))

	// Include sorted tool names for deterministic hash
	var toolNames []string
	for _, tool := range req.Tools {
		toolNames = append(toolNames, tool.Name)
	}
	sort.Strings(toolNames)
	h.Write([]byte(strings.Join(toolNames, ",")))

	return fmt.Sprintf("%x", h.Sum(nil))[:16]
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
