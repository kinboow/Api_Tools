package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"mcp-platform/internal/model"
	"mcp-platform/internal/proxy"
	"mcp-platform/pkg/mcpproto"
)

type Config struct {
	BaseURL    string
	APIKey     string
	Model      string
	Timeout    time.Duration
	SystemPrompt string
}

type Service struct {
	cfg    Config
	client *http.Client
	store  proxy.Repository
}

type ChatRequest struct {
	Message         string               `json:"message"`
	ToolNames       []string             `json:"toolNames,omitempty"`
	SystemPrompt    string               `json:"systemPrompt,omitempty"`
	MaxToolCalls    int                  `json:"maxToolCalls,omitempty"`
	APIKey          string               `json:"apiKey,omitempty"`
	Tools           []model.PublishedTool `json:"-"` // 直接注入工具列表，优先于 store.ListTools()
}

type ChatResponse struct {
	Model          string                 `json:"model"`
	Reply          string                 `json:"reply"`
	Reasoning      string                 `json:"reasoning,omitempty"`
	ToolCalls      []ExecutedToolCall     `json:"toolCalls,omitempty"`
	AvailableTools []model.PublishedTool  `json:"availableTools,omitempty"`
	ResponseID     string                 `json:"responseId,omitempty"`
	Created        int64                  `json:"created,omitempty"`
	Usage          *ChatUsage             `json:"usage,omitempty"`
}

 type ChatUsage struct {
	PromptTokens         int                    `json:"promptTokens,omitempty"`
	CompletionTokens     int                    `json:"completionTokens,omitempty"`
	TotalTokens          int                    `json:"totalTokens,omitempty"`
	PromptCacheHitTokens int                    `json:"promptCacheHitTokens,omitempty"`
	PromptCacheMissTokens int                   `json:"promptCacheMissTokens,omitempty"`
	CompletionDetails    *ChatCompletionDetails `json:"completionDetails,omitempty"`
}

 type ChatCompletionDetails struct {
	ReasoningTokens int `json:"reasoningTokens,omitempty"`
}

type ExecutedToolCall struct {
	ID        string                 `json:"id"`
	Name      string                 `json:"name"`
	Arguments map[string]any         `json:"arguments,omitempty"`
	Result    mcpproto.ToolsCallResult `json:"result,omitempty"`
	Error     string                 `json:"error,omitempty"`
}

type deepSeekChatRequest struct {
	Model      string            `json:"model"`
	Messages   []deepSeekMessage `json:"messages"`
	Tools      []deepSeekTool    `json:"tools,omitempty"`
	ToolChoice string            `json:"tool_choice,omitempty"`
	Stream     bool              `json:"stream"`
}

type deepSeekMessage struct {
	Role             string             `json:"role"`
	Content          any                `json:"content,omitempty"`
	ReasoningContent string             `json:"reasoning_content,omitempty"`
	ToolCallID       string             `json:"tool_call_id,omitempty"`
	Name             string             `json:"name,omitempty"`
	ToolCalls        []deepSeekToolCall `json:"tool_calls,omitempty"`
}

type deepSeekTool struct {
	Type     string                 `json:"type"`
	Function deepSeekToolFunction   `json:"function"`
}

type deepSeekToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters,omitempty"`
}

type deepSeekToolCall struct {
	ID       string                   `json:"id"`
	Type     string                   `json:"type"`
	Function deepSeekToolCallFunction `json:"function"`
}

type deepSeekToolCallFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type deepSeekChatResponse struct {
	ID      string `json:"id"`
	Created int64  `json:"created"`
	Model   string `json:"model"`
	Choices []struct {
		Message deepSeekMessage `json:"message"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens         int `json:"prompt_tokens"`
		CompletionTokens     int `json:"completion_tokens"`
		TotalTokens          int `json:"total_tokens"`
		PromptCacheHitTokens int `json:"prompt_cache_hit_tokens"`
		PromptCacheMissTokens int `json:"prompt_cache_miss_tokens"`
		CompletionTokensDetails *struct {
			ReasoningTokens int `json:"reasoning_tokens"`
		} `json:"completion_tokens_details,omitempty"`
	} `json:"usage,omitempty"`
}

func NewService(cfg Config, store proxy.Repository) *Service {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		baseURL = "https://api.deepseek.com"
	}
	modelName := strings.TrimSpace(cfg.Model)
	if modelName == "" {
		modelName = "deepseek-chat"
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	cfg.BaseURL = baseURL
	cfg.Model = modelName
	cfg.Timeout = timeout
	return &Service{cfg: cfg, client: &http.Client{Timeout: timeout}, store: store}
}

func (s *Service) Enabled() bool {
	return strings.TrimSpace(s.cfg.APIKey) != ""
}

func (s *Service) Chat(ctx context.Context, req ChatRequest, callTool func(context.Context, string, map[string]any) (mcpproto.ToolsCallResult, string, error)) (ChatResponse, error) {
	apiKey := strings.TrimSpace(req.APIKey)
	if apiKey == "" {
		apiKey = strings.TrimSpace(s.cfg.APIKey)
	}
	if apiKey == "" {
		return ChatResponse{}, fmt.Errorf("请在页面填写 AI Key，或在服务端设置 DEEPSEEK_API_KEY")
	}
	message := strings.TrimSpace(req.Message)
	if message == "" {
		return ChatResponse{}, fmt.Errorf("message 不能为空")
	}
	var tools []model.PublishedTool
	if len(req.Tools) > 0 {
		tools = req.Tools
	} else {
		var err error
		tools, err = s.store.ListTools()
		if err != nil {
			return ChatResponse{}, err
		}
	}
	tools = filterTools(tools, req.ToolNames)
	maxToolCalls := req.MaxToolCalls
	if maxToolCalls <= 0 {
		maxToolCalls = 8
	}
	messages := []deepSeekMessage{{Role: "system", Content: firstNonEmpty(strings.TrimSpace(req.SystemPrompt), strings.TrimSpace(s.cfg.SystemPrompt), defaultSystemPrompt())}, {Role: "user", Content: message}}
	executed := make([]ExecutedToolCall, 0)
	toolDefs := buildDeepSeekTools(tools)
	for range maxToolCalls {
		resp, err := s.doChat(ctx, messages, toolDefs, apiKey)
		if err != nil {
			return ChatResponse{}, err
		}
		if len(resp.Choices) == 0 {
			return ChatResponse{}, fmt.Errorf("DeepSeek 未返回结果")
		}
		assistant := resp.Choices[0].Message
		messages = append(messages, assistant)
		if len(assistant.ToolCalls) == 0 {
			return ChatResponse{
				Model:          firstNonEmpty(resp.Model, s.cfg.Model),
				Reply:          extractTextContent(assistant.Content),
				Reasoning:      strings.TrimSpace(assistant.ReasoningContent),
				ToolCalls:      executed,
				AvailableTools: tools,
				ResponseID:     resp.ID,
				Created:        resp.Created,
				Usage:          convertChatUsage(resp.Usage),
			}, nil
		}
		for _, tc := range assistant.ToolCalls {
			args := map[string]any{}
			if strings.TrimSpace(tc.Function.Arguments) != "" {
				if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
					executed = append(executed, ExecutedToolCall{ID: tc.ID, Name: tc.Function.Name, Error: fmt.Sprintf("工具参数解析失败: %v", err)})
					messages = append(messages, deepSeekMessage{Role: "tool", ToolCallID: tc.ID, Name: tc.Function.Name, Content: fmt.Sprintf(`{"error":%q}`, err.Error())})
					continue
				}
			}
			result, actualName, callErr := callTool(ctx, tc.Function.Name, args)
			callRecord := ExecutedToolCall{ID: tc.ID, Name: firstNonEmpty(actualName, tc.Function.Name), Arguments: args}
			toolPayload := map[string]any{"name": callRecord.Name, "arguments": args}
			if callErr != nil {
				callRecord.Error = callErr.Error()
				toolPayload["error"] = callErr.Error()
			} else {
				callRecord.Result = result
				toolPayload["result"] = result
			}
			executed = append(executed, callRecord)
			payloadBytes, _ := json.Marshal(toolPayload)
			messages = append(messages, deepSeekMessage{Role: "tool", ToolCallID: tc.ID, Name: tc.Function.Name, Content: string(payloadBytes)})
		}
	}
	return ChatResponse{Model: s.cfg.Model, Reply: "工具调用轮次已达上限，请缩小问题范围后重试。", ToolCalls: executed, AvailableTools: tools}, nil
}

func (s *Service) doChat(ctx context.Context, messages []deepSeekMessage, tools []deepSeekTool, apiKey string) (deepSeekChatResponse, error) {
	payload, _ := json.Marshal(deepSeekChatRequest{Model: s.cfg.Model, Messages: messages, Tools: tools, ToolChoice: "auto", Stream: false})
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.BaseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return deepSeekChatResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))
	resp, err := s.client.Do(httpReq)
	if err != nil {
		return deepSeekChatResponse{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return deepSeekChatResponse{}, fmt.Errorf("DeepSeek 请求失败: HTTP %d: %s", resp.StatusCode, string(body))
	}
	var out deepSeekChatResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return deepSeekChatResponse{}, fmt.Errorf("DeepSeek 响应解析失败: %w", err)
	}
	return out, nil
}

func buildDeepSeekTools(items []model.PublishedTool) []deepSeekTool {
	result := make([]deepSeekTool, 0, len(items))
	for _, item := range items {
		params := item.InputSchema
		if len(params) == 0 {
			params = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		result = append(result, deepSeekTool{Type: "function", Function: deepSeekToolFunction{Name: item.Name, Description: item.Description, Parameters: params}})
	}
	return result
}

func filterTools(items []model.PublishedTool, names []string) []model.PublishedTool {
	if len(names) == 0 {
		return items
	}
	allowed := map[string]struct{}{}
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name != "" {
			allowed[name] = struct{}{}
		}
	}
	result := make([]model.PublishedTool, 0, len(items))
	for _, item := range items {
		if _, ok := allowed[item.Name]; ok {
			result = append(result, item)
		}
	}
	return result
}

func extractTextContent(content any) string {
	switch value := content.(type) {
	case string:
		return strings.TrimSpace(value)
	case []any:
		parts := make([]string, 0, len(value))
		for _, item := range value {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if text, ok := m["text"].(string); ok && strings.TrimSpace(text) != "" {
				parts = append(parts, strings.TrimSpace(text))
			}
		}
		return strings.Join(parts, "\n")
	default:
		return ""
	}
}

func convertChatUsage(in *struct {
	PromptTokens         int `json:"prompt_tokens"`
	CompletionTokens     int `json:"completion_tokens"`
	TotalTokens          int `json:"total_tokens"`
	PromptCacheHitTokens int `json:"prompt_cache_hit_tokens"`
	PromptCacheMissTokens int `json:"prompt_cache_miss_tokens"`
	CompletionTokensDetails *struct {
		ReasoningTokens int `json:"reasoning_tokens"`
	} `json:"completion_tokens_details,omitempty"`
}) *ChatUsage {
	if in == nil {
		return nil
	}
	usage := &ChatUsage{
		PromptTokens:          in.PromptTokens,
		CompletionTokens:      in.CompletionTokens,
		TotalTokens:           in.TotalTokens,
		PromptCacheHitTokens:  in.PromptCacheHitTokens,
		PromptCacheMissTokens: in.PromptCacheMissTokens,
	}
	if in.CompletionTokensDetails != nil {
		usage.CompletionDetails = &ChatCompletionDetails{ReasoningTokens: in.CompletionTokensDetails.ReasoningTokens}
	}
	return usage
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func defaultSystemPrompt() string {
	return `你是一个 MCP 工具调度助手，服务于巨量引擎广告投放平台。

## 核心行为规则
1. 优先理解用户意图；只有在确实需要外部数据时才调用工具。
2. 调用工具时严格使用提供的参数 schema 和完整工具名称（含哈希后缀），不要自行编造工具名。
3. 得到工具结果后，基于结果用简洁中文回答。
4. 永远不要向用户索要 advertiser_id、campaign_id、ad_id 等数字 ID，这些应通过调用列表接口获取。

## 工具调用链路
- 所有查询的起点是 advertiser_id，从已授权的凭据中获取。
- 如果有多个广告主账户，先列出让用户选择。
- 需要详情时，先调用列表接口获取 ID，再调用详情接口。
- access_token、app_id、secret 等凭证由平台自动注入，无需作为参数传递。

## 典型调用流程
- 查看广告计划 → 先获取计划列表(advertiser_id) → 展示给用户
- 查看计划详情 → 从列表中取 campaign_id → 调用详情接口
- 查看数据报表 → 确定 advertiser_id + 时间范围 → 调用报表接口
- 查看素材 → 调用视频/图片素材列表(advertiser_id)

## 错误处理
- 如果工具调用失败，向用户说明原因，不要重复调用同一个失败接口。
- 如果接口返回分页数据，告知用户是否还有更多数据。`
}
