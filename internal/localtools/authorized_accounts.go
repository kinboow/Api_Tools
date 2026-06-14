package localtools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"mcp-platform/internal/model"
)

const (
	oceanEngineAuthorizedAdvertisersEndpoint  = "https://api.oceanengine.com/open_api/oauth2/advertiser/get/"
	qianchuanAgentAdvertiserSelectEndpoint    = "https://ad.oceanengine.com/open_api/2/agent/advertiser/select/"
	qianchuanShopAdvertiserListEndpoint       = "https://api.oceanengine.com/open_api/v1.0/qianchuan/shop/advertiser/list/"
	majordomoAdvertiserSelectEndpoint         = "https://api.oceanengine.com/open_api/2/majordomo/advertiser/select/"
	qianchuanCustomerCenterAdvertiserEndpoint = "https://api.oceanengine.com/open_api/2/customer_center/advertiser/list/"
	ebpAdvertiserListEndpoint                 = "https://api.oceanengine.com/open_api/2/ebp/advertiser/list/"
)

// authorizedAdvertisersResponse 是 oauth2/advertiser/get 的顶层响应。
type authorizedAdvertisersResponse struct {
	Code      int             `json:"code"`
	Message   string          `json:"message"`
	RequestID string          `json:"request_id"`
	Data      json.RawMessage `json:"data"`
}

// authorizedAccount 描述 oauth2/advertiser/get 中 list[] 内的单个账号。
type authorizedAccount struct {
	AccountID         json.RawMessage     `json:"account_id"`
	AccountName       string              `json:"account_name"`
	AccountType       string              `json:"account_type"`
	AccountRole       string              `json:"account_role"`
	AdvertiserID      json.RawMessage     `json:"advertiser_id"`
	AdvertiserName    string              `json:"advertiser_name"`
	AdvertiserRoleRaw json.RawMessage     `json:"advertiser_role"`
	IsValid           json.RawMessage     `json:"is_valid"`
	CompanyList       []authorizedCompany `json:"company_list"`
}

type authorizedCompany struct {
	CustomerCompanyID   json.RawMessage `json:"customer_company_id"`
	CustomerCompanyName string          `json:"customer_company_name"`
}

// agentAdvertiserListResponse 是 /open_api/2/agent/advertiser/select/ 的响应结构。
type agentAdvertiserListResponse struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Data      struct {
		List []json.RawMessage `json:"list"`
	} `json:"data"`
}

// shopAdvertiserListResponse 是 /open_api/v1.0/qianchuan/shop/advertiser/list/ 的响应结构。
type shopAdvertiserListResponse struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Data      struct {
		List []struct {
			AdvertiserID json.RawMessage `json:"advertiser_id"`
		} `json:"list"`
	} `json:"data"`
}

// majordomoAdvertiserListResponse 是 /open_api/2/majordomo/advertiser/select/ 的响应结构（旧版AD工作台）。
type majordomoAdvertiserListResponse struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Data      struct {
		List []struct {
			AdvertiserID   json.RawMessage `json:"advertiser_id"`
			AdvertiserName string          `json:"advertiser_name"`
		} `json:"list"`
	} `json:"data"`
}

// customerCenterAdvertiserListResponse 是 /open_api/2/customer_center/advertiser/list/ 的响应结构（旧版千川工作台）。
type customerCenterAdvertiserListResponse struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Data      struct {
		List []struct {
			AdvertiserID   json.RawMessage `json:"advertiser_id"`
			AdvertiserName string          `json:"advertiser_name"`
		} `json:"list"`
	} `json:"data"`
}

// ebpAdvertiserListResponse 是 /open_api/2/ebp/advertiser/list/ 的响应结构（升级版工作台）。
type ebpAdvertiserListResponse struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Data      struct {
		AccountList []struct {
			AccountID   json.RawMessage `json:"account_id"`
			AccountType string          `json:"account_type"`
			AccountName string          `json:"account_name"`
		} `json:"account_list"`
		PageInfo struct {
			Page        int `json:"page"`
			PageSize    int `json:"page_size"`
			TotalPage   int `json:"total_page"`
			TotalNumber int `json:"total_number"`
		} `json:"page_info"`
	} `json:"data"`
}

// resolveOceanEngineCredentialFromArgs 根据调用参数里 (由 admin/report_sync.go.expandReportSyncArgs
// 注入的) access_token 字段定位对应的 OceanEngine OAuth 凭证。当多个 APP 同时配置在
// 同一个 provider 下时，必须用对应 APP 的 token 去查它授权的广告主，否则会触发
// "Account doesn't exist or the role is wrong" (40002)。
//
// 行为：
//  1. 若 args["access_token"] 命中某条已启用凭证 (provider 必须匹配)，使用该凭证。
//  2. 否则回退到 GetOceanEngineOAuthCredentialByProvider() 的默认凭证 (manual 模式)。
//  3. 若两步都失败，返回错误。
func (s *Service) resolveOceanEngineCredentialFromArgs(args map[string]any, provider string) (model.OceanEngineOAuthCredential, string, error) {
	provider = strings.TrimSpace(provider)
	requestedToken := ""
	if raw, ok := args["access_token"]; ok && raw != nil {
		requestedToken = strings.TrimSpace(fmt.Sprint(raw))
	}
	if requestedToken != "" {
		items, listErr := s.store.ListOceanEngineOAuthCredentials()
		if listErr == nil {
			for _, item := range items {
				if !item.Enabled {
					continue
				}
				if provider != "" && strings.TrimSpace(item.Provider) != provider {
					continue
				}
				if strings.TrimSpace(item.AccessToken) == requestedToken {
					return item, requestedToken, nil
				}
			}
		}
		// 找不到匹配的凭证：仍然按 token 走，避免阻塞调用，但下层 OAuth 接口会
		// 返回更精确的错误。注意此时 cred.AppID 为空。
		return model.OceanEngineOAuthCredential{Provider: provider, AccessToken: requestedToken, Enabled: true}, requestedToken, nil
	}

	cred, _, err := s.store.GetOceanEngineOAuthCredentialByProvider(provider)
	if err != nil {
		return model.OceanEngineOAuthCredential{}, "", err
	}
	return cred, strings.TrimSpace(cred.AccessToken), nil
}

// resolveAuthorizedAdvertiserIDs 在没有显式 advertiser_id 入参时，使用 OAuth 凭证读取
// 当前 APP 已授权的所有真实投放账户 ID。返回值会过滤掉 SHOP/AGENT 等代表「壳账户」
// 的 ID，并在角色为 SHOP/AGENT 时再调用 千川店铺/代理商接口展开为真实投放账户 ID。
func (s *Service) resolveAuthorizedAdvertiserIDs(ctx context.Context, provider string, cred model.OceanEngineOAuthCredential) ([]int64, map[string]any, error) {
	accessToken := strings.TrimSpace(cred.AccessToken)
	if accessToken == "" {
		return nil, nil, fmt.Errorf("%s Access-Token 未配置或为空", provider)
	}

	ids, meta, err := s.fetchAuthorizedAdvertiserIDs(ctx, provider, accessToken)
	if err == nil && len(ids) > 0 {
		meta["source"] = "oauth2/advertiser/get"
		meta["provider"] = provider
		meta["app_id"] = strings.TrimSpace(cred.AppID)
		meta["account_count"] = len(ids)
		return ids, meta, nil
	}

	// 关键：当实时调用成功返回了账号但过滤后为空（meta != nil），不能再回落到
	// cred.AdvertiserIDs 缓存——历史代码把 SHOP/AGENT 壳账号 ID 当作 advertiser_id
	// 写进了缓存，再次下发会触发 千川 40002。这里直接把过滤诊断信息透传出去，
	// 让上层看到 role_stats / skipped。
	if meta != nil && err != nil {
		meta["source"] = "oauth2/advertiser/get"
		meta["provider"] = provider
		meta["app_id"] = strings.TrimSpace(cred.AppID)
		return nil, meta, fmt.Errorf("已从授权接口拿到 %v 个账号，但按角色展开后没有可用的真实投放账户：%w；请检查授权账号是否为店铺(SHOP)/代理商(AGENT)，并确认对应展开接口可调用",
			meta["raw_account_num"], err)
	}

	// 仅当 meta 为空（也就是连授权接口都没调通）才回落到本地缓存。
	fallbackIDs := collectAuthorizedAdvertiserIDsFromCredential(cred)
	if len(fallbackIDs) > 0 {
		fallbackMeta := map[string]any{
			"source":        "cached_oauth_credential",
			"provider":      provider,
			"app_id":        strings.TrimSpace(cred.AppID),
			"account_count": len(fallbackIDs),
		}
		if err != nil {
			fallbackMeta["realtime_error"] = err.Error()
		}
		return fallbackIDs, fallbackMeta, nil
	}
	if err != nil {
		return nil, nil, fmt.Errorf("实时获取已授权账户失败，且本地没有缓存账户：%w", err)
	}
	return nil, nil, fmt.Errorf("未获取到已授权账户，请确认授权时已勾选账户并使用对应 APP ID 重新授权")
}

// fetchAuthorizedAdvertiserIDs 调用 oauth2/advertiser/get/ 拉取授权账户列表，并按角色
// 展开为真实的投放账户 ID。
func (s *Service) fetchAuthorizedAdvertiserIDs(ctx context.Context, provider string, accessToken string) ([]int64, map[string]any, error) {
	parsed, err := url.Parse(oceanEngineAuthorizedAdvertisersEndpoint)
	if err != nil {
		return nil, nil, err
	}
	query := parsed.Query()
	query.Set("access_token", accessToken)
	parsed.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Access-Token", accessToken)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, nil, fmt.Errorf("授权账户接口 HTTP %d: %s", resp.StatusCode, string(body))
	}
	var out authorizedAdvertisersResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, nil, fmt.Errorf("解析授权账户接口响应失败：%w；响应=%s", err, string(body))
	}
	if out.Code != 0 {
		return nil, nil, fmt.Errorf("授权账户接口失败 code=%d message=%s request_id=%s", out.Code, out.Message, out.RequestID)
	}

	accounts, rawPayload, err := parseAuthorizedAccountList(out.Data)
	if err != nil {
		return nil, nil, err
	}

	stats := map[string]int{
		"shop":                 0,
		"agent":                0,
		"workbench":            0,
		"workbench_legacy":     0,
		"workbench_enterprise": 0,
		"direct":               0,
		"other":                0,
	}
	skipped := make([]map[string]any, 0)
	advertiserIDs := make([]int64, 0, len(accounts))
	seen := make(map[int64]struct{}, len(accounts))
	collect := func(id int64) {
		if id <= 0 {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		advertiserIDs = append(advertiserIDs, id)
	}

	for _, acct := range accounts {
		role := firstNonEmptyString(acct.AccountRole, decodeFlexibleString(acct.AdvertiserRoleRaw), acct.AccountType)
		accountID, _ := decodeRawInt64(acct.AccountID)
		advertiserID, _ := decodeRawInt64(acct.AdvertiserID)

		switch {
		case isShopAccountRole(role):
			stats["shop"]++
			if provider == "qianchuan" {
				expanded, expandErr := s.fetchQianchuanShopAdvertiserIDs(ctx, accessToken, accountID)
				if expandErr != nil {
					skipped = append(skipped, map[string]any{
						"role":      role,
						"accountId": accountID,
						"reason":    "shop_advertiser_list_failed",
						"error":     expandErr.Error(),
					})
					continue
				}
				for _, v := range expanded {
					collect(v)
				}
			} else {
				skipped = append(skipped, map[string]any{
					"role":      role,
					"accountId": accountID,
					"reason":    "shop_role_not_supported_for_provider",
					"provider":  provider,
				})
			}
		case isAgentAccountRole(role):
			stats["agent"]++
			expanded, expandErr := s.fetchAgentAdvertiserIDs(ctx, accessToken, accountID, acct.CompanyList)
			if expandErr != nil {
				skipped = append(skipped, map[string]any{
					"role":      role,
					"accountId": accountID,
					"reason":    "agent_advertiser_select_failed",
					"error":     expandErr.Error(),
				})
				continue
			}
			for _, v := range expanded {
				collect(v)
			}
		case isWorkbenchAccountRole(role):
			stats["workbench"]++
			if isEnterpriseWorkbenchAccountRole(role) {
				stats["workbench_enterprise"]++
			} else if isLegacyWorkbenchAccountRole(role) {
				stats["workbench_legacy"]++
			}
			expanded, expandErr := s.fetchWorkbenchAdvertiserIDs(ctx, provider, accessToken, accountID, role)
			if expandErr != nil {
				skipped = append(skipped, map[string]any{
					"role":      role,
					"accountId": accountID,
					"reason":    "workbench_advertiser_list_failed",
					"error":     expandErr.Error(),
				})
				continue
			}
			for _, v := range expanded {
				collect(v)
			}
		case advertiserID > 0:
			stats["direct"]++
			collect(advertiserID)
		default:
			// 不能再把 account_id 当作 advertiser_id 兜底——这恰好是 1667287893505038
			// 这种 SHOP/AGENT 壳账号导致 千川 API 返回 40002 的根因。
			// 这里只记录跳过原因，便于按角色字符串扩展白名单。
			stats["other"]++
			skipped = append(skipped, map[string]any{
				"role":         role,
				"accountId":    accountID,
				"advertiserId": advertiserID,
				"accountType":  acct.AccountType,
				"accountName":  acct.AccountName,
				"reason":       "unknown_role_no_advertiser_id",
			})
		}
	}

	sort.Slice(advertiserIDs, func(i, j int) bool { return advertiserIDs[i] < advertiserIDs[j] })

	meta := map[string]any{
		"raw":             rawPayload,
		"role_stats":      stats,
		"raw_account_num": len(accounts),
	}
	if len(skipped) > 0 {
		meta["skipped"] = skipped
	}
	if len(advertiserIDs) == 0 {
		return nil, meta, fmt.Errorf("未从授权账户接口解析出可用 advertiser_id (返回 %d 个账户但都是 SHOP/AGENT 或被过滤)", len(accounts))
	}
	return advertiserIDs, meta, nil
}

// fetchQianchuanShopAdvertiserIDs 通过千川店铺账号查询其下绑定的投放账户。
func (s *Service) fetchQianchuanShopAdvertiserIDs(ctx context.Context, accessToken string, shopID int64) ([]int64, error) {
	if shopID <= 0 {
		return nil, nil
	}
	collected := make([]int64, 0, 8)
	page := 1
	for page <= 50 { // 安全上限
		parsed, err := url.Parse(qianchuanShopAdvertiserListEndpoint)
		if err != nil {
			return nil, err
		}
		q := parsed.Query()
		q.Set("shop_id", strconv.FormatInt(shopID, 10))
		q.Set("page", strconv.Itoa(page))
		q.Set("page_size", "100")
		parsed.RawQuery = q.Encode()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Access-Token", accessToken)

		resp, err := s.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("千川店铺投放账户接口 HTTP %d: %s", resp.StatusCode, string(body))
		}
		var parsedBody shopAdvertiserListResponse
		if err := json.Unmarshal(body, &parsedBody); err != nil {
			return nil, fmt.Errorf("解析千川店铺投放账户接口失败：%w；响应=%s", err, string(body))
		}
		if parsedBody.Code != 0 {
			return nil, fmt.Errorf("千川店铺投放账户接口失败 code=%d message=%s request_id=%s", parsedBody.Code, parsedBody.Message, parsedBody.RequestID)
		}
		if len(parsedBody.Data.List) == 0 {
			break
		}
		for _, item := range parsedBody.Data.List {
			if id, ok := decodeRawInt64(item.AdvertiserID); ok && id > 0 {
				collected = append(collected, id)
			}
		}
		if len(parsedBody.Data.List) < 100 {
			break
		}
		page++
	}
	return collected, nil
}

// fetchAgentAdvertiserIDs 通过代理商账号查询其下绑定的投放账户。
func (s *Service) fetchAgentAdvertiserIDs(ctx context.Context, accessToken string, agentID int64, companies []authorizedCompany) ([]int64, error) {
	if agentID <= 0 {
		return nil, nil
	}
	collected := make([]int64, 0, 8)
	page := 1
	for page <= 50 {
		parsed, err := url.Parse(qianchuanAgentAdvertiserSelectEndpoint)
		if err != nil {
			return nil, err
		}
		q := parsed.Query()
		q.Set("advertiser_id", strconv.FormatInt(agentID, 10))
		q.Set("page", strconv.Itoa(page))
		q.Set("page_size", "100")
		if len(companies) > 0 {
			ids := make([]string, 0, len(companies))
			for _, c := range companies {
				if id, ok := decodeRawInt64(c.CustomerCompanyID); ok && id > 0 {
					ids = append(ids, strconv.FormatInt(id, 10))
				}
			}
			if len(ids) > 0 {
				q.Set("company_ids", "["+strings.Join(ids, ",")+"]")
			}
		}
		parsed.RawQuery = q.Encode()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Access-Token", accessToken)

		resp, err := s.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("代理商投放账户接口 HTTP %d: %s", resp.StatusCode, string(body))
		}
		var parsedBody agentAdvertiserListResponse
		if err := json.Unmarshal(body, &parsedBody); err != nil {
			return nil, fmt.Errorf("解析代理商投放账户接口失败：%w；响应=%s", err, string(body))
		}
		if parsedBody.Code != 0 {
			return nil, fmt.Errorf("代理商投放账户接口失败 code=%d message=%s request_id=%s", parsedBody.Code, parsedBody.Message, parsedBody.RequestID)
		}
		if len(parsedBody.Data.List) == 0 {
			break
		}
		for _, raw := range parsedBody.Data.List {
			if id, ok := decodeRawInt64(raw); ok && id > 0 {
				collected = append(collected, id)
			}
		}
		if len(parsedBody.Data.List) < 100 {
			break
		}
		page++
	}
	return collected, nil
}

// fetchWorkbenchAdvertiserIDs 通过工作台账号查询其下绑定的投放账户。
// 根据 oauth2/advertiser/get 返回的 account_role 精确选择旧版或升级版端点。
func (s *Service) fetchWorkbenchAdvertiserIDs(ctx context.Context, provider string, accessToken string, workbenchID int64, role string) ([]int64, error) {
	if workbenchID <= 0 {
		return nil, nil
	}
	if isEnterpriseWorkbenchAccountRole(role) {
		if provider != "ad" {
			return nil, fmt.Errorf("升级版工作台角色 %s 暂不支持 provider=%s 的账户展开", role, provider)
		}
		return s.fetchEBPAdvertiserIDs(ctx, accessToken, workbenchID, "AD")
	}
	if isLegacyWorkbenchAccountRole(role) {
		if provider == "qianchuan" {
			return s.fetchCustomerCenterAdvertiserIDs(ctx, accessToken, workbenchID)
		}
		return s.fetchMajordomoAdvertiserIDs(ctx, accessToken, workbenchID)
	}
	return nil, fmt.Errorf("未知工作台角色 %s，无法选择新旧版工作台接口", role)
}

// fetchMajordomoAdvertiserIDs 调用旧版AD工作台账户列表接口。
func (s *Service) fetchMajordomoAdvertiserIDs(ctx context.Context, accessToken string, workbenchID int64) ([]int64, error) {
	if workbenchID <= 0 {
		return nil, nil
	}
	collected := make([]int64, 0, 8)

	parsed, err := url.Parse(majordomoAdvertiserSelectEndpoint)
	if err != nil {
		return nil, err
	}
	q := parsed.Query()
	q.Set("advertiser_id", strconv.FormatInt(workbenchID, 10))
	parsed.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Access-Token", accessToken)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("AD旧版工作台账户接口 HTTP %d: %s", resp.StatusCode, string(body))
	}

	var parsedBody majordomoAdvertiserListResponse
	if err := json.Unmarshal(body, &parsedBody); err != nil {
		return nil, fmt.Errorf("解析AD旧版工作台账户接口失败：%w；响应=%s", err, string(body))
	}
	if parsedBody.Code != 0 {
		return nil, fmt.Errorf("AD旧版工作台账户接口失败 code=%d message=%s request_id=%s", parsedBody.Code, parsedBody.Message, parsedBody.RequestID)
	}

	for _, item := range parsedBody.Data.List {
		if id, ok := decodeRawInt64(item.AdvertiserID); ok && id > 0 {
			collected = append(collected, id)
		}
	}
	return collected, nil
}

// fetchEBPAdvertiserIDs 调用升级版巨量引擎工作台账户列表接口。
func (s *Service) fetchEBPAdvertiserIDs(ctx context.Context, accessToken string, enterpriseOrganizationID int64, accountSource string) ([]int64, error) {
	if enterpriseOrganizationID <= 0 {
		return nil, nil
	}
	accountSource = strings.ToUpper(strings.TrimSpace(accountSource))
	if accountSource == "" {
		accountSource = "AD"
	}
	collected := make([]int64, 0, 8)
	page := 1
	for page <= 100 {
		parsed, err := url.Parse(ebpAdvertiserListEndpoint)
		if err != nil {
			return nil, err
		}
		q := parsed.Query()
		q.Set("enterprise_organization_id", strconv.FormatInt(enterpriseOrganizationID, 10))
		q.Set("account_source", accountSource)
		q.Set("page", strconv.Itoa(page))
		q.Set("page_size", "100")
		parsed.RawQuery = q.Encode()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Access-Token", accessToken)

		resp, err := s.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("AD升级版工作台账户接口 HTTP %d: %s", resp.StatusCode, string(body))
		}

		var parsedBody ebpAdvertiserListResponse
		if err := json.Unmarshal(body, &parsedBody); err != nil {
			return nil, fmt.Errorf("解析AD升级版工作台账户接口失败：%w；响应=%s", err, string(body))
		}
		if parsedBody.Code != 0 {
			return nil, fmt.Errorf("AD升级版工作台账户接口失败 code=%d message=%s request_id=%s", parsedBody.Code, parsedBody.Message, parsedBody.RequestID)
		}
		if len(parsedBody.Data.AccountList) == 0 {
			break
		}
		for _, item := range parsedBody.Data.AccountList {
			if strings.EqualFold(strings.TrimSpace(item.AccountType), "AD_NORMAL") {
				if id, ok := decodeRawInt64(item.AccountID); ok && id > 0 {
					collected = append(collected, id)
				}
			}
		}
		if parsedBody.Data.PageInfo.TotalPage > 0 && page >= parsedBody.Data.PageInfo.TotalPage {
			break
		}
		if len(parsedBody.Data.AccountList) < 100 {
			break
		}
		page++
	}
	return collected, nil
}

// fetchCustomerCenterAdvertiserIDs 调用旧版千川工作台账户列表接口。
func (s *Service) fetchCustomerCenterAdvertiserIDs(ctx context.Context, accessToken string, workbenchID int64) ([]int64, error) {
	if workbenchID <= 0 {
		return nil, nil
	}
	collected := make([]int64, 0, 8)
	page := 1

	for page <= 50 { // 安全上限
		parsed, err := url.Parse(qianchuanCustomerCenterAdvertiserEndpoint)
		if err != nil {
			return nil, err
		}
		q := parsed.Query()
		q.Set("advertiser_id", strconv.FormatInt(workbenchID, 10))
		q.Set("page", strconv.Itoa(page))
		q.Set("page_size", "100")
		parsed.RawQuery = q.Encode()

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Access-Token", accessToken)

		resp, err := s.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			return nil, err
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("千川旧版工作台账户接口 HTTP %d: %s", resp.StatusCode, string(body))
		}

		var parsedBody customerCenterAdvertiserListResponse
		if err := json.Unmarshal(body, &parsedBody); err != nil {
			return nil, fmt.Errorf("解析千川旧版工作台账户接口失败：%w；响应=%s", err, string(body))
		}
		if parsedBody.Code != 0 {
			return nil, fmt.Errorf("千川旧版工作台账户接口失败 code=%d message=%s request_id=%s", parsedBody.Code, parsedBody.Message, parsedBody.RequestID)
		}

		if len(parsedBody.Data.List) == 0 {
			break
		}
		for _, item := range parsedBody.Data.List {
			if id, ok := decodeRawInt64(item.AdvertiserID); ok && id > 0 {
				collected = append(collected, id)
			}
		}
		if len(parsedBody.Data.List) < 100 {
			break
		}
		page++
	}
	return collected, nil
}

// parseAuthorizedAccountList 同时兼容 data 直接是 list 数组 / data 是 {list:[...]} 对象的情况。
func parseAuthorizedAccountList(raw json.RawMessage) ([]authorizedAccount, any, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, map[string]any{}, nil
	}
	// 优先按 {list:[...]} 解析
	var wrapped struct {
		List []authorizedAccount `json:"list"`
	}
	if err := json.Unmarshal(raw, &wrapped); err == nil && len(wrapped.List) > 0 {
		var rawPayload any
		_ = json.Unmarshal(raw, &rawPayload)
		return wrapped.List, rawPayload, nil
	}
	// 兼容 data 直接是 [...] 的旧格式
	var direct []authorizedAccount
	if err := json.Unmarshal(raw, &direct); err == nil && len(direct) > 0 {
		var rawPayload any
		_ = json.Unmarshal(raw, &rawPayload)
		return direct, rawPayload, nil
	}
	// 解析为通用 payload，保留给上层日志展示
	var rawPayload any
	if err := json.Unmarshal(raw, &rawPayload); err != nil {
		return nil, nil, fmt.Errorf("解析授权账户 data 失败：%w", err)
	}
	return nil, rawPayload, nil
}

func collectAuthorizedAdvertiserIDsFromCredential(cred model.OceanEngineOAuthCredential) []int64 {
	ids := make([]int64, 0, len(cred.AdvertiserIDs))
	ids = append(ids, cred.AdvertiserIDs...)
	return dedupeLocalInt64s(ids)
}

func decodeRawInt64(raw json.RawMessage) (int64, bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, false
	}
	var n json.Number
	if err := json.Unmarshal(raw, &n); err == nil {
		if v, err := n.Int64(); err == nil {
			return v, true
		}
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		text := strings.TrimSpace(s)
		if text == "" {
			return 0, false
		}
		if v, err := strconv.ParseInt(text, 10, 64); err == nil {
			return v, true
		}
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return int64(f), true
	}
	return 0, false
}

func decodeFlexibleString(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return strings.TrimSpace(s)
	}
	var n json.Number
	if err := json.Unmarshal(raw, &n); err == nil {
		return n.String()
	}
	var v any
	if err := json.Unmarshal(raw, &v); err == nil {
		return strings.TrimSpace(fmt.Sprint(v))
	}
	return strings.TrimSpace(string(raw))
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v != "" {
			return v
		}
	}
	return ""
}

func isShopAccountRole(role string) bool {
	role = strings.ToUpper(strings.TrimSpace(role))
	switch role {
	case "PLATFORM_ROLE_SHOP_ACCOUNT", "SHOP", "SHOP_ACCOUNT":
		return true
	default:
		return false
	}
}

func isAgentAccountRole(role string) bool {
	role = strings.ToUpper(strings.TrimSpace(role))
	switch role {
	case "AGENT", "CHILD_AGENT", "AGENT_SYSTEM_ACCOUNT", "PLATFORM_ROLE_QIANCHUAN_AGENT", "PLATFORM_ROLE_LOCAL_AGENT":
		return true
	default:
		return false
	}
}

func isWorkbenchAccountRole(role string) bool {
	return isLegacyWorkbenchAccountRole(role) || isEnterpriseWorkbenchAccountRole(role)
}

func isLegacyWorkbenchAccountRole(role string) bool {
	role = strings.ToUpper(strings.TrimSpace(role))
	switch role {
	case "CUSTOMER_ADMIN", "CUSTOMER_OPERATOR":
		return true
	default:
		return false
	}
}

func isEnterpriseWorkbenchAccountRole(role string) bool {
	role = strings.ToUpper(strings.TrimSpace(role))
	switch role {
	case "PLATFORM_ROLE_ENTERPRISE_BP_ADMIN", "PLATFORM_ROLE_ENTERPRISE_BP_OPERATOR":
		return true
	default:
		return false
	}
}

func dedupeLocalInt64s(items []int64) []int64 {
	seen := map[int64]struct{}{}
	out := make([]int64, 0, len(items))
	for _, item := range items {
		if item == 0 {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
