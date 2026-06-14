package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"

	"mcp-platform/pkg/mcpproto"
)

func main() {
	addr := getenv("MOCK_MCP_ADDR", ":18080")
	mux := http.NewServeMux()
	mux.HandleFunc("/mcp", handleMCP)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	log.Printf("mock mcp server listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}

func handleMCP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var req mcpproto.JSONRPCRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, mcpproto.NewError(nil, -32700, "parse error", err.Error()))
		return
	}
	resp := dispatch(req)
	if strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		w.Header().Set("Content-Type", "text/event-stream")
		b, _ := json.Marshal(resp)
		_, _ = w.Write([]byte("event: message\n"))
		_, _ = w.Write([]byte("data: " + string(b) + "\n\n"))
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func dispatch(req mcpproto.JSONRPCRequest) mcpproto.JSONRPCResponse {
	switch req.Method {
	case "initialize":
		return mcpproto.NewResult(req.ID, map[string]any{"protocolVersion": "2024-11-05", "serverInfo": map[string]any{"name": "mock-mcp-server", "version": "0.1.0"}, "capabilities": map[string]any{"tools": map[string]any{}}})
	case "tools/list":
		return mcpproto.NewResult(req.ID, mcpproto.ToolsListResult{Tools: []mcpproto.Tool{
			{Name: "echo", Description: "回显输入参数", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"message": map[string]any{"type": "string"}}}},
			{Name: "sum", Description: "计算两个数字之和", InputSchema: map[string]any{"type": "object", "properties": map[string]any{"a": map[string]any{"type": "number"}, "b": map[string]any{"type": "number"}}}},
		}})
	case "tools/call":
		var params mcpproto.ToolsCallParams
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return mcpproto.NewError(req.ID, -32602, "invalid params", err.Error())
		}
		switch params.Name {
		case "echo":
			b, _ := json.Marshal(params.Arguments)
			return mcpproto.NewResult(req.ID, mcpproto.ToolsCallResult{Content: []mcpproto.ContentItem{{Type: "text", Text: string(b)}}})
		case "sum":
			a, _ := params.Arguments["a"].(float64)
			b, _ := params.Arguments["b"].(float64)
			return mcpproto.NewResult(req.ID, mcpproto.ToolsCallResult{Content: []mcpproto.ContentItem{{Type: "text", Text: jsonNumber(a + b)}}})
		default:
			return mcpproto.NewError(req.ID, -32004, "mock tool not found", params.Name)
		}
	default:
		return mcpproto.NewError(req.ID, -32601, "method not found", req.Method)
	}
}

func jsonNumber(v float64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func getenv(key string, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
