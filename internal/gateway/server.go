package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"mcp-platform/internal/localtools"
	"mcp-platform/internal/model"
	"mcp-platform/internal/proxy"
	"mcp-platform/pkg/mcpproto"
)

type Server struct {
	store proxy.Repository
	local *localtools.Service
}

func NewServer(store proxy.Repository, local *localtools.Service) *Server {
	return &Server{store: store, local: local}
}

func (s *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc("/mcp", s.handleMCP)
}

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
		return
	}
	var req mcpproto.JSONRPCRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, mcpproto.NewError(nil, -32700, "解析请求失败", err.Error()))
		return
	}
	callerIP := extractCallerIP(r)
	resp := s.dispatch(r.Context(), req, callerIP)
	if strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		b, _ := json.Marshal(resp)
		_, _ = w.Write([]byte("event: message\n"))
		_, _ = w.Write([]byte("data: " + string(b) + "\n\n"))
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) dispatch(ctx context.Context, req mcpproto.JSONRPCRequest, callerIP string) mcpproto.JSONRPCResponse {
	switch req.Method {
	case "initialize":
		return mcpproto.NewResult(req.ID, map[string]any{"protocolVersion": "2024-11-05", "serverInfo": map[string]any{"name": "mcp-platform-gateway", "version": "0.1.0"}, "capabilities": map[string]any{"tools": map[string]any{}}})
	case "notifications/initialized":
		return mcpproto.NewResult(req.ID, map[string]any{})
	case "tools/list":
		if s.local == nil {
			return mcpproto.NewError(req.ID, -32000, "本地 API 工具服务未初始化", nil)
		}
		return mcpproto.NewResult(req.ID, mcpproto.ToolsListResult{Tools: s.local.Tools()})
	case "tools/call":
		var params mcpproto.ToolsCallParams
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return mcpproto.NewError(req.ID, -32602, "请求参数无效", err.Error())
		}
		start := time.Now()
		result, toolName, err := s.callLocalTool(ctx, params.Name, params.Arguments)
		log := model.CallLog{ID: proxy.NewID("log"), TraceID: proxy.NewID("trace"), ToolName: toolName, CallerIP: callerIP, Arguments: params.Arguments, Status: "success", DurationMS: time.Since(start).Milliseconds(), CreatedAt: time.Now()}
		if err != nil {
			log.Status = "error"
			log.ErrorMessage = err.Error()
			_ = s.store.AppendLog(log)
			return mcpproto.NewError(req.ID, -32000, err.Error(), nil)
		}
		_ = s.store.AppendLog(log)
		return mcpproto.NewResult(req.ID, result)
	default:
		return mcpproto.NewError(req.ID, -32601, "方法不存在", req.Method)
	}
}

func (s *Server) callLocalTool(ctx context.Context, name string, args map[string]any) (mcpproto.ToolsCallResult, string, error) {
	if s.local == nil {
		return mcpproto.ToolsCallResult{}, name, errors.New("本地 API 工具服务未初始化")
	}
	res, spec, err := s.local.Call(ctx, name, args)
	if err != nil {
		return mcpproto.ToolsCallResult{}, name, err
	}
	return res, spec.Name, nil
}

// extractCallerIP 从请求中提取调用方真实 IP，
// 优先读取反向代理设置的标准头，回退到 RemoteAddr。
func extractCallerIP(r *http.Request) string {
	// X-Forwarded-For 可能包含多个 IP（client, proxy1, proxy2），取第一个
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if idx := strings.IndexByte(xff, ','); idx > 0 {
			return strings.TrimSpace(xff[:idx])
		}
		return strings.TrimSpace(xff)
	}
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return strings.TrimSpace(xri)
	}
	// RemoteAddr 格式通常为 ip:port
	addr := r.RemoteAddr
	if idx := strings.LastIndex(addr, ":"); idx > 0 {
		return addr[:idx]
	}
	return addr
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
