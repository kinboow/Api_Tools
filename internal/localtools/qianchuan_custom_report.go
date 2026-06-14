package localtools

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"mcp-platform/internal/model"
	"mcp-platform/internal/proxy"
	"mcp-platform/pkg/mcpproto"
)

const qianchuanCustomReportToolName = "qianchuan_custom_report_by_topic"

var qianchuanDefaultDataTopics = []string{"ECP_BASIC_DATA"}

const (
	qianchuanCustomConfigEndpoint  = "https://api.oceanengine.com/open_api/v1.0/qianchuan/report/custom/config/get/"
	qianchuanCustomReportEndpoint  = "https://api.oceanengine.com/open_api/v1.0/qianchuan/report/custom/get/"
	defaultQianchuanReportPageSize = 100
	maxQianchuanReportPages        = 200
)

func qianchuanCustomReportTool() mcpproto.Tool {
	return mcpproto.Tool{
		Name:        qianchuanCustomReportToolName,
		Description: "巨量千川自定义报表全量同步入库并查询。advertiser_id 可选（不传则同步所有已授权客户），data_topic 可选（不传则同步全部内置数据主题），每个主题会按可用维度逐个拉取并按字段入库。",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"advertiser_id": map[string]any{"type": "number", "description": "客户ID（可选，不传则自动同步所有已授权客户）"},
				"data_topic":    map[string]any{"type": "string", "description": "数据主题（可选，不传则同步全部内置数据主题），例如 ECP_BASIC_DATA"},
			},
			"required":             []string{},
			"additionalProperties": false,
		},
	}
}

func (s *Service) callQianchuanCustomReportByTopic(ctx context.Context, args map[string]any) (mcpproto.ToolsCallResult, ToolSpec, error) {
	spec := ToolSpec{Name: qianchuanCustomReportToolName, Provider: "qianchuan", Title: "千川自定义报表全量入库查询"}

	dataTopics := qianchuanDefaultDataTopics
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
	// 都用自己对应 APP 的 token 去查千川报表；否则回退到默认 provider 凭证（manual 模式）。
	cred, accessToken, credErr := s.resolveOceanEngineCredentialFromArgs(args, "qianchuan")
	if credErr != nil {
		return mcpproto.ToolsCallResult{}, spec, credErr
	}
	if accessToken == "" {
		return mcpproto.ToolsCallResult{}, spec, fmt.Errorf("千川 Access-Token 未配置或为空")
	}

	// 注入本次工具调用的请求标签，便于下层公共 HTTP 入口在每次真实 OpenAPI 请求结束
	// 后回调 HTTPRequestObserver 给上层报表面板做实时展示。
	baseLabels := httpRequestLabels{
		Tool:              spec.Name,
		Provider:          "qianchuan",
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
		resolvedIDs, meta, err := s.resolveAuthorizedAdvertiserIDs(ctx, "qianchuan", cred)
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
		result, err := s.syncQianchuanReportsForAdvertiser(ctx, accessToken, advertiserID, dataTopics)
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
		return mcpproto.ToolsCallResult{Content: []mcpproto.ContentItem{{Type: "text", Text: string(out)}}}, spec, fmt.Errorf("千川报表同步失败：%d/%d 个账户失败，首个错误: %v", failedCount, len(advertiserIDs), firstError)
	}
	return mcpproto.ToolsCallResult{Content: []mcpproto.ContentItem{{Type: "text", Text: string(out)}}}, spec, nil
}

func (s *Service) syncQianchuanReportsForAdvertiser(ctx context.Context, accessToken string, advertiserID int64, dataTopics []string) (map[string]any, error) {
	configs, err := s.fetchQianchuanCustomReportConfigs(ctx, accessToken, advertiserID, dataTopics)
	if err != nil {
		return nil, err
	}

	startTime, endTime := defaultReportTimeRange(time.Now())
	topicResults := make([]map[string]any, 0, len(configs))
	storedRows := 0
	totalNum := 0
	dimensionSyncCount := 0

	for _, cfg := range configs {
		result, err := s.syncQianchuanReportTopicByDimensions(ctx, accessToken, advertiserID, cfg, startTime, endTime)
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

func (s *Service) syncQianchuanReportTopicByDimensions(ctx context.Context, accessToken string, advertiserID int64, cfg qianchuanTopicConfig, startTime string, endTime string) (map[string]any, error) {
	dataTopic := strings.TrimSpace(cfg.DataTopic)
	fields := make([]model.QianchuanCustomReportField, 0, len(cfg.Dimensions)+len(cfg.Metrics)+1)
	dimensions := make([]string, 0, len(cfg.Dimensions))
	requiredDimensions := make([]string, 0)
	metrics := make([]string, 0, len(cfg.Metrics))

	fields = append(fields, model.QianchuanCustomReportField{Field: "dimension_scope", Name: "同步维度范围", Kind: "dimension", Unit: 0})
	for _, dim := range cfg.Dimensions {
		field := strings.TrimSpace(dim.Field)
		if field == "" {
			continue
		}
		dimensions = append(dimensions, field)
		if dim.IsRequired {
			requiredDimensions = append(requiredDimensions, field)
		}
		fields = append(fields, model.QianchuanCustomReportField{Field: field, Name: dim.Name, Kind: "dimension", Unit: 0})
	}
	for _, metric := range cfg.Metrics {
		field := strings.TrimSpace(metric.Field)
		if field == "" {
			continue
		}
		metrics = append(metrics, field)
		fields = append(fields, model.QianchuanCustomReportField{Field: field, Name: metric.Name, Kind: "metric", Unit: metric.Unit})
	}
	if dataTopic == "" || len(dimensions) == 0 || len(metrics) == 0 {
		return nil, fmt.Errorf("数据主题 %s 未获取到可用维度或指标", dataTopic)
	}
	if err := s.store.EnsureQianchuanCustomReportTopic(dataTopic, fields); err != nil {
		return nil, err
	}
	tableName := proxy.QianchuanTopicTableName(dataTopic)

	dimensionResults := make([]map[string]any, 0, len(dimensions))
	storedRows := 0
	totalNum := 0
	for _, dimension := range dimensions {
		requestDimensions := mergeQianchuanDimensions(requiredDimensions, []string{dimension})
		result, err := s.syncQianchuanReportDimension(ctx, accessToken, advertiserID, dataTopic, dimension, requestDimensions, metrics, startTime, endTime)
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

	rows, err := s.store.ListQianchuanCustomReportRows(advertiserID, dataTopic, 1000)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"data_topic":           dataTopic,
		"table_name":           tableName,
		"field_count":          len(fields),
		"fields":               fields,
		"dimensions":           dimensions,
		"required_dimensions":  requiredDimensions,
		"metrics":              metrics,
		"dimension_sync_count": len(dimensions),
		"stored_rows":          storedRows,
		"total_num":            totalNum,
		"dimension_results":    dimensionResults,
		"row_count":            len(rows),
		"sample_rows":          truncateQianchuanRowsForLog(rows, 5),
	}, nil
}

func truncateQianchuanRowsForLog(rows []model.QianchuanCustomReportRow, limit int) []model.QianchuanCustomReportRow {
	if limit <= 0 || len(rows) <= limit {
		return rows
	}
	return rows[:limit]
}

func (s *Service) syncQianchuanReportDimension(ctx context.Context, accessToken string, advertiserID int64, dataTopic string, dimensionScope string, dimensions []string, metrics []string, startTime string, endTime string) (map[string]any, error) {
	storedRows := 0
	totalNum := 0
	for page := 1; page <= maxQianchuanReportPages; page++ {
		report, err := s.fetchQianchuanCustomReportPage(ctx, accessToken, advertiserID, dataTopic, dimensions, metrics, startTime, endTime, page, defaultQianchuanReportPageSize)
		if err != nil {
			return nil, err
		}
		if report.Pagination.TotalNum > 0 {
			totalNum = report.Pagination.TotalNum
		}
		for _, row := range report.Rows {
			values := flattenQianchuanReportRow(row)
			values["dimension_scope"] = dimensionScope
			raw, _ := json.Marshal(row)
			rowHash := qianchuanReportRowHash(advertiserID, dataTopic, values)
			if err := s.store.SaveQianchuanCustomReportRow(model.QianchuanCustomReportRow{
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
		if report.Pagination.TotalPage > 0 && page >= report.Pagination.TotalPage {
			break
		}
		if len(report.Rows) < defaultQianchuanReportPageSize {
			break
		}
	}
	return map[string]any{
		"dimension":          dimensionScope,
		"request_dimensions": dimensions,
		"stored_rows":        storedRows,
		"total_num":          totalNum,
	}, nil
}

type qianchuanConfigResponse struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Data      struct {
		CustomConfigDatas []qianchuanTopicConfig `json:"custom_config_datas"`
	} `json:"data"`
}

type qianchuanTopicConfig struct {
	DataTopic  string                    `json:"data_topic"`
	Dimensions []qianchuanDimensionField `json:"dimensions"`
	Metrics    []qianchuanMetricField    `json:"metrics"`
}

type qianchuanDimensionField struct {
	Field      string `json:"field"`
	Name       string `json:"name"`
	IsRequired bool   `json:"is_required"`
}

type qianchuanMetricField struct {
	Field string `json:"field"`
	Name  string `json:"name"`
	Unit  int    `json:"unit"`
}

type qianchuanReportResponse struct {
	Code      int    `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
	Data      struct {
		Rows       []qianchuanReportAPIRow `json:"rows"`
		Pagination struct {
			Page      int `json:"page"`
			PageSize  int `json:"page_size"`
			TotalPage int `json:"total_page"`
			TotalNum  int `json:"total_num"`
		} `json:"pagination"`
	} `json:"data"`
}

type qianchuanReportAPIRow struct {
	Dimensions map[string]any `json:"dimensions"`
	Metrics    map[string]any `json:"metrics"`
}

type qianchuanReportPage struct {
	Rows       []qianchuanReportAPIRow
	Pagination struct {
		Page      int
		PageSize  int
		TotalPage int
		TotalNum  int
	}
}

func (s *Service) fetchQianchuanCustomReportConfigs(ctx context.Context, accessToken string, advertiserID int64, dataTopics []string) ([]qianchuanTopicConfig, error) {
	u, _ := url.Parse(qianchuanCustomConfigEndpoint)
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
	var resp qianchuanConfigResponse
	if err := s.doQianchuanGET(ctx, accessToken, u.String(), &resp); err != nil {
		return nil, err
	}
	if resp.Code != 0 {
		return nil, fmt.Errorf("获取千川自定义报表配置失败 code=%d message=%s request_id=%s", resp.Code, resp.Message, resp.RequestID)
	}
	wanted := make(map[string]struct{}, len(dataTopics))
	for _, dataTopic := range dataTopics {
		dataTopic = strings.TrimSpace(dataTopic)
		if dataTopic != "" {
			wanted[strings.ToLower(dataTopic)] = struct{}{}
		}
	}
	configs := make([]qianchuanTopicConfig, 0, len(resp.Data.CustomConfigDatas))
	for _, item := range resp.Data.CustomConfigDatas {
		dataTopic := strings.TrimSpace(item.DataTopic)
		if dataTopic == "" {
			continue
		}
		if _, ok := wanted[strings.ToLower(dataTopic)]; ok {
			configs = append(configs, item)
		}
	}
	if len(configs) == 0 {
		return nil, fmt.Errorf("未找到数据主题配置：%s", strings.Join(dataTopics, ","))
	}
	return configs, nil
}

func (s *Service) fetchQianchuanCustomReportPage(ctx context.Context, accessToken string, advertiserID int64, dataTopic string, dimensions []string, metrics []string, startTime string, endTime string, page int, pageSize int) (qianchuanReportPage, error) {
	u, _ := url.Parse(qianchuanCustomReportEndpoint)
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
	var resp qianchuanReportResponse
	if err := s.doQianchuanGET(ctx, accessToken, u.String(), &resp); err != nil {
		return qianchuanReportPage{}, err
	}
	if resp.Code != 0 {
		return qianchuanReportPage{}, fmt.Errorf("获取千川自定义报表失败 code=%d message=%s request_id=%s", resp.Code, resp.Message, resp.RequestID)
	}
	out := qianchuanReportPage{Rows: resp.Data.Rows}
	out.Pagination.Page = resp.Data.Pagination.Page
	out.Pagination.PageSize = resp.Data.Pagination.PageSize
	out.Pagination.TotalPage = resp.Data.Pagination.TotalPage
	out.Pagination.TotalNum = resp.Data.Pagination.TotalNum
	return out, nil
}

func (s *Service) doQianchuanGET(ctx context.Context, accessToken string, endpoint string, out any) error {
	labels := httpRequestLabelsFrom(ctx)
	startedAt := time.Now()
	event := HTTPRequestEvent{
		Tool:              labels.Tool,
		Stage:             labels.Stage,
		Method:            http.MethodGet,
		URL:               endpoint,
		Provider:          labels.Provider,
		AppID:             labels.AppID,
		AccessTokenMasked: labels.AccessTokenMasked,
		AdvertiserID:      labels.AdvertiserID,
		DataTopic:         labels.DataTopic,
	}
	finish := func(err error) error {
		event.DurationMs = time.Since(startedAt).Milliseconds()
		if err != nil {
			event.Error = err.Error()
		}
		emitHTTPRequest(ctx, event)
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return finish(err)
	}
	req.Header.Set("Access-Token", accessToken)
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return finish(err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		return finish(err)
	}
	event.Status = resp.StatusCode
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return finish(fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(payload)))
	}
	if err := json.Unmarshal(payload, out); err != nil {
		return finish(fmt.Errorf("解析响应失败: %w; payload=%s", err, string(payload)))
	}
	// 解析顶层 code/message/request_id 用于在前端面板展示业务级返回。
	var meta struct {
		Code      int    `json:"code"`
		Message   string `json:"message"`
		RequestID string `json:"request_id"`
	}
	if jsonErr := json.Unmarshal(payload, &meta); jsonErr == nil {
		event.APICode = meta.Code
		event.APIMessage = meta.Message
		event.APIRequestID = meta.RequestID
	}
	return finish(nil)
}

func requiredInt64Arg(args map[string]any, key string) (int64, error) {
	v, ok := args[key]
	if !ok || v == nil {
		return 0, fmt.Errorf("%s 不能为空", key)
	}
	switch vv := v.(type) {
	case int:
		return int64(vv), nil
	case int64:
		return vv, nil
	case float64:
		return int64(vv), nil
	case json.Number:
		return vv.Int64()
	case string:
		return strconv.ParseInt(strings.TrimSpace(vv), 10, 64)
	default:
		return 0, fmt.Errorf("%s 类型不支持: %T", key, v)
	}
}

func defaultReportTimeRange(now time.Time) (string, string) {
	yesterday := now.AddDate(0, 0, -1)
	date := yesterday.Format("2006-01-02")
	return date + " 00:00:00", date + " 23:59:59"
}

func setJSONQuery(q url.Values, key string, value any) {
	b, _ := json.Marshal(value)
	q.Set(key, string(b))
}

func mergeQianchuanDimensions(groups ...[]string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0)
	for _, group := range groups {
		for _, item := range group {
			item = strings.TrimSpace(item)
			if item == "" {
				continue
			}
			key := strings.ToLower(item)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			out = append(out, item)
		}
	}
	return out
}

func flattenQianchuanReportRow(row qianchuanReportAPIRow) map[string]any {
	out := map[string]any{}
	for k, v := range row.Dimensions {
		out[k] = v
	}
	for k, v := range row.Metrics {
		out[k] = v
	}
	return out
}

func qianchuanReportRowHash(advertiserID int64, dataTopic string, values map[string]any) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(strconv.FormatInt(advertiserID, 10))
	b.WriteString("|")
	b.WriteString(dataTopic)
	for _, key := range keys {
		b.WriteString("|")
		b.WriteString(key)
		b.WriteString("=")
		b.WriteString(fmt.Sprint(values[key]))
	}
	sum := sha1.Sum([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}
