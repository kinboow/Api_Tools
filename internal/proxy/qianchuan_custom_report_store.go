package proxy

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"mcp-platform/internal/model"
)

const qianchuanCustomReportTablePrefix = "qianchuan_custom_report_"

func (s *Store) EnsureQianchuanCustomReportTopic(dataTopic string, fields []model.QianchuanCustomReportField) error {
	return nil
}

func (s *Store) SaveQianchuanCustomReportRow(in model.QianchuanCustomReportRow) error {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("qc_row")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	s.mu.Lock()
	defer s.mu.Unlock()
	key := fmt.Sprintf("%d:%s:%s", in.AdvertiserID, in.DataTopic, in.RowHash)
	s.qianchuanRows[key] = in
	return nil
}

func (s *Store) ListQianchuanCustomReportRows(advertiserID int64, dataTopic string, limit int) ([]model.QianchuanCustomReportRow, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 {
		limit = 1000
	}
	items := make([]model.QianchuanCustomReportRow, 0)
	for _, item := range s.qianchuanRows {
		if item.AdvertiserID == advertiserID && strings.EqualFold(item.DataTopic, dataTopic) {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].UpdatedAt.After(items[j].UpdatedAt) })
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func (s *MySQLStore) EnsureQianchuanCustomReportTopic(dataTopic string, fields []model.QianchuanCustomReportField) error {
	tableName := qianchuanTopicTableName(dataTopic)
	createStmt := fmt.Sprintf("CREATE TABLE IF NOT EXISTS `%s` (\n  id VARCHAR(64) PRIMARY KEY,\n  advertiser_id BIGINT NOT NULL,\n  data_topic VARCHAR(128) NOT NULL,\n  row_hash VARCHAR(64) NOT NULL,\n  raw_json JSON NULL,\n  created_at DATETIME(3) NOT NULL,\n  updated_at DATETIME(3) NOT NULL,\n  UNIQUE KEY uk_advertiser_topic_row_hash (advertiser_id, data_topic, row_hash),\n  KEY idx_advertiser_topic_updated_at (advertiser_id, data_topic, updated_at)\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci", tableName)
	if _, err := s.db.Exec(createStmt); err != nil {
		return err
	}
	for _, field := range fields {
		column := sanitizeMySQLIdentifier(field.Field)
		if column == "" {
			continue
		}
		if columnExists, err := s.mysqlColumnExists(tableName, column); err != nil {
			return err
		} else if columnExists {
			continue
		}
		columnType := "TEXT NULL"
		if field.Kind == "metric" {
			columnType = "DOUBLE NULL"
		}
		stmt := fmt.Sprintf("ALTER TABLE `%s` ADD COLUMN `%s` %s", tableName, column, columnType)
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func (s *MySQLStore) SaveQianchuanCustomReportRow(in model.QianchuanCustomReportRow) error {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("qc_row")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	tableName := qianchuanTopicTableName(in.DataTopic)
	columns := []string{"id", "advertiser_id", "data_topic", "row_hash", "raw_json", "created_at", "updated_at"}
	args := []any{in.ID, in.AdvertiserID, in.DataTopic, in.RowHash, nullString(in.RawJSON), in.CreatedAt, in.UpdatedAt}
	keys := make([]string, 0, len(in.Values))
	for key := range in.Values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		column := sanitizeMySQLIdentifier(key)
		if column == "" {
			continue
		}
		columns = append(columns, column)
		args = append(args, normalizeQianchuanColumnValue(in.Values[key]))
	}
	placeholders := make([]string, len(columns))
	quotedColumns := make([]string, len(columns))
	updates := make([]string, 0, len(columns))
	for i, column := range columns {
		placeholders[i] = "?"
		quotedColumns[i] = "`" + column + "`"
		if column != "id" && column != "advertiser_id" && column != "data_topic" && column != "row_hash" && column != "created_at" {
			updates = append(updates, fmt.Sprintf("`%s`=VALUES(`%s`)", column, column))
		}
	}
	stmt := fmt.Sprintf("INSERT INTO `%s` (%s) VALUES (%s) ON DUPLICATE KEY UPDATE %s", tableName, strings.Join(quotedColumns, ", "), strings.Join(placeholders, ", "), strings.Join(updates, ", "))
	_, err := s.db.Exec(stmt, args...)
	return err
}

func (s *MySQLStore) ListQianchuanCustomReportRows(advertiserID int64, dataTopic string, limit int) ([]model.QianchuanCustomReportRow, error) {
	if limit <= 0 || limit > 5000 {
		limit = 1000
	}
	tableName := qianchuanTopicTableName(dataTopic)
	stmt := fmt.Sprintf("SELECT * FROM `%s` WHERE advertiser_id = ? AND data_topic = ? ORDER BY updated_at DESC LIMIT ?", tableName)
	rows, err := s.db.Query(stmt, advertiserID, dataTopic, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	items := make([]model.QianchuanCustomReportRow, 0)
	for rows.Next() {
		values := make([]any, len(columns))
		ptrs := make([]any, len(columns))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		item := model.QianchuanCustomReportRow{Values: map[string]any{}}
		for i, column := range columns {
			value := normalizeSQLValue(values[i])
			switch column {
			case "id":
				item.ID = fmt.Sprint(value)
			case "advertiser_id":
				item.AdvertiserID = toInt64(value)
			case "data_topic":
				item.DataTopic = fmt.Sprint(value)
			case "row_hash":
				item.RowHash = fmt.Sprint(value)
			case "raw_json":
				item.RawJSON = fmt.Sprint(value)
			case "created_at":
				item.CreatedAt = toTime(value)
			case "updated_at":
				item.UpdatedAt = toTime(value)
			default:
				item.Values[column] = value
			}
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *MySQLStore) mysqlColumnExists(tableName string, columnName string) (bool, error) {
	row := s.db.QueryRow(`SELECT COUNT(*) FROM information_schema.COLUMNS WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ? AND COLUMN_NAME = ?`, tableName, columnName)
	var count int
	if err := row.Scan(&count); err != nil {
		return false, err
	}
	return count > 0, nil
}

func qianchuanTopicTableName(dataTopic string) string {
	return QianchuanTopicTableName(dataTopic)
}

// QianchuanTopicTableName 计算千川自定义报表按数据主题分表的物理表名。
func QianchuanTopicTableName(dataTopic string) string {
	return qianchuanCustomReportTablePrefix + sanitizeMySQLIdentifier(strings.ToLower(strings.TrimSpace(dataTopic)))
}

func sanitizeMySQLIdentifier(raw string) string {
	raw = strings.TrimSpace(strings.ToLower(raw))
	var b strings.Builder
	lastUnderscore := false
	for _, r := range raw {
		ok := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_'
		if !ok {
			r = '_'
		}
		if r == '_' {
			if lastUnderscore {
				continue
			}
			lastUnderscore = true
		} else {
			lastUnderscore = false
		}
		b.WriteRune(r)
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "unknown"
	}
	if out[0] >= '0' && out[0] <= '9' {
		out = "f_" + out
	}
	if len(out) > 48 {
		out = out[:48]
	}
	return out
}

func normalizeQianchuanColumnValue(value any) any {
	switch v := value.(type) {
	case nil:
		return nil
	case string:
		return normalizeReportStringValue(v)
	case float64, float32, int, int64, int32, bool:
		return v
	case json.Number:
		if f, err := v.Float64(); err == nil {
			return f
		}
		return normalizeReportStringValue(v.String())
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}

func normalizeReportStringValue(value string) any {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || trimmed == "-" || trimmed == "--" || strings.EqualFold(trimmed, "null") || strings.EqualFold(trimmed, "nil") {
		return nil
	}
	numeric := strings.ReplaceAll(trimmed, ",", "")
	numeric = strings.TrimSuffix(numeric, "%")
	if f, err := strconv.ParseFloat(numeric, 64); err == nil {
		return f
	}
	return trimmed
}

func normalizeSQLValue(value any) any {
	switch v := value.(type) {
	case nil:
		return nil
	case []byte:
		return string(v)
	case time.Time:
		return v
	default:
		return v
	}
}

func toInt64(value any) int64 {
	switch v := value.(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case []byte:
		var out int64
		_, _ = fmt.Sscan(string(v), &out)
		return out
	case string:
		var out int64
		_, _ = fmt.Sscan(v, &out)
		return out
	default:
		return 0
	}
}

func toTime(value any) time.Time {
	switch v := value.(type) {
	case time.Time:
		return v
	case string:
		for _, layout := range []string{"2006-01-02 15:04:05.999", "2006-01-02 15:04:05", time.RFC3339Nano} {
			if t, err := time.ParseInLocation(layout, v, time.Local); err == nil {
				return t
			}
		}
	}
	return time.Time{}
}

var _ sql.Scanner
