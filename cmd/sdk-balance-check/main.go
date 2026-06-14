package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	qcadvertiser "github.com/bububa/oceanengine/marketing-api/api/qianchuan/advertiser"
	qcshopapi "github.com/bububa/oceanengine/marketing-api/api/qianchuan/shop"
	"github.com/bububa/oceanengine/marketing-api/core"
	qcadvertisermodel "github.com/bububa/oceanengine/marketing-api/model/qianchuan/advertiser"
	qcshopmodel "github.com/bububa/oceanengine/marketing-api/model/qianchuan/shop"

	"mcp-platform/internal/model"
	"mcp-platform/internal/proxy"
	"mcp-platform/pkg/config"
)

const (
	qianchuanAuthorizedURL = "https://api.oceanengine.com/open_api/oauth2/advertiser/get/"
	agentAdvertiserListURL = "https://ad.oceanengine.com/open_api/2/agent/advertiser/select/"
)

func main() {
	cfg := config.Load()
	store, err := newRepository(cfg)
	if err != nil {
		log.Fatalf("init store failed: %v", err)
	}
	defer func() { _ = store.Close() }()

	cred, ok, err := loadQianchuanCredential(store)
	if err != nil {
		log.Fatalf("load qianchuan credential failed: %v", err)
	}
	if !ok {
		log.Fatal("NO_CREDENTIAL:qianchuan")
	}
	if strings.TrimSpace(cred.AppID) == "" || strings.TrimSpace(cred.Secret) == "" {
		log.Fatal("EMPTY_APP_CONFIG:qianchuan")
	}
	if strings.TrimSpace(cred.AccessToken) == "" {
		log.Fatal("EMPTY_ACCESS_TOKEN:qianchuan")
	}

	appID, err := strconv.ParseUint(strings.TrimSpace(cred.AppID), 10, 64)
	if err != nil {
		log.Fatalf("invalid app id %q: %v", cred.AppID, err)
	}

	client := core.NewSDKClient(appID, strings.TrimSpace(cred.Secret))
	client.SetDebug(true)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	advertiserID, source, patch, err := resolveAdvertiserID(ctx, client, cred)
	if err != nil {
		log.Fatal(err)
	}
	if len(patch.AdvertiserIDs) > 0 || patch.AuthorizedInfoJSON != "" {
		patch.Enabled = cred.Enabled
		if _, ok, err := store.UpdateOceanEngineOAuthCredential(cred.ID, patch); err != nil {
			log.Printf("WARN_UPDATE_CREDENTIAL_FAILED: %v", err)
		} else if !ok {
			log.Printf("WARN_UPDATE_CREDENTIAL_NOT_FOUND: %s", cred.ID)
		}
	}

	balance, err := qcadvertiser.BalanceGet(ctx, client, strings.TrimSpace(cred.AccessToken), &qcadvertisermodel.BalanceGetRequest{
		AdvertiserID: advertiserID,
	})
	if err != nil {
		log.Fatalf("BALANCE_GET_ERROR: %v", err)
	}

	payload := map[string]any{
		"provider":         cred.Provider,
		"advertiser_id":    advertiserID,
		"advertiser_source": source,
		"app_id":           cred.AppID,
		"access_expires":   cred.AccessTokenExpiresAt,
		"balance":          balance,
	}
	out, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		log.Fatalf("marshal result failed: %v", err)
	}
	fmt.Println(string(out))
}

func newRepository(cfg config.Config) (proxy.Repository, error) {
	switch cfg.StoreDriver {
	case "mysql":
		return proxy.NewMySQLStore(cfg.MySQLDSN, cfg.MySQLAutoMigrate)
	default:
		return proxy.NewStore(), nil
	}
}

func loadQianchuanCredential(store proxy.Repository) (model.OceanEngineOAuthCredential, bool, error) {
	cred, ok, err := store.GetOceanEngineOAuthCredentialByProvider("qianchuan")
	if err != nil || ok {
		return cred, ok, err
	}
	items, err := store.ListOceanEngineOAuthCredentials()
	if err != nil {
		return model.OceanEngineOAuthCredential{}, false, err
	}
	for _, item := range items {
		if item.Provider == "qianchuan" {
			log.Printf("WARN_QIANCHUAN_CREDENTIAL_DISABLED id=%s enabled=%v", item.ID, item.Enabled)
			return item, true, nil
		}
	}
	return model.OceanEngineOAuthCredential{}, false, nil
}

func resolveAdvertiserID(ctx context.Context, client *core.SDKClient, cred model.OceanEngineOAuthCredential) (uint64, string, model.OceanEngineOAuthCredential, error) {
	if raw := strings.TrimSpace(os.Getenv("ADVERTISER_ID")); raw != "" {
		v, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			return 0, "", model.OceanEngineOAuthCredential{}, fmt.Errorf("invalid ADVERTISER_ID %q: %w", raw, err)
		}
		return v, "env", model.OceanEngineOAuthCredential{}, nil
	}
	ignoreStored := strings.EqualFold(strings.TrimSpace(os.Getenv("IGNORE_STORED_ADVERTISER_IDS")), "1") || strings.EqualFold(strings.TrimSpace(os.Getenv("IGNORE_STORED_ADVERTISER_IDS")), "true")
	if !ignoreStored && len(cred.AdvertiserIDs) > 0 && cred.AdvertiserIDs[0] > 0 {
		return uint64(cred.AdvertiserIDs[0]), "stored", model.OceanEngineOAuthCredential{}, nil
	}
	id, patch, err := discoverAdvertiserID(ctx, client, cred)
	if err != nil {
		return 0, "", model.OceanEngineOAuthCredential{}, err
	}
	return id, "authorized_account_discovery", patch, nil
}

func discoverAdvertiserID(ctx context.Context, client *core.SDKClient, cred model.OceanEngineOAuthCredential) (uint64, model.OceanEngineOAuthCredential, error) {
	authorized, raw, err := getAuthorizedAccounts(ctx, strings.TrimSpace(cred.AccessToken))
	if err != nil {
		return 0, model.OceanEngineOAuthCredential{}, fmt.Errorf("AUTHORIZED_ACCOUNT_GET_ERROR: %w", err)
	}
	if len(authorized) == 0 {
		return 0, model.OceanEngineOAuthCredential{}, fmt.Errorf("NO_AUTHORIZED_ACCOUNTS:qianchuan")
	}

	ids := make([]int64, 0, 8)
	seen := make(map[int64]struct{})
	collect := func(v uint64) {
		if v == 0 || v > uint64(^uint(0)>>1) && strconv.IntSize == 32 {
			return
		}
		iv := int64(v)
		if _, ok := seen[iv]; ok {
			return
		}
		seen[iv] = struct{}{}
		ids = append(ids, iv)
	}

	relatedCandidates := make([]uint64, 0, 8)
	directCandidates := make([]uint64, 0, 8)
	appendCandidate := func(dst []uint64, v uint64) []uint64 {
		if v == 0 {
			return dst
		}
		for _, existing := range dst {
			if existing == v {
				return dst
			}
		}
		return append(dst, v)
	}
	for _, acct := range authorized {
		role := firstNonEmpty(acct.AccountRole, acct.AdvertiserRole, acct.AccountType)
		switch {
		case isShopRole(role):
			list, err := getShopAdvertisers(ctx, client, strings.TrimSpace(cred.AccessToken), acct.AccountID)
			if err != nil {
				log.Printf("WARN_SHOP_ADVERTISER_LIST_FAILED shop_id=%d err=%v", acct.AccountID, err)
				continue
			}
			for _, v := range list {
				collect(v)
				relatedCandidates = appendCandidate(relatedCandidates, v)
			}
		case isAgentRole(role):
			list, err := getAgentAdvertisers(ctx, strings.TrimSpace(cred.AccessToken), acct.AccountID, acct.CompanyList)
			if err != nil {
				log.Printf("WARN_AGENT_ADVERTISER_LIST_FAILED agent_id=%d err=%v", acct.AccountID, err)
				continue
			}
			for _, v := range list {
				collect(v)
				relatedCandidates = appendCandidate(relatedCandidates, v)
			}
		case acct.AdvertiserID > 0 && isDirectAdvertiserRole(role):
			collect(acct.AdvertiserID)
			directCandidates = appendCandidate(directCandidates, acct.AdvertiserID)
		case acct.AdvertiserID > 0:
			collect(acct.AdvertiserID)
			directCandidates = appendCandidate(directCandidates, acct.AdvertiserID)
		}
	}

	preferredCandidates := relatedCandidates
	if len(preferredCandidates) == 0 {
		preferredCandidates = directCandidates
	}

	candidateTypes, err := getAdvertiserTypes(ctx, client, strings.TrimSpace(cred.AccessToken), uint64sToInt64s(preferredCandidates))
	if err != nil {
		log.Printf("WARN_ADVERTISER_TYPE_GET_FAILED: %v", err)
	} else {
		for _, item := range candidateTypes {
			log.Printf("INFO_ADVERTISER_TYPE advertiser_id=%d ecp_type=%s", item.AdvertiserID, item.EcpType)
		}
		for _, item := range candidateTypes {
			if isBalanceSupportedEcpType(string(item.EcpType)) {
				return item.AdvertiserID, model.OceanEngineOAuthCredential{AdvertiserIDs: ids, AuthorizedInfoJSON: raw}, nil
			}
		}
	}

	for _, v := range preferredCandidates {
		if v > 0 {
			return v, model.OceanEngineOAuthCredential{AdvertiserIDs: ids, AuthorizedInfoJSON: raw}, nil
		}
	}
	for _, v := range directCandidates {
		if v > 0 {
			return v, model.OceanEngineOAuthCredential{AdvertiserIDs: ids, AuthorizedInfoJSON: raw}, nil
		}
	}
	if len(ids) > 0 {
		return uint64(ids[0]), model.OceanEngineOAuthCredential{AdvertiserIDs: ids, AuthorizedInfoJSON: raw}, nil
	}
	return 0, model.OceanEngineOAuthCredential{}, fmt.Errorf("NO_ADVERTISER_IDS_DISCOVERED:qianchuan")
}

func getAuthorizedAccounts(ctx context.Context, accessToken string) ([]authorizedAccount, string, error) {
	u, err := url.Parse(qianchuanAuthorizedURL)
	if err != nil {
		return nil, "", err
	}
	q := u.Query()
	q.Set("access_token", accessToken)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Access-Token", accessToken)

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()

	var resp authorizedAccountsResponse
	if err := decodeJSONResponse(res, &resp); err != nil {
		return nil, "", err
	}
	if resp.Code != 0 {
		return nil, "", fmt.Errorf("code=%d message=%s request_id=%s", resp.Code, resp.Message, resp.RequestID)
	}
	for i := range resp.Data.List {
		resp.Data.List[i].normalize()
	}
	raw, _ := json.Marshal(resp.Data)
	return resp.Data.List, string(raw), nil
}

func getShopAdvertisers(ctx context.Context, client *core.SDKClient, accessToken string, shopID uint64) ([]uint64, error) {
	if shopID == 0 {
		return nil, nil
	}
	resp, err := qcshopapi.AdvertiserList(ctx, client, accessToken, &qcshopmodel.AdvertiserListRequest{
		ShopID:   shopID,
		Page:     1,
		PageSize: 100,
	})
	if err != nil {
		return nil, err
	}
	if resp == nil {
		return nil, nil
	}
	return resp.List, nil
}

func getAgentAdvertisers(ctx context.Context, accessToken string, agentID uint64, companies []authorizedCompany) ([]uint64, error) {
	if agentID == 0 {
		return nil, nil
	}
	u, err := url.Parse(agentAdvertiserListURL)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("advertiser_id", strconv.FormatUint(agentID, 10))
	q.Set("page", "1")
	q.Set("page_size", "100")
	if len(companies) > 0 {
		companyIDs := make([]string, 0, len(companies))
		for _, c := range companies {
			if c.CustomerCompanyID > 0 {
				companyIDs = append(companyIDs, strconv.FormatUint(c.CustomerCompanyID, 10))
			}
		}
		if len(companyIDs) > 0 {
			q.Set("company_ids", "["+strings.Join(companyIDs, ",")+"]")
		}
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Access-Token", accessToken)

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()

	var resp agentAdvertiserListResponse
	if err := decodeJSONResponse(res, &resp); err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("code=%d message=%s request_id=%s", resp.Code, resp.Message, resp.RequestID)
	}
	return resp.Data.List, nil
}

func uint64sToInt64s(values []uint64) []int64 {
	out := make([]int64, 0, len(values))
	for _, v := range values {
		if v == 0 || v > uint64(^uint(0)>>1) && strconv.IntSize == 32 {
			continue
		}
		out = append(out, int64(v))
	}
	return out
}

func getAdvertiserTypes(ctx context.Context, client *core.SDKClient, accessToken string, ids []int64) ([]qcadvertisermodel.Advertiser, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	uniq := make([]uint64, 0, len(ids))
	seen := make(map[uint64]struct{}, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		v := uint64(id)
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		uniq = append(uniq, v)
	}
	if len(uniq) == 0 {
		return nil, nil
	}
	items := make([]qcadvertisermodel.Advertiser, 0, len(uniq))
	for start := 0; start < len(uniq); start += 20 {
		end := start + 20
		if end > len(uniq) {
			end = len(uniq)
		}
		part, err := qcadvertiser.TypeGet(ctx, client, accessToken, &qcadvertisermodel.TypeGetRequest{AdvertiserIDs: uniq[start:end]})
		if err != nil {
			return nil, err
		}
		items = append(items, part...)
	}
	return items, nil
}

func isBalanceSupportedEcpType(ecpType string) bool {
	switch strings.TrimSpace(ecpType) {
	case "SHOP", "SHOP_STAR", "COMMON_STAR":
		return true
	default:
		return false
	}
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

func decodeJSONResponse(res *http.Response, out any) error {
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("http status %d", res.StatusCode)
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		return err
	}
	return nil
}

func isShopRole(role string) bool {
	return role == "PLATFORM_ROLE_SHOP_ACCOUNT"
}

func isAgentRole(role string) bool {
	switch role {
	case "AGENT", "CHILD_AGENT", "AGENT_SYSTEM_ACCOUNT", "PLATFORM_ROLE_QIANCHUAN_AGENT", "PLATFORM_ROLE_LOCAL_AGENT":
		return true
	default:
		return false
	}
}

func isDirectAdvertiserRole(role string) bool {
	switch role {
	case "ADVERTISER", "CUSTOMER_ADMIN", "CUSTOMER_OPERATOR", "PLATFORM_ROLE_ENTERPRISE_BP_ADMIN", "PLATFORM_ROLE_ENTERPRISE_BP_OPERATOR":
		return true
	default:
		return false
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v != "" {
			return v
		}
	}
	return ""
}

type authorizedAccountsResponse struct {
	Code      int                    `json:"code"`
	Message   string                 `json:"message"`
	RequestID string                 `json:"request_id"`
	Data      authorizedAccountsData `json:"data"`
}

type authorizedAccountsData struct {
	List []authorizedAccount `json:"list"`
}

type authorizedAccount struct {
	AccountID         uint64              `json:"account_id"`
	AccountName       string              `json:"account_name"`
	AccountType       string              `json:"account_type"`
	AdvertiserID      uint64              `json:"advertiser_id"`
	AdvertiserName    string              `json:"advertiser_name"`
	AdvertiserRole    string              `json:"-"`
	AdvertiserRoleRaw json.RawMessage     `json:"advertiser_role"`
	AccountRole       string              `json:"account_role"`
	IsValid           bool                `json:"is_valid"`
	CompanyList       []authorizedCompany `json:"company_list"`
}

func (a *authorizedAccount) normalize() {
	a.AdvertiserRole = decodeFlexibleString(a.AdvertiserRoleRaw)
}

type authorizedCompany struct {
	CustomerCompanyID   uint64 `json:"customer_company_id"`
	CustomerCompanyName string `json:"customer_company_name"`
}

type agentAdvertiserListResponse struct {
	Code      int                       `json:"code"`
	Message   string                    `json:"message"`
	RequestID string                    `json:"request_id"`
	Data      agentAdvertiserListData   `json:"data"`
}

type agentAdvertiserListData struct {
	List []uint64 `json:"list"`
}
