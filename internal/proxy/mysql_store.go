package proxy

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"mcp-platform/internal/model"
)

type MySQLStore struct {
	db *sql.DB
}

func NewMySQLStore(dsn string, autoMigrate bool) (*MySQLStore, error) {
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(50)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(30 * time.Minute)
	store := &MySQLStore{db: db}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	if autoMigrate {
		if err := store.Migrate(); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	return store, nil
}

func (s *MySQLStore) Migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS upstream_mcps (
			id VARCHAR(64) PRIMARY KEY,
			name VARCHAR(128) NOT NULL,
			provider_type VARCHAR(64) NOT NULL,
			namespace VARCHAR(64) NOT NULL,
			base_url VARCHAR(1024) NOT NULL,
			auth_type VARCHAR(32) NOT NULL DEFAULT 'none',
			api_key TEXT NULL,
			access_token TEXT NULL,
			tool_range TEXT NULL,
			enabled BOOLEAN NOT NULL DEFAULT TRUE,
			created_at DATETIME(3) NOT NULL,
			updated_at DATETIME(3) NOT NULL,
			KEY idx_upstream_namespace (namespace),
			KEY idx_upstream_enabled (enabled)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS mcp_tools (
			name VARCHAR(255) PRIMARY KEY,
			description TEXT NULL,
			input_schema JSON NULL,
			upstream_id VARCHAR(64) NOT NULL,
			namespace VARCHAR(64) NOT NULL,
			origin_tool_name VARCHAR(255) NOT NULL,
			enabled BOOLEAN NOT NULL DEFAULT TRUE,
			created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
			updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
			KEY idx_tools_upstream (upstream_id),
			KEY idx_tools_namespace (namespace),
			KEY idx_tools_enabled (enabled)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS mcp_call_logs (
			id VARCHAR(64) PRIMARY KEY,
			trace_id VARCHAR(64) NOT NULL,
			tool_name VARCHAR(255) NOT NULL,
			upstream_id VARCHAR(64) NULL,
			caller_ip VARCHAR(128) NULL,
			arguments_json JSON NULL,
			status VARCHAR(32) NOT NULL,
			error_message TEXT NULL,
			duration_ms BIGINT NOT NULL DEFAULT 0,
			created_at DATETIME(3) NOT NULL,
			KEY idx_logs_trace_id (trace_id),
			KEY idx_logs_tool_time (tool_name, created_at),
			KEY idx_logs_status_time (status, created_at),
			KEY idx_logs_caller_ip_time (caller_ip, created_at),
			KEY idx_logs_created_at (created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS api_clients (
			id VARCHAR(64) PRIMARY KEY,
			name VARCHAR(128) NOT NULL,
			api_key_hash VARCHAR(255) NOT NULL,
			enabled BOOLEAN NOT NULL DEFAULT TRUE,
			created_at DATETIME(3) NOT NULL,
			updated_at DATETIME(3) NOT NULL,
			KEY idx_api_clients_enabled (enabled)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS operation_audit_logs (
			id VARCHAR(64) PRIMARY KEY,
			operator_id VARCHAR(64) NULL,
			operator_name VARCHAR(128) NULL,
			operation_type VARCHAR(64) NOT NULL,
			target_type VARCHAR(64) NOT NULL,
			target_id VARCHAR(128) NULL,
			before_data JSON NULL,
			after_data JSON NULL,
			created_at DATETIME(3) NOT NULL,
			KEY idx_audit_target (target_type, target_id),
			KEY idx_audit_created_at (created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS admin_roles (
			id VARCHAR(64) PRIMARY KEY,
			name VARCHAR(64) NOT NULL,
			description VARCHAR(255) NULL,
			permissions JSON NOT NULL,
			is_system BOOLEAN NOT NULL DEFAULT FALSE,
			created_at DATETIME(3) NOT NULL,
			updated_at DATETIME(3) NOT NULL,
			UNIQUE KEY uk_role_name (name)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS admin_users (
			id VARCHAR(64) PRIMARY KEY,
			username VARCHAR(64) NOT NULL,
			phone VARCHAR(20) NOT NULL,
			email VARCHAR(128) NULL DEFAULT '',
			password_hash VARCHAR(255) NOT NULL,
			role_id VARCHAR(64) NOT NULL,
			enabled BOOLEAN NOT NULL DEFAULT TRUE,
			last_login_at DATETIME(3) NULL,
			created_at DATETIME(3) NOT NULL,
			updated_at DATETIME(3) NOT NULL,
			UNIQUE KEY uk_username (username),
			UNIQUE KEY uk_phone (phone),
			KEY idx_users_role (role_id),
			KEY idx_users_enabled (enabled)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS oceanengine_oauth_credentials (
			id VARCHAR(64) PRIMARY KEY,
			provider VARCHAR(32) NOT NULL,
			app_id VARCHAR(64) NOT NULL,
			secret TEXT NOT NULL,
			redirect_uri VARCHAR(1024) NULL,
			authorization_base_url VARCHAR(1024) NULL,
			scope VARCHAR(1024) NULL,
			material_auth VARCHAR(16) NULL,
			tool_range TEXT NULL,
			upstream_id VARCHAR(64) NULL,
			access_token TEXT NULL,
			refresh_token TEXT NULL,
			access_token_expires_at DATETIME(3) NULL,
			refresh_token_expires_at DATETIME(3) NULL,
			advertiser_ids JSON NULL,
			user_info_json JSON NULL,
			authorized_info_json JSON NULL,
			last_refresh_at DATETIME(3) NULL,
			last_refresh_error TEXT NULL,
			enabled BOOLEAN NOT NULL DEFAULT TRUE,
			created_at DATETIME(3) NOT NULL,
			updated_at DATETIME(3) NOT NULL,
			UNIQUE KEY uk_oauth_provider (provider),
			KEY idx_oauth_enabled_expires (enabled, access_token_expires_at),
			KEY idx_oauth_upstream (upstream_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`ALTER TABLE upstream_mcps MODIFY COLUMN tool_range TEXT NULL`,
		`ALTER TABLE oceanengine_oauth_credentials MODIFY COLUMN tool_range TEXT NULL`,
		`CREATE TABLE IF NOT EXISTS api_key_credentials (
			id VARCHAR(64) PRIMARY KEY,
			name VARCHAR(128) NOT NULL,
			api_key TEXT NULL,
			key_prefix VARCHAR(64) NULL,
			key_masked VARCHAR(255) NULL,
			scope VARCHAR(255) NULL,
			enabled BOOLEAN NOT NULL DEFAULT TRUE,
			created_at DATETIME(3) NOT NULL,
			updated_at DATETIME(3) NOT NULL,
			KEY idx_api_key_credentials_enabled (enabled),
			KEY idx_api_key_credentials_updated_at (updated_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS report_sync_runs (
			id VARCHAR(64) PRIMARY KEY,
			scope VARCHAR(128) NOT NULL,
			status VARCHAR(32) NOT NULL,
			triggered_by VARCHAR(128) NULL,
			started_at DATETIME(3) NOT NULL,
			finished_at DATETIME(3) NULL,
			summary_json JSON NULL,
			error_message TEXT NULL,
			created_at DATETIME(3) NOT NULL,
			updated_at DATETIME(3) NOT NULL,
			KEY idx_report_sync_runs_status_started_at (status, started_at),
			KEY idx_report_sync_runs_scope_started_at (scope, started_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS report_sync_records (
			id VARCHAR(64) PRIMARY KEY,
			run_id VARCHAR(64) NOT NULL,
			provider VARCHAR(64) NOT NULL,
			tool_name VARCHAR(255) NOT NULL,
			doc_path VARCHAR(1024) NOT NULL,
			title VARCHAR(255) NOT NULL,
			record_type VARCHAR(32) NOT NULL,
			entity_key VARCHAR(255) NOT NULL,
			parent_entity_key VARCHAR(255) NULL,
			payload_json JSON NULL,
			created_at DATETIME(3) NOT NULL,
			updated_at DATETIME(3) NOT NULL,
			KEY idx_report_sync_records_run_created_at (run_id, created_at),
			KEY idx_report_sync_records_entity_key (entity_key),
			KEY idx_report_sync_records_parent_entity_key (parent_entity_key)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS report_sync_relations (
			id VARCHAR(64) PRIMARY KEY,
			run_id VARCHAR(64) NOT NULL,
			source_key VARCHAR(255) NOT NULL,
			target_key VARCHAR(255) NOT NULL,
			relation_type VARCHAR(64) NOT NULL,
			metadata_json JSON NULL,
			created_at DATETIME(3) NOT NULL,
			KEY idx_report_sync_relations_run_created_at (run_id, created_at),
			KEY idx_report_sync_relations_source_key (source_key),
			KEY idx_report_sync_relations_target_key (target_key)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS structured_report_tables (
			name VARCHAR(191) PRIMARY KEY,
			provider VARCHAR(64) NOT NULL,
			tool_name VARCHAR(255) NOT NULL,
			doc_path VARCHAR(1024) NOT NULL,
			title VARCHAR(255) NOT NULL,
			description TEXT NULL,
			created_at DATETIME(3) NOT NULL,
			updated_at DATETIME(3) NOT NULL,
			KEY idx_structured_report_tables_provider (provider),
			KEY idx_structured_report_tables_tool_name (tool_name)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS structured_report_rows (
			id VARCHAR(64) PRIMARY KEY,
			table_name VARCHAR(191) NOT NULL,
			run_id VARCHAR(64) NOT NULL,
			provider VARCHAR(64) NOT NULL,
			tool_name VARCHAR(255) NOT NULL,
			doc_path VARCHAR(1024) NOT NULL,
			title VARCHAR(255) NOT NULL,
			record_type VARCHAR(32) NOT NULL,
			entity_key VARCHAR(255) NOT NULL,
			parent_entity_key VARCHAR(255) NULL,
			primary_id VARCHAR(255) NULL,
			primary_name VARCHAR(255) NULL,
			stat_time VARCHAR(128) NULL,
			start_time VARCHAR(128) NULL,
			end_time VARCHAR(128) NULL,
			status VARCHAR(128) NULL,
			cost DOUBLE NOT NULL DEFAULT 0,
			impressions BIGINT NOT NULL DEFAULT 0,
			clicks BIGINT NOT NULL DEFAULT 0,
			ctr DOUBLE NOT NULL DEFAULT 0,
			raw_json JSON NULL,
			created_at DATETIME(3) NOT NULL,
			updated_at DATETIME(3) NOT NULL,
			KEY idx_structured_report_rows_run_created_at (run_id, created_at),
			KEY idx_structured_report_rows_table_name (table_name),
			KEY idx_structured_report_rows_entity_key (entity_key),
			KEY idx_structured_report_rows_primary_id (primary_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		fmt.Sprintf("CREATE TABLE IF NOT EXISTS `%s` (\n\t\tid VARCHAR(64) PRIMARY KEY,\n\t\tadvertiser_id BIGINT NOT NULL,\n\t\tclue_id VARCHAR(128) NOT NULL,\n\t\traw_json JSON NULL,\n\t\tcreated_at DATETIME(3) NOT NULL,\n\t\tupdated_at DATETIME(3) NOT NULL,\n\t\tUNIQUE KEY uk_advertiser_clue (advertiser_id, clue_id),\n\t\tKEY idx_advertiser_updated_at (advertiser_id, updated_at),\n\t\tKEY idx_clue_id (clue_id)\n\t) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci", feiyuLeadTableName),
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	return s.seedDefaultRBAC()
}

func (s *MySQLStore) CreateUpstream(in model.UpstreamMCP) (model.UpstreamMCP, error) {
	in = PrepareUpstreamForCreate(in)
	_, err := s.db.Exec(`INSERT INTO upstream_mcps (id, name, provider_type, namespace, base_url, auth_type, api_key, access_token, tool_range, enabled, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, in.ID, in.Name, in.ProviderType, in.Namespace, in.BaseURL, in.AuthType, in.APIKey, in.AccessToken, in.ToolRange, in.Enabled, in.CreatedAt, in.UpdatedAt)
	return in, err
}

func (s *MySQLStore) ListUpstreams() ([]model.UpstreamMCP, error) {
	rows, err := s.db.Query(`SELECT id, name, provider_type, namespace, base_url, auth_type, api_key, access_token, tool_range, enabled, created_at, updated_at FROM upstream_mcps ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.UpstreamMCP{}
	for rows.Next() {
		item, err := scanUpstream(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *MySQLStore) GetUpstream(id string) (model.UpstreamMCP, bool, error) {
	row := s.db.QueryRow(`SELECT id, name, provider_type, namespace, base_url, auth_type, api_key, access_token, tool_range, enabled, created_at, updated_at FROM upstream_mcps WHERE id = ?`, id)
	item, err := scanUpstream(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.UpstreamMCP{}, false, nil
	}
	return item, err == nil, err
}

func (s *MySQLStore) UpdateUpstream(id string, patch model.UpstreamMCP) (model.UpstreamMCP, bool, error) {
	cur, ok, err := s.GetUpstream(id)
	if err != nil || !ok {
		return model.UpstreamMCP{}, ok, err
	}
	cur = MergeUpstreamPatch(cur, patch)
	_, err = s.db.Exec(`UPDATE upstream_mcps SET name=?, provider_type=?, namespace=?, base_url=?, auth_type=?, api_key=?, access_token=?, tool_range=?, enabled=?, updated_at=? WHERE id=?`, cur.Name, cur.ProviderType, cur.Namespace, cur.BaseURL, cur.AuthType, cur.APIKey, cur.AccessToken, cur.ToolRange, cur.Enabled, cur.UpdatedAt, cur.ID)
	return cur, err == nil, err
}

func (s *MySQLStore) ReplaceTools(upstream model.UpstreamMCP, tools []model.PublishedTool) ([]model.PublishedTool, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`DELETE FROM mcp_tools WHERE upstream_id = ?`, upstream.ID); err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	for _, tool := range tools {
		schemaJSON, _ := json.Marshal(tool.InputSchema)
		if _, err := tx.Exec(`INSERT INTO mcp_tools (name, description, input_schema, upstream_id, namespace, origin_tool_name, enabled) VALUES (?, ?, ?, ?, ?, ?, ?) ON DUPLICATE KEY UPDATE description=VALUES(description), input_schema=VALUES(input_schema), upstream_id=VALUES(upstream_id), namespace=VALUES(namespace), origin_tool_name=VALUES(origin_tool_name), enabled=VALUES(enabled)`, tool.Name, tool.Description, nullJSON(schemaJSON), tool.UpstreamID, tool.Namespace, tool.OriginToolName, tool.Enabled); err != nil {
			_ = tx.Rollback()
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return tools, nil
}

func (s *MySQLStore) ListTools() ([]model.PublishedTool, error) {
	return s.queryTools(`SELECT name, description, input_schema, upstream_id, namespace, origin_tool_name, enabled FROM mcp_tools WHERE enabled = TRUE ORDER BY namespace, name`)
}

func (s *MySQLStore) ListToolsByUpstream(upstreamID string) ([]model.PublishedTool, error) {
	return s.queryTools(`SELECT name, description, input_schema, upstream_id, namespace, origin_tool_name, enabled FROM mcp_tools WHERE upstream_id = ? ORDER BY name`, upstreamID)
}

func (s *MySQLStore) GetTool(name string) (model.PublishedTool, bool, error) {
	row := s.db.QueryRow(`SELECT name, description, input_schema, upstream_id, namespace, origin_tool_name, enabled FROM mcp_tools WHERE name = ?`, name)
	item, err := scanTool(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.PublishedTool{}, false, nil
	}
	return item, err == nil, err
}

func (s *MySQLStore) AppendLog(log model.CallLog) error {
	if log.ID == "" {
		log.ID = NewID("log")
	}
	if log.TraceID == "" {
		log.TraceID = NewID("trace")
	}
	if log.CreatedAt.IsZero() {
		log.CreatedAt = time.Now()
	}
	args, _ := json.Marshal(log.Arguments)
	_, err := s.db.Exec(`INSERT INTO mcp_call_logs (id, trace_id, tool_name, upstream_id, caller_ip, arguments_json, status, error_message, duration_ms, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, log.ID, log.TraceID, log.ToolName, log.UpstreamID, nullString(log.CallerIP), nullJSON(args), log.Status, log.ErrorMessage, log.DurationMS, log.CreatedAt)
	return err
}

func (s *MySQLStore) ListLogs() ([]model.CallLog, error) {
	rows, err := s.db.Query(`SELECT id, trace_id, tool_name, upstream_id, caller_ip, arguments_json, status, error_message, duration_ms, created_at FROM mcp_call_logs ORDER BY created_at DESC LIMIT 1000`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.CallLog{}
	for rows.Next() {
		var item model.CallLog
		var callerIP sql.NullString
		var args sql.NullString
		if err := rows.Scan(&item.ID, &item.TraceID, &item.ToolName, &item.UpstreamID, &callerIP, &args, &item.Status, &item.ErrorMessage, &item.DurationMS, &item.CreatedAt); err != nil {
			return nil, err
		}
		if callerIP.Valid {
			item.CallerIP = callerIP.String
		}
		if args.Valid && args.String != "" {
			_ = json.Unmarshal([]byte(args.String), &item.Arguments)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *MySQLStore) CreateAdminRole(in model.AdminRole) (model.AdminRole, error) {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("role")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	permissionsJSON, _ := json.Marshal(in.Permissions)
	_, err := s.db.Exec(`INSERT INTO admin_roles (id, name, description, permissions, is_system, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, in.ID, in.Name, nullString(in.Description), string(permissionsJSON), in.IsSystem, in.CreatedAt, in.UpdatedAt)
	return in, err
}

func (s *MySQLStore) ListAdminRoles() ([]model.AdminRole, error) {
	rows, err := s.db.Query(`SELECT id, name, description, permissions, is_system, created_at, updated_at FROM admin_roles ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.AdminRole{}
	for rows.Next() {
		item, err := scanAdminRole(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *MySQLStore) GetAdminRole(id string) (model.AdminRole, bool, error) {
	row := s.db.QueryRow(`SELECT id, name, description, permissions, is_system, created_at, updated_at FROM admin_roles WHERE id = ?`, id)
	item, err := scanAdminRole(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.AdminRole{}, false, nil
	}
	return item, err == nil, err
}

func (s *MySQLStore) UpdateAdminRole(id string, patch model.AdminRole) (model.AdminRole, bool, error) {
	cur, ok, err := s.GetAdminRole(id)
	if err != nil || !ok {
		return model.AdminRole{}, ok, err
	}
	cur = mergeAdminRolePatch(cur, patch)
	permissionsJSON, _ := json.Marshal(cur.Permissions)
	_, err = s.db.Exec(`UPDATE admin_roles SET name=?, description=?, permissions=?, is_system=?, updated_at=? WHERE id=?`, cur.Name, nullString(cur.Description), string(permissionsJSON), cur.IsSystem, cur.UpdatedAt, cur.ID)
	return cur, err == nil, err
}

func (s *MySQLStore) DeleteAdminRole(id string) error {
	_, err := s.db.Exec(`DELETE FROM admin_roles WHERE id = ?`, id)
	return err
}

func (s *MySQLStore) CreateAdminUser(in model.AdminUser) (model.AdminUser, error) {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("user")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	_, err := s.db.Exec(`INSERT INTO admin_users (id, username, phone, email, password_hash, role_id, enabled, last_login_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, in.ID, in.Username, in.Phone, in.Email, in.PasswordHash, in.RoleID, in.Enabled, nullTime(in.LastLoginAt), in.CreatedAt, in.UpdatedAt)
	if err != nil {
		return model.AdminUser{}, err
	}
	out, _, err := s.GetAdminUser(in.ID)
	return out, err
}

func (s *MySQLStore) ListAdminUsers() ([]model.AdminUser, error) {
	rows, err := s.db.Query(`SELECT u.id, u.username, u.phone, u.email, u.password_hash, u.role_id, r.name, r.permissions, u.enabled, u.last_login_at, u.created_at, u.updated_at FROM admin_users u LEFT JOIN admin_roles r ON r.id = u.role_id ORDER BY u.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.AdminUser{}
	for rows.Next() {
		item, err := scanAdminUser(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *MySQLStore) GetAdminUser(id string) (model.AdminUser, bool, error) {
	row := s.db.QueryRow(`SELECT u.id, u.username, u.phone, u.email, u.password_hash, u.role_id, r.name, r.permissions, u.enabled, u.last_login_at, u.created_at, u.updated_at FROM admin_users u LEFT JOIN admin_roles r ON r.id = u.role_id WHERE u.id = ?`, id)
	item, err := scanAdminUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.AdminUser{}, false, nil
	}
	return item, err == nil, err
}

func (s *MySQLStore) GetAdminUserByUsername(username string) (model.AdminUser, bool, error) {
	row := s.db.QueryRow(`SELECT u.id, u.username, u.phone, u.email, u.password_hash, u.role_id, r.name, r.permissions, u.enabled, u.last_login_at, u.created_at, u.updated_at FROM admin_users u LEFT JOIN admin_roles r ON r.id = u.role_id WHERE u.username = ?`, strings.TrimSpace(username))
	item, err := scanAdminUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.AdminUser{}, false, nil
	}
	return item, err == nil, err
}

func (s *MySQLStore) UpdateAdminUser(id string, patch model.AdminUser) (model.AdminUser, bool, error) {
	cur, ok, err := s.GetAdminUser(id)
	if err != nil || !ok {
		return model.AdminUser{}, ok, err
	}
	cur = mergeAdminUserPatch(cur, patch)
	_, err = s.db.Exec(`UPDATE admin_users SET username=?, phone=?, email=?, password_hash=?, role_id=?, enabled=?, last_login_at=?, updated_at=? WHERE id=?`, cur.Username, cur.Phone, cur.Email, cur.PasswordHash, cur.RoleID, cur.Enabled, nullTime(cur.LastLoginAt), cur.UpdatedAt, cur.ID)
	if err != nil {
		return model.AdminUser{}, false, err
	}
	out, _, err := s.GetAdminUser(id)
	return out, err == nil, err
}

func (s *MySQLStore) DeleteAdminUser(id string) error {
	_, err := s.db.Exec(`DELETE FROM admin_users WHERE id = ?`, id)
	return err
}

func (s *MySQLStore) CountAdminUsers() (int, error) {
	var total int
	err := s.db.QueryRow(`SELECT COUNT(1) FROM admin_users`).Scan(&total)
	return total, err
}

func (s *MySQLStore) TouchAdminUserLastLogin(id string, at time.Time) error {
	_, err := s.db.Exec(`UPDATE admin_users SET last_login_at=?, updated_at=? WHERE id=?`, at, time.Now(), id)
	return err
}

func (s *MySQLStore) SaveOceanEngineOAuthCredential(in model.OceanEngineOAuthCredential) (model.OceanEngineOAuthCredential, error) {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("oe_oauth")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	advertiserIDs, _ := json.Marshal(in.AdvertiserIDs)
	_, err := s.db.Exec(`INSERT INTO oceanengine_oauth_credentials (id, provider, app_id, secret, redirect_uri, authorization_base_url, scope, material_auth, tool_range, upstream_id, access_token, refresh_token, access_token_expires_at, refresh_token_expires_at, advertiser_ids, user_info_json, authorized_info_json, last_refresh_at, last_refresh_error, enabled, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON DUPLICATE KEY UPDATE app_id=VALUES(app_id), secret=VALUES(secret), redirect_uri=VALUES(redirect_uri), authorization_base_url=VALUES(authorization_base_url), scope=VALUES(scope), material_auth=VALUES(material_auth), tool_range=VALUES(tool_range), upstream_id=VALUES(upstream_id), access_token=VALUES(access_token), refresh_token=VALUES(refresh_token), access_token_expires_at=VALUES(access_token_expires_at), refresh_token_expires_at=VALUES(refresh_token_expires_at), advertiser_ids=VALUES(advertiser_ids), user_info_json=VALUES(user_info_json), authorized_info_json=VALUES(authorized_info_json), last_refresh_at=VALUES(last_refresh_at), last_refresh_error=VALUES(last_refresh_error), enabled=VALUES(enabled), updated_at=VALUES(updated_at)`, in.ID, in.Provider, in.AppID, in.Secret, in.RedirectURI, in.AuthorizationBaseURL, in.Scope, in.MaterialAuth, in.ToolRange, in.UpstreamID, in.AccessToken, in.RefreshToken, nullTime(in.AccessTokenExpiresAt), nullTime(in.RefreshTokenExpiresAt), nullJSON(advertiserIDs), nullString(in.UserInfoJSON), nullString(in.AuthorizedInfoJSON), nullTime(in.LastRefreshAt), in.LastRefreshError, in.Enabled, in.CreatedAt, in.UpdatedAt)
	return in, err
}

func (s *MySQLStore) ListOceanEngineOAuthCredentials() ([]model.OceanEngineOAuthCredential, error) {
	rows, err := s.db.Query(`SELECT id, provider, app_id, secret, redirect_uri, authorization_base_url, scope, material_auth, tool_range, upstream_id, access_token, refresh_token, access_token_expires_at, refresh_token_expires_at, advertiser_ids, user_info_json, authorized_info_json, last_refresh_at, last_refresh_error, enabled, created_at, updated_at FROM oceanengine_oauth_credentials ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.OceanEngineOAuthCredential{}
	for rows.Next() {
		item, err := scanOceanEngineOAuthCredential(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *MySQLStore) GetOceanEngineOAuthCredential(id string) (model.OceanEngineOAuthCredential, bool, error) {
	row := s.db.QueryRow(`SELECT id, provider, app_id, secret, redirect_uri, authorization_base_url, scope, material_auth, tool_range, upstream_id, access_token, refresh_token, access_token_expires_at, refresh_token_expires_at, advertiser_ids, user_info_json, authorized_info_json, last_refresh_at, last_refresh_error, enabled, created_at, updated_at FROM oceanengine_oauth_credentials WHERE id = ?`, id)
	item, err := scanOceanEngineOAuthCredential(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.OceanEngineOAuthCredential{}, false, nil
	}
	return item, err == nil, err
}

func (s *MySQLStore) GetOceanEngineOAuthCredentialByProvider(provider string) (model.OceanEngineOAuthCredential, bool, error) {
	row := s.db.QueryRow(`SELECT id, provider, app_id, secret, redirect_uri, authorization_base_url, scope, material_auth, tool_range, upstream_id, access_token, refresh_token, access_token_expires_at, refresh_token_expires_at, advertiser_ids, user_info_json, authorized_info_json, last_refresh_at, last_refresh_error, enabled, created_at, updated_at FROM oceanengine_oauth_credentials WHERE provider = ? AND enabled = TRUE`, provider)
	item, err := scanOceanEngineOAuthCredential(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.OceanEngineOAuthCredential{}, false, nil
	}
	return item, err == nil, err
}

func (s *MySQLStore) UpdateOceanEngineOAuthCredential(id string, patch model.OceanEngineOAuthCredential) (model.OceanEngineOAuthCredential, bool, error) {
	cur, ok, err := s.GetOceanEngineOAuthCredential(id)
	if err != nil || !ok {
		return model.OceanEngineOAuthCredential{}, ok, err
	}
	cur = MergeOceanEngineOAuthCredentialPatch(cur, patch)
	advertiserIDs, _ := json.Marshal(cur.AdvertiserIDs)
	_, err = s.db.Exec(`UPDATE oceanengine_oauth_credentials SET provider=?, app_id=?, secret=?, redirect_uri=?, authorization_base_url=?, scope=?, material_auth=?, tool_range=?, upstream_id=?, access_token=?, refresh_token=?, access_token_expires_at=?, refresh_token_expires_at=?, advertiser_ids=?, user_info_json=?, authorized_info_json=?, last_refresh_at=?, last_refresh_error=?, enabled=?, updated_at=? WHERE id=?`, cur.Provider, cur.AppID, cur.Secret, cur.RedirectURI, cur.AuthorizationBaseURL, cur.Scope, cur.MaterialAuth, cur.ToolRange, cur.UpstreamID, cur.AccessToken, cur.RefreshToken, nullTime(cur.AccessTokenExpiresAt), nullTime(cur.RefreshTokenExpiresAt), nullJSON(advertiserIDs), nullString(cur.UserInfoJSON), nullString(cur.AuthorizedInfoJSON), nullTime(cur.LastRefreshAt), cur.LastRefreshError, cur.Enabled, cur.UpdatedAt, cur.ID)
	return cur, err == nil, err
}

func (s *MySQLStore) CreateAPIKeyCredential(in model.APIKeyCredential) (model.APIKeyCredential, error) {
	now := time.Now()
	if in.ID == "" {
		in.ID = NewID("api_key")
	}
	if in.CreatedAt.IsZero() {
		in.CreatedAt = now
	}
	in.UpdatedAt = now
	_, err := s.db.Exec(`INSERT INTO api_key_credentials (id, name, api_key, key_prefix, key_masked, scope, enabled, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, in.ID, in.Name, nullString(in.Key), nullString(in.KeyPrefix), nullString(in.KeyMasked), nullString(in.Scope), in.Enabled, in.CreatedAt, in.UpdatedAt)
	return in, err
}

func (s *MySQLStore) ListAPIKeyCredentials() ([]model.APIKeyCredential, error) {
	rows, err := s.db.Query(`SELECT id, name, api_key, key_prefix, key_masked, scope, enabled, created_at, updated_at FROM api_key_credentials ORDER BY updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.APIKeyCredential{}
	for rows.Next() {
		item, err := scanAPIKeyCredential(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *MySQLStore) GetAPIKeyCredential(id string) (model.APIKeyCredential, bool, error) {
	row := s.db.QueryRow(`SELECT id, name, api_key, key_prefix, key_masked, scope, enabled, created_at, updated_at FROM api_key_credentials WHERE id = ?`, id)
	item, err := scanAPIKeyCredential(row)
	if errors.Is(err, sql.ErrNoRows) {
		return model.APIKeyCredential{}, false, nil
	}
	return item, err == nil, err
}

func (s *MySQLStore) UpdateAPIKeyCredential(id string, patch model.APIKeyCredential) (model.APIKeyCredential, bool, error) {
	cur, ok, err := s.GetAPIKeyCredential(id)
	if err != nil || !ok {
		return model.APIKeyCredential{}, ok, err
	}
	if patch.Name != "" {
		cur.Name = patch.Name
	}
	if patch.Key != "" {
		cur.Key = patch.Key
	}
	if patch.KeyPrefix != "" {
		cur.KeyPrefix = patch.KeyPrefix
	}
	if patch.KeyMasked != "" {
		cur.KeyMasked = patch.KeyMasked
	}
	if patch.Scope != "" {
		cur.Scope = patch.Scope
	}
	cur.Enabled = patch.Enabled
	cur.UpdatedAt = time.Now()
	_, err = s.db.Exec(`UPDATE api_key_credentials SET name=?, api_key=?, key_prefix=?, key_masked=?, scope=?, enabled=?, updated_at=? WHERE id=?`, cur.Name, nullString(cur.Key), nullString(cur.KeyPrefix), nullString(cur.KeyMasked), nullString(cur.Scope), cur.Enabled, cur.UpdatedAt, cur.ID)
	return cur, err == nil, err
}

func (s *MySQLStore) DeleteAPIKeyCredential(id string) error {
	_, err := s.db.Exec(`DELETE FROM api_key_credentials WHERE id = ?`, id)
	return err
}

func (s *MySQLStore) Close() error { return s.db.Close() }

func (s *MySQLStore) seedDefaultRBAC() error {
	roles := []model.AdminRole{
		{ID: "role_super_admin", Name: "超级管理员", Description: "拥有系统全部权限", Permissions: []model.AdminPermission{model.PermissionAll}, IsSystem: true},
		{ID: "role_admin", Name: "管理员", Description: "日常运营管理权限", Permissions: []model.AdminPermission{model.PermissionDashboardRead, model.PermissionUpstreamRead, model.PermissionUpstreamWrite, model.PermissionOAuthRead, model.PermissionOAuthWrite, model.PermissionLogsRead, model.PermissionAdvertisersRead, model.PermissionToolsRead, model.PermissionToolsSync, model.PermissionAPIKeyRead, model.PermissionAPIKeyWrite}, IsSystem: true},
		{ID: "role_viewer", Name: "只读用户", Description: "仅可查看数据", Permissions: []model.AdminPermission{model.PermissionDashboardRead, model.PermissionUpstreamRead, model.PermissionOAuthRead, model.PermissionLogsRead, model.PermissionAdvertisersRead, model.PermissionToolsRead, model.PermissionAPIKeyRead}, IsSystem: true},
	}
	for _, role := range roles {
		permissionsJSON, _ := json.Marshal(role.Permissions)
		if _, err := s.db.Exec(`INSERT INTO admin_roles (id, name, description, permissions, is_system, created_at, updated_at) VALUES (?, ?, ?, ?, ?, NOW(3), NOW(3)) ON DUPLICATE KEY UPDATE id=id`, role.ID, role.Name, role.Description, string(permissionsJSON), role.IsSystem); err != nil {
			return err
		}
	}
	_, err := s.db.Exec(`INSERT INTO admin_users (id, username, phone, email, password_hash, role_id, enabled, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, TRUE, NOW(3), NOW(3)) ON DUPLICATE KEY UPDATE id=id`, "user_default_admin", "admin", "13800000000", "admin@example.com", "$2a$10$4GfD0QbE3kA8M6B7zM2JZeKfWmJ0GQxP0yQz4JY6h0yKfM7zYq6QK", "role_super_admin")
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO api_key_credentials (id, name, key_prefix, key_masked, scope, enabled, created_at, updated_at) VALUES (?, ?, ?, ?, ?, TRUE, NOW(3), NOW(3)) ON DUPLICATE KEY UPDATE id=id`, "api_key_default", "默认接入密钥", "mkp_live", "mkp_live_xxxx_xxxx_ab12", "全部 MCP 工具调用")
	return err
}

func (s *MySQLStore) queryTools(query string, args ...any) ([]model.PublishedTool, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []model.PublishedTool{}
	for rows.Next() {
		item, err := scanTool(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

type scanner interface {
	Scan(dest ...any) error
}

func scanUpstream(row scanner) (model.UpstreamMCP, error) {
	var item model.UpstreamMCP
	if err := row.Scan(&item.ID, &item.Name, &item.ProviderType, &item.Namespace, &item.BaseURL, &item.AuthType, &item.APIKey, &item.AccessToken, &item.ToolRange, &item.Enabled, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return model.UpstreamMCP{}, err
	}
	return item, nil
}

func scanTool(row scanner) (model.PublishedTool, error) {
	var item model.PublishedTool
	var schema sql.NullString
	if err := row.Scan(&item.Name, &item.Description, &schema, &item.UpstreamID, &item.Namespace, &item.OriginToolName, &item.Enabled); err != nil {
		return model.PublishedTool{}, err
	}
	if schema.Valid && schema.String != "" {
		_ = json.Unmarshal([]byte(schema.String), &item.InputSchema)
	}
	return item, nil
}

func scanAdminRole(row scanner) (model.AdminRole, error) {
	var item model.AdminRole
	var description sql.NullString
	var permissions sql.NullString
	if err := row.Scan(&item.ID, &item.Name, &description, &permissions, &item.IsSystem, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return model.AdminRole{}, err
	}
	if description.Valid {
		item.Description = description.String
	}
	if permissions.Valid && permissions.String != "" {
		_ = json.Unmarshal([]byte(permissions.String), &item.Permissions)
	}
	return item, nil
}

func scanAdminUser(row scanner) (model.AdminUser, error) {
	var item model.AdminUser
	var email, roleName, permissions sql.NullString
	var lastLogin sql.NullTime
	if err := row.Scan(&item.ID, &item.Username, &item.Phone, &email, &item.PasswordHash, &item.RoleID, &roleName, &permissions, &item.Enabled, &lastLogin, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return model.AdminUser{}, err
	}
	if email.Valid {
		item.Email = email.String
	}
	if roleName.Valid {
		item.RoleName = roleName.String
	}
	if permissions.Valid && permissions.String != "" {
		_ = json.Unmarshal([]byte(permissions.String), &item.Permissions)
	}
	if lastLogin.Valid {
		item.LastLoginAt = lastLogin.Time
	}
	return item, nil
}

func scanOceanEngineOAuthCredential(row scanner) (model.OceanEngineOAuthCredential, error) {
	var item model.OceanEngineOAuthCredential
	var accessExpires, refreshExpires, lastRefresh sql.NullTime
	var advertiserIDs, userInfo, authorizedInfo sql.NullString
	if err := row.Scan(&item.ID, &item.Provider, &item.AppID, &item.Secret, &item.RedirectURI, &item.AuthorizationBaseURL, &item.Scope, &item.MaterialAuth, &item.ToolRange, &item.UpstreamID, &item.AccessToken, &item.RefreshToken, &accessExpires, &refreshExpires, &advertiserIDs, &userInfo, &authorizedInfo, &lastRefresh, &item.LastRefreshError, &item.Enabled, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return model.OceanEngineOAuthCredential{}, err
	}
	if accessExpires.Valid {
		item.AccessTokenExpiresAt = accessExpires.Time
	}
	if refreshExpires.Valid {
		item.RefreshTokenExpiresAt = refreshExpires.Time
	}
	if lastRefresh.Valid {
		item.LastRefreshAt = lastRefresh.Time
	}
	if advertiserIDs.Valid && advertiserIDs.String != "" {
		_ = json.Unmarshal([]byte(advertiserIDs.String), &item.AdvertiserIDs)
	}
	if userInfo.Valid {
		item.UserInfoJSON = userInfo.String
	}
	if authorizedInfo.Valid {
		item.AuthorizedInfoJSON = authorizedInfo.String
	}
	return item, nil
}

func scanAPIKeyCredential(row scanner) (model.APIKeyCredential, error) {
	var item model.APIKeyCredential
	var apiKey, keyPrefix, keyMasked, scope sql.NullString
	if err := row.Scan(&item.ID, &item.Name, &apiKey, &keyPrefix, &keyMasked, &scope, &item.Enabled, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return model.APIKeyCredential{}, err
	}
	if apiKey.Valid {
		item.Key = apiKey.String
	}
	if keyPrefix.Valid {
		item.KeyPrefix = keyPrefix.String
	}
	if keyMasked.Valid {
		item.KeyMasked = keyMasked.String
	}
	if scope.Valid {
		item.Scope = scope.String
	}
	return item, nil
}

func nullJSON(b []byte) any {
	if len(b) == 0 || string(b) == "null" {
		return nil
	}
	return string(b)
}

func nullString(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func nullTime(v time.Time) any {
	if v.IsZero() {
		return nil
	}
	return v
}
