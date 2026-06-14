package admin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"mcp-platform/internal/model"
	"mcp-platform/internal/proxy"
)

const (
	oceanEngineADMCPURL                = "https://open.oceanengine.com/ad/mcp"
	oceanEngineQianchuanMCPURL         = "https://open.oceanengine.com/qianchuan/mcp"
	oceanEngineDefaultAuthURL          = "https://ad.oceanengine.com/openapi/audit/oauth.html"
	oceanEngineRefreshBeforeExpiration = 2 * time.Hour
)

type oceanEngineAuthorizeURLRequest struct {
	Provider             string `json:"provider"`
	AppID                string `json:"appId"`
	Secret               string `json:"secret"`
	State                string `json:"state"`
	Scope                string `json:"scope"`
	RedirectURI          string `json:"redirectUri"`
	MaterialAuth         string `json:"materialAuth"`
	AuthorizationBaseURL string `json:"authorizationBaseUrl"`
	ToolRange            string `json:"toolRange"`
	SaveCredential       bool   `json:"saveCredential"`
}

type oceanEngineAuthorizeURLResponse struct {
	AuthorizeURL string                           `json:"authorizeUrl"`
	State        string                           `json:"state"`
	RedirectURI  string                           `json:"redirectUri,omitempty"`
	CallbackURL  string                           `json:"callbackUrl"`
	Credential   model.OceanEngineOAuthCredential `json:"credential,omitempty"`
}

type oceanEngineExchangeRegisterRequest struct {
	Provider     string `json:"provider"`
	AppID        string `json:"appId"`
	Secret       string `json:"secret"`
	AuthCode     string `json:"authCode"`
	ToolRange    string `json:"toolRange"`
	Test         bool   `json:"test"`
	SyncTools    bool   `json:"syncTools"`
	Name         string `json:"name"`
	Namespace    string `json:"namespace"`
	ProviderType string `json:"providerType"`
	UpstreamID   string `json:"upstreamId"`
	AllowUpdate  bool   `json:"allowUpdate"`
}

type oceanEngineExchangeRegisterResponse struct {
	Provider       string                           `json:"provider"`
	Upstream       model.UpstreamMCP                `json:"upstream"`
	Credential     model.OceanEngineOAuthCredential `json:"credential"`
	Token          oceanEngineTokenData             `json:"token"`
	UserInfo       any                              `json:"userInfo,omitempty"`
	AuthorizedInfo any                              `json:"authorizedInfo,omitempty"`
	SyncedTools    []model.PublishedTool            `json:"syncedTools,omitempty"`
	TestStatus     string                           `json:"testStatus,omitempty"`
}

type oceanEngineTokenResponse struct {
	Code      int                  `json:"code"`
	Message   string               `json:"message"`
	Data      oceanEngineTokenData `json:"data"`
	RequestID string               `json:"request_id"`
}

type oceanEngineTokenData struct {
	AccessToken           string  `json:"access_token"`
	RefreshToken          string  `json:"refresh_token,omitempty"`
	ExpiresIn             int64   `json:"expires_in,omitempty"`
	RefreshTokenExpiresIn int64   `json:"refresh_token_expires_in,omitempty"`
	AdvertiserIDs         []int64 `json:"advertiser_ids,omitempty"`
	AccessTokenExpiresAt  string  `json:"access_token_expires_at,omitempty"`
	RefreshTokenExpiresAt string  `json:"refresh_token_expires_at,omitempty"`
}

type oceanEngineAPIResponse struct {
	Code      int             `json:"code"`
	Message   string          `json:"message"`
	Data      json.RawMessage `json:"data"`
	RequestID string          `json:"request_id"`
}

func (s *Server) RegisterPublic(mux *http.ServeMux) {
	mux.HandleFunc("/oauth/oceanengine/ad/callback", s.handleOceanEngineCallback("ad"))
	mux.HandleFunc("/oauth/oceanengine/qianchuan/callback", s.handleOceanEngineCallback("qianchuan"))
}

func (s *Server) StartOceanEngineTokenRefresher(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = time.Hour
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		_ = s.RefreshOceanEngineTokens(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := s.RefreshOceanEngineTokens(ctx); err != nil {
					log.Printf("oceanengine token refresher error: %v", err)
				}
			}
		}
	}()
}

func (s *Server) handleOceanEngineCredentials(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := s.store.ListOceanEngineOAuthCredentials()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, items)
	case http.MethodPost:
		var in oceanEngineAuthorizeURLRequest
		if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		cred, err := s.saveOAuthCredentialFromAuthorizeRequest(r, in)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, cred)
	default:
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
	}
}

func (s *Server) handleOceanEngineAuthorizeURL(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var in oceanEngineAuthorizeURLRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	provider := normalizeOceanEngineProvider(in.Provider)
	if provider == "" {
		provider = "ad"
	}
	in.Provider = provider
	if old, ok, err := s.store.GetOceanEngineOAuthCredentialByProvider(provider); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	} else if ok {
		fillOAuthAuthorizeRequestFromCredential(&in, old)
	}
	if strings.TrimSpace(in.AppID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请先为当前平台保存 APP ID 配置"})
		return
	}
	if strings.TrimSpace(in.RedirectURI) == "" {
		in.RedirectURI = callbackURLFromRequest(r, provider)
	}
	if strings.TrimSpace(in.AuthorizationBaseURL) == "" {
		in.AuthorizationBaseURL = oceanEngineDefaultAuthURL
	}
	state := strings.TrimSpace(in.State)
	if state == "" {
		state = proxy.NewID("oe_state")
	}
	parsed, err := url.Parse(in.AuthorizationBaseURL)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	q := parsed.Query()
	q.Set("app_id", strings.TrimSpace(in.AppID))
	q.Set("state", state)
	q.Set("redirect_uri", strings.TrimSpace(in.RedirectURI))
	if strings.TrimSpace(in.Scope) != "" {
		q.Set("scope", strings.TrimSpace(in.Scope))
	}
	if strings.TrimSpace(in.MaterialAuth) != "" {
		q.Set("material_auth", strings.TrimSpace(in.MaterialAuth))
	}
	parsed.RawQuery = q.Encode()
	var cred model.OceanEngineOAuthCredential
	if in.SaveCredential || strings.TrimSpace(in.Secret) != "" {
		cred, err = s.saveOAuthCredentialFromAuthorizeRequest(r, in)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
	}
	writeJSON(w, http.StatusOK, oceanEngineAuthorizeURLResponse{AuthorizeURL: parsed.String(), State: state, RedirectURI: strings.TrimSpace(in.RedirectURI), CallbackURL: callbackURLFromRequest(r, provider), Credential: cred})
}

func (s *Server) handleOceanEngineCallback(provider string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authCode := strings.TrimSpace(r.URL.Query().Get("auth_code"))
		if authCode == "" {
			authCode = strings.TrimSpace(r.URL.Query().Get("code"))
		}
		callbackParams := collectCallbackParams(r)
		if authCode == "" {
			writeOceanEngineCallbackPage(w, http.StatusBadRequest, provider, false, "回调缺少 auth_code", "巨量引擎没有在回调 URL 中返回 auth_code/code 参数，请检查授权链接和开发者后台回调地址。", callbackParams, nil)
			return
		}
		cred, ok, err := s.store.GetOceanEngineOAuthCredentialByProvider(provider)
		if err != nil {
			writeOceanEngineCallbackPage(w, http.StatusInternalServerError, provider, false, "读取授权配置失败", err.Error(), callbackParams, nil)
			return
		}
		if !ok {
			writeOceanEngineCallbackPage(w, http.StatusBadRequest, provider, false, "未找到 APP 配置", "请先在管理台填写 APP ID / APP Secret，并勾选“生成授权链接时保存 APP 配置用于回调自动换 Token”。", callbackParams, nil)
			return
		}
		res, err := s.exchangeRegisterAndPersist(r.Context(), oceanEngineExchangeRegisterRequest{Provider: provider, AppID: cred.AppID, Secret: cred.Secret, AuthCode: authCode, ToolRange: defaultOceanEngineToolRange(provider, cred.ToolRange), UpstreamID: cred.UpstreamID, AllowUpdate: true, SyncTools: true})
		if err != nil {
			writeOceanEngineCallbackPage(w, http.StatusBadGateway, provider, false, "授权接入失败", err.Error(), callbackParams, nil)
			return
		}
		writeOceanEngineCallbackPage(w, http.StatusOK, provider, true, "授权成功", "Token 已自动保存，授权返回信息已持久化，并已注册/更新对应 MCP。", callbackParams, res)
	}
}

func (s *Server) handleOceanEngineExchangeRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
		return
	}
	var in oceanEngineExchangeRegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	provider := normalizeOceanEngineProvider(in.Provider)
	if provider == "" {
		provider = "ad"
	}
	in.Provider = provider
	if old, ok, err := s.store.GetOceanEngineOAuthCredentialByProvider(provider); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	} else if ok {
		fillOAuthExchangeRequestFromCredential(&in, old)
	}
	res, err := s.exchangeRegisterAndPersist(r.Context(), in)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) exchangeRegisterAndPersist(ctx context.Context, in oceanEngineExchangeRegisterRequest) (oceanEngineExchangeRegisterResponse, error) {
	provider := normalizeOceanEngineProvider(in.Provider)
	if provider == "" {
		return oceanEngineExchangeRegisterResponse{}, fmt.Errorf("平台类型必须是巨量营销 AD 或巨量千川")
	}
	if strings.TrimSpace(in.AppID) == "" || strings.TrimSpace(in.Secret) == "" || strings.TrimSpace(in.AuthCode) == "" {
		return oceanEngineExchangeRegisterResponse{}, fmt.Errorf("APP ID、APP Secret 和 auth_code 均不能为空")
	}
	token, err := exchangeOceanEngineAccessToken(ctx, provider, in.AppID, in.Secret, in.AuthCode)
	if err != nil {
		return oceanEngineExchangeRegisterResponse{}, err
	}
	if token.AccessToken == "" {
		return oceanEngineExchangeRegisterResponse{}, fmt.Errorf("巨量引擎未返回 access_token")
	}
	now := time.Now()
	fillTokenExpireTime(&token, now)
	userInfo, userInfoJSON := s.fetchUserInfoJSON(ctx, token.AccessToken)
	authorizedInfo, authorizedInfoJSON := s.fetchAuthorizedInfoJSON(ctx, provider, token.AccessToken)
	upstream := buildOceanEngineUpstream(provider, in, token.AccessToken)
	created, err := s.createOrUpdateOceanEngineUpstream(upstream, strings.TrimSpace(in.UpstreamID), true)
	if err != nil {
		return oceanEngineExchangeRegisterResponse{}, err
	}
	cred, err := s.saveTokenCredential(provider, in, created.ID, token, userInfoJSON, authorizedInfoJSON)
	if err != nil {
		return oceanEngineExchangeRegisterResponse{}, err
	}
	res := oceanEngineExchangeRegisterResponse{Provider: provider, Upstream: created, Credential: cred, Token: token, UserInfo: userInfo, AuthorizedInfo: authorizedInfo}
	if in.Test {
		if _, err := s.client.ListTools(ctx, created); err != nil {
			return res, fmt.Errorf("上游 MCP 连通性测试失败：%w", err)
		}
		res.TestStatus = "正常"
	}
	if in.SyncTools {
		tools, err := s.client.ListTools(ctx, created)
		if err != nil {
			return res, fmt.Errorf("同步工具列表失败：%w", err)
		}
		published, err := s.store.ReplaceTools(created, proxy.PublishTools(created, tools))
		if err != nil {
			return res, err
		}
		res.SyncedTools = published
	}
	return res, nil
}

func (s *Server) RefreshOceanEngineTokens(ctx context.Context) error {
	items, err := s.store.ListOceanEngineOAuthCredentials()
	if err != nil {
		return err
	}
	var errs []string
	for _, cred := range items {
		if !cred.Enabled || cred.RefreshToken == "" || cred.Secret == "" || cred.AppID == "" {
			continue
		}
		if !cred.AccessTokenExpiresAt.IsZero() && time.Until(cred.AccessTokenExpiresAt) > oceanEngineRefreshBeforeExpiration {
			continue
		}
		if err := s.refreshOneOceanEngineToken(ctx, cred); err != nil {
			errs = append(errs, cred.Provider+": "+err.Error())
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return nil
}

func (s *Server) refreshOneOceanEngineToken(ctx context.Context, cred model.OceanEngineOAuthCredential) error {
	token, err := refreshOceanEngineAccessToken(ctx, cred.Provider, cred.AppID, cred.Secret, cred.RefreshToken)
	if err != nil {
		_, _, _ = s.store.UpdateOceanEngineOAuthCredential(cred.ID, model.OceanEngineOAuthCredential{Enabled: cred.Enabled, LastRefreshAt: time.Now(), LastRefreshError: err.Error()})
		return err
	}
	fillTokenExpireTime(&token, time.Now())
	patch := model.OceanEngineOAuthCredential{Enabled: true, AccessToken: token.AccessToken, RefreshToken: token.RefreshToken, AdvertiserIDs: token.AdvertiserIDs, AccessTokenExpiresAt: parseRFC3339Time(token.AccessTokenExpiresAt), RefreshTokenExpiresAt: parseRFC3339Time(token.RefreshTokenExpiresAt), LastRefreshAt: time.Now(), LastRefreshError: ""}
	if _, _, err := s.store.UpdateOceanEngineOAuthCredential(cred.ID, patch); err != nil {
		return err
	}
	if cred.UpstreamID != "" {
		_, _, err = s.store.UpdateUpstream(cred.UpstreamID, model.UpstreamMCP{AuthType: model.AuthAccessToken, AccessToken: token.AccessToken, Enabled: true})
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) handleOceanEngineRefreshNow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
		return
	}
	if err := s.RefreshOceanEngineTokens(r.Context()); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	items, _ := s.store.ListOceanEngineOAuthCredentials()
	writeJSON(w, http.StatusOK, items)
}

func fillOAuthAuthorizeRequestFromCredential(in *oceanEngineAuthorizeURLRequest, cred model.OceanEngineOAuthCredential) {
	if strings.TrimSpace(in.AppID) == "" {
		in.AppID = cred.AppID
	}
	if strings.TrimSpace(in.Secret) == "" {
		in.Secret = cred.Secret
	}
	if strings.TrimSpace(in.RedirectURI) == "" {
		in.RedirectURI = cred.RedirectURI
	}
	if strings.TrimSpace(in.AuthorizationBaseURL) == "" {
		in.AuthorizationBaseURL = cred.AuthorizationBaseURL
	}
	if strings.TrimSpace(in.Scope) == "" {
		in.Scope = cred.Scope
	}
	if strings.TrimSpace(in.MaterialAuth) == "" {
		in.MaterialAuth = cred.MaterialAuth
	}
	if strings.TrimSpace(in.ToolRange) == "" {
		in.ToolRange = defaultOceanEngineToolRange(in.Provider, cred.ToolRange)
	}
}

func fillOAuthExchangeRequestFromCredential(in *oceanEngineExchangeRegisterRequest, cred model.OceanEngineOAuthCredential) {
	if strings.TrimSpace(in.AppID) == "" {
		in.AppID = cred.AppID
	}
	if strings.TrimSpace(in.Secret) == "" {
		in.Secret = cred.Secret
	}
	if strings.TrimSpace(in.ToolRange) == "" {
		in.ToolRange = defaultOceanEngineToolRange(in.Provider, cred.ToolRange)
	}
	if strings.TrimSpace(in.UpstreamID) == "" {
		in.UpstreamID = cred.UpstreamID
	}
}

func (s *Server) saveOAuthCredentialFromAuthorizeRequest(r *http.Request, in oceanEngineAuthorizeURLRequest) (model.OceanEngineOAuthCredential, error) {
	provider := normalizeOceanEngineProvider(in.Provider)
	if provider == "" {
		provider = "ad"
	}
	if strings.TrimSpace(in.AppID) == "" || strings.TrimSpace(in.Secret) == "" {
		return model.OceanEngineOAuthCredential{}, fmt.Errorf("使用回调自动换取 Token 前，必须先保存 APP ID 和 APP Secret")
	}
	redirectURI := strings.TrimSpace(in.RedirectURI)
	if redirectURI == "" {
		redirectURI = callbackURLFromRequest(r, provider)
	}
	baseURL := strings.TrimSpace(in.AuthorizationBaseURL)
	if baseURL == "" {
		baseURL = oceanEngineDefaultAuthURL
	}
	toolRange := defaultOceanEngineToolRange(provider, in.ToolRange)
	if old, ok, err := s.store.GetOceanEngineOAuthCredentialByProvider(provider); err != nil {
		return model.OceanEngineOAuthCredential{}, err
	} else if ok {
		updated, _, err := s.store.UpdateOceanEngineOAuthCredential(old.ID, model.OceanEngineOAuthCredential{Provider: provider, AppID: strings.TrimSpace(in.AppID), Secret: strings.TrimSpace(in.Secret), RedirectURI: redirectURI, AuthorizationBaseURL: baseURL, Scope: strings.TrimSpace(in.Scope), MaterialAuth: strings.TrimSpace(in.MaterialAuth), ToolRange: toolRange, Enabled: true})
		return updated, err
	}
	return s.store.SaveOceanEngineOAuthCredential(model.OceanEngineOAuthCredential{Provider: provider, AppID: strings.TrimSpace(in.AppID), Secret: strings.TrimSpace(in.Secret), RedirectURI: redirectURI, AuthorizationBaseURL: baseURL, Scope: strings.TrimSpace(in.Scope), MaterialAuth: strings.TrimSpace(in.MaterialAuth), ToolRange: toolRange, Enabled: true})
}

func (s *Server) saveTokenCredential(provider string, in oceanEngineExchangeRegisterRequest, upstreamID string, token oceanEngineTokenData, userInfoJSON string, authorizedInfoJSON string) (model.OceanEngineOAuthCredential, error) {
	patch := model.OceanEngineOAuthCredential{Provider: provider, AppID: strings.TrimSpace(in.AppID), Secret: strings.TrimSpace(in.Secret), ToolRange: defaultOceanEngineToolRange(provider, in.ToolRange), UpstreamID: upstreamID, AccessToken: token.AccessToken, RefreshToken: token.RefreshToken, AccessTokenExpiresAt: parseRFC3339Time(token.AccessTokenExpiresAt), RefreshTokenExpiresAt: parseRFC3339Time(token.RefreshTokenExpiresAt), AdvertiserIDs: token.AdvertiserIDs, UserInfoJSON: userInfoJSON, AuthorizedInfoJSON: authorizedInfoJSON, LastRefreshError: "", Enabled: true}
	if old, ok, err := s.store.GetOceanEngineOAuthCredentialByProvider(provider); err != nil {
		return model.OceanEngineOAuthCredential{}, err
	} else if ok {
		updated, _, err := s.store.UpdateOceanEngineOAuthCredential(old.ID, patch)
		return updated, err
	}
	return s.store.SaveOceanEngineOAuthCredential(patch)
}

func (s *Server) fetchUserInfoJSON(ctx context.Context, accessToken string) (any, string) {
	raw, err := getOceanEngineUserInfo(ctx, accessToken)
	if err != nil {
		v := map[string]string{"warning": err.Error()}
		return v, toJSONString(v)
	}
	return raw, toJSONString(raw)
}

func (s *Server) fetchAuthorizedInfoJSON(ctx context.Context, provider string, accessToken string) (any, string) {
	if provider != "ad" {
		return nil, ""
	}
	raw, err := getOceanEngineAuthorizedAdvertisers(ctx, accessToken)
	if err != nil {
		v := map[string]string{"warning": err.Error()}
		return v, toJSONString(v)
	}
	return raw, toJSONString(raw)
}

func (s *Server) createOrUpdateOceanEngineUpstream(upstream model.UpstreamMCP, upstreamID string, allowUpdate bool) (model.UpstreamMCP, error) {
	if upstreamID != "" {
		if _, ok, err := s.store.GetUpstream(upstreamID); err != nil {
			return model.UpstreamMCP{}, err
		} else if ok && allowUpdate {
			updated, _, err := s.store.UpdateUpstream(upstreamID, upstream)
			return updated, err
		}
	}
	items, err := s.store.ListUpstreams()
	if err != nil {
		return model.UpstreamMCP{}, err
	}
	for _, item := range items {
		if item.ProviderType == upstream.ProviderType && item.Namespace == upstream.Namespace {
			if allowUpdate {
				updated, _, err := s.store.UpdateUpstream(item.ID, upstream)
				return updated, err
			}
			return model.UpstreamMCP{}, fmt.Errorf("上游 MCP 已存在：%s，请启用允许更新后重试", item.ID)
		}
	}
	return s.store.CreateUpstream(upstream)
}

func buildOceanEngineUpstream(provider string, in oceanEngineExchangeRegisterRequest, accessToken string) model.UpstreamMCP {
	name := strings.TrimSpace(in.Name)
	namespace := strings.TrimSpace(in.Namespace)
	providerType := strings.TrimSpace(in.ProviderType)
	baseURL := oceanEngineADMCPURL
	if provider == "ad" {
		if name == "" {
			name = "巨量营销 AD MCP"
		}
		if namespace == "" {
			namespace = "ad"
		}
		if providerType == "" {
			providerType = "oceanengine_ad"
		}
	} else {
		baseURL = oceanEngineQianchuanMCPURL
		if name == "" {
			name = "巨量千川 MCP"
		}
		if namespace == "" {
			namespace = "qianchuan"
		}
		if providerType == "" {
			providerType = "oceanengine_qianchuan"
		}
	}
	return model.UpstreamMCP{Name: name, ProviderType: providerType, Namespace: namespace, BaseURL: baseURL, AuthType: model.AuthAccessToken, AccessToken: accessToken, ToolRange: defaultOceanEngineToolRange(provider, in.ToolRange), Enabled: true}
}

func defaultOceanEngineToolRange(provider, toolRange string) string {
	trimmed := strings.TrimSpace(toolRange)
	if trimmed != "" {
		return trimmed
	}
	if normalizeOceanEngineProvider(provider) == "ad" {
		return strings.TrimSpace(oceanEngineADAllToolRange)
	}
	return ""
}

func normalizeOceanEngineProvider(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "ad", "oceanengine_ad", "巨量营销":
		return "ad"
	case "qianchuan", "oceanengine_qianchuan", "千川", "巨量千川":
		return "qianchuan"
	default:
		return ""
	}
}

func exchangeOceanEngineAccessToken(ctx context.Context, provider, appID, secret, authCode string) (oceanEngineTokenData, error) {
	endpoint := "https://api.oceanengine.com/open_api/oauth2/access_token/"
	body := map[string]any{"app_id": parseAppID(appID), "secret": strings.TrimSpace(secret), "auth_code": strings.TrimSpace(authCode)}
	if provider == "qianchuan" {
		endpoint = "https://ad.oceanengine.com/open_api/oauth2/access_token/"
		body["grant_type"] = "auth_code"
	}
	var out oceanEngineTokenResponse
	if err := postOceanEngineJSON(ctx, endpoint, body, &out); err != nil {
		return oceanEngineTokenData{}, err
	}
	if out.Code != 0 {
		return oceanEngineTokenData{}, fmt.Errorf("巨量引擎换取 Token 失败，错误码=%d，消息=%s，请求ID=%s", out.Code, out.Message, out.RequestID)
	}
	return out.Data, nil
}

func refreshOceanEngineAccessToken(ctx context.Context, provider, appID, secret, refreshToken string) (oceanEngineTokenData, error) {
	endpoint := "https://api.oceanengine.com/open_api/oauth2/refresh_token/"
	body := map[string]any{"app_id": parseAppID(appID), "secret": strings.TrimSpace(secret), "refresh_token": strings.TrimSpace(refreshToken)}
	if provider == "qianchuan" {
		endpoint = "https://ad.oceanengine.com/open_api/oauth2/refresh_token/"
		body["grant_type"] = "refresh_token"
	}
	var out oceanEngineTokenResponse
	if err := postOceanEngineJSON(ctx, endpoint, body, &out); err != nil {
		return oceanEngineTokenData{}, err
	}
	if out.Code != 0 {
		return oceanEngineTokenData{}, fmt.Errorf("巨量引擎刷新 Token 失败，错误码=%d，消息=%s，请求ID=%s", out.Code, out.Message, out.RequestID)
	}
	return out.Data, nil
}

func getOceanEngineUserInfo(ctx context.Context, accessToken string) (any, error) {
	return getOceanEngineAPI(ctx, "https://api.oceanengine.com/open_api/2/user/info/", accessToken)
}

func getOceanEngineAuthorizedAdvertisers(ctx context.Context, accessToken string) (any, error) {
	endpoint := "https://api.oceanengine.com/open_api/oauth2/advertiser/get/?access_token=" + url.QueryEscape(accessToken)
	return getOceanEngineAPI(ctx, endpoint, "")
}

func postOceanEngineJSON(ctx context.Context, endpoint string, body any, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return decodeOceanEngineResponse(res, out)
}

func getOceanEngineAPI(ctx context.Context, endpoint, accessToken string) (any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if accessToken != "" {
		req.Header.Set("Access-Token", accessToken)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var out oceanEngineAPIResponse
	if err := decodeOceanEngineResponse(res, &out); err != nil {
		return nil, err
	}
	if out.Code != 0 {
		return nil, fmt.Errorf("巨量引擎接口调用失败，错误码=%d，消息=%s，请求ID=%s", out.Code, out.Message, out.RequestID)
	}
	if len(out.Data) == 0 {
		return map[string]any{}, nil
	}
	var data any
	if err := json.Unmarshal(out.Data, &data); err != nil {
		return nil, err
	}
	return data, nil
}

func decodeOceanEngineResponse(res *http.Response, out any) error {
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("巨量引擎 HTTP 状态异常：%d，响应=%s", res.StatusCode, string(body))
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("解析巨量引擎响应失败：%w；响应=%s", err, string(body))
	}
	return nil
}

func collectCallbackParams(r *http.Request) map[string][]string {
	params := make(map[string][]string, len(r.URL.Query()))
	for key, values := range r.URL.Query() {
		copied := make([]string, len(values))
		copy(copied, values)
		params[key] = copied
	}
	return params
}

func writeOceanEngineCallbackPage(w http.ResponseWriter, status int, provider string, success bool, title string, message string, callbackParams map[string][]string, result any) {
	statusText := "失败"
	statusClass := "error"
	if success {
		statusText = "成功"
		statusClass = "success"
	}
	payload := map[string]any{"provider": provider, "success": success, "title": title, "message": message, "callbackParams": callbackParams, "result": result}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>巨量引擎 OAuth 回调%s</title>
  <style>
    body { margin: 0; background: #f5f7fb; color: #1f2937; font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; }
    .wrap { max-width: 980px; margin: 40px auto; padding: 0 20px; }
    .card { background: #fff; border-radius: 14px; box-shadow: 0 8px 30px rgba(15, 23, 42, .08); padding: 28px; }
    .badge { display: inline-block; padding: 5px 12px; border-radius: 999px; font-size: 13px; font-weight: 700; }
    .success { background: #ecfdf3; color: #15803d; }
    .error { background: #fef2f2; color: #b91c1c; }
    h1 { margin: 16px 0 8px; font-size: 28px; }
    p { color: #4b5563; line-height: 1.7; }
    pre { white-space: pre-wrap; word-break: break-word; background: #0f172a; color: #d1e7ff; padding: 16px; border-radius: 10px; overflow: auto; }
    .grid { display: grid; grid-template-columns: 140px 1fr; gap: 10px; margin: 18px 0; }
    .key { color: #6b7280; }
    .actions { display: flex; gap: 10px; flex-wrap: wrap; margin-top: 18px; }
    button { border: 0; border-radius: 8px; padding: 10px 14px; cursor: pointer; background: #2563eb; color: #fff; }
    button.secondary { background: #64748b; }
  </style>
</head>
<body>
  <main class="wrap">
    <section class="card">
      <span class="badge %s">%s</span>
      <h1>%s</h1>
      <p>%s</p>
      <div class="grid">
        <div class="key">业务线</div><div>%s</div>
        <div class="key">下一步</div><div>回到管理台刷新“上游 MCP 列表”和“OAuth 授权与 Token 状态”。</div>
      </div>
      <h3>本次回调接收到的参数</h3>
      <pre>%s</pre>
      <h3>处理结果</h3>
      <pre id="payload">%s</pre>
      <div class="actions">
        <button onclick="copyPayload()">复制处理结果</button>
        <button class="secondary" onclick="window.close()">关闭页面</button>
      </div>
    </section>
  </main>
  <script>
    function copyPayload() {
      navigator.clipboard.writeText(document.getElementById('payload').innerText).then(function(){ alert('已复制'); });
    }
  </script>
</body>
</html>`, html.EscapeString(statusText), html.EscapeString(statusClass), html.EscapeString("回调"+statusText), html.EscapeString(title), html.EscapeString(message), html.EscapeString(provider), html.EscapeString(toPrettyJSONString(callbackParams)), html.EscapeString(toPrettyJSONString(payload)))
}

func callbackURLFromRequest(r *http.Request, provider string) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := r.Host
	return fmt.Sprintf("%s://%s/oauth/oceanengine/%s/callback", scheme, host, provider)
}

func parseAppID(appID string) any {
	trimmed := strings.TrimSpace(appID)
	if n, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		return n
	}
	return trimmed
}

func fillTokenExpireTime(token *oceanEngineTokenData, now time.Time) {
	if token.ExpiresIn > 0 {
		token.AccessTokenExpiresAt = now.Add(time.Duration(token.ExpiresIn) * time.Second).Format(time.RFC3339)
	}
	if token.RefreshTokenExpiresIn > 0 {
		token.RefreshTokenExpiresAt = now.Add(time.Duration(token.RefreshTokenExpiresIn) * time.Second).Format(time.RFC3339)
	}
}

func parseRFC3339Time(v string) time.Time {
	if v == "" {
		return time.Time{}
	}
	t, _ := time.Parse(time.RFC3339, v)
	return t
}

func toJSONString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func toPrettyJSONString(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}
