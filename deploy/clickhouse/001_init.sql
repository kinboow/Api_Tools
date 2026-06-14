CREATE DATABASE IF NOT EXISTS mcp_logs;

CREATE TABLE IF NOT EXISTS mcp_logs.mcp_call_logs
(
  id String,
  trace_id String,
  tool_name String,
  upstream_id String,
  status String,
  error_message String,
  duration_ms Int64,
  request_time DateTime64(3),
  created_date Date DEFAULT toDate(request_time)
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(created_date)
ORDER BY (created_date, tool_name, trace_id);

CREATE TABLE IF NOT EXISTS mcp_logs.mcp_call_payloads
(
  trace_id String,
  request_arguments String,
  upstream_request_body String,
  response_body String,
  response_summary String,
  request_time DateTime64(3),
  created_date Date DEFAULT toDate(request_time)
)
ENGINE = MergeTree
PARTITION BY toYYYYMM(created_date)
ORDER BY (created_date, trace_id);
