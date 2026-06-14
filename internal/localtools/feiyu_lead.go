package localtools

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"mcp-platform/internal/model"
	"mcp-platform/internal/proxy"
	"mcp-platform/pkg/mcpproto"
)

const (
	feiyuLeadToolName = "ad_feiyu_leads_sync"
	feiyuLeadEndpoint = "https://ad.oceanengine.com/open_api/2/tools/clue/get/"
	feiyuLeadPageSize = 100
	maxFeiyuLeadPages = 10000
)

func feiyuLeadTool() mcpproto.Tool {
	return mcpproto.Tool{
		Name:        feiyuLeadToolName,
		Description: "巨量营销飞鱼线索列表全量同步入库。默认同步所有已授权客户，查询时间为当前时间向前 22 个月到当前时间，page_size 固定 100，并自动抓取所有分页。",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"advertiser_id": map[string]any{"type": "number", "description": "客户ID（可选，不传则自动同步所有已授权客户）"},
			},
			"required":             []string{},
			"additionalProperties": false,
		},
	}
}

func (s *Service) callFeiyuLeadSync(ctx context.Context, args map[string]any) (mcpproto.ToolsCallResult, ToolSpec, error) {
	spec := ToolSpec{Name: feiyuLeadToolName, Provider: "ad", Title: "巨量营销飞鱼线索列表同步", DocPath: "API文档归档/API文档归档/巨量引擎-巨量营销-全部接口/飞鱼线索管理/获取线索列表.md", Endpoint: feiyuLeadEndpoint, Method: "GET"}
	cred, accessToken, credErr := s.resolveOceanEngineCredentialFromArgs(args, "ad")
	if credErr != nil {
		return mcpproto.ToolsCallResult{}, spec, credErr
	}
	if accessToken == "" {
		return mcpproto.ToolsCallResult{}, spec, fmt.Errorf("巨量营销 Access-Token 未配置或为空")
	}
	baseLabels := httpRequestLabels{Tool: spec.Name, Provider: "ad", AppID: strings.TrimSpace(cred.AppID), AccessTokenMasked: maskAccessToken(accessToken)}
	ctx = withHTTPRequestLabels(ctx, baseLabels)
	advertiserIDs, advertiserResolveMeta, err := s.resolveFeiyuAdvertiserIDs(ctx, args, cred)
	if err != nil {
		return mcpproto.ToolsCallResult{}, spec, err
	}
	if err := s.store.EnsureFeiyuLeadTable(); err != nil {
		return mcpproto.ToolsCallResult{}, spec, err
	}
	startTime, endTime := feiyuLeadTimeRange(time.Now())
	results := make([]map[string]any, 0, len(advertiserIDs))
	totalStoredRows := 0
	totalNum := 0
	failedCount := 0
	var firstError error
	for _, advertiserID := range advertiserIDs {
		result, err := s.syncFeiyuLeadsForAdvertiser(ctx, accessToken, advertiserID, startTime, endTime)
		if err != nil {
			failedCount++
			if firstError == nil {
				firstError = err
			}
			results = append(results, map[string]any{"advertiser_id": advertiserID, "error": err.Error()})
			continue
		}
		results = append(results, result)
		if stored, ok := result["stored_rows"].(int); ok {
			totalStoredRows += stored
		}
		if total, ok := result["total_num"].(int); ok {
			totalNum += total
		}
	}
	payload := map[string]any{
		"data_type":           "feiyu_leads",
		"table_name":          proxy.FeiyuLeadTableName(),
		"advertiser_count":    len(advertiserIDs),
		"advertiser_ids":      advertiserIDs,
		"time_range":          map[string]string{"start_time": startTime, "end_time": endTime},
		"page_size":           feiyuLeadPageSize,
		"total_stored_rows":   totalStoredRows,
		"total_num":           totalNum,
		"storage_strategy":    "单独飞鱼线索表，按 advertiser_id + clue_id 去重入库",
		"pagination_strategy": "page 从 1 自动递增，page_size 固定 100，直到 total_page 或空页结束",
		"failed_count":        failedCount,
		"succeeded_count":     len(advertiserIDs) - failedCount,
		"results":             results,
	}
	if advertiserResolveMeta != nil {
		payload["advertiser_resolve"] = map[string]any{
			"source":          advertiserResolveMeta["source"],
			"role_stats":      advertiserResolveMeta["role_stats"],
			"raw_account_num": advertiserResolveMeta["raw_account_num"],
			"skipped":         advertiserResolveMeta["skipped"],
			"app_id":          advertiserResolveMeta["app_id"],
		}
	}
	out, _ := json.MarshalIndent(payload, "", "  ")
	if failedCount > 0 {
		return mcpproto.ToolsCallResult{Content: []mcpproto.ContentItem{{Type: "text", Text: string(out)}}}, spec, fmt.Errorf("飞鱼线索同步失败：%d/%d 个账户失败，首个错误: %v", failedCount, len(advertiserIDs), firstError)
	}
	return mcpproto.ToolsCallResult{Content: []mcpproto.ContentItem{{Type: "text", Text: string(out)}}}, spec, nil
}

func (s *Service) resolveFeiyuAdvertiserIDs(ctx context.Context, args map[string]any, cred model.OceanEngineOAuthCredential) ([]int64, map[string]any, error) {
	if advertiserIDArg, ok := args["advertiser_id"]; ok && advertiserIDArg != nil {
		advertiserID, err := requiredInt64Arg(args, "advertiser_id")
		if err != nil {
			return nil, nil, err
		}
		return []int64{advertiserID}, nil, nil
	}
	return s.resolveAuthorizedAdvertiserIDs(ctx, "ad", cred)
}

func (s *Service) syncFeiyuLeadsForAdvertiser(ctx context.Context, accessToken string, advertiserID int64, startTime string, endTime string) (map[string]any, error) {
	storedRows := 0
	totalNum := 0
	totalPage := 0
	for page := 1; page <= maxFeiyuLeadPages; page++ {
		leadPage, err := s.fetchFeiyuLeadPage(ctx, accessToken, advertiserID, startTime, endTime, page, feiyuLeadPageSize)
		if err != nil {
			return nil, err
		}
		if leadPage.PageInfo.TotalNumber > 0 {
			totalNum = leadPage.PageInfo.TotalNumber
		}
		if leadPage.PageInfo.TotalPage > 0 {
			totalPage = leadPage.PageInfo.TotalPage
		}
		for _, item := range leadPage.List {
			values := normalizeFeiyuLeadValues(item)
			clueID := strings.TrimSpace(fmt.Sprint(values["clue_id"]))
			if clueID == "" || clueID == "<nil>" {
				clueID = feiyuLeadRowHash(advertiserID, values)
			}
			raw, _ := json.Marshal(item)
			if err := s.store.SaveFeiyuLeadRow(model.FeiyuLeadRow{AdvertiserID: advertiserID, ClueID: clueID, Values: values, RawJSON: string(raw)}); err != nil {
				return nil, err
			}
			storedRows++
		}
		if leadPage.PageInfo.TotalPage > 0 && page >= leadPage.PageInfo.TotalPage {
			break
		}
		if len(leadPage.List) < feiyuLeadPageSize {
			break
		}
	}
	rows, err := s.store.ListFeiyuLeadRows(advertiserID, 1000)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"advertiser_id": advertiserID,
		"table_name":    proxy.FeiyuLeadTableName(),
		"time_range":    map[string]string{"start_time": startTime, "end_time": endTime},
		"page_size":     feiyuLeadPageSize,
		"total_page":    totalPage,
		"stored_rows":   storedRows,
		"total_num":     totalNum,
		"row_count":     len(rows),
		"sample_rows":   truncateFeiyuLeadRowsForLog(rows, 5),
	}, nil
}

type feiyuLeadResponse struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Data      struct {
		PageInfo struct {
			Page        int `json:"page"`
			PageSize    int `json:"page_size"`
			TotalNumber int `json:"total_number"`
			TotalPage   int `json:"total_page"`
		} `json:"page_info"`
		List []map[string]any `json:"list"`
	} `json:"data"`
}

type feiyuLeadPage struct {
	List     []map[string]any
	PageInfo struct {
		Page        int
		PageSize    int
		TotalNumber int
		TotalPage   int
	}
}

func (s *Service) fetchFeiyuLeadPage(ctx context.Context, accessToken string, advertiserID int64, startTime string, endTime string, page int, pageSize int) (feiyuLeadPage, error) {
	u, _ := url.Parse(feiyuLeadEndpoint)
	q := u.Query()
	setJSONQuery(q, "advertiser_ids", []int64{advertiserID})
	q.Set("start_time", startTime)
	q.Set("end_time", endTime)
	q.Set("page", strconv.Itoa(page))
	q.Set("page_size", strconv.Itoa(pageSize))
	u.RawQuery = q.Encode()
	labels := httpRequestLabelsFrom(ctx)
	labels.Stage = fmt.Sprintf("fetch_feiyu_leads_page_%d", page)
	labels.AdvertiserID = advertiserID
	labels.DataTopic = "feiyu_leads"
	ctx = withHTTPRequestLabels(ctx, labels)
	var resp feiyuLeadResponse
	if err := s.doQianchuanGET(ctx, accessToken, u.String(), &resp); err != nil {
		return feiyuLeadPage{}, err
	}
	if resp.Code != 0 {
		return feiyuLeadPage{}, fmt.Errorf("获取飞鱼线索列表失败 code=%d message=%s request_id=%s", resp.Code, resp.Message, resp.RequestID)
	}
	out := feiyuLeadPage{List: resp.Data.List}
	out.PageInfo.Page = resp.Data.PageInfo.Page
	out.PageInfo.PageSize = resp.Data.PageInfo.PageSize
	out.PageInfo.TotalNumber = resp.Data.PageInfo.TotalNumber
	out.PageInfo.TotalPage = resp.Data.PageInfo.TotalPage
	return out, nil
}

func feiyuLeadTimeRange(now time.Time) (string, string) {
	start := now.AddDate(0, -22, 0)
	return start.Format("2006-01-02 15:04:05"), now.Format("2006-01-02 15:04:05")
}

func normalizeFeiyuLeadValues(item map[string]any) map[string]any {
	out := make(map[string]any, len(item))
	for key, value := range item {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		switch v := value.(type) {
		case map[string]any, []any:
			b, _ := json.Marshal(v)
			out[key] = string(b)
		default:
			out[key] = v
		}
	}
	return out
}

func feiyuLeadRowHash(advertiserID int64, values map[string]any) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := []string{strconv.FormatInt(advertiserID, 10)}
	for _, key := range keys {
		parts = append(parts, key+"="+fmt.Sprint(values[key]))
	}
	sum := sha1.Sum([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:])
}

func truncateFeiyuLeadRowsForLog(rows []model.FeiyuLeadRow, limit int) []model.FeiyuLeadRow {
	if limit <= 0 || len(rows) <= limit {
		return rows
	}
	return rows[:limit]
}
