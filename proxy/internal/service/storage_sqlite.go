package service

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	_ "github.com/mattn/go-sqlite3"

	"github.com/seifghazi/claude-code-monitor/internal/config"
	"github.com/seifghazi/claude-code-monitor/internal/model"
)

type sqliteStorageService struct {
	db     *sql.DB
	config *config.StorageConfig
}

func NewSQLiteStorageService(cfg *config.StorageConfig) (StorageService, error) {
	db, err := sql.Open("sqlite3", cfg.DBPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	service := &sqliteStorageService{
		db:     db,
		config: cfg,
	}

	if err := service.createTables(); err != nil {
		return nil, fmt.Errorf("failed to create tables: %w", err)
	}

	return service, nil
}

func (s *sqliteStorageService) createTables() error {
	schema := `
	CREATE TABLE IF NOT EXISTS requests (
		id TEXT PRIMARY KEY,
		timestamp DATETIME DEFAULT CURRENT_TIMESTAMP,
		method TEXT NOT NULL,
		endpoint TEXT NOT NULL,
		headers TEXT NOT NULL,
		body TEXT NOT NULL,
		user_agent TEXT,
		content_type TEXT,
		prompt_grade TEXT,
		response TEXT,
		model TEXT,
		original_model TEXT,
		routed_model TEXT,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	CREATE INDEX IF NOT EXISTS idx_timestamp ON requests(timestamp DESC);
	CREATE INDEX IF NOT EXISTS idx_endpoint ON requests(endpoint);
	CREATE INDEX IF NOT EXISTS idx_model ON requests(model);
	`

	if _, err := s.db.Exec(schema); err != nil {
		return err
	}

	// Agent SDK support: add new columns with safe migration
	migrations := []string{
		"ALTER TABLE requests ADD COLUMN sdk_source TEXT DEFAULT 'claude-code'",
		"ALTER TABLE requests ADD COLUMN subagent_type TEXT",
		"ALTER TABLE requests ADD COLUMN parent_request_id TEXT",
		"ALTER TABLE requests ADD COLUMN agent_session_id TEXT",
		"ALTER TABLE requests ADD COLUMN tool_names TEXT",
		"ALTER TABLE requests ADD COLUMN total_cost_usd REAL DEFAULT 0",
		"ALTER TABLE requests ADD COLUMN duration_ms INTEGER DEFAULT 0",
	}

	for _, migration := range migrations {
		_, err := s.db.Exec(migration)
		if err != nil && !strings.Contains(err.Error(), "duplicate column name") {
			return fmt.Errorf("migration failed: %w", err)
		}
	}

	// New indexes for Agent SDK queries
	indexMigrations := []string{
		"CREATE INDEX IF NOT EXISTS idx_sdk_source ON requests(sdk_source)",
		"CREATE INDEX IF NOT EXISTS idx_agent_session_id ON requests(agent_session_id)",
		"CREATE INDEX IF NOT EXISTS idx_parent_request_id ON requests(parent_request_id)",
		"CREATE INDEX IF NOT EXISTS idx_subagent_type ON requests(subagent_type)",
	}
	for _, idx := range indexMigrations {
		s.db.Exec(idx)
	}

	return nil
}

func (s *sqliteStorageService) SaveRequest(request *model.RequestLog) (string, error) {
	headersJSON, err := json.Marshal(request.Headers)
	if err != nil {
		return "", fmt.Errorf("failed to marshal headers: %w", err)
	}

	bodyJSON, err := json.Marshal(request.Body)
	if err != nil {
		return "", fmt.Errorf("failed to marshal body: %w", err)
	}

	query := `
		INSERT INTO requests (id, timestamp, method, endpoint, headers, body, user_agent, content_type, model, original_model, routed_model,
			sdk_source, subagent_type, parent_request_id, agent_session_id, tool_names, total_cost_usd, duration_ms)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`

	sdkSource := request.SdkSource
	if sdkSource == "" {
		sdkSource = "claude-code"
	}

	_, err = s.db.Exec(query,
		request.RequestID,
		request.Timestamp,
		request.Method,
		request.Endpoint,
		string(headersJSON),
		string(bodyJSON),
		request.UserAgent,
		request.ContentType,
		request.Model,
		request.OriginalModel,
		request.RoutedModel,
		sdkSource,
		nullString(request.SubagentType),
		nullString(request.ParentRequestID),
		nullString(request.AgentSessionID),
		nullString(request.ToolNames),
		request.TotalCostUsd,
		request.DurationMs,
	)

	if err != nil {
		return "", fmt.Errorf("failed to insert request: %w", err)
	}

	return request.RequestID, nil
}

// allColumns is the standard SELECT column list for requests
const allColumns = `id, timestamp, method, endpoint, headers, body, model, user_agent, content_type, prompt_grade, response, original_model, routed_model,
	sdk_source, subagent_type, parent_request_id, agent_session_id, tool_names, total_cost_usd, duration_ms`

// scanRequest scans a row into a RequestLog, handling all JSON fields and nullable columns
func scanRequest(scanner interface{ Scan(dest ...interface{}) error }) (*model.RequestLog, error) {
	var req model.RequestLog
	var headersJSON, bodyJSON string
	var promptGradeJSON, responseJSON sql.NullString
	var sdkSource, subagentType, parentRequestID, agentSessionID, toolNames sql.NullString
	var totalCostUsd sql.NullFloat64
	var durationMs sql.NullInt64

	err := scanner.Scan(
		&req.RequestID,
		&req.Timestamp,
		&req.Method,
		&req.Endpoint,
		&headersJSON,
		&bodyJSON,
		&req.Model,
		&req.UserAgent,
		&req.ContentType,
		&promptGradeJSON,
		&responseJSON,
		&req.OriginalModel,
		&req.RoutedModel,
		&sdkSource,
		&subagentType,
		&parentRequestID,
		&agentSessionID,
		&toolNames,
		&totalCostUsd,
		&durationMs,
	)
	if err != nil {
		return nil, err
	}

	if err := json.Unmarshal([]byte(headersJSON), &req.Headers); err != nil {
		return nil, fmt.Errorf("failed to unmarshal headers: %w", err)
	}

	var body interface{}
	if err := json.Unmarshal([]byte(bodyJSON), &body); err != nil {
		return nil, fmt.Errorf("failed to unmarshal body: %w", err)
	}
	req.Body = body

	if promptGradeJSON.Valid {
		var grade model.PromptGrade
		if err := json.Unmarshal([]byte(promptGradeJSON.String), &grade); err == nil {
			req.PromptGrade = &grade
		}
	}

	if responseJSON.Valid {
		var resp model.ResponseLog
		if err := json.Unmarshal([]byte(responseJSON.String), &resp); err == nil {
			req.Response = &resp
		}
	}

	// Agent SDK fields
	if sdkSource.Valid {
		req.SdkSource = sdkSource.String
	}
	if subagentType.Valid {
		req.SubagentType = subagentType.String
	}
	if parentRequestID.Valid {
		req.ParentRequestID = parentRequestID.String
	}
	if agentSessionID.Valid {
		req.AgentSessionID = agentSessionID.String
	}
	if toolNames.Valid {
		req.ToolNames = toolNames.String
	}
	if totalCostUsd.Valid {
		req.TotalCostUsd = totalCostUsd.Float64
	}
	if durationMs.Valid {
		req.DurationMs = durationMs.Int64
	}

	return &req, nil
}

func (s *sqliteStorageService) GetRequests(page, limit int) ([]model.RequestLog, int, error) {
	// Get total count
	var total int
	err := s.db.QueryRow("SELECT COUNT(*) FROM requests").Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get total count: %w", err)
	}

	// Get paginated results
	offset := (page - 1) * limit
	query := fmt.Sprintf(`
		SELECT %s
		FROM requests
		ORDER BY timestamp DESC
		LIMIT ? OFFSET ?
	`, allColumns)

	rows, err := s.db.Query(query, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to query requests: %w", err)
	}
	defer rows.Close()

	var requests []model.RequestLog
	for rows.Next() {
		req, err := scanRequest(rows)
		if err != nil {
			continue
		}
		requests = append(requests, *req)
	}

	return requests, total, nil
}

func (s *sqliteStorageService) ClearRequests() (int, error) {
	result, err := s.db.Exec("DELETE FROM requests")
	if err != nil {
		return 0, fmt.Errorf("failed to clear requests: %w", err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("failed to get rows affected: %w", err)
	}

	return int(rowsAffected), nil
}

func (s *sqliteStorageService) UpdateRequestWithGrading(requestID string, grade *model.PromptGrade) error {
	gradeJSON, err := json.Marshal(grade)
	if err != nil {
		return fmt.Errorf("failed to marshal grade: %w", err)
	}

	query := "UPDATE requests SET prompt_grade = ? WHERE id = ?"
	_, err = s.db.Exec(query, string(gradeJSON), requestID)
	if err != nil {
		return fmt.Errorf("failed to update request with grading: %w", err)
	}

	return nil
}

func (s *sqliteStorageService) UpdateRequestWithResponse(request *model.RequestLog) error {
	responseJSON, err := json.Marshal(request.Response)
	if err != nil {
		return fmt.Errorf("failed to marshal response: %w", err)
	}

	query := "UPDATE requests SET response = ? WHERE id = ?"
	_, err = s.db.Exec(query, string(responseJSON), request.RequestID)
	if err != nil {
		return fmt.Errorf("failed to update request with response: %w", err)
	}

	return nil
}

func (s *sqliteStorageService) EnsureDirectoryExists() error {
	// No directory needed for SQLite
	return nil
}

func (s *sqliteStorageService) GetRequestByShortID(shortID string) (*model.RequestLog, string, error) {
	query := fmt.Sprintf(`
		SELECT %s
		FROM requests
		WHERE id LIKE ?
		ORDER BY timestamp DESC
		LIMIT 1
	`, allColumns)

	row := s.db.QueryRow(query, "%"+shortID)
	req, err := scanRequest(row)
	if err == sql.ErrNoRows {
		return nil, "", fmt.Errorf("request with ID %s not found", shortID)
	}
	if err != nil {
		return nil, "", fmt.Errorf("failed to query request: %w", err)
	}

	return req, req.RequestID, nil
}

func (s *sqliteStorageService) GetConfig() *config.StorageConfig {
	return s.config
}

func (s *sqliteStorageService) GetAllRequests(modelFilter string) ([]*model.RequestLog, error) {
	query := fmt.Sprintf("SELECT %s FROM requests", allColumns)
	args := []interface{}{}
	conditions := []string{}

	if modelFilter != "" && modelFilter != "all" {
		conditions = append(conditions, "LOWER(model) LIKE ?")
		args = append(args, "%"+strings.ToLower(modelFilter)+"%")
	}

	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}

	query += " ORDER BY timestamp DESC"

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query requests: %w", err)
	}
	defer rows.Close()

	var requests []*model.RequestLog
	for rows.Next() {
		req, err := scanRequest(rows)
		if err != nil {
			continue
		}
		requests = append(requests, req)
	}

	return requests, nil
}

// GetAllRequestsFiltered returns requests with multiple filter options
func (s *sqliteStorageService) GetAllRequestsFiltered(modelFilter, sdkSourceFilter, subagentTypeFilter, agentSessionFilter string) ([]*model.RequestLog, error) {
	query := fmt.Sprintf("SELECT %s FROM requests", allColumns)
	args := []interface{}{}
	conditions := []string{}

	if modelFilter != "" && modelFilter != "all" {
		conditions = append(conditions, "LOWER(model) LIKE ?")
		args = append(args, "%"+strings.ToLower(modelFilter)+"%")
	}
	if sdkSourceFilter != "" && sdkSourceFilter != "all" {
		conditions = append(conditions, "sdk_source = ?")
		args = append(args, sdkSourceFilter)
	}
	if subagentTypeFilter != "" {
		conditions = append(conditions, "subagent_type = ?")
		args = append(args, subagentTypeFilter)
	}
	if agentSessionFilter != "" {
		conditions = append(conditions, "agent_session_id = ?")
		args = append(args, agentSessionFilter)
	}

	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}

	query += " ORDER BY timestamp DESC"

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query requests: %w", err)
	}
	defer rows.Close()

	var requests []*model.RequestLog
	for rows.Next() {
		req, err := scanRequest(rows)
		if err != nil {
			continue
		}
		requests = append(requests, req)
	}

	return requests, nil
}

func (s *sqliteStorageService) GetSessions(page, limit int) ([]AgentSession, int, error) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 {
		limit = 10
	}

	// Count distinct sessions
	var total int
	err := s.db.QueryRow(`
		SELECT COUNT(DISTINCT agent_session_id)
		FROM requests
		WHERE agent_session_id IS NOT NULL AND agent_session_id != ''
	`).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to count sessions: %w", err)
	}

	offset := (page - 1) * limit
	query := `
		SELECT
			agent_session_id,
			COALESCE(MAX(sdk_source), 'claude-code') as sdk_source,
			COUNT(*) as request_count,
			COALESCE(SUM(total_cost_usd), 0) as total_cost,
			MIN(timestamp) as start_time,
			MAX(timestamp) as end_time
		FROM requests
		WHERE agent_session_id IS NOT NULL AND agent_session_id != ''
		GROUP BY agent_session_id
		ORDER BY MAX(timestamp) DESC
		LIMIT ? OFFSET ?
	`

	rows, err := s.db.Query(query, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to query sessions: %w", err)
	}
	defer rows.Close()

	var sessions []AgentSession
	for rows.Next() {
		var sess AgentSession
		err := rows.Scan(
			&sess.AgentSessionID,
			&sess.SdkSource,
			&sess.RequestCount,
			&sess.TotalCostUsd,
			&sess.StartTime,
			&sess.EndTime,
		)
		if err != nil {
			continue
		}
		sessions = append(sessions, sess)
	}

	return sessions, total, nil
}

func (s *sqliteStorageService) GetSessionTree(agentSessionID string) (*SessionTree, error) {
	query := fmt.Sprintf(`
		SELECT %s
		FROM requests
		WHERE agent_session_id = ?
		ORDER BY timestamp ASC
	`, allColumns)

	rows, err := s.db.Query(query, agentSessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to query session requests: %w", err)
	}
	defer rows.Close()

	// Collect all requests
	var allRequests []*model.RequestLog
	requestMap := make(map[string]*SessionTreeNode)

	for rows.Next() {
		req, err := scanRequest(rows)
		if err != nil {
			continue
		}
		allRequests = append(allRequests, req)
		requestMap[req.RequestID] = &SessionTreeNode{
			Request:  req,
			Children: []*SessionTreeNode{},
		}
	}

	// Build tree by linking parent-child relationships
	var roots []*SessionTreeNode
	for _, req := range allRequests {
		node := requestMap[req.RequestID]
		if req.ParentRequestID != "" {
			if parent, ok := requestMap[req.ParentRequestID]; ok {
				parent.Children = append(parent.Children, node)
				continue
			}
		}
		roots = append(roots, node)
	}

	return &SessionTree{
		SessionID: agentSessionID,
		Roots:     roots,
	}, nil
}

func nullString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}

func (s *sqliteStorageService) Close() error {
	return s.db.Close()
}
