package proxy

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"mcp-platform/internal/model"
)

const marketingCustomReportTablePrefix = "marketing_custom_report_"

func (s *Store) EnsureMarketingCustomReportTopic(dataTopic string, fields []model.MarketingCustomReportField) error {
	return nil
}

func (s *Store) SaveMarketingCustomReportRow(in model.MarketingCustomReportRow) error {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("mk_row")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	s.mu.Lock()
	defer s.mu.Unlock()
	key := fmt.Sprintf("%d:%s:%s", in.AdvertiserID, in.DataTopic, in.RowHash)
	s.marketingRows[key] = in
	return nil
}

func (s *Store) ListMarketingCustomReportRows(advertiserID int64, dataTopic string, limit int) ([]model.MarketingCustomReportRow, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 {
		limit = 1000
	}
	items := make([]model.MarketingCustomReportRow, 0)
	for _, item := range s.marketingRows {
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

func (s *MySQLStore) EnsureMarketingCustomReportTopic(dataTopic string, fields []model.MarketingCustomReportField) error {
	tableName := marketingTopicTableName(dataTopic)
	createStmt := fmt.Sprintf("CREATE TABLE IF NOT EXISTS `%s` (\n  id VARCHAR(64) PRIMARY KEY,\n  advertiser_id BIGINT NOT NULL,\n  data_topic VARCHAR(128) NOT NULL,\n  row_hash VARCHAR(64) NOT NULL,\n  raw_json JSON NULL,\n  created_at DATETIME(3) NOT NULL,\n  updated_at DATETIME(3) NOT NULL,\n  UNIQUE KEY uk_advertiser_topic_row_hash (advertiser_id, data_topic, row_hash),\n  KEY idx_advertiser_topic_updated_at (advertiser_id, data_topic, updated_at)\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci", tableName)
	if _, err := s.db.Exec(createStmt); err != nil {
		return err
	}
	for _, field := range fields {
		column := sanitizeMySQLIdentifier(field.Field)
		if column == "" {
			continue
		}
		columnType := "TEXT NULL"
		if columnExists, err := s.mysqlColumnExists(tableName, column); err != nil {
			return err
		} else if columnExists {
			stmt := fmt.Sprintf("ALTER TABLE `%s` MODIFY COLUMN `%s` %s", tableName, column, columnType)
			if _, err := s.db.Exec(stmt); err != nil {
				return err
			}
			continue
		}
		stmt := fmt.Sprintf("ALTER TABLE `%s` ADD COLUMN `%s` %s", tableName, column, columnType)
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func (s *MySQLStore) SaveMarketingCustomReportRow(in model.MarketingCustomReportRow) error {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("mk_row")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	tableName := marketingTopicTableName(in.DataTopic)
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

func (s *MySQLStore) ListMarketingCustomReportRows(advertiserID int64, dataTopic string, limit int) ([]model.MarketingCustomReportRow, error) {
	if limit <= 0 || limit > 5000 {
		limit = 1000
	}
	tableName := marketingTopicTableName(dataTopic)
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
	items := make([]model.MarketingCustomReportRow, 0)
	for rows.Next() {
		values := make([]any, len(columns))
		ptrs := make([]any, len(columns))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		item := model.MarketingCustomReportRow{Values: map[string]any{}}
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

func marketingTopicTableName(dataTopic string) string {
	return MarketingTopicTableName(dataTopic)
}

// MarketingTopicTableName 计算巨量营销自定义报表按数据主题分表的物理表名。
func MarketingTopicTableName(dataTopic string) string {
	return marketingCustomReportTablePrefix + sanitizeMySQLIdentifier(strings.ToLower(strings.TrimSpace(dataTopic)))
}
