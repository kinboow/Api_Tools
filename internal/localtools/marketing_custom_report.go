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

const marketingCustomReportToolName = "ad_custom_report_by_topic"

var marketingDefaultDataTopics = []string{
	"BASIC_DATA",
	"QUERY_DATA",
	"BIDWORD_DATA",
	"MATERIAL_DATA",
	"PRODUCT_DATA",
	"ONE_KEY_BOOST_DATA",
	"DMP_DATA",
	"VIDEO_DUARATION_DATA",
	"MATERIAL_BOOST_DATA",
	"STD_BASIC_DATA",
	"STD_MATERIAL_DATA",
	"STD_QUERY_DATA",
	"STD_BIDWORD_DATA",
	"STD_DMP_DATA",
	"STD_PRODUCT_DATA",
}

const (
	marketingCustomConfigEndpoint = "https://api.oceanengine.com/open_api/v3.0/report/custom/config/get/"
	marketingCustomReportEndpoint = "https://api.oceanengine.com/open_api/v3.0/report/custom/get/"
)

func marketingCustomReportTool() mcpproto.Tool {
	return mcpproto.Tool{
		Name:        marketingCustomReportToolName,
		Description: "巨量营销自定义报表全量同步入库并查询。advertiser_id 可选（不传则同步所有已授权客户），data_topic 可选（不传则同步全部营销数据主题），每个主题会按可用维度逐个拉取并按字段入库。",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"advertiser_id": map[string]any{"type": "number", "description": "客户ID（可选，不传则自动同步所有已授权客户）"},
				"data_topic":    map[string]any{"type": "string", "description": "数据主题（可选，不传则同步全部营销数据主题），例如 BASIC_DATA"},
			},
			"required":             []string{},
			"additionalProperties": false,
		},
	}
}

func (s *Service) callMarketingCustomReportByTopic(ctx context.Context, args map[string]any) (mcpproto.ToolsCallResult, ToolSpec, error) {
	spec := ToolSpec{Name: marketingCustomReportToolName, Provider: "ad", Title: "巨量营销自定义报表全量入库查询"}

	dataTopics := marketingDefaultDataTopics
	if dataTopicArg, ok := args["data_topic"]; ok && dataTopicArg != nil {
		dataTopic := strings.TrimSpace(fmt.Sprint(dataTopicArg))
		if dataTopic != "" {
			dataTopics = []string{dataTopic}
		}
	}
	if len(dataTopics) == 0 {
		return mcpproto.ToolsCallResult{}, spec, fmt.Errorf("data_topic 为空且没有配置默认数据主题")
	}

	// 优先使用编排层 (expandReportSyncArgs) 注入的 access_token，确保每一组授权账户
	// 都用自己对应 APP 的 token 去查营销报表；否则回退到默认 provider 凭证。
	cred, accessToken, credErr := s.resolveOceanEngineCredentialFromArgs(args, "ad")
	if credErr != nil {
		return mcpproto.ToolsCallResult{}, spec, credErr
	}
	if accessToken == "" {
		return mcpproto.ToolsCallResult{}, spec, fmt.Errorf("巨量营销 Access-Token 未配置或为空")
	}

	baseLabels := httpRequestLabels{
		Tool:              spec.Name,
		Provider:          "ad",
		AppID:             strings.TrimSpace(cred.AppID),
		AccessTokenMasked: maskAccessToken(accessToken),
	}
	ctx = withHTTPRequestLabels(ctx, baseLabels)

	var advertiserIDs []int64
	var advertiserResolveMeta map[string]any
	if advertiserIDArg, ok := args["advertiser_id"]; ok && advertiserIDArg != nil {
		advertiserID, err := requiredInt64Arg(args, "advertiser_id")
		if err != nil {
			return mcpproto.ToolsCallResult{}, spec, err
		}
		advertiserIDs = []int64{advertiserID}
	} else {
		resolvedIDs, meta, err := s.resolveAuthorizedAdvertiserIDs(ctx, "ad", cred)
		if err != nil {
			return mcpproto.ToolsCallResult{}, spec, err
		}
		advertiserIDs = resolvedIDs
		advertiserResolveMeta = meta
	}

	results := make([]map[string]any, 0, len(advertiserIDs))
	totalStoredRows := 0
	totalNum := 0
	totalTopicCount := 0
	totalDimensionSyncCount := 0
	failedCount := 0
	var firstError error

	for _, advertiserID := range advertiserIDs {
		result, err := s.syncMarketingReportsForAdvertiser(ctx, accessToken, advertiserID, dataTopics)
		if err != nil {
			failedCount++
			if firstError == nil {
				firstError = err
			}
			results = append(results, map[string]any{
				"advertiser_id": advertiserID,
				"error":         err.Error(),
			})
			continue
		}
		results = append(results, result)
		if stored, ok := result["stored_rows"].(int); ok {
			totalStoredRows += stored
		}
		if total, ok := result["total_num"].(int); ok {
			totalNum += total
		}
		if topicCount, ok := result["topic_count"].(int); ok {
			totalTopicCount += topicCount
		}
		if dimensionSyncCount, ok := result["dimension_sync_count"].(int); ok {
			totalDimensionSyncCount += dimensionSyncCount
		}
	}

	payload := map[string]any{
		"data_topics":                dataTopics,
		"advertiser_count":           len(advertiserIDs),
		"advertiser_ids":             advertiserIDs,
		"topic_count":                totalTopicCount,
		"dimension_sync_count":       totalDimensionSyncCount,
		"total_stored_rows":          totalStoredRows,
		"total_num":                  totalNum,
		"sync_strategy":              "advertiser -> data_topic -> dimension",
		"dimension_storage_strategy": "按数据主题分表，按字段精确入库",
		"failed_count":               failedCount,
		"succeeded_count":            len(advertiserIDs) - failedCount,
		"results":                    results,
	}
	if advertiserResolveMeta != nil {
		// 仅展示精简元信息，不包含原始账户列表，避免日志面板过大。
		payload["advertiser_resolve"] = map[string]any{
			"source":          advertiserResolveMeta["source"],
			"role_stats":      advertiserResolveMeta["role_stats"],
			"raw_account_num": advertiserResolveMeta["raw_account_num"],
			"skipped":         advertiserResolveMeta["skipped"],
			"app_id":          advertiserResolveMeta["app_id"],
		}
	}
	out, _ := json.MarshalIndent(payload, "", "  ")
	// 如果有任何 advertiser 失败，返回错误以便上游正确设置任务状态为 error
	if failedCount > 0 {
		return mcpproto.ToolsCallResult{Content: []mcpproto.ContentItem{{Type: "text", Text: string(out)}}}, spec, fmt.Errorf("巨量营销报表同步失败：%d/%d 个账户失败，首个错误: %v", failedCount, len(advertiserIDs), firstError)
	}
	return mcpproto.ToolsCallResult{Content: []mcpproto.ContentItem{{Type: "text", Text: string(out)}}}, spec, nil
}

func (s *Service) syncMarketingReportsForAdvertiser(ctx context.Context, accessToken string, advertiserID int64, dataTopics []string) (map[string]any, error) {
	configs, err := s.fetchMarketingCustomReportConfigs(ctx, accessToken, advertiserID, dataTopics)
	if err != nil {
		return nil, err
	}

	startTime, endTime := defaultReportTimeRange(time.Now())
	topicResults := make([]map[string]any, 0, len(configs))
	storedRows := 0
	totalNum := 0
	dimensionSyncCount := 0

	for _, cfg := range configs {
		result, err := s.syncMarketingReportTopicByDimensions(ctx, accessToken, advertiserID, cfg, startTime, endTime)
		if err != nil {
			topicResults = append(topicResults, map[string]any{
				"data_topic": strings.TrimSpace(cfg.DataTopic),
				"error":      err.Error(),
			})
			continue
		}
		topicResults = append(topicResults, result)
		if stored, ok := result["stored_rows"].(int); ok {
			storedRows += stored
		}
		if total, ok := result["total_num"].(int); ok {
			totalNum += total
		}
		if count, ok := result["dimension_sync_count"].(int); ok {
			dimensionSyncCount += count
		}
	}

	return map[string]any{
		"advertiser_id":           advertiserID,
		"time_range":              map[string]string{"start_time": startTime, "end_time": endTime},
		"topic_count":             len(configs),
		"dimension_sync_count":    dimensionSyncCount,
		"stored_rows":             storedRows,
		"total_num":               totalNum,
		"dimension_sync_strategy": "逐数据主题、逐维度请求，写入同一主题表",
		"topics":                  topicResults,
	}, nil
}

func (s *Service) syncMarketingReportTopicByDimensions(ctx context.Context, accessToken string, advertiserID int64, cfg marketingTopicConfig, startTime string, endTime string) (map[string]any, error) {
	dataTopic := strings.TrimSpace(cfg.DataTopic)
	fields := make([]model.MarketingCustomReportField, 0, len(cfg.Dimensions)+len(cfg.Metrics)+1)
	dimensions := make([]string, 0, len(cfg.Dimensions))
	metrics := make([]string, 0, len(cfg.Metrics))

	fields = append(fields, model.MarketingCustomReportField{Field: "dimension_scope", Name: "同步维度范围", Kind: "dimension", Unit: 0})
	for _, dim := range cfg.Dimensions {
		field := strings.TrimSpace(dim.Field)
		if field == "" {
			continue
		}
		dimensions = append(dimensions, field)
		fields = append(fields, model.MarketingCustomReportField{Field: field, Name: dim.Name, Kind: "dimension", Unit: 0})
	}
	for _, metric := range cfg.Metrics {
		field := strings.TrimSpace(metric.Field)
		if field == "" {
			continue
		}
		metrics = append(metrics, field)
		fields = append(fields, model.MarketingCustomReportField{Field: field, Name: metric.Name, Kind: "metric", Unit: 0})
	}
	if dataTopic == "" || len(dimensions) == 0 || len(metrics) == 0 {
		return nil, fmt.Errorf("数据主题 %s 未获取到可用维度或指标", dataTopic)
	}
	if err := s.store.EnsureMarketingCustomReportTopic(dataTopic, fields); err != nil {
		return nil, err
	}
	tableName := proxy.MarketingTopicTableName(dataTopic)

	dimensionResults := make([]map[string]any, 0, len(dimensions))
	storedRows := 0
	totalNum := 0
	metricNamesByField := marketingMetricNamesByField(cfg.Metrics)
	for _, dimension := range dimensions {
		requestDimensions := mergeQianchuanDimensions([]string{dimension})
		result, err := s.syncMarketingReportDimension(ctx, accessToken, advertiserID, dataTopic, dimension, requestDimensions, metrics, metricNamesByField, startTime, endTime)
		if err != nil {
			dimensionResults = append(dimensionResults, map[string]any{
				"dimension": dimension,
				"error":     err.Error(),
			})
			continue
		}
		dimensionResults = append(dimensionResults, result)
		if stored, ok := result["stored_rows"].(int); ok {
			storedRows += stored
		}
		if total, ok := result["total_num"].(int); ok {
			totalNum += total
		}
	}

	rows, err := s.store.ListMarketingCustomReportRows(advertiserID, dataTopic, 1000)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"data_topic":           dataTopic,
		"table_name":           tableName,
		"field_count":          len(fields),
		"fields":               fields,
		"dimensions":           dimensions,
		"metrics":              metrics,
		"dimension_sync_count": len(dimensions),
		"stored_rows":          storedRows,
		"total_num":            totalNum,
		"dimension_results":    dimensionResults,
		"row_count":            len(rows),
		"sample_rows":          truncateMarketingRowsForLog(rows, 5),
	}, nil
}

func truncateMarketingRowsForLog(rows []model.MarketingCustomReportRow, limit int) []model.MarketingCustomReportRow {
	if limit <= 0 || len(rows) <= limit {
		return rows
	}
	return rows[:limit]
}

func (s *Service) syncMarketingReportDimension(ctx context.Context, accessToken string, advertiserID int64, dataTopic string, dimensionScope string, dimensions []string, metrics []string, metricNamesByField map[string]string, startTime string, endTime string) (map[string]any, error) {
	activeMetrics := append([]string(nil), metrics...)
	skippedMetrics := []string{}
	storedRows := 0
	totalNum := 0
	for page := 1; page <= maxQianchuanReportPages; page++ {
		var report marketingReportPage
		var err error
		for retry := 0; retry < 3; retry++ {
			report, err = s.fetchMarketingCustomReportPage(ctx, accessToken, advertiserID, dataTopic, dimensions, activeMetrics, startTime, endTime, page, defaultQianchuanReportPageSize)
			if err == nil {
				break
			}
			apiErr, ok := err.(marketingCustomReportAPIError)
			if !ok {
				return nil, err
			}
			if apiErr.Code == 40000 && page == 1 {
				filteredMetrics, removedMetrics := pruneMarketingConflictMetrics(activeMetrics, metricNamesByField, apiErr.Message)
				if len(removedMetrics) > 0 && len(filteredMetrics) > 0 {
					activeMetrics = filteredMetrics
					skippedMetrics = append(skippedMetrics, removedMetrics...)
					continue
				}
			}
			if apiErr.Code == 50000 && retry < 2 {
				time.Sleep(time.Duration(retry+1) * 300 * time.Millisecond)
				continue
			}
			return nil, err
		}
		if err != nil {
			return nil, err
		}
		if report.PageInfo.TotalNumber > 0 {
			totalNum = report.PageInfo.TotalNumber
		}
		for _, row := range report.Rows {
			values := flattenMarketingReportRow(row)
			values["dimension_scope"] = dimensionScope
			raw, _ := json.Marshal(row)
			rowHash := marketingReportRowHash(advertiserID, dataTopic, values)
			if err := s.store.SaveMarketingCustomReportRow(model.MarketingCustomReportRow{
				AdvertiserID: advertiserID,
				DataTopic:    dataTopic,
				RowHash:      rowHash,
				Values:       values,
				RawJSON:      string(raw),
			}); err != nil {
				return nil, err
			}
			storedRows++
		}
		if report.PageInfo.TotalPage > 0 && page >= report.PageInfo.TotalPage {
			break
		}
		if len(report.Rows) < defaultQianchuanReportPageSize {
			break
		}
	}
	return map[string]any{
		"dimension":          dimensionScope,
		"request_dimensions": dimensions,
		"requested_metrics":  activeMetrics,
		"skipped_metrics":    uniqueStrings(skippedMetrics),
		"stored_rows":        storedRows,
		"total_num":          totalNum,
	}, nil
}

func marketingMetricNamesByField(metrics []marketingMetricField) map[string]string {
	out := make(map[string]string, len(metrics))
	for _, metric := range metrics {
		field := strings.TrimSpace(metric.Field)
		if field == "" {
			continue
		}
		out[field] = strings.TrimSpace(metric.Name)
	}
	return out
}

func pruneMarketingConflictMetrics(metrics []string, namesByField map[string]string, message string) ([]string, []string) {
	message = strings.TrimSpace(message)
	if message == "" {
		return metrics, nil
	}
	filtered := make([]string, 0, len(metrics))
	removed := make([]string, 0)
	for _, metric := range metrics {
		name := strings.TrimSpace(namesByField[metric])
		if name != "" && strings.Contains(message, name) {
			removed = append(removed, metric)
			continue
		}
		filtered = append(filtered, metric)
	}
	return filtered, removed
}

func uniqueStrings(values []string) []string {
	if len(values) == 0 {
		return values
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

type marketingConfigResponse struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Data      struct {
		List []marketingTopicConfig `json:"list"`
	} `json:"data"`
}

type marketingTopicConfig struct {
	DataTopic  string                    `json:"data_topic"`
	Dimensions []marketingDimensionField `json:"dimensions"`
	Metrics    []marketingMetricField    `json:"metrics"`
}

type marketingDimensionField struct {
	Field string `json:"field"`
	Name  string `json:"name"`
}

type marketingMetricField struct {
	Field string `json:"field"`
	Name  string `json:"name"`
}

type marketingReportResponse struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Data      struct {
		Rows     []marketingReportAPIRow `json:"rows"`
		PageInfo struct {
			Page        int `json:"page"`
			PageSize    int `json:"page_size"`
			TotalPage   int `json:"total_page"`
			TotalNumber int `json:"total_number"`
		} `json:"page_info"`
	} `json:"data"`
}

type marketingReportAPIRow struct {
	Dimensions map[string]any `json:"dimensions"`
	Metrics    map[string]any `json:"metrics"`
}

type marketingReportPage struct {
	Rows     []marketingReportAPIRow
	PageInfo struct {
		Page        int
		PageSize    int
		TotalPage   int
		TotalNumber int
	}
}

type marketingCustomReportAPIError struct {
	Code      int
	Message   string
	RequestID string
}

func (e marketingCustomReportAPIError) Error() string {
	return fmt.Sprintf("获取巨量营销自定义报表失败 code=%d message=%s request_id=%s", e.Code, e.Message, e.RequestID)
}

func (s *Service) fetchMarketingCustomReportConfigs(ctx context.Context, accessToken string, advertiserID int64, dataTopics []string) ([]marketingTopicConfig, error) {
	const maxTopicsPerRequest = 10 // API限制：data_topics最多10个

	// 如果 data_topics 超过限制，分批请求
	if len(dataTopics) > maxTopicsPerRequest {
		allConfigs := make([]marketingTopicConfig, 0, len(dataTopics))
		for i := 0; i < len(dataTopics); i += maxTopicsPerRequest {
			end := i + maxTopicsPerRequest
			if end > len(dataTopics) {
				end = len(dataTopics)
			}
			batch := dataTopics[i:end]
			batchConfigs, err := s.fetchMarketingCustomReportConfigsBatch(ctx, accessToken, advertiserID, batch)
			if err != nil {
				return nil, fmt.Errorf("批次 %d-%d 获取配置失败: %w", i+1, end, err)
			}
			allConfigs = append(allConfigs, batchConfigs...)
		}
		if len(allConfigs) == 0 {
			return nil, fmt.Errorf("未找到巨量营销数据主题配置：%s", strings.Join(dataTopics, ","))
		}
		return allConfigs, nil
	}

	return s.fetchMarketingCustomReportConfigsBatch(ctx, accessToken, advertiserID, dataTopics)
}

func (s *Service) fetchMarketingCustomReportConfigsBatch(ctx context.Context, accessToken string, advertiserID int64, dataTopics []string) ([]marketingTopicConfig, error) {
	u, _ := url.Parse(marketingCustomConfigEndpoint)
	q := u.Query()
	q.Set("advertiser_id", strconv.FormatInt(advertiserID, 10))
	b, _ := json.Marshal(dataTopics)
	q.Set("data_topics", string(b))
	u.RawQuery = q.Encode()
	labels := httpRequestLabelsFrom(ctx)
	labels.Stage = "fetch_config"
	labels.AdvertiserID = advertiserID
	labels.DataTopic = strings.Join(dataTopics, ",")
	ctx = withHTTPRequestLabels(ctx, labels)
	var resp marketingConfigResponse
	if err := s.doQianchuanGET(ctx, accessToken, u.String(), &resp); err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("获取巨量营销自定义报表配置失败 code=%d message=%s request_id=%s", resp.Code, resp.Message, resp.RequestID)
	}
	wanted := make(map[string]struct{}, len(dataTopics))
	for _, dataTopic := range dataTopics {
		dataTopic = strings.TrimSpace(dataTopic)
		if dataTopic != "" {
			wanted[strings.ToLower(dataTopic)] = struct{}{}
		}
	}
	configs := make([]marketingTopicConfig, 0, len(resp.Data.List))
	for _, item := range resp.Data.List {
		dataTopic := strings.TrimSpace(item.DataTopic)
		if dataTopic == "" {
			continue
		}
		if _, ok := wanted[strings.ToLower(dataTopic)]; ok {
			configs = append(configs, item)
		}
	}
	if len(configs) == 0 {
		return nil, fmt.Errorf("未找到巨量营销数据主题配置：%s", strings.Join(dataTopics, ","))
	}
	return configs, nil
}

func (s *Service) fetchMarketingCustomReportPage(ctx context.Context, accessToken string, advertiserID int64, dataTopic string, dimensions []string, metrics []string, startTime string, endTime string, page int, pageSize int) (marketingReportPage, error) {
	u, _ := url.Parse(marketingCustomReportEndpoint)
	q := u.Query()
	q.Set("advertiser_id", strconv.FormatInt(advertiserID, 10))
	q.Set("data_topic", dataTopic)
	setJSONQuery(q, "dimensions", dimensions)
	setJSONQuery(q, "metrics", metrics)
	setJSONQuery(q, "filters", []map[string]any{})
	q.Set("start_time", startTime)
	q.Set("end_time", endTime)
	setJSONQuery(q, "order_by", []map[string]any{})
	q.Set("page", strconv.Itoa(page))
	q.Set("page_size", strconv.Itoa(pageSize))
	u.RawQuery = q.Encode()
	labels := httpRequestLabelsFrom(ctx)
	labels.Stage = fmt.Sprintf("fetch_report_page_%d", page)
	labels.AdvertiserID = advertiserID
	labels.DataTopic = dataTopic
	ctx = withHTTPRequestLabels(ctx, labels)
	var resp marketingReportResponse
	if err := s.doQianchuanGET(ctx, accessToken, u.String(), &resp); err != nil {
		return marketingReportPage{}, err
	}
	if resp.Code != 0 {
		return marketingReportPage{}, marketingCustomReportAPIError{Code: resp.Code, Message: resp.Message, RequestID: resp.RequestID}
	}
	out := marketingReportPage{Rows: resp.Data.Rows}
	out.PageInfo.Page = resp.Data.PageInfo.Page
	out.PageInfo.PageSize = resp.Data.PageInfo.PageSize
	out.PageInfo.TotalPage = resp.Data.PageInfo.TotalPage
	out.PageInfo.TotalNumber = resp.Data.PageInfo.TotalNumber
	return out, nil
}

func flattenMarketingReportRow(row marketingReportAPIRow) map[string]any {
	out := map[string]any{}
	for k, v := range row.Dimensions {
		out[k] = v
	}
	for k, v := range row.Metrics {
		out[k] = v
	}
	return out
}

func marketingReportRowHash(advertiserID int64, dataTopic string, values map[string]any) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := []string{strconv.FormatInt(advertiserID, 10), strings.TrimSpace(dataTopic)}
	for _, key := range keys {
		parts = append(parts, key+"="+fmt.Sprint(values[key]))
	}
	sum := sha1.Sum([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:])
}
