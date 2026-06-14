package proxy

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"mcp-platform/internal/model"
	"mcp-platform/pkg/mcpproto"
)

type Client struct {
	httpClient *http.Client
}

func NewClient(timeout time.Duration) *Client {
	return &Client{httpClient: &http.Client{Timeout: timeout}}
}

func (c *Client) ListTools(ctx context.Context, upstream model.UpstreamMCP) ([]mcpproto.Tool, error) {
	var result mcpproto.ToolsListResult
	if err := c.rpc(ctx, upstream, "tools/list", map[string]any{}, &result); err != nil {
		return nil, err
	}
	return result.Tools, nil
}

func (c *Client) CallTool(ctx context.Context, upstream model.UpstreamMCP, name string, args map[string]any) (mcpproto.ToolsCallResult, error) {
	var result mcpproto.ToolsCallResult
	err := c.rpc(ctx, upstream, "tools/call", mcpproto.ToolsCallParams{Name: name, Arguments: args}, &result)
	return result, err
}

func (c *Client) rpc(ctx context.Context, upstream model.UpstreamMCP, method string, params any, out any) error {
	if strings.TrimSpace(upstream.BaseURL) == "" {
		return errors.New("上游 MCP 地址不能为空")
	}
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": NewID("rpc"), "method": method, "params": params})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, upstream.BaseURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	applyAuthHeaders(req, upstream)
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("上游 MCP HTTP 状态异常：%d", resp.StatusCode)
	}
	var rpcResp mcpproto.JSONRPCResponse
	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(contentType, "text/event-stream") {
		if err := decodeSSEJSONRPC(resp.Body, &rpcResp); err != nil {
			return err
		}
	} else if err := json.NewDecoder(resp.Body).Decode(&rpcResp); err != nil {
		return err
	}
	if rpcResp.Error != nil {
		return fmt.Errorf("上游 MCP RPC 调用失败，错误码 %d：%s", rpcResp.Error.Code, rpcResp.Error.Message)
	}
	b, _ := json.Marshal(rpcResp.Result)
	return json.Unmarshal(b, out)
}

func applyAuthHeaders(req *http.Request, upstream model.UpstreamMCP) {
	if upstream.ToolRange != "" {
		req.Header.Set("Tool-Range", upstream.ToolRange)
	}
	switch upstream.AuthType {
	case model.AuthAPIKey:
		req.Header.Set("Authorization", "Bearer "+upstream.APIKey)
		req.Header.Set("X-API-Key", upstream.APIKey)
	case model.AuthAccessToken:
		req.Header.Set("Authorization", "Bearer "+upstream.AccessToken)
		req.Header.Set("Access-Token", upstream.AccessToken)
	}
}

func decodeSSEJSONRPC(r io.Reader, out *mcpproto.JSONRPCResponse) error {
	scanner := bufio.NewScanner(r)
	var data strings.Builder
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "data:") {
			data.WriteString(strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
		if line == "" && data.Len() > 0 {
			if err := json.Unmarshal([]byte(data.String()), out); err == nil {
				return nil
			}
			data.Reset()
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if data.Len() > 0 {
		return json.Unmarshal([]byte(data.String()), out)
	}
	return errors.New("上游 MCP SSE 响应为空")
}

func PublishTools(upstream model.UpstreamMCP, tools []mcpproto.Tool) []model.PublishedTool {
	items := make([]model.PublishedTool, 0, len(tools))
	ns := NormalizeNamespace(upstream.Namespace)
	for _, t := range tools {
		origin := t.Name
		published := ns + "_" + origin
		items = append(items, model.PublishedTool{Name: published, Description: t.Description, InputSchema: t.InputSchema, UpstreamID: upstream.ID, Namespace: ns, OriginToolName: origin, Enabled: true})
	}
	return items
}
