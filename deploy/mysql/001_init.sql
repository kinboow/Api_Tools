CREATE TABLE IF NOT EXISTS upstream_mcps (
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
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS mcp_tools (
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
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS mcp_call_logs (
  id VARCHAR(64) PRIMARY KEY,
  trace_id VARCHAR(64) NOT NULL,
  tool_name VARCHAR(255) NOT NULL,
  upstream_id VARCHAR(64) NULL,
  arguments_json JSON NULL,
  status VARCHAR(32) NOT NULL,
  error_message TEXT NULL,
  duration_ms BIGINT NOT NULL DEFAULT 0,
  created_at DATETIME(3) NOT NULL,
  KEY idx_logs_trace_id (trace_id),
  KEY idx_logs_tool_time (tool_name, created_at),
  KEY idx_logs_status_time (status, created_at),
  KEY idx_logs_created_at (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS api_clients (
  id VARCHAR(64) PRIMARY KEY,
  name VARCHAR(128) NOT NULL,
  api_key_hash VARCHAR(255) NOT NULL,
  enabled BOOLEAN NOT NULL DEFAULT TRUE,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  KEY idx_api_clients_enabled (enabled)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS operation_audit_logs (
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
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS admin_roles (
  id VARCHAR(64) PRIMARY KEY,
  name VARCHAR(64) NOT NULL,
  description VARCHAR(255) NULL,
  permissions JSON NOT NULL,
  is_system BOOLEAN NOT NULL DEFAULT FALSE,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  UNIQUE KEY uk_role_name (name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS admin_users (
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
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT INTO admin_roles (id, name, description, permissions, is_system, created_at, updated_at)
SELECT 'role_super_admin', '超级管理员', '拥有系统全部权限', JSON_ARRAY('*'), TRUE, NOW(3), NOW(3)
WHERE NOT EXISTS (SELECT 1 FROM admin_roles WHERE id = 'role_super_admin');

INSERT INTO admin_roles (id, name, description, permissions, is_system, created_at, updated_at)
SELECT 'role_admin', '管理员', '日常运营管理权限', JSON_ARRAY('upstream:read', 'upstream:write', 'oauth:read', 'oauth:write', 'logs:read', 'advertisers:read', 'tools:read', 'tools:sync'), TRUE, NOW(3), NOW(3)
WHERE NOT EXISTS (SELECT 1 FROM admin_roles WHERE id = 'role_admin');

INSERT INTO admin_roles (id, name, description, permissions, is_system, created_at, updated_at)
SELECT 'role_viewer', '只读用户', '仅可查看数据', JSON_ARRAY('upstream:read', 'oauth:read', 'logs:read', 'advertisers:read', 'tools:read'), TRUE, NOW(3), NOW(3)
WHERE NOT EXISTS (SELECT 1 FROM admin_roles WHERE id = 'role_viewer');

INSERT INTO admin_users (id, username, phone, email, password_hash, role_id, enabled, last_login_at, created_at, updated_at)
SELECT 'user_default_admin', 'admin', '13800000000', 'admin@example.com', '$2a$10$4GfD0QbE3kA8M6B7zM2JZeKfWmJ0GQxP0yQz4JY6h0yKfM7zYq6QK', 'role_super_admin', TRUE, NULL, NOW(3), NOW(3)
WHERE NOT EXISTS (SELECT 1 FROM admin_users WHERE id = 'user_default_admin');

CREATE TABLE IF NOT EXISTS marketing_feiyu_leads (
  id VARCHAR(64) PRIMARY KEY,
  advertiser_id BIGINT NOT NULL,
  clue_id VARCHAR(128) NOT NULL,
  raw_json JSON NULL,
  created_at DATETIME(3) NOT NULL,
  updated_at DATETIME(3) NOT NULL,
  UNIQUE KEY uk_advertiser_clue (advertiser_id, clue_id),
  KEY idx_advertiser_updated_at (advertiser_id, updated_at),
  KEY idx_clue_id (clue_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
