package localtools

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"mcp-platform/internal/model"
	"mcp-platform/internal/proxy"
	"mcp-platform/pkg/mcpproto"
)

var (
	headingAddressPattern = regexp.MustCompile(`(?m)^#+\s*请求地址\s*$`)
	headingMethodPattern  = regexp.MustCompile(`(?m)^#+\s*请求方?法\s*$`)
	headingHeaderPattern  = regexp.MustCompile(`(?m)^#+\s*(请求Header|Header|请求头)\s*$`)
	headingParamsPattern  = regexp.MustCompile(`(?m)^#+\s*请求参数\s*$`)
	urlPattern            = regexp.MustCompile(`https?://[^\s>]+`)
)

type Parameter struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required,omitempty"`
}

type ToolSpec struct {
	Name                string         `json:"name"`
	Provider            string         `json:"provider"`
	Title               string         `json:"title"`
	Description         string         `json:"description,omitempty"`
	Method              string         `json:"method"`
	Endpoint            string         `json:"endpoint"`
	DocPath             string         `json:"docPath"`
	Params              []Parameter    `json:"params,omitempty"`
	Headers             []Parameter    `json:"headers,omitempty"`
	RequiresAccessToken bool           `json:"requiresAccessToken,omitempty"`
	ContentType         string         `json:"contentType,omitempty"`
	InputSchema         map[string]any `json:"inputSchema,omitempty"`
}

type LoadSpecsOptions struct {
	Filter func(ToolSpec) bool
}

type Service struct {
	root       string
	store      proxy.Repository
	httpClient *http.Client
	specs      map[string]ToolSpec
	ordered    []ToolSpec
}

func NewService(root string, store proxy.Repository, timeout time.Duration) (*Service, error) {
	specs, err := LoadSpecs(root)
	if err != nil {
		return nil, err
	}
	return &Service{
		root:       root,
		store:      store,
		httpClient: &http.Client{Timeout: timeout},
		specs:      specsByName(specs),
		ordered:    specs,
	}, nil
}

func (s *Service) Tools() []mcpproto.Tool {
	items := make([]mcpproto.Tool, 0, len(s.ordered)+3)
	items = append(items, qianchuanCustomReportTool(), marketingCustomReportTool(), feiyuLeadTool())
	for _, spec := range s.ordered {
		items = append(items, mcpproto.Tool{
			Name:        spec.Name,
			Description: buildToolDescription(spec),
			InputSchema: spec.InputSchema,
		})
	}
	return items
}

func (s *Service) HasTool(name string) bool {
	if name == qianchuanCustomReportToolName || name == marketingCustomReportToolName || name == feiyuLeadToolName {
		return true
	}
	_, ok := s.specs[name]
	return ok
}

// fuzzyMatchSpec 尝试模糊匹配工具名。
// AI 经常省略 URL 中间路径段（如 open_api_2）、域名和 doc hash 后缀（doc_XXXXXXXX），
// 也可能把路径中的数字版本写成 v2。
func (s *Service) fuzzyMatchSpec(name string) (ToolSpec, bool) {
	name = strings.TrimSpace(strings.ToLower(name))
	if name == "" {
		return ToolSpec{}, false
	}
	nameNoHash := stripDocHash(name)

	type scoredCandidate struct {
		spec  ToolSpec
		score int
	}
	var candidates []scoredCandidate
	requestTokens := meaningfulToolTokens(nameNoHash)

	for specName, spec := range s.specs {
		specNoHash := stripDocHash(specName)
		if specNoHash == nameNoHash {
			return spec, true
		}
		if strings.HasSuffix(specNoHash, "_"+nameNoHash) || strings.HasSuffix(specNoHash, nameNoHash) {
			candidates = append(candidates, scoredCandidate{spec: spec, score: 10000 - len(spec.Name)})
			continue
		}
		if !sameRequestedProvider(nameNoHash, spec.Provider) {
			continue
		}
		if score, ok := fuzzyToolTokenScore(requestTokens, meaningfulToolTokens(specNoHash)); ok {
			candidates = append(candidates, scoredCandidate{spec: spec, score: score})
		}
	}
	if len(candidates) == 0 {
		return ToolSpec{}, false
	}
	best := candidates[0]
	for _, c := range candidates[1:] {
		if c.score > best.score || (c.score == best.score && len(c.spec.Name) < len(best.spec.Name)) {
			best = c
		}
	}
	return best.spec, true
}

func sameRequestedProvider(name string, provider string) bool {
	parts := strings.Split(name, "_")
	if len(parts) == 0 || parts[0] == "" {
		return true
	}
	return parts[0] == strings.TrimSpace(strings.ToLower(provider))
}

func fuzzyToolTokenScore(requestTokens []string, specTokens []string) (int, bool) {
	if len(requestTokens) == 0 || len(specTokens) == 0 {
		return 0, false
	}
	specSet := make(map[string]int, len(specTokens))
	for idx, token := range specTokens {
		if _, exists := specSet[token]; !exists {
			specSet[token] = idx
		}
	}
	matched := 0
	score := 0
	for _, token := range requestTokens {
		idx, ok := specSet[token]
		if !ok {
			return 0, false
		}
		matched++
		score += 1000 - idx
	}
	return score + matched*10000 - len(specTokens), true
}

func meaningfulToolTokens(name string) []string {
	raw := strings.Split(stripDocHash(strings.TrimSpace(strings.ToLower(name))), "_")
	tokens := make([]string, 0, len(raw))
	for _, token := range raw {
		for _, normalized := range normalizeToolToken(token) {
			if isIgnoredToolToken(normalized) {
				continue
			}
			tokens = append(tokens, normalized)
		}
	}
	return tokens
}

func normalizeToolToken(token string) []string {
	token = strings.TrimSpace(token)
	if token == "" {
		return nil
	}
	if len(token) > 1 && token[0] == 'v' && isAllDigits(token[1:]) {
		return []string{token[1:]}
	}
	if strings.HasPrefix(token, "oauth") && len(token) > len("oauth") && isAllDigits(token[len("oauth"):]) {
		return []string{"oauth", token[len("oauth"):]}
	}
	return []string{token}
}

func isIgnoredToolToken(token string) bool {
	switch token {
	case "ad", "qianchuan", "oceanengine", "com", "open", "api", "doc", "www", "https", "http":
		return true
	default:
		return false
	}
}

func isAllDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// stripDocHash 移除工具名末尾的 _doc_XXXXXXXX 哈希段
func stripDocHash(name string) string {
	// doc hash 格式: _doc_XXXXXXXX (8位十六进制)
	if idx := strings.LastIndex(name, "_doc_"); idx > 0 && len(name)-idx == 13 {
		return name[:idx]
	}
	return name
}

func (s *Service) Call(ctx context.Context, name string, args map[string]any) (mcpproto.ToolsCallResult, ToolSpec, error) {
	if name == qianchuanCustomReportToolName {
		return s.callQianchuanCustomReportByTopic(ctx, args)
	}
	if name == marketingCustomReportToolName {
		return s.callMarketingCustomReportByTopic(ctx, args)
	}
	if name == feiyuLeadToolName {
		return s.callFeiyuLeadSync(ctx, args)
	}
	spec, ok := s.specs[name]
	if !ok {
		// 模糊匹配：AI 可能省略了 URL 路径中间段或 doc hash 后缀
		spec, ok = s.fuzzyMatchSpec(name)
		if !ok {
			return mcpproto.ToolsCallResult{}, ToolSpec{}, fmt.Errorf("本地 API 工具不存在：%s", name)
		}
	}
	requestArgs := cloneMap(args)
	cred, _, err := s.store.GetOceanEngineOAuthCredentialByProvider(spec.Provider)
	if err != nil {
		return mcpproto.ToolsCallResult{}, spec, err
	}
	applyCredentialDefaults(requestArgs, spec, cred)
	body, endpoint, err := s.buildHTTPRequest(spec, requestArgs)
	if err != nil {
		return mcpproto.ToolsCallResult{}, spec, err
	}
	req, err := http.NewRequestWithContext(ctx, spec.Method, endpoint, body)
	if err != nil {
		return mcpproto.ToolsCallResult{}, spec, err
	}
	if spec.ContentType != "" {
		req.Header.Set("Content-Type", spec.ContentType)
	}
	if spec.RequiresAccessToken {
		accessToken := strings.TrimSpace(cred.AccessToken)
		if accessToken == "" {
			return mcpproto.ToolsCallResult{}, spec, fmt.Errorf("工具 %s 需要 %s 平台 Access-Token，但当前未配置有效授权", spec.Name, spec.Provider)
		}
		req.Header.Set("Access-Token", accessToken)
		req.Header.Set("Authorization", "Bearer "+accessToken)
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return mcpproto.ToolsCallResult{}, spec, err
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		return mcpproto.ToolsCallResult{}, spec, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return mcpproto.ToolsCallResult{}, spec, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(payload))
	}
	formatted := formatJSON(payload)
	return mcpproto.ToolsCallResult{Content: []mcpproto.ContentItem{{Type: "text", Text: formatted}}}, spec, nil
}

func (s *Service) buildHTTPRequest(spec ToolSpec, args map[string]any) (io.Reader, string, error) {
	if spec.Method == http.MethodGet {
		parsed, err := url.Parse(spec.Endpoint)
		if err != nil {
			return nil, "", err
		}
		query := parsed.Query()
		for key, value := range args {
			if value == nil {
				continue
			}
			query.Set(key, encodeArgumentValue(value))
		}
		parsed.RawQuery = query.Encode()
		return nil, parsed.String(), nil
	}
	payload, err := json.Marshal(args)
	if err != nil {
		return nil, "", err
	}
	return bytes.NewReader(payload), spec.Endpoint, nil
}

func LoadSpecs(root string) ([]ToolSpec, error) {
	return LoadSpecsWithOptions(root, LoadSpecsOptions{})
}

func LoadReportSyncSpecs(root string) ([]ToolSpec, error) {
	_ = strings.TrimSpace(root)
	return []ToolSpec{
		{
			Name:        qianchuanCustomReportToolName,
			Provider:    "qianchuan",
			Title:       "千川自定义报表按主题入库查询",
			Description: "巨量千川自定义报表，按数据主题同步入库并查询",
			DocPath:     "internal/qianchuan_custom_report",
			Endpoint:    "https://api.oceanengine.com/open_api/v1.0/qianchuan/report/custom/get/",
			Method:      "POST",
		},
		{
			Name:        marketingCustomReportToolName,
			Provider:    "ad",
			Title:       "巨量营销自定义报表按主题入库查询",
			Description: "巨量营销自定义报表，按数据主题同步入库并查询",
			DocPath:     "internal/marketing_custom_report",
			Endpoint:    "https://api.oceanengine.com/open_api/v3.0/report/custom/get/",
			Method:      "GET",
		},
		{
			Name:        feiyuLeadToolName,
			Provider:    "ad",
			Title:       "巨量营销飞鱼线索列表同步",
			Description: "巨量营销飞鱼线索列表，按近 22 个月时间窗自动分页同步并写入独立线索表",
			DocPath:     "API文档归档/API文档归档/巨量引擎-巨量营销-全部接口/飞鱼线索管理/获取线索列表.md",
			Endpoint:    feiyuLeadEndpoint,
			Method:      "GET",
		},
	}, nil
}

func LoadSpecsWithOptions(root string, options LoadSpecsOptions) ([]ToolSpec, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, fmt.Errorf("API 文档目录不能为空")
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("API 文档目录不是文件夹：%s", root)
	}
	var specs []ToolSpec
	seenNames := map[string]string{}
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if filepath.Ext(path) != ".md" || filepath.Base(path) == "00_概述.md" {
			return nil
		}
		contentBytes, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		content := string(contentBytes)
		if !looksLikeAPIDoc(content) {
			return nil
		}
		spec, err := parseToolSpec(root, path, content)
		if err != nil {
			return fmt.Errorf("解析 %s 失败: %w", path, err)
		}
		if options.Filter != nil && !options.Filter(spec) {
			return nil
		}
		if old, ok := seenNames[spec.Name]; ok {
			return fmt.Errorf("工具名冲突：%s 同时来自 %s 和 %s", spec.Name, old, spec.DocPath)
		}
		seenNames[spec.Name] = spec.DocPath
		specs = append(specs, spec)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(specs, func(i, j int) bool { return specs[i].Name < specs[j].Name })
	return specs, nil
}

func looksLikeAPIDoc(content string) bool {
	return headingAddressPattern.MatchString(content) && headingMethodPattern.MatchString(content) && (headingHeaderPattern.MatchString(content) || headingParamsPattern.MatchString(content))
}

func parseToolSpec(root, path, content string) (ToolSpec, error) {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return ToolSpec{}, err
	}
	rel = filepath.ToSlash(rel)
	provider := detectProvider(rel)
	if provider == "" {
		return ToolSpec{}, fmt.Errorf("无法从文档路径识别 provider")
	}
	title := extractTitle(content)
	if title == "" {
		return ToolSpec{}, fmt.Errorf("缺少标题")
	}
	endpoint := extractEndpoint(content)
	if endpoint == "" {
		return ToolSpec{}, fmt.Errorf("缺少请求地址")
	}
	method := strings.ToUpper(extractSectionScalar(content, headingMethodPattern))
	if method == "" {
		return ToolSpec{}, fmt.Errorf("缺少请求方法")
	}
	headers := parseTableSection(content, headingHeaderPattern)
	params := parseTableSection(content, headingParamsPattern)
	spec := ToolSpec{
		Name:                buildToolName(provider, endpoint, rel),
		Provider:            provider,
		Title:               title,
		Description:         extractDescription(content, title),
		Method:              method,
		Endpoint:            endpoint,
		DocPath:             rel,
		Params:              params,
		Headers:             headers,
		RequiresAccessToken: hasHeader(headers, "Access-Token"),
		ContentType:         detectContentType(headers, method),
	}
	spec.InputSchema = buildInputSchema(spec)
	return spec, nil
}

func extractTitle(content string) string {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(strings.TrimPrefix(line, "#"))
		if strings.HasPrefix(strings.TrimSpace(line), "#") && trimmed != "" {
			return strings.TrimSpace(trimmed)
		}
	}
	return ""
}

func extractDescription(content, title string) string {
	lines := strings.Split(content, "\n")
	seenTitle := false
	var desc []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if !seenTitle {
			if strings.HasPrefix(trimmed, "#") && strings.TrimSpace(strings.TrimPrefix(trimmed, "#")) == title {
				seenTitle = true
			}
			continue
		}
		if trimmed == "" && len(desc) == 0 {
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			break
		}
		desc = append(desc, trimmed)
	}
	return strings.TrimSpace(strings.Join(desc, " "))
}

func extractEndpoint(content string) string {
	section := extractSection(content, headingAddressPattern)
	match := urlPattern.FindString(section)
	return strings.TrimSpace(match)
}

func extractSectionScalar(content string, pattern *regexp.Regexp) string {
	section := extractSection(content, pattern)
	for _, line := range strings.Split(section, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "|") {
			continue
		}
		return trimmed
	}
	return ""
}

func extractSection(content string, pattern *regexp.Regexp) string {
	loc := pattern.FindStringIndex(content)
	if loc == nil {
		return ""
	}
	rest := content[loc[1]:]
	next := regexp.MustCompile(`(?m)^#+\s+`).FindStringIndex(rest)
	if next == nil {
		return rest
	}
	return rest[:next[0]]
}

func parseTableSection(content string, pattern *regexp.Regexp) []Parameter {
	section := extractSection(content, pattern)
	if section == "" {
		return nil
	}
	var items []Parameter
	for _, line := range strings.Split(section, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "|") {
			continue
		}
		cells := splitMarkdownRow(trimmed)
		if len(cells) < 3 {
			continue
		}
		if isMarkdownSeparator(cells) || strings.Contains(cells[0], "字段") {
			continue
		}
		name, required := normalizeParameterName(cells[0])
		if name == "" {
			continue
		}
		items = append(items, Parameter{
			Name:        name,
			Type:        normalizeType(cells[1]),
			Description: strings.TrimSpace(strings.Join(cells[2:], " ")),
			Required:    required,
		})
	}
	return dedupeParameters(items)
}

func splitMarkdownRow(line string) []string {
	trimmed := strings.TrimSpace(strings.Trim(line, "|"))
	parts := strings.Split(trimmed, "|")
	cells := make([]string, 0, len(parts))
	for _, part := range parts {
		cells = append(cells, strings.TrimSpace(strings.ReplaceAll(part, "\u00a0", " ")))
	}
	return cells
}

func isMarkdownSeparator(cells []string) bool {
	for _, cell := range cells {
		cell = strings.TrimSpace(strings.ReplaceAll(cell, "-", ""))
		if cell != "" {
			return false
		}
	}
	return true
}

func normalizeParameterName(raw string) (string, bool) {
	raw = strings.ReplaceAll(raw, "\u00a0", " ")
	raw = strings.TrimSpace(raw)
	required := strings.Contains(raw, "必填")
	raw = strings.ReplaceAll(raw, "必填", "")
	raw = strings.ReplaceAll(raw, "（必填）", "")
	raw = strings.ReplaceAll(raw, "(必填)", "")
	raw = strings.TrimSpace(raw)
	return raw, required
}

func normalizeType(raw string) string {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(v, "[]"), strings.Contains(v, "list"):
		return "array"
	case strings.Contains(v, "json"), strings.Contains(v, "object"):
		return "object"
	case strings.Contains(v, "bool"):
		return "boolean"
	case strings.Contains(v, "int"), strings.Contains(v, "long"), strings.Contains(v, "number"):
		return "number"
	default:
		return "string"
	}
}

func dedupeParameters(items []Parameter) []Parameter {
	seen := map[string]Parameter{}
	order := []string{}
	for _, item := range items {
		if item.Name == "" {
			continue
		}
		if _, ok := seen[item.Name]; !ok {
			order = append(order, item.Name)
		}
		seen[item.Name] = item
	}
	out := make([]Parameter, 0, len(order))
	for _, name := range order {
		out = append(out, seen[name])
	}
	return out
}

func hasHeader(headers []Parameter, name string) bool {
	for _, item := range headers {
		if strings.EqualFold(strings.TrimSpace(item.Name), name) {
			return true
		}
	}
	return false
}

func detectContentType(headers []Parameter, method string) string {
	for _, item := range headers {
		if strings.EqualFold(strings.TrimSpace(item.Name), "Content-Type") {
			desc := strings.ToLower(item.Description)
			if strings.Contains(desc, "application/json") {
				return "application/json"
			}
		}
	}
	if method == http.MethodPost || method == http.MethodPut || method == http.MethodPatch {
		return "application/json"
	}
	return ""
}

func buildInputSchema(spec ToolSpec) map[string]any {
	properties := map[string]any{}
	required := make([]string, 0)
	for _, param := range spec.Params {
		if isCredentialParameter(param.Name) {
			continue
		}
		property := map[string]any{
			"type":        param.Type,
			"description": param.Description,
		}
		if param.Type == "array" {
			property["items"] = map[string]any{"type": "string"}
		}
		properties[param.Name] = property
		if param.Required {
			required = append(required, param.Name)
		}
	}
	sort.Strings(required)
	schema := map[string]any{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": true,
		"description":          buildToolDescription(spec),
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	schema["x-provider"] = spec.Provider
	schema["x-endpoint"] = spec.Endpoint
	schema["x-method"] = spec.Method
	schema["x-doc-path"] = spec.DocPath
	schema["x-hidden-credential-params"] = []string{"access_token", "app_id", "secret"}
	return schema
}

func buildToolDescription(spec ToolSpec) string {
	parts := []string{spec.Title}
	if spec.Description != "" {
		parts = append(parts, spec.Description)
	}
	parts = append(parts, fmt.Sprintf("[%s %s]", spec.Method, spec.Endpoint))
	parts = append(parts, "文档: "+spec.DocPath)
	return strings.Join(parts, " ")
}

func buildToolName(provider, endpoint, docPath string) string {
	parts := []string{provider}
	parsed, err := url.Parse(endpoint)
	if err == nil {
		host := sanitizeToolSegment(parsed.Host)
		if host != "" {
			parts = append(parts, host)
		}
		if parsed.Path != "" {
			for _, segment := range strings.Split(parsed.Path, "/") {
				segment = sanitizeToolSegment(segment)
				if segment == "" {
					continue
				}
				parts = append(parts, segment)
			}
		}
	} else {
		for _, segment := range strings.Split(endpoint, "/") {
			segment = sanitizeToolSegment(segment)
			if segment == "" {
				continue
			}
			parts = append(parts, segment)
		}
	}
	parts = append(parts, shortDocHash(docPath))
	return strings.Join(parts, "_")
}

func shortDocHash(docPath string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(filepath.ToSlash(docPath)))
	return fmt.Sprintf("doc_%08x", h.Sum32())
}

func sanitizeToolSegment(v string) string {
	v = strings.TrimSpace(strings.ToLower(v))
	v = strings.ReplaceAll(v, ".", "_")
	v = strings.ReplaceAll(v, "-", "_")
	v = strings.ReplaceAll(v, " ", "_")
	var b strings.Builder
	lastUnderscore := false
	for _, r := range v {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
			if r == '_' {
				if lastUnderscore {
					continue
				}
				lastUnderscore = true
			} else {
				lastUnderscore = false
			}
			b.WriteRune(r)
		}
	}
	return strings.Trim(b.String(), "_")
}

func detectProvider(rel string) string {
	if strings.Contains(rel, "巨量引擎-巨量营销-全部接口") {
		return "ad"
	}
	if strings.Contains(rel, "巨量引擎-巨量千川-全部接口") {
		return "qianchuan"
	}
	return ""
}

func isReportSyncCandidate(spec ToolSpec) bool {
	docPath := filepath.ToSlash(strings.TrimSpace(spec.DocPath))

	// 硬编码的本地报表工具总是候选项
	if strings.HasPrefix(docPath, "internal/") {
		return true
	}

	if !isReportScopeDocPath(docPath) {
		return false
	}
	if isReportMetadataDoc(spec.Title) || isReportAsyncTaskDoc(spec.Title) {
		return false
	}
	title := strings.TrimSpace(spec.Title)
	if title == "" {
		return false
	}
	return isReportPrimaryDataDoc(title) || isReportDependencyDetailDoc(title)
}

func isReportScopeDocPath(docPath string) bool {
	prefixes := []string{
		"巨量引擎-巨量千川-全部接口/数据报表/",
		"巨量引擎-巨量营销-全部接口/数据报表/",
	}
	for _, prefix := range prefixes {
		if strings.HasPrefix(docPath, prefix) {
			return true
		}
	}
	return false
}

func isReportMetadataDoc(title string) bool {
	title = strings.TrimSpace(title)
	metadataKeywords := []string{"可用指标和维度", "可用维度和指标", "枚举", "字典", "说明"}
	for _, keyword := range metadataKeywords {
		if strings.Contains(title, keyword) {
			return true
		}
	}
	return false
}

func isReportAsyncTaskDoc(title string) bool {
	title = strings.TrimSpace(title)
	keywords := []string{"下载任务", "导出任务"}
	for _, keyword := range keywords {
		if strings.Contains(title, keyword) {
			return true
		}
	}
	return false
}

func isReportPrimaryDataDoc(title string) bool {
	title = strings.TrimSpace(title)
	keywords := []string{"报表", "数据", "洞察", "表现", "分析"}
	for _, keyword := range keywords {
		if strings.Contains(title, keyword) {
			return true
		}
	}
	return false
}

func isReportDependencyDetailDoc(title string) bool {
	title = strings.TrimSpace(title)
	keywords := []string{"详情", "列表"}
	for _, keyword := range keywords {
		if strings.Contains(title, keyword) {
			return true
		}
	}
	return false
}

func specsByName(items []ToolSpec) map[string]ToolSpec {
	out := make(map[string]ToolSpec, len(items))
	for _, item := range items {
		out[item.Name] = item
	}
	return out
}

func cloneMap(in map[string]any) map[string]any {
	if in == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func applyCredentialDefaults(args map[string]any, spec ToolSpec, cred model.OceanEngineOAuthCredential) {
	if _, ok := args["access_token"]; !ok && strings.TrimSpace(cred.AccessToken) != "" {
		if hasParam(spec.Params, "access_token") {
			args["access_token"] = cred.AccessToken
		}
	}
	if _, ok := args["app_id"]; !ok && strings.TrimSpace(cred.AppID) != "" {
		if hasParam(spec.Params, "app_id") {
			args["app_id"] = cred.AppID
		}
	}
	if _, ok := args["secret"]; !ok && strings.TrimSpace(cred.Secret) != "" {
		if hasParam(spec.Params, "secret") {
			args["secret"] = cred.Secret
		}
	}
}

func hasParam(params []Parameter, name string) bool {
	for _, item := range params {
		if item.Name == name {
			return true
		}
	}
	return false
}

func isCredentialParameter(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "access_token", "app_id", "secret":
		return true
	default:
		return false
	}
}

func encodeArgumentValue(v any) string {
	switch vv := v.(type) {
	case string:
		return vv
	case fmt.Stringer:
		return vv.String()
	case float64, float32, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, bool:
		return fmt.Sprint(v)
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprint(v)
		}
		return string(b)
	}
}

func formatJSON(payload []byte) string {
	var out bytes.Buffer
	if err := json.Indent(&out, payload, "", "  "); err == nil {
		return out.String()
	}
	return string(payload)
}
