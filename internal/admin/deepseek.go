package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"mcp-platform/internal/ai"
	"mcp-platform/internal/model"
	"mcp-platform/pkg/mcpproto"
)

// MCPClientConfig 配置 DeepSeek Chat 通过 MCP 协议调用工具时的连接信息。
type MCPClientConfig struct {
	// Endpoint 是 MCP 网关的完整 URL，例如 http://127.0.0.1:8080/mcp
	Endpoint string
	// APIKey 用于 MCP 网关鉴权（X-API-Key 头），如果网关开启了 RequireMCPAuth 则必填
	APIKey string
	// Timeout HTTP 请求超时
	Timeout time.Duration
}

type deepSeekChatRequest struct {
	Message      string   `json:"message"`
	ToolNames    []string `json:"toolNames,omitempty"`
	SystemPrompt string   `json:"systemPrompt,omitempty"`
	MaxToolCalls int      `json:"maxToolCalls,omitempty"`
	APIKey       string   `json:"apiKey,omitempty"`
}

func (s *Server) handleDeepSeekChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
		return
	}
	if s.ai == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "AI 服务未初始化"})
		return
	}
	var in deepSeekChatRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请求参数格式不正确"})
		return
	}
	if s.local == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "本地工具服务未初始化"})
		return
	}
	// 将本地工具转换为 PublishedTool 格式注入到 ChatRequest，
	// 这样 AI 看到的工具名和 MCP 网关使用的名称一致。
	localMCPTools := s.local.Tools()
	publishedTools := make([]model.PublishedTool, 0, len(localMCPTools))
	for _, t := range localMCPTools {
		publishedTools = append(publishedTools, model.PublishedTool{
			Name:        t.Name,
			Description: t.Description,
			InputSchema: t.InputSchema,
			Enabled:     true,
		})
	}

	// 构建 callTool 回调：优先通过 MCP 协议调用（走 /mcp 端点），
	// 如果未配置 MCP 端点则回退到直接调用本地工具。
	callTool := s.buildCallToolFunc(r)

	res, err := s.ai.Chat(r.Context(), ai.ChatRequest{
		Message:      strings.TrimSpace(in.Message),
		ToolNames:    in.ToolNames,
		SystemPrompt: in.SystemPrompt,
		MaxToolCalls: in.MaxToolCalls,
		APIKey:       strings.TrimSpace(in.APIKey),
		Tools:        publishedTools,
	}, callTool)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// buildCallToolFunc 返回一个工具调用函数。
// 如果配置了 mcpClient（MCP 端点地址），则通过 HTTP 走 MCP 协议调用，
// 这样工具调用会经过 API Key 鉴权、IP 日志记录等统一流程。
// 否则回退到直接调用 s.local.Call()。
func (s *Server) buildCallToolFunc(r *http.Request) func(context.Context, string, map[string]any) (mcpproto.ToolsCallResult, string, error) {
	if s.mcpClient.Endpoint != "" {
		return func(ctx context.Context, name string, args map[string]any) (mcpproto.ToolsCallResult, string, error) {
			return s.callToolViaMCP(ctx, name, args, r)
		}
	}
	// 回退：直接调用本地工具
	return func(ctx context.Context, name string, args map[string]any) (mcpproto.ToolsCallResult, string, error) {
		result, spec, err := s.local.Call(ctx, name, args)
		return result, spec.Name, err
	}
}

// callToolViaMCP 通过 HTTP POST 请求 MCP 网关的 /mcp 端点执行 tools/call。
// 这样每次 AI 工具调用都会：
// 1. 经过 API Key 鉴权（如果网关开启了 RequireMCPAuth）
// 2. 被记录到 CallLog（含 CallerIP 等信息）
// 3. 走统一的工具名模糊匹配逻辑
func (s *Server) callToolViaMCP(ctx context.Context, name string, args map[string]any, originalReq *http.Request) (mcpproto.ToolsCallResult, string, error) {
	// 构造 MCP JSON-RPC 请求
	params := mcpproto.ToolsCallParams{
		Name:      name,
		Arguments: args,
	}
	paramsJSON, err := json.Marshal(params)
	if err != nil {
		return mcpproto.ToolsCallResult{}, name, fmt.Errorf("序列化工具参数失败: %w", err)
	}
	rpcReq := mcpproto.JSONRPCRequest{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`"ai-tool-call"`),
		Method:  "tools/call",
		Params:  paramsJSON,
	}
	body, err := json.Marshal(rpcReq)
	if err != nil {
		return mcpproto.ToolsCallResult{}, name, fmt.Errorf("序列化 RPC 请求失败: %w", err)
	}

	timeout := s.mcpClient.Timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	httpClient := &http.Client{Timeout: timeout}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.mcpClient.Endpoint, bytes.NewReader(body))
	if err != nil {
		return mcpproto.ToolsCallResult{}, name, fmt.Errorf("创建 MCP 请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	// 传递 API Key 用于 MCP 网关鉴权
	if s.mcpClient.APIKey != "" {
		req.Header.Set("X-API-Key", s.mcpClient.APIKey)
	}

	// 转发原始请求的 IP 信息，使网关能正确记录调用来源
	if xff := originalReq.Header.Get("X-Forwarded-For"); xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	} else if xri := originalReq.Header.Get("X-Real-IP"); xri != "" {
		req.Header.Set("X-Forwarded-For", xri)
	} else if originalReq.RemoteAddr != "" {
		// 提取 IP 部分（去掉端口）
		addr := originalReq.RemoteAddr
		if idx := strings.LastIndex(addr, ":"); idx > 0 {
			addr = addr[:idx]
		}
		req.Header.Set("X-Forwarded-For", addr)
	}

	resp, err := httpClient.Do(req)
	if err != nil {
		return mcpproto.ToolsCallResult{}, name, fmt.Errorf("MCP 请求失败: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return mcpproto.ToolsCallResult{}, name, fmt.Errorf("读取 MCP 响应失败: %w", err)
	}

	// 解析 JSON-RPC 响应
	var rpcResp mcpproto.JSONRPCResponse
	if err := json.Unmarshal(respBody, &rpcResp); err != nil {
		return mcpproto.ToolsCallResult{}, name, fmt.Errorf("解析 MCP 响应失败: %w (body: %s)", err, string(respBody))
	}

	// 检查是否有错误
	if rpcResp.Error != nil {
		return mcpproto.ToolsCallResult{}, name, fmt.Errorf("MCP 工具调用失败: %s", rpcResp.Error.Message)
	}

	// 解析 result
	if rpcResp.Result == nil {
		return mcpproto.ToolsCallResult{}, name, fmt.Errorf("MCP 响应缺少 result 字段")
	}
	resultJSON, err := json.Marshal(rpcResp.Result)
	if err != nil {
		return mcpproto.ToolsCallResult{}, name, fmt.Errorf("序列化 MCP result 失败: %w", err)
	}
	var toolResult mcpproto.ToolsCallResult
	if err := json.Unmarshal(resultJSON, &toolResult); err != nil {
		return mcpproto.ToolsCallResult{}, name, fmt.Errorf("解析工具调用结果失败: %w", err)
	}

	return toolResult, name, nil
}
