package proxy

import (
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"mcp-platform/internal/model"
)

func (s *Store) CreateReportSyncRun(in model.ReportSyncRun) (model.ReportSyncRun, error) {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("sync_run")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	if in.StartedAt.IsZero() {
		in.StartedAt = now
	}
	in.UpdatedAt = now
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reportSyncRuns[in.ID] = in
	return in, nil
}

func (s *Store) UpdateReportSyncRun(id string, patch model.ReportSyncRun) (model.ReportSyncRun, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.reportSyncRuns[id]
	if !ok {
		return model.ReportSyncRun{}, false, nil
	}
	if patch.Scope != "" {
		cur.Scope = patch.Scope
	}
	if patch.Status != "" {
		cur.Status = patch.Status
	}
	if patch.TriggeredBy != "" {
		cur.TriggeredBy = patch.TriggeredBy
	}
	if !patch.StartedAt.IsZero() {
		cur.StartedAt = patch.StartedAt
	}
	if !patch.FinishedAt.IsZero() {
		cur.FinishedAt = patch.FinishedAt
	}
	if patch.SummaryJSON != "" {
		cur.SummaryJSON = patch.SummaryJSON
	}
	if patch.ErrorMessage != "" {
		cur.ErrorMessage = patch.ErrorMessage
	}
	cur.UpdatedAt = time.Now()
	s.reportSyncRuns[id] = cur
	return cur, true, nil
}

func (s *Store) GetReportSyncRun(id string) (model.ReportSyncRun, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.reportSyncRuns[id]
	return item, ok, nil
}

func (s *Store) SaveReportSyncRecord(in model.ReportSyncRecord) (model.ReportSyncRecord, error) {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("sync_record")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	in.EntityKey = normalizeReportSyncKey(in.EntityKey)
	in.ParentEntityKey = normalizeReportSyncKey(in.ParentEntityKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reportSyncRecords[in.ID] = in
	return in, nil
}

func (s *Store) ListReportSyncRecordsByRun(runID string) ([]model.ReportSyncRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]model.ReportSyncRecord, 0)
	for _, item := range s.reportSyncRecords {
		if item.RunID == runID {
			items = append(items, item)
		}
	}
	return items, nil
}

func (s *Store) SaveReportSyncRelation(in model.ReportSyncRelation) (model.ReportSyncRelation, error) {
	if in.ID == "" {
		in.ID = NewID("sync_rel")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = time.Now()
	}
	in.SourceKey = normalizeReportSyncKey(in.SourceKey)
	in.TargetKey = normalizeReportSyncKey(in.TargetKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reportSyncRelations = append(s.reportSyncRelations, in)
	return in, nil
}

func (s *Store) ListReportSyncRelationsByRun(runID string) ([]model.ReportSyncRelation, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]model.ReportSyncRelation, 0)
	for _, item := range s.reportSyncRelations {
		if item.RunID == runID {
			items = append(items, item)
		}
	}
	return items, nil
}

func (s *Store) SaveStructuredReportTable(in model.StructuredReportTable) (model.StructuredReportTable, error) {
	now := time.Now()
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	s.mu.Lock()
	defer s.mu.Unlock()
	s.structuredTables[in.Name] = in
	return in, nil
}

func (s *Store) ListStructuredReportTables() ([]model.StructuredReportTable, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]model.StructuredReportTable, 0, len(s.structuredTables))
	for _, item := range s.structuredTables {
		items = append(items, item)
	}
	return items, nil
}

func (s *Store) SaveStructuredReportRow(in model.StructuredReportRow) (model.StructuredReportRow, error) {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("structured_row")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	in.EntityKey = normalizeReportSyncKey(in.EntityKey)
	in.ParentEntityKey = normalizeReportSyncKey(in.ParentEntityKey)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.structuredReportRows[in.ID] = in
	return in, nil
}

func (s *Store) ListStructuredReportRowsByRun(runID string) ([]model.StructuredReportRow, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	items := make([]model.StructuredReportRow, 0)
	for _, item := range s.structuredReportRows {
		if item.RunID == runID {
			items = append(items, item)
		}
	}
	return items, nil
}

func (s *MySQLStore) CreateReportSyncRun(in model.ReportSyncRun) (model.ReportSyncRun, error) {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("sync_run")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	if in.StartedAt.IsZero() {
		in.StartedAt = now
	}
	in.UpdatedAt = now
	_, err := s.db.Exec(`INSERT INTO report_sync_runs (id, scope, status, triggered_by, started_at, finished_at, summary_json, error_message, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, in.ID, in.Scope, in.Status, nullString(in.TriggeredBy), in.StartedAt, nullTime(in.FinishedAt), nullString(in.SummaryJSON), nullString(in.ErrorMessage), in.CreatedAt, in.UpdatedAt)
	return in, err
}

func (s *MySQLStore) UpdateReportSyncRun(id string, patch model.ReportSyncRun) (model.ReportSyncRun, bool, error) {
	cur, ok, err := s.GetReportSyncRun(id)
	if err != nil || !ok {
		return model.ReportSyncRun{}, ok, err
	}
	if patch.Scope != "" {
		cur.Scope = patch.Scope
	}
	if patch.Status != "" {
		cur.Status = patch.Status
	}
	if patch.TriggeredBy != "" {
		cur.TriggeredBy = patch.TriggeredBy
	}
	if !patch.StartedAt.IsZero() {
		cur.StartedAt = patch.StartedAt
	}
	if !patch.FinishedAt.IsZero() {
		cur.FinishedAt = patch.FinishedAt
	}
	if patch.SummaryJSON != "" {
		cur.SummaryJSON = patch.SummaryJSON
	}
	if patch.ErrorMessage != "" {
		cur.ErrorMessage = patch.ErrorMessage
	}
	cur.UpdatedAt = time.Now()
	_, err = s.db.Exec(`UPDATE report_sync_runs SET scope=?, status=?, triggered_by=?, started_at=?, finished_at=?, summary_json=?, error_message=?, updated_at=? WHERE id=?`, cur.Scope, cur.Status, nullString(cur.TriggeredBy), cur.StartedAt, nullTime(cur.FinishedAt), nullString(cur.SummaryJSON), nullString(cur.ErrorMessage), cur.UpdatedAt, cur.ID)
	return cur, err == nil, err
}

func (s *MySQLStore) GetReportSyncRun(id string) (model.ReportSyncRun, bool, error) {
	row := s.db.QueryRow(`SELECT id, scope, status, triggered_by, started_at, finished_at, summary_json, error_message, created_at, updated_at FROM report_sync_runs WHERE id = ?`, id)
	item, err := scanReportSyncRun(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.ReportSyncRun{}, false, nil
	}
	return item, err == nil, err
}

func (s *MySQLStore) SaveReportSyncRecord(in model.ReportSyncRecord) (model.ReportSyncRecord, error) {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("sync_record")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	in.EntityKey = normalizeReportSyncKey(in.EntityKey)
	in.ParentEntityKey = normalizeReportSyncKey(in.ParentEntityKey)
	_, err := s.db.Exec(`INSERT INTO report_sync_records (id, run_id, provider, tool_name, doc_path, title, record_type, entity_key, parent_entity_key, payload_json, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, in.ID, in.RunID, in.Provider, in.ToolName, in.DocPath, in.Title, in.RecordType, in.EntityKey, nullString(in.ParentEntityKey), nullString(in.PayloadJSON), in.CreatedAt, in.UpdatedAt)
	return in, err
}

func (s *MySQLStore) ListReportSyncRecordsByRun(runID string) ([]model.ReportSyncRecord, error) {
	rows, err := s.db.Query(`SELECT id, run_id, provider, tool_name, doc_path, title, record_type, entity_key, parent_entity_key, payload_json, created_at, updated_at FROM report_sync_records WHERE run_id = ? ORDER BY created_at ASC`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.ReportSyncRecord{}
	for rows.Next() {
		item, err := scanReportSyncRecord(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *MySQLStore) SaveReportSyncRelation(in model.ReportSyncRelation) (model.ReportSyncRelation, error) {
	if in.ID == "" {
		in.ID = NewID("sync_rel")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = time.Now()
	}
	in.SourceKey = normalizeReportSyncKey(in.SourceKey)
	in.TargetKey = normalizeReportSyncKey(in.TargetKey)
	_, err := s.db.Exec(`INSERT INTO report_sync_relations (id, run_id, source_key, target_key, relation_type, metadata_json, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, in.ID, in.RunID, in.SourceKey, in.TargetKey, in.RelationType, nullString(in.MetadataJSON), in.CreatedAt)
	return in, err
}

func (s *MySQLStore) ListReportSyncRelationsByRun(runID string) ([]model.ReportSyncRelation, error) {
	rows, err := s.db.Query(`SELECT id, run_id, source_key, target_key, relation_type, metadata_json, created_at FROM report_sync_relations WHERE run_id = ? ORDER BY created_at ASC`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.ReportSyncRelation{}
	for rows.Next() {
		item, err := scanReportSyncRelation(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *MySQLStore) SaveStructuredReportTable(in model.StructuredReportTable) (model.StructuredReportTable, error) {
	now := time.Now()
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	_, err := s.db.Exec(`INSERT INTO structured_report_tables (name, provider, tool_name, doc_path, title, description, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?) ON DUPLICATE KEY UPDATE provider=VALUES(provider), tool_name=VALUES(tool_name), doc_path=VALUES(doc_path), title=VALUES(title), description=VALUES(description), updated_at=VALUES(updated_at)`, in.Name, in.Provider, in.ToolName, in.DocPath, in.Title, nullString(in.Description), in.CreatedAt, in.UpdatedAt)
	return in, err
}

func (s *MySQLStore) ListStructuredReportTables() ([]model.StructuredReportTable, error) {
	rows, err := s.db.Query(`SELECT name, provider, tool_name, doc_path, title, description, created_at, updated_at FROM structured_report_tables ORDER BY provider, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.StructuredReportTable{}
	for rows.Next() {
		item, err := scanStructuredReportTable(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *MySQLStore) SaveStructuredReportRow(in model.StructuredReportRow) (model.StructuredReportRow, error) {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("structured_row")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	in.EntityKey = normalizeReportSyncKey(in.EntityKey)
	in.ParentEntityKey = normalizeReportSyncKey(in.ParentEntityKey)
	_, err := s.db.Exec(`INSERT INTO structured_report_rows (id, table_name, run_id, provider, tool_name, doc_path, title, record_type, entity_key, parent_entity_key, primary_id, primary_name, stat_time, start_time, end_time, status, cost, impressions, clicks, ctr, raw_json, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, in.ID, in.TableName, in.RunID, in.Provider, in.ToolName, in.DocPath, in.Title, in.RecordType, in.EntityKey, nullString(in.ParentEntityKey), nullString(in.PrimaryID), nullString(in.PrimaryName), nullString(in.StatTime), nullString(in.StartTime), nullString(in.EndTime), nullString(in.Status), in.Cost, in.Impressions, in.Clicks, in.CTR, nullString(in.RawJSON), in.CreatedAt, in.UpdatedAt)
	return in, err
}

func (s *MySQLStore) ListStructuredReportRowsByRun(runID string) ([]model.StructuredReportRow, error) {
	rows, err := s.db.Query(`SELECT id, table_name, run_id, provider, tool_name, doc_path, title, record_type, entity_key, parent_entity_key, primary_id, primary_name, stat_time, start_time, end_time, status, cost, impressions, clicks, ctr, raw_json, created_at, updated_at FROM structured_report_rows WHERE run_id = ? ORDER BY created_at ASC`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.StructuredReportRow{}
	for rows.Next() {
		item, err := scanStructuredReportRow(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func scanReportSyncRun(row scanner) (model.ReportSyncRun, error) {
	var item model.ReportSyncRun
	var triggeredBy, summaryJSON, errorMessage sql.NullString
	var finishedAt sql.NullTime
	if err := row.Scan(&item.ID, &item.Scope, &item.Status, &triggeredBy, &item.StartedAt, &finishedAt, &summaryJSON, &errorMessage, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return model.ReportSyncRun{}, err
	}
	if triggeredBy.Valid {
		item.TriggeredBy = triggeredBy.String
	}
	if finishedAt.Valid {
		item.FinishedAt = finishedAt.Time
	}
	if summaryJSON.Valid {
		item.SummaryJSON = summaryJSON.String
	}
	if errorMessage.Valid {
		item.ErrorMessage = errorMessage.String
	}
	return item, nil
}

func scanReportSyncRecord(row scanner) (model.ReportSyncRecord, error) {
	var item model.ReportSyncRecord
	var parentEntityKey, payloadJSON sql.NullString
	if err := row.Scan(&item.ID, &item.RunID, &item.Provider, &item.ToolName, &item.DocPath, &item.Title, &item.RecordType, &item.EntityKey, &parentEntityKey, &payloadJSON, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return model.ReportSyncRecord{}, err
	}
	if parentEntityKey.Valid {
		item.ParentEntityKey = parentEntityKey.String
	}
	if payloadJSON.Valid {
		item.PayloadJSON = payloadJSON.String
	}
	return item, nil
}

func scanReportSyncRelation(row scanner) (model.ReportSyncRelation, error) {
	var item model.ReportSyncRelation
	var metadataJSON sql.NullString
	if err := row.Scan(&item.ID, &item.RunID, &item.SourceKey, &item.TargetKey, &item.RelationType, &metadataJSON, &item.CreatedAt); err != nil {
		return model.ReportSyncRelation{}, err
	}
	if metadataJSON.Valid {
		item.MetadataJSON = metadataJSON.String
	}
	return item, nil
}

func scanStructuredReportTable(row scanner) (model.StructuredReportTable, error) {
	var item model.StructuredReportTable
	var description sql.NullString
	if err := row.Scan(&item.Name, &item.Provider, &item.ToolName, &item.DocPath, &item.Title, &description, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return model.StructuredReportTable{}, err
	}
	if description.Valid {
		item.Description = description.String
	}
	return item, nil
}

func scanStructuredReportRow(row scanner) (model.StructuredReportRow, error) {
	var item model.StructuredReportRow
	var parentEntityKey, primaryID, primaryName, statTime, startTime, endTime, status, rawJSON sql.NullString
	if err := row.Scan(&item.ID, &item.TableName, &item.RunID, &item.Provider, &item.ToolName, &item.DocPath, &item.Title, &item.RecordType, &item.EntityKey, &parentEntityKey, &primaryID, &primaryName, &statTime, &startTime, &endTime, &status, &item.Cost, &item.Impressions, &item.Clicks, &item.CTR, &rawJSON, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return model.StructuredReportRow{}, err
	}
	if parentEntityKey.Valid {
		item.ParentEntityKey = parentEntityKey.String
	}
	if primaryID.Valid {
		item.PrimaryID = primaryID.String
	}
	if primaryName.Valid {
		item.PrimaryName = primaryName.String
	}
	if statTime.Valid {
		item.StatTime = statTime.String
	}
	if startTime.Valid {
		item.StartTime = startTime.String
	}
	if endTime.Valid {
		item.EndTime = endTime.String
	}
	if status.Valid {
		item.Status = status.String
	}
	if rawJSON.Valid {
		item.RawJSON = rawJSON.String
	}
	return item, nil
}

func normalizeReportSyncKey(key string) string {
	key = strings.TrimSpace(key)
	if key == "" || len(key) <= 255 {
		return key
	}
	sum := sha1.Sum([]byte(key))
	return fmt.Sprintf("entity:sha1=%s", hex.EncodeToString(sum[:]))
}
