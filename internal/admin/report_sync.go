package admin

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"mcp-platform/internal/localtools"
	"mcp-platform/internal/model"
	"mcp-platform/internal/proxy"
	"mcp-platform/pkg/mcpproto"
)

type reportSyncRequest struct {
	Scope              string                    `json:"scope"`
	TriggeredBy        string                    `json:"triggeredBy"`
	Mode               string                    `json:"mode"`
	Provider           string                    `json:"provider"`
	CommonArgs         map[string]any            `json:"commonArgs"`
	ToolArgs           map[string]map[string]any `json:"toolArgs"`
	LimitPerSpec       int                       `json:"limitPerSpec"`
	DetailLimitPerSpec int                       `json:"detailLimitPerSpec"`
}

type reportSyncResponse struct {
	Run               model.ReportSyncRun    `json:"run"`
	SpecCount         int                    `json:"specCount"`
	CallCount         int                    `json:"callCount"`
	RecordCount       int                    `json:"recordCount"`
	RelationCount     int                    `json:"relationCount"`
	SucceededToolDocs []string               `json:"succeededToolDocs,omitempty"`
	FailedCalls       []reportSyncFailedCall `json:"failedCalls,omitempty"`
}

type reportSyncLogger func(level string, stage string, message string, fields map[string]any)

type reportSyncStreamEvent struct {
	Type    string              `json:"type"`
	Time    string              `json:"time,omitempty"`
	Level   string              `json:"level,omitempty"`
	Stage   string              `json:"stage,omitempty"`
	Message string              `json:"message,omitempty"`
	Fields  map[string]any      `json:"fields,omitempty"`
	Result  *reportSyncResponse `json:"result,omitempty"`
	Error   string              `json:"error,omitempty"`
}

func emitReportSyncLog(logger reportSyncLogger, level string, stage string, message string, fields map[string]any) {
	if logger != nil {
		logger(level, stage, message, fields)
	}
}

type reportSyncFailedCall struct {
	ToolName string `json:"toolName"`
	DocPath  string `json:"docPath"`
	Error    string `json:"error"`
}

type syncEntity struct {
	Key     string
	Payload map[string]any
	Spec    localtools.ToolSpec
}

func (s *Server) handleInternalReportSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
		return
	}
	var in reportSyncRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	resp, runErr, statusCode := s.runReportSyncRequest(r.Context(), in, "report-sync")
	if runErr != nil {
		writeJSON(w, statusCode, map[string]any{
			"run":         resp.Run,
			"summary":     resp,
			"error":       runErr.Error(),
			"failedCalls": resp.FailedCalls,
		})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAdminReportSyncRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
		return
	}
	var in reportSyncRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if strings.TrimSpace(in.TriggeredBy) == "" {
		in.TriggeredBy = "admin-console"
	}
	resp, runErr, statusCode := s.runReportSyncRequest(r.Context(), in, "admin-report-sync")
	if runErr != nil {
		writeJSON(w, statusCode, map[string]any{
			"run":         resp.Run,
			"summary":     resp,
			"error":       runErr.Error(),
			"failedCalls": resp.FailedCalls,
		})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAdminReportSyncRunStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "当前服务不支持流式响应"})
		return
	}
	var in reportSyncRequest
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if strings.TrimSpace(in.TriggeredBy) == "" {
		in.TriggeredBy = "admin-console"
	}

	w.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	encoder := json.NewEncoder(w)
	writeEvent := func(event reportSyncStreamEvent) {
		if event.Time == "" {
			event.Time = time.Now().Format(time.RFC3339Nano)
		}
		_ = encoder.Encode(event)
		flusher.Flush()
	}
	logger := func(level string, stage string, message string, fields map[string]any) {
		writeEvent(reportSyncStreamEvent{Type: "log", Level: level, Stage: stage, Message: message, Fields: fields})
	}

	logger("info", "request", "已接收报表同步请求，开始创建同步任务", map[string]any{
		"mode":               in.Mode,
		"scope":              in.Scope,
		"provider":           in.Provider,
		"triggeredBy":        in.TriggeredBy,
		"limitPerSpec":       in.LimitPerSpec,
		"detailLimitPerSpec": in.DetailLimitPerSpec,
	})
	resp, runErr, _ := s.runReportSyncRequestWithLogger(r.Context(), in, "admin-report-sync", logger)
	if runErr != nil {
		writeEvent(reportSyncStreamEvent{Type: "error", Level: "error", Stage: "finish", Message: "报表同步执行失败", Result: &resp, Error: runErr.Error()})
		return
	}
	writeEvent(reportSyncStreamEvent{Type: "result", Level: "info", Stage: "finish", Message: "报表同步执行完成", Result: &resp})
}

func (s *Server) handleAdminReportSyncRunByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "请求方法不允许"})
		return
	}
	id := strings.Trim(strings.TrimPrefix(r.URL.Path, "/admin/report-sync/runs/"), "/")
	if id == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "同步任务不存在"})
		return
	}
	resp, err := s.buildReportSyncRunDetail(id)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if resp.Run.ID == "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "同步任务不存在"})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) runReportSyncRequest(ctx context.Context, in reportSyncRequest, defaultScope string) (reportSyncResponse, error, int) {
	return s.runReportSyncRequestWithLogger(ctx, in, defaultScope, nil)
}

func (s *Server) runReportSyncRequestWithLogger(ctx context.Context, in reportSyncRequest, defaultScope string, logger reportSyncLogger) (reportSyncResponse, error, int) {
	if s.local == nil {
		return reportSyncResponse{}, fmt.Errorf("本地文档同步服务未启用"), http.StatusNotImplemented
	}
	in.Scope = strings.TrimSpace(in.Scope)
	if in.Scope == "" {
		in.Scope = defaultScope
	}
	run, err := s.store.CreateReportSyncRun(model.ReportSyncRun{
		ID:          proxy.NewID("sync_run"),
		Scope:       in.Scope,
		Status:      "running",
		TriggeredBy: strings.TrimSpace(in.TriggeredBy),
		StartedAt:   time.Now(),
	})
	if err != nil {
		emitReportSyncLog(logger, "error", "run_create", "创建同步任务失败", map[string]any{"error": err.Error()})
		return reportSyncResponse{}, err, http.StatusInternalServerError
	}
	emitReportSyncLog(logger, "info", "run_create", "同步任务已创建", map[string]any{"runId": run.ID, "scope": run.Scope, "startedAt": run.StartedAt})
	resp, runErr := s.executeReportSync(ctx, run, in, logger)
	summaryJSON, _ := json.Marshal(resp)
	patch := model.ReportSyncRun{
		Status:      "success",
		FinishedAt:  time.Now(),
		SummaryJSON: string(summaryJSON),
	}
	statusCode := http.StatusOK
	if runErr != nil {
		patch.Status = "error"
		patch.ErrorMessage = runErr.Error()
		statusCode = http.StatusBadGateway
	}
	updated, _, updateErr := s.store.UpdateReportSyncRun(run.ID, patch)
	if updateErr == nil {
		resp.Run = updated
		emitReportSyncLog(logger, "info", "run_update", "同步任务状态已更新", map[string]any{"runId": updated.ID, "status": updated.Status, "finishedAt": updated.FinishedAt})
	} else {
		emitReportSyncLog(logger, "warn", "run_update", "同步任务状态更新失败", map[string]any{"runId": run.ID, "error": updateErr.Error()})
	}
	return resp, runErr, statusCode
}

type reportSyncRunDetailResponse struct {
	Run              model.ReportSyncRun           `json:"run"`
	Summary          any                           `json:"summary,omitempty"`
	Records          []model.ReportSyncRecord      `json:"records,omitempty"`
	Relations        []model.ReportSyncRelation    `json:"relations,omitempty"`
	StructuredRows   []model.StructuredReportRow   `json:"structuredRows,omitempty"`
	StructuredTables []model.StructuredReportTable `json:"structuredTables,omitempty"`
}

func (s *Server) buildReportSyncRunDetail(id string) (reportSyncRunDetailResponse, error) {
	run, ok, err := s.store.GetReportSyncRun(id)
	if err != nil {
		return reportSyncRunDetailResponse{}, err
	}
	if !ok {
		return reportSyncRunDetailResponse{}, nil
	}
	records, err := s.store.ListReportSyncRecordsByRun(id)
	if err != nil {
		return reportSyncRunDetailResponse{}, err
	}
	relations, err := s.store.ListReportSyncRelationsByRun(id)
	if err != nil {
		return reportSyncRunDetailResponse{}, err
	}
	structuredRows, err := s.store.ListStructuredReportRowsByRun(id)
	if err != nil {
		return reportSyncRunDetailResponse{}, err
	}
	structuredTables, err := s.store.ListStructuredReportTables()
	if err != nil {
		return reportSyncRunDetailResponse{}, err
	}
	filteredTables := filterStructuredTablesForRows(structuredTables, structuredRows)
	return reportSyncRunDetailResponse{
		Run:              run,
		Summary:          parseSummaryJSON(run.SummaryJSON),
		Records:          records,
		Relations:        relations,
		StructuredRows:   structuredRows,
		StructuredTables: filteredTables,
	}, nil
}

func parseSummaryJSON(text string) any {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	var out any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		return text
	}
	return out
}

func filterStructuredTablesForRows(all []model.StructuredReportTable, rows []model.StructuredReportRow) []model.StructuredReportTable {
	if len(rows) == 0 || len(all) == 0 {
		return nil
	}
	used := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		if strings.TrimSpace(row.TableName) != "" {
			used[row.TableName] = struct{}{}
		}
	}
	items := make([]model.StructuredReportTable, 0, len(used))
	for _, item := range all {
		if _, ok := used[item.Name]; ok {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Provider == items[j].Provider {
			return items[i].Name < items[j].Name
		}
		return items[i].Provider < items[j].Provider
	})
	return items
}

func (s *Server) executeReportSync(ctx context.Context, run model.ReportSyncRun, in reportSyncRequest, logger reportSyncLogger) (reportSyncResponse, error) {
	emitReportSyncLog(logger, "info", "spec_load", "开始加载报表同步接口配置", map[string]any{"docsRoot": s.docsRoot})
	specs, err := localtools.LoadReportSyncSpecs(s.docsRoot)
	if err != nil {
		emitReportSyncLog(logger, "error", "spec_load", "加载报表同步接口配置失败", map[string]any{"error": err.Error()})
		return reportSyncResponse{Run: run}, err
	}
	providerFilter := normalizeOceanEngineProvider(in.Provider)
	primarySpecs, detailSpecs := splitReportSpecs(specs)
	primarySpecs = filterSpecsByProvider(primarySpecs, providerFilter)
	detailSpecs = filterSpecsByProvider(detailSpecs, providerFilter)
	resp := reportSyncResponse{Run: run, SpecCount: len(primarySpecs) + len(detailSpecs)}
	emitReportSyncLog(logger, "info", "spec_load", "报表同步接口配置加载完成", map[string]any{"specCount": len(specs), "primarySpecCount": len(primarySpecs), "detailSpecCount": len(detailSpecs), "providerFilter": providerFilter})

	emitReportSyncLog(logger, "info", "arg_expand", "开始展开授权账户和同步参数", map[string]any{"mode": in.Mode, "providerFilter": providerFilter})
	expandedArgs, err := s.expandReportSyncArgs(ctx, in)
	if err != nil {
		emitReportSyncLog(logger, "error", "arg_expand", "展开同步参数失败", map[string]any{"error": err.Error()})
		return resp, err
	}
	if len(expandedArgs) == 0 {
		expandedArgs = []map[string]any{mergedArgs(in.CommonArgs, nil)}
	}
	emitReportSyncLog(logger, "info", "arg_expand", "同步参数展开完成", map[string]any{"accountArgCount": len(expandedArgs)})

	for argIndex, commonArgs := range expandedArgs {
		entityMap := map[string]syncEntity{}
		seenDetailCalls := map[string]struct{}{}
		argProvider := normalizeOceanEngineProvider(stringFromAny(commonArgs["provider"]))
		// 把每组授权凭证对应的 AppID / 脱敏 access_token 写入日志，便于在面板上确认
		// 「这一批请求是用哪个开发者应用、哪个 access_token 发出的」。
		credAppID := stringFromAny(commonArgs["_credential_app_id"])
		credTokenMasked := stringFromAny(commonArgs["_credential_token_masked"])
		emitReportSyncLog(logger, "info", "account", "开始处理一组授权账户参数", map[string]any{
			"index":             argIndex + 1,
			"total":             len(expandedArgs),
			"provider":          commonArgs["provider"],
			"advertiserId":      commonArgs["advertiser_id"],
			"credentialAppId":   credAppID,
			"accessTokenMasked": credTokenMasked,
		})
		// commonArgs 里附带的 `_credential_*` 仅用于编排层日志，不传给下游工具。
		commonArgs = stripCredentialMetaArgs(commonArgs)
		for _, spec := range primarySpecs {
			// 同一组 commonArgs 只跑同 provider 的工具，避免把营销 access_token 灌给千川报表工具。
			if argProvider != "" && spec.Provider != "" && spec.Provider != argProvider {
				continue
			}
			args := mergedArgs(commonArgs, in.ToolArgs[spec.Name])
			callResp, entities, callErr := s.callAndPersistSyncSpec(ctx, run, spec, args, "primary", "", logger)
			mergeSyncResponse(&resp, callResp)
			for _, entity := range entities {
				entityMap[entity.Key] = entity
			}
			if callErr != nil {
				err = callErr
			}
		}

		detailLimit := in.DetailLimitPerSpec
		if detailLimit <= 0 {
			detailLimit = 20
		}
		for _, spec := range detailSpecs {
			if argProvider != "" && spec.Provider != "" && spec.Provider != argProvider {
				continue
			}
			count := 0
			keys := sortedEntityKeys(entityMap)
			for _, key := range keys {
				entity := entityMap[key]
				args, ok := buildDetailCallArgs(spec, entity.Payload, commonArgs, in.ToolArgs[spec.Name])
				if !ok {
					continue
				}
				dedupeKey := spec.Name + ":" + entity.Key
				if _, exists := seenDetailCalls[dedupeKey]; exists {
					continue
				}
				seenDetailCalls[dedupeKey] = struct{}{}
				callResp, _, callErr := s.callAndPersistSyncSpec(ctx, run, spec, args, "detail", entity.Key, logger)
				mergeSyncResponse(&resp, callResp)
				if callErr != nil {
					err = callErr
				}
				count++
				if count >= detailLimit {
					break
				}
			}
		}
	}
	emitReportSyncLog(logger, "info", "finish", "报表同步执行流程结束", map[string]any{"callCount": resp.CallCount, "recordCount": resp.RecordCount, "relationCount": resp.RelationCount, "failedCallCount": len(resp.FailedCalls)})
	return resp, err
}

func (s *Server) callAndPersistSyncSpec(ctx context.Context, run model.ReportSyncRun, spec localtools.ToolSpec, args map[string]any, recordType string, parentEntityKey string, logger reportSyncLogger) (reportSyncResponse, []syncEntity, error) {
	parentEntityKey = normalizeEntityKey(parentEntityKey)
	emitReportSyncLog(logger, "info", "tool_call", "开始调用报表接口工具", map[string]any{"toolName": spec.Name, "provider": spec.Provider, "docPath": spec.DocPath, "recordType": recordType, "parentEntityKey": parentEntityKey, "argKeys": sortedMapKeys(args)})
	// 把每次真实 OpenAPI 请求的详情透传到前端实时日志面板，便于排查
	// 「Access-Token / AppID / advertiser_id 是否对得上」之类的 40002 问题。
	observerCtx := localtools.WithHTTPRequestObserver(ctx, func(event localtools.HTTPRequestEvent) {
		fields := map[string]any{
			"toolName":          event.Tool,
			"requestStage":      event.Stage,
			"method":            event.Method,
			"url":               event.URL,
			"provider":          event.Provider,
			"appId":             event.AppID,
			"accessTokenMasked": event.AccessTokenMasked,
			"advertiserId":      event.AdvertiserID,
			"dataTopic":         event.DataTopic,
			"httpStatus":        event.Status,
			"apiCode":           event.APICode,
			"apiMessage":        event.APIMessage,
			"apiRequestId":      event.APIRequestID,
			"durationMs":        event.DurationMs,
		}
		if event.Error != "" {
			fields["error"] = event.Error
		}
		level := "info"
		if event.Error != "" || event.APICode != 0 || (event.Status != 0 && (event.Status < 200 || event.Status >= 300)) {
			level = "warn"
		}
		emitReportSyncLog(logger, level, "http_request", "上游 OpenAPI 请求详情", fields)
	})
	res, _, err := s.local.Call(observerCtx, spec.Name, args)
	if err != nil {
		emitReportSyncLog(logger, "error", "tool_call", "报表接口工具调用失败", map[string]any{"toolName": spec.Name, "provider": spec.Provider, "error": err.Error()})
		return reportSyncResponse{FailedCalls: []reportSyncFailedCall{{ToolName: spec.Name, DocPath: spec.DocPath, Error: err.Error()}}}, nil, err
	}
	payloadText := joinToolContent(res)
	emitReportSyncLog(logger, "info", "tool_parse", "报表接口工具返回成功，开始解析返回内容", map[string]any{"toolName": spec.Name, "payloadBytes": len(payloadText)})
	payload, parseErr := parseToolPayload(payloadText)
	if parseErr != nil {
		emitReportSyncLog(logger, "error", "tool_parse", "解析报表接口返回内容失败", map[string]any{"toolName": spec.Name, "error": parseErr.Error()})
		return reportSyncResponse{FailedCalls: []reportSyncFailedCall{{ToolName: spec.Name, DocPath: spec.DocPath, Error: parseErr.Error()}}}, nil, parseErr
	}
	emitCustomReportPersistLogs(logger, spec, payload)
	entities := extractSyncEntities(spec, payload)
	emitReportSyncLog(logger, "info", "entity_extract", "报表返回内容已解析并提取实体", map[string]any{"toolName": spec.Name, "entityCount": len(entities)})
	rootRecord := model.ReportSyncRecord{
		RunID:           run.ID,
		Provider:        spec.Provider,
		ToolName:        spec.Name,
		DocPath:         spec.DocPath,
		Title:           spec.Title,
		RecordType:      recordType + "_payload",
		EntityKey:       normalizeEntityKey(spec.Name + ":payload"),
		ParentEntityKey: parentEntityKey,
		PayloadJSON:     payloadText,
	}
	if _, err := s.store.SaveReportSyncRecord(rootRecord); err != nil {
		emitReportSyncLog(logger, "error", "persist", "保存报表原始返回记录失败", map[string]any{"toolName": spec.Name, "error": err.Error()})
		return reportSyncResponse{}, nil, err
	}
	persistedRecords := 1
	persistedRelations := 0
	for _, entity := range entities {
		entityJSON, _ := json.Marshal(entity.Payload)
		entityJSONText := string(entityJSON)
		if _, err := s.store.SaveReportSyncRecord(model.ReportSyncRecord{
			RunID:           run.ID,
			Provider:        spec.Provider,
			ToolName:        spec.Name,
			DocPath:         spec.DocPath,
			Title:           spec.Title,
			RecordType:      recordType,
			EntityKey:       entity.Key,
			ParentEntityKey: parentEntityKey,
			PayloadJSON:     entityJSONText,
		}); err != nil {
			emitReportSyncLog(logger, "error", "persist", "保存实体原始记录失败", map[string]any{"toolName": spec.Name, "entityKey": entity.Key, "error": err.Error()})
			return reportSyncResponse{}, nil, err
		}
		if err := s.saveStructuredEntity(run, spec, recordType, parentEntityKey, entity.Key, entity.Payload, entityJSONText); err != nil {
			emitReportSyncLog(logger, "error", "persist", "保存结构化实体记录失败", map[string]any{"toolName": spec.Name, "entityKey": entity.Key, "error": err.Error()})
			return reportSyncResponse{}, nil, err
		}
		persistedRecords++
		if parentEntityKey != "" {
			meta, _ := json.Marshal(map[string]any{"toolName": spec.Name, "docPath": spec.DocPath})
			if _, err := s.store.SaveReportSyncRelation(model.ReportSyncRelation{
				RunID:        run.ID,
				SourceKey:    parentEntityKey,
				TargetKey:    entity.Key,
				RelationType: "detail",
				MetadataJSON: string(meta),
			}); err != nil {
				emitReportSyncLog(logger, "error", "persist", "保存实体关联关系失败", map[string]any{"toolName": spec.Name, "entityKey": entity.Key, "parentEntityKey": parentEntityKey, "error": err.Error()})
				return reportSyncResponse{}, nil, err
			}
			persistedRelations++
		}
	}
	emitReportSyncLog(logger, "info", "persist", "报表接口数据已完成入库", map[string]any{"toolName": spec.Name, "recordType": recordType, "persistedRecords": persistedRecords, "persistedRelations": persistedRelations})
	return reportSyncResponse{
		CallCount:         1,
		RecordCount:       persistedRecords,
		RelationCount:     persistedRelations,
		SucceededToolDocs: []string{spec.DocPath},
		Run:               run,
	}, entities, nil
}

func splitReportSpecs(specs []localtools.ToolSpec) ([]localtools.ToolSpec, []localtools.ToolSpec) {
	primary := make([]localtools.ToolSpec, 0)
	detail := make([]localtools.ToolSpec, 0)
	for _, spec := range specs {
		if strings.Contains(strings.TrimSpace(spec.Title), "详情") {
			detail = append(detail, spec)
			continue
		}
		primary = append(primary, spec)
	}
	return primary, detail
}

// filterSpecsByProvider 在指定 provider 时只保留对应平台的工具配置；
// 当 provider 为空时返回原列表，保持向后兼容（同时同步 ad + qianchuan）。
func filterSpecsByProvider(specs []localtools.ToolSpec, provider string) []localtools.ToolSpec {
	provider = strings.TrimSpace(provider)
	if provider == "" {
		return specs
	}
	out := make([]localtools.ToolSpec, 0, len(specs))
	for _, spec := range specs {
		if strings.TrimSpace(spec.Provider) == "" {
			// 没有 provider 标记的通用工具一律保留，避免被意外过滤掉。
			out = append(out, spec)
			continue
		}
		if spec.Provider == provider {
			out = append(out, spec)
		}
	}
	return out
}

func buildDetailCallArgs(spec localtools.ToolSpec, payload map[string]any, commonArgs map[string]any, toolArgs map[string]any) (map[string]any, bool) {
	args := mergedArgs(commonArgs, toolArgs)
	businessRequired := 0
	for _, param := range spec.Params {
		if !param.Required || isAuthParam(param.Name) {
			continue
		}
		businessRequired++
		if _, ok := args[param.Name]; ok {
			continue
		}
		if value, ok := pickObjectValue(payload, param.Name); ok {
			args[param.Name] = value
		}
	}
	if businessRequired == 0 {
		return args, true
	}
	for _, param := range spec.Params {
		if !param.Required || isAuthParam(param.Name) {
			continue
		}
		if _, ok := args[param.Name]; !ok {
			return nil, false
		}
	}
	return args, true
}

func extractSyncEntities(spec localtools.ToolSpec, payload any) []syncEntity {
	objects := collectObjectNodes(payload)
	items := make([]syncEntity, 0, len(objects))
	seen := map[string]struct{}{}
	for _, obj := range objects {
		entityKey := deriveEntityKey(spec, obj)
		if entityKey == "" {
			continue
		}
		if _, ok := seen[entityKey]; ok {
			continue
		}
		seen[entityKey] = struct{}{}
		items = append(items, syncEntity{Key: entityKey, Payload: obj, Spec: spec})
	}
	return items
}

func collectObjectNodes(payload any) []map[string]any {
	nodes := make([]map[string]any, 0)
	var walk func(any)
	walk = func(v any) {
		switch vv := v.(type) {
		case map[string]any:
			if looksLikeEntityObject(vv) {
				nodes = append(nodes, vv)
			}
			for _, child := range vv {
				walk(child)
			}
		case []any:
			for _, child := range vv {
				walk(child)
			}
		}
	}
	walk(payload)
	return nodes
}

func looksLikeEntityObject(v map[string]any) bool {
	if len(v) == 0 {
		return false
	}
	for _, key := range []string{"id", "live_room_id", "room_id", "campaign_id", "ad_id", "advertiser_id", "item_id", "product_id"} {
		if _, ok := pickObjectValue(v, key); ok {
			return true
		}
	}
	return len(v) >= 2
}

func deriveEntityKey(spec localtools.ToolSpec, obj map[string]any) string {
	for _, key := range []string{"live_room_id", "room_id", "campaign_id", "ad_id", "advertiser_id", "item_id", "product_id", "creative_id", "id"} {
		if value, ok := pickObjectValue(obj, key); ok {
			return normalizeEntityKey(fmt.Sprintf("%s:%s=%v", spec.Provider, key, value))
		}
	}
	payloadJSON, _ := json.Marshal(obj)
	if len(payloadJSON) == 0 {
		return ""
	}
	return hashedEntityKey(spec.Provider, payloadJSON)
}

func normalizeEntityKey(key string) string {
	key = strings.TrimSpace(key)
	if key == "" || len(key) <= 255 {
		return key
	}
	return hashedEntityKey("entity", []byte(key))
}

func hashedEntityKey(prefix string, payload []byte) string {
	prefix = strings.Trim(strings.TrimSpace(prefix), ":")
	if prefix == "" {
		prefix = "entity"
	}
	sum := sha1.Sum(payload)
	return fmt.Sprintf("%s:sha1=%s", prefix, hex.EncodeToString(sum[:]))
}

func pickObjectValue(obj map[string]any, key string) (any, bool) {
	candidates := []string{key, strings.ToLower(key), strings.ToUpper(key)}
	for _, alias := range aliasKeys(key) {
		candidates = append(candidates, alias)
	}
	for _, candidate := range candidates {
		for currentKey, currentValue := range obj {
			if strings.EqualFold(strings.TrimSpace(currentKey), strings.TrimSpace(candidate)) {
				return currentValue, true
			}
		}
	}
	return nil, false
}

func aliasKeys(key string) []string {
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "room_id":
		return []string{"live_room_id"}
	case "live_room_id":
		return []string{"room_id"}
	case "advertiser_id":
		return []string{"account_id"}
	default:
		return nil
	}
}

func sortedMapKeys(items map[string]any) []string {
	keys := make([]string, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func isAuthParam(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "access_token", "app_id", "secret":
		return true
	default:
		return false
	}
}

func mergedArgs(base map[string]any, override map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range override {
		out[k] = v
	}
	return out
}

// stripCredentialMetaArgs 去掉 expandReportSyncArgs 注入的 `_credential_*` 调试字段，
// 这些字段只用于编排层（日志、UI 显示），不应该传给下游工具，否则可能被误当成业务参数。
func stripCredentialMetaArgs(args map[string]any) map[string]any {
	if len(args) == 0 {
		return args
	}
	out := make(map[string]any, len(args))
	for k, v := range args {
		if strings.HasPrefix(k, "_credential_") {
			continue
		}
		out[k] = v
	}
	return out
}

func (s *Server) expandReportSyncArgs(ctx context.Context, in reportSyncRequest) ([]map[string]any, error) {
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	providerFilter := normalizeOceanEngineProvider(in.Provider)
	if mode == "manual" {
		return []map[string]any{mergedArgs(in.CommonArgs, nil)}, nil
	}
	if hasExplicitBusinessTarget(in.CommonArgs) {
		return []map[string]any{mergedArgs(in.CommonArgs, nil)}, nil
	}
	items, err := s.store.ListOceanEngineOAuthCredentials()
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for _, cred := range items {
		if !cred.Enabled || strings.TrimSpace(cred.AccessToken) == "" {
			continue
		}
		provider := normalizeOceanEngineProvider(cred.Provider)
		if provider == "" {
			continue
		}
		// 当请求显式指定平台 (provider=ad / qianchuan) 时，仅展开匹配的授权凭据，
		// 避免把营销凭据传给千川报表工具或反之。
		if providerFilter != "" && provider != providerFilter {
			continue
		}
		// 自动同步模式下不在编排层按已缓存的 advertiser_id 预拆分。
		// 直接交由本地工具的 resolveAuthorizedAdvertiserIDs() 去实时拉取并按角色
		// (SHOP/AGENT/直投) 展开为真实的投放账户 ID，避免把 SHOP/AGENT 壳账号 ID
		// 误当作投放账户传给千川自定义报表 API 而触发
		// "Account doesn't exist or the role is wrong" 错误。
		base := mergedArgs(in.CommonArgs, map[string]any{
			"access_token": cred.AccessToken,
			"provider":     provider,
			// 把对应凭证的 AppID / 脱敏 token 也带进来，便于下游工具在 emit 请求详情时显示。
			"_credential_app_id":       strings.TrimSpace(cred.AppID),
			"_credential_token_masked": localtools.MaskAccessToken(cred.AccessToken),
		})
		out = append(out, base)
	}
	if len(out) == 0 {
		return []map[string]any{mergedArgs(in.CommonArgs, nil)}, nil
	}
	return out, nil
}

func hasExplicitBusinessTarget(args map[string]any) bool {
	for _, key := range []string{"advertiser_id", "account_id", "shop_id", "store_id"} {
		if _, ok := args[key]; ok {
			return true
		}
		if _, ok := args[strings.ToUpper(key)]; ok {
			return true
		}
		if _, ok := args[strings.ToLower(key)]; ok {
			return true
		}
	}
	return false
}

func extractAuthorizedAdvertiserIDs(cred model.OceanEngineOAuthCredential) []int64 {
	if len(cred.AdvertiserIDs) > 0 {
		return dedupeInt64s(cred.AdvertiserIDs)
	}
	text := strings.TrimSpace(cred.AuthorizedInfoJSON)
	if text == "" {
		return nil
	}
	var payload any
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		return nil
	}
	ids := make([]int64, 0)
	walkCollectAdvertiserIDs(payload, &ids)
	return dedupeInt64s(ids)
}

func walkCollectAdvertiserIDs(v any, out *[]int64) {
	switch vv := v.(type) {
	case map[string]any:
		for _, key := range []string{"advertiser_id", "account_id"} {
			if raw, ok := pickObjectValue(vv, key); ok {
				if id, ok := toInt64(raw); ok {
					*out = append(*out, id)
				}
			}
		}
		for _, child := range vv {
			walkCollectAdvertiserIDs(child, out)
		}
	case []any:
		for _, child := range vv {
			walkCollectAdvertiserIDs(child, out)
		}
	}
}

func dedupeInt64s(items []int64) []int64 {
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

func toInt64(v any) (int64, bool) {
	switch vv := v.(type) {
	case int:
		return int64(vv), true
	case int32:
		return int64(vv), true
	case int64:
		return vv, true
	case float64:
		return int64(vv), true
	case json.Number:
		i, err := vv.Int64()
		return i, err == nil
	case string:
		s := strings.TrimSpace(vv)
		if s == "" {
			return 0, false
		}
		i, err := strconv.ParseInt(s, 10, 64)
		return i, err == nil
	default:
		return 0, false
	}
}

func joinToolContent(res mcpproto.ToolsCallResult) string {
	parts := make([]string, 0, len(res.Content))
	for _, item := range res.Content {
		if strings.TrimSpace(item.Text) != "" {
			parts = append(parts, item.Text)
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

func parseToolPayload(text string) (any, error) {
	if strings.TrimSpace(text) == "" {
		return nil, fmt.Errorf("工具返回为空")
	}
	var payload any
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		return nil, fmt.Errorf("解析工具返回 JSON 失败: %w", err)
	}
	return payload, nil
}

// emitCustomReportPersistLogs 解析自定义报表本地工具的返回 payload，
// 并按 advertiser -> data_topic -> dimension 的层级输出实时日志，
// 让前端实时日志面板能够看到「每个数据主题写入了哪张物理表、字段数、行数」等字段级入库细节。
func emitCustomReportPersistLogs(logger reportSyncLogger, spec localtools.ToolSpec, payload any) {
	if logger == nil {
		return
	}
	root, ok := payload.(map[string]any)
	if !ok {
		return
	}

	// 顶层概览
	emitReportSyncLog(logger, "info", "custom_report_summary", "自定义报表已按字段写入分主题表", map[string]any{
		"toolName":                 spec.Name,
		"provider":                 spec.Provider,
		"advertiserCount":          intFromAny(root["advertiser_count"]),
		"topicCount":               intFromAny(root["topic_count"]),
		"dimensionSyncCount":       intFromAny(root["dimension_sync_count"]),
		"totalStoredRows":          intFromAny(root["total_stored_rows"]),
		"totalNum":                 intFromAny(root["total_num"]),
		"dataTopics":               root["data_topics"],
		"dimensionStorageStrategy": stringFromAny(root["dimension_storage_strategy"]),
	})

	advertiserResults, _ := root["results"].([]any)
	for _, advertiserItem := range advertiserResults {
		advertiser, ok := advertiserItem.(map[string]any)
		if !ok {
			continue
		}
		advertiserID := intFromAny(advertiser["advertiser_id"])
		if errMsg := stringFromAny(advertiser["error"]); errMsg != "" {
			emitReportSyncLog(logger, "warn", "custom_report_advertiser", "广告主自定义报表同步失败", map[string]any{
				"toolName":     spec.Name,
				"provider":     spec.Provider,
				"advertiserId": advertiserID,
				"error":        errMsg,
			})
			continue
		}
		emitReportSyncLog(logger, "info", "custom_report_advertiser", "广告主自定义报表全主题同步完成", map[string]any{
			"toolName":           spec.Name,
			"provider":           spec.Provider,
			"advertiserId":       advertiserID,
			"topicCount":         intFromAny(advertiser["topic_count"]),
			"dimensionSyncCount": intFromAny(advertiser["dimension_sync_count"]),
			"storedRows":         intFromAny(advertiser["stored_rows"]),
			"totalNum":           intFromAny(advertiser["total_num"]),
			"timeRange":          advertiser["time_range"],
		})

		topics, _ := advertiser["topics"].([]any)
		for _, topicItem := range topics {
			topic, ok := topicItem.(map[string]any)
			if !ok {
				continue
			}
			dataTopic := stringFromAny(topic["data_topic"])
			if errMsg := stringFromAny(topic["error"]); errMsg != "" {
				emitReportSyncLog(logger, "warn", "custom_report_topic", "数据主题同步失败", map[string]any{
					"toolName":     spec.Name,
					"provider":     spec.Provider,
					"advertiserId": advertiserID,
					"dataTopic":    dataTopic,
					"error":        errMsg,
				})
				continue
			}
			tableName := stringFromAny(topic["table_name"])
			fieldNames := extractFieldNames(topic["fields"])
			emitReportSyncLog(logger, "info", "custom_report_topic", "数据主题已按字段写入分主题表", map[string]any{
				"toolName":           spec.Name,
				"provider":           spec.Provider,
				"advertiserId":       advertiserID,
				"dataTopic":          dataTopic,
				"tableName":          tableName,
				"fieldCount":         intFromAny(topic["field_count"]),
				"fieldNames":         fieldNames,
				"dimensions":         topic["dimensions"],
				"requiredDimensions": topic["required_dimensions"],
				"metrics":            topic["metrics"],
				"dimensionSyncCount": intFromAny(topic["dimension_sync_count"]),
				"storedRows":         intFromAny(topic["stored_rows"]),
				"totalNum":           intFromAny(topic["total_num"]),
				"rowCount":           intFromAny(topic["row_count"]),
			})

			dimensionResults, _ := topic["dimension_results"].([]any)
			for _, dimItem := range dimensionResults {
				dim, ok := dimItem.(map[string]any)
				if !ok {
					continue
				}
				dimension := stringFromAny(dim["dimension"])
				if errMsg := stringFromAny(dim["error"]); errMsg != "" {
					emitReportSyncLog(logger, "warn", "custom_report_dimension", "维度数据写入失败", map[string]any{
						"toolName":     spec.Name,
						"provider":     spec.Provider,
						"advertiserId": advertiserID,
						"dataTopic":    dataTopic,
						"tableName":    tableName,
						"dimension":    dimension,
						"error":        errMsg,
					})
					continue
				}
				emitReportSyncLog(logger, "info", "custom_report_dimension", "维度数据已写入分主题表", map[string]any{
					"toolName":          spec.Name,
					"provider":          spec.Provider,
					"advertiserId":      advertiserID,
					"dataTopic":         dataTopic,
					"tableName":         tableName,
					"dimension":         dimension,
					"requestDimensions": dim["request_dimensions"],
					"storedRows":        intFromAny(dim["stored_rows"]),
					"totalNum":          intFromAny(dim["total_num"]),
				})
			}
		}
	}
}

// extractFieldNames 从 fields 列表里抽取字段名，用于日志展示，避免日志中塞入完整字段对象。
func extractFieldNames(raw any) []string {
	items, ok := raw.([]any)
	if !ok {
		return nil
	}
	names := make([]string, 0, len(items))
	for _, item := range items {
		obj, ok := item.(map[string]any)
		if !ok {
			continue
		}
		name := stringFromAny(obj["field"])
		if name == "" {
			name = stringFromAny(obj["Field"])
		}
		if name == "" {
			continue
		}
		names = append(names, name)
	}
	return names
}

// intFromAny 在 JSON 解码出来的 any 上取整数，处理 float64/json.Number/字符串等情况。
func intFromAny(v any) int64 {
	if v == nil {
		return 0
	}
	if i, ok := anyToInt64(v); ok {
		return i
	}
	return 0
}

// stringFromAny 在 JSON 解码出来的 any 上取字符串。
func stringFromAny(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func (s *Server) saveStructuredEntity(run model.ReportSyncRun, spec localtools.ToolSpec, recordType string, parentEntityKey string, entityKey string, payload map[string]any, rawJSON string) error {
	tableName := deriveStructuredTableName(spec)
	if _, err := s.store.SaveStructuredReportTable(model.StructuredReportTable{
		Name:        tableName,
		Provider:    spec.Provider,
		ToolName:    spec.Name,
		DocPath:     spec.DocPath,
		Title:       spec.Title,
		Description: spec.Description,
	}); err != nil {
		return err
	}
	_, err := s.store.SaveStructuredReportRow(model.StructuredReportRow{
		TableName:       tableName,
		RunID:           run.ID,
		Provider:        spec.Provider,
		ToolName:        spec.Name,
		DocPath:         spec.DocPath,
		Title:           spec.Title,
		RecordType:      recordType,
		EntityKey:       entityKey,
		ParentEntityKey: parentEntityKey,
		PrimaryID:       firstStringValue(payload, "id", "campaign_id", "ad_id", "advertiser_id", "room_id", "live_room_id", "item_id", "product_id", "creative_id"),
		PrimaryName:     firstStringValue(payload, "name", "campaign_name", "ad_name", "advertiser_name", "room_name", "live_room_name", "item_name", "product_name", "creative_name"),
		StatTime:        firstStringValue(payload, "stat_time", "time", "date", "report_date"),
		StartTime:       firstStringValue(payload, "start_time", "begin_time"),
		EndTime:         firstStringValue(payload, "end_time", "finish_time"),
		Status:          firstStringValue(payload, "status", "marketing_goal", "opt_status", "run_status"),
		Cost:            firstFloatValue(payload, "cost", "stat_cost", "cash_cost", "total_cost", "consume", "spend"),
		Impressions:     firstIntValue(payload, "show", "shows", "impression", "impressions", "view", "views"),
		Clicks:          firstIntValue(payload, "click", "clicks", "clk", "total_click"),
		CTR:             firstFloatValue(payload, "ctr", "click_rate"),
		RawJSON:         rawJSON,
	})
	return err
}

func deriveStructuredTableName(spec localtools.ToolSpec) string {
	provider := sanitizeStructuredSegment(spec.Provider)
	if provider == "" {
		provider = "report"
	}
	name := sanitizeStructuredSegment(spec.Title)
	if name == "" {
		name = sanitizeStructuredSegment(spec.Name)
	}
	if name == "" {
		name = "dataset"
	}
	return provider + "_" + name
}

func sanitizeStructuredSegment(v string) string {
	v = strings.TrimSpace(strings.ToLower(v))
	replacer := strings.NewReplacer(
		"巨量营销", "oceanengine_ad",
		"巨量千川", "oceanengine_qianchuan",
		"qianchuan", "qianchuan",
		"ad", "ad",
		"获取", "get_",
		"数据", "data",
		"报表", "report",
		"详情", "detail",
		"列表", "list",
		"直播间", "live_room",
		"投放计划", "campaign",
		"广告组", "ad_group",
		"广告", "ad",
		"商品", "product",
		"账户", "account",
		"自定义", "custom",
		" ", "_",
		"-", "_",
		"/", "_",
		"（", "_",
		"）", "_",
		"(", "_",
		")", "_",
		"【", "_",
		"】", "_",
		"、", "_",
		"，", "_",
		",", "_",
	)
	v = replacer.Replace(v)
	var b strings.Builder
	lastUnderscore := false
	for _, r := range v {
		isASCII := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if isASCII {
			b.WriteRune(r)
			lastUnderscore = false
			continue
		}
		if !lastUnderscore {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	out := strings.Trim(b.String(), "_")
	for strings.Contains(out, "__") {
		out = strings.ReplaceAll(out, "__", "_")
	}
	return out
}

func firstStringValue(obj map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := pickObjectValue(obj, key); ok {
			text := strings.TrimSpace(fmt.Sprint(value))
			if text != "" && text != "<nil>" {
				return text
			}
		}
	}
	return ""
}

func firstFloatValue(obj map[string]any, keys ...string) float64 {
	for _, key := range keys {
		if value, ok := pickObjectValue(obj, key); ok {
			if v, ok := anyToFloat64(value); ok {
				return v
			}
		}
	}
	return 0
}

func firstIntValue(obj map[string]any, keys ...string) int64 {
	for _, key := range keys {
		if value, ok := pickObjectValue(obj, key); ok {
			if v, ok := anyToInt64(value); ok {
				return v
			}
		}
	}
	return 0
}

func anyToFloat64(v any) (float64, bool) {
	switch vv := v.(type) {
	case float64:
		return vv, true
	case float32:
		return float64(vv), true
	case int:
		return float64(vv), true
	case int64:
		return float64(vv), true
	case int32:
		return float64(vv), true
	case int16:
		return float64(vv), true
	case int8:
		return float64(vv), true
	case uint:
		return float64(vv), true
	case uint64:
		return float64(vv), true
	case uint32:
		return float64(vv), true
	case uint16:
		return float64(vv), true
	case uint8:
		return float64(vv), true
	case json.Number:
		f, err := vv.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(vv), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func anyToInt64(v any) (int64, bool) {
	switch vv := v.(type) {
	case int:
		return int64(vv), true
	case int64:
		return vv, true
	case int32:
		return int64(vv), true
	case int16:
		return int64(vv), true
	case int8:
		return int64(vv), true
	case uint:
		return int64(vv), true
	case uint64:
		return int64(vv), true
	case uint32:
		return int64(vv), true
	case uint16:
		return int64(vv), true
	case uint8:
		return int64(vv), true
	case float64:
		return int64(vv), true
	case float32:
		return int64(vv), true
	case json.Number:
		i, err := vv.Int64()
		return i, err == nil
	case string:
		i, err := strconv.ParseInt(strings.TrimSpace(vv), 10, 64)
		if err == nil {
			return i, true
		}
		f, ferr := strconv.ParseFloat(strings.TrimSpace(vv), 64)
		return int64(f), ferr == nil
	default:
		return 0, false
	}
}

func mergeSyncResponse(target *reportSyncResponse, current reportSyncResponse) {
	target.CallCount += current.CallCount
	target.RecordCount += current.RecordCount
	target.RelationCount += current.RelationCount
	target.SucceededToolDocs = append(target.SucceededToolDocs, current.SucceededToolDocs...)
	target.FailedCalls = append(target.FailedCalls, current.FailedCalls...)
}

func sortedEntityKeys(items map[string]syncEntity) []string {
	keys := make([]string, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
