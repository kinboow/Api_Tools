package proxy

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"mcp-platform/internal/model"
)

const feiyuLeadTableName = "marketing_feiyu_leads"

var feiyuLeadColumns = []string{
	"clue_id",
	"advertiser_id",
	"advertiser_name",
	"ad_id",
	"ad_name",
	"creative_id",
	"promotion_id",
	"promotion_name",
	"mid_info",
	"site_id",
	"site_name",
	"external_url",
	"clue_type",
	"module_name",
	"module_id",
	"create_time",
	"create_time_detail",
	"date",
	"clue_source",
	"name",
	"telephone",
	"gender",
	"age",
	"email",
	"weixin",
	"qq",
	"province_name",
	"city_name",
	"address",
	"location",
	"remark",
	"remark_dict",
	"form_remark",
	"app_name",
	"convert_status",
	"req_id",
	"clue_state",
	"clue_state_name",
	"clue_owner_name",
	"follow_state_name",
	"country_name",
	"system_tags",
	"tags",
	"allocation_status",
	"ext_info",
	"telephone_address",
	"search_bid_word",
	"store",
	"request_id",
}

func (s *Store) EnsureFeiyuLeadTable() error {
	return nil
}

func (s *Store) SaveFeiyuLeadRow(in model.FeiyuLeadRow) error {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("feiyu_lead")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	s.mu.Lock()
	defer s.mu.Unlock()
	key := fmt.Sprintf("%d:%s", in.AdvertiserID, strings.TrimSpace(in.ClueID))
	s.feiyuLeadRows[key] = in
	return nil
}

func (s *Store) ListFeiyuLeadRows(advertiserID int64, limit int) ([]model.FeiyuLeadRow, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 {
		limit = 1000
	}
	items := make([]model.FeiyuLeadRow, 0)
	for _, item := range s.feiyuLeadRows {
		if item.AdvertiserID == advertiserID {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].UpdatedAt.After(items[j].UpdatedAt) })
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func (s *MySQLStore) EnsureFeiyuLeadTable() error {
	createStmt := fmt.Sprintf("CREATE TABLE IF NOT EXISTS `%s` (\n  id VARCHAR(64) PRIMARY KEY,\n  advertiser_id BIGINT NOT NULL,\n  clue_id VARCHAR(128) NOT NULL,\n  raw_json JSON NULL,\n  created_at DATETIME(3) NOT NULL,\n  updated_at DATETIME(3) NOT NULL,\n  UNIQUE KEY uk_advertiser_clue (advertiser_id, clue_id),\n  KEY idx_advertiser_updated_at (advertiser_id, updated_at),\n  KEY idx_clue_id (clue_id)\n) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci", feiyuLeadTableName)
	if _, err := s.db.Exec(createStmt); err != nil {
		return err
	}
	for _, column := range feiyuLeadColumns {
		column = sanitizeMySQLIdentifier(column)
		if column == "" || column == "id" || column == "raw_json" || column == "created_at" || column == "updated_at" {
			continue
		}
		columnType := "TEXT NULL"
		if column == "advertiser_id" {
			columnType = "BIGINT NOT NULL"
		}
		if column == "clue_id" {
			columnType = "VARCHAR(128) NOT NULL"
		}
		columnExists, err := s.mysqlColumnExists(feiyuLeadTableName, column)
		if err != nil {
			return err
		}
		if columnExists {
			continue
		}
		stmt := fmt.Sprintf("ALTER TABLE `%s` ADD COLUMN `%s` %s", feiyuLeadTableName, column, columnType)
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func (s *MySQLStore) SaveFeiyuLeadRow(in model.FeiyuLeadRow) error {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("feiyu_lead")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	columns := []string{"id", "advertiser_id", "clue_id", "raw_json", "created_at", "updated_at"}
	args := []any{in.ID, in.AdvertiserID, in.ClueID, nullString(in.RawJSON), in.CreatedAt, in.UpdatedAt}
	for _, key := range feiyuLeadColumns {
		column := sanitizeMySQLIdentifier(key)
		if column == "" || column == "advertiser_id" || column == "clue_id" {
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
		if column != "id" && column != "advertiser_id" && column != "clue_id" && column != "created_at" {
			updates = append(updates, fmt.Sprintf("`%s`=VALUES(`%s`)", column, column))
		}
	}
	stmt := fmt.Sprintf("INSERT INTO `%s` (%s) VALUES (%s) ON DUPLICATE KEY UPDATE %s", feiyuLeadTableName, strings.Join(quotedColumns, ", "), strings.Join(placeholders, ", "), strings.Join(updates, ", "))
	_, err := s.db.Exec(stmt, args...)
	return err
}

func (s *MySQLStore) ListFeiyuLeadRows(advertiserID int64, limit int) ([]model.FeiyuLeadRow, error) {
	if limit <= 0 || limit > 5000 {
		limit = 1000
	}
	stmt := fmt.Sprintf("SELECT * FROM `%s` WHERE advertiser_id = ? ORDER BY updated_at DESC LIMIT ?", feiyuLeadTableName)
	rows, err := s.db.Query(stmt, advertiserID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	items := make([]model.FeiyuLeadRow, 0)
	for rows.Next() {
		values := make([]any, len(columns))
		ptrs := make([]any, len(columns))
		for i := range values {
			ptrs[i] = &values[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		item := model.FeiyuLeadRow{Values: map[string]any{}}
		for i, column := range columns {
			value := normalizeSQLValue(values[i])
			switch column {
			case "id":
				item.ID = fmt.Sprint(value)
			case "advertiser_id":
				item.AdvertiserID = toInt64(value)
			case "clue_id":
				item.ClueID = fmt.Sprint(value)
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

func FeiyuLeadTableName() string {
	return feiyuLeadTableName
}
