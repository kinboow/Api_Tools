package localtools

import (
	"context"
	"strings"
)

// HTTPRequestEvent 描述一次本地工具向上游 (巨量引擎/千川 OpenAPI) 发出的真实 HTTP
// 请求详情，便于报表同步面板等上层组件实时展示「请求是用哪个 APP/access-token 发
// 给哪个 advertiser 的」。注意 AccessToken 字段始终是脱敏后的值，不会泄露明文。
type HTTPRequestEvent struct {
	Tool              string `json:"tool,omitempty"`
	Stage             string `json:"stage,omitempty"`
	Method            string `json:"method,omitempty"`
	URL               string `json:"url,omitempty"`
	Provider          string `json:"provider,omitempty"`
	AppID             string `json:"appId,omitempty"`
	AccessTokenMasked string `json:"accessTokenMasked,omitempty"`
	AdvertiserID      int64  `json:"advertiserId,omitempty"`
	DataTopic         string `json:"dataTopic,omitempty"`
	Status            int    `json:"status,omitempty"`
	APICode           int    `json:"apiCode,omitempty"`
	APIMessage        string `json:"apiMessage,omitempty"`
	APIRequestID      string `json:"apiRequestId,omitempty"`
	DurationMs        int64  `json:"durationMs,omitempty"`
	Error             string `json:"error,omitempty"`
}

// HTTPRequestObserver 由调用方提供，用于在每次真实 HTTP 调用结束后接收 HTTPRequestEvent。
type HTTPRequestObserver func(event HTTPRequestEvent)

type httpObserverCtxKey struct{}

// WithHTTPRequestObserver 把 observer 挂到 ctx 上，下游 doQianchuanGET / 授权账户接口
// 等会读取并触发回调。observer 为 nil 时直接返回原 ctx。
func WithHTTPRequestObserver(ctx context.Context, observer HTTPRequestObserver) context.Context {
	if observer == nil {
		return ctx
	}
	return context.WithValue(ctx, httpObserverCtxKey{}, observer)
}

func httpRequestObserverFrom(ctx context.Context) HTTPRequestObserver {
	if ctx == nil {
		return nil
	}
	v := ctx.Value(httpObserverCtxKey{})
	if v == nil {
		return nil
	}
	if observer, ok := v.(HTTPRequestObserver); ok {
		return observer
	}
	return nil
}

func emitHTTPRequest(ctx context.Context, event HTTPRequestEvent) {
	observer := httpRequestObserverFrom(ctx)
	if observer == nil {
		return
	}
	observer(event)
}

// httpRequestLabels 是上层 (callQianchuanCustomReportByTopic 等) 注入的「本批次请求的
// 业务上下文」，下层公共 HTTP 入口取出后填进 HTTPRequestEvent。
type httpRequestLabels struct {
	Tool              string
	Stage             string
	Provider          string
	AppID             string
	AccessTokenMasked string
	AdvertiserID      int64
	DataTopic         string
}

type httpRequestLabelsCtxKey struct{}

func withHTTPRequestLabels(ctx context.Context, labels httpRequestLabels) context.Context {
	return context.WithValue(ctx, httpRequestLabelsCtxKey{}, labels)
}

func httpRequestLabelsFrom(ctx context.Context) httpRequestLabels {
	if ctx == nil {
		return httpRequestLabels{}
	}
	v := ctx.Value(httpRequestLabelsCtxKey{})
	if v == nil {
		return httpRequestLabels{}
	}
	if labels, ok := v.(httpRequestLabels); ok {
		return labels
	}
	return httpRequestLabels{}
}

// MaskAccessToken 把 access_token 脱敏成形如 "abcd12****wxyz" 的展示串，避免在日志或前端
// 暴露明文。该函数被 internal/admin 等包用于「把当前所用 token 摘要写入实时同步日志」的场景。
func MaskAccessToken(token string) string {
	token = strings.TrimSpace(token)
	if token == "" {
		return ""
	}
	if len(token) <= 12 {
		return "****"
	}
	return token[:6] + "****" + token[len(token)-4:]
}

// maskAccessToken 是包内沿用的小写别名，等价于 MaskAccessToken。
func maskAccessToken(token string) string {
	return MaskAccessToken(token)
}
