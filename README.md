# MCP Platform - 巨量引擎广告数据聚合平台

基于 Model Context Protocol (MCP) 的巨量引擎广告数据聚合与管理平台，支持巨量营销（AD）和巨量千川（Qianchuan）双平台数据同步、自定义报表查询和飞鱼线索管理。

## 核心功能

### 🔐 统一授权管理
- OAuth 2.0 授权流程
- 多账户授权支持
- Access Token 自动刷新
- 企业版 BP 工作台支持

### 📊 自动报表同步
- **巨量千川自定义报表**：按数据主题自动同步，支持全量维度组合查询
- **巨量营销自定义报表**：按数据主题自动同步，支持冲突指标自动降级重试
- **飞鱼线索管理**：近 22 个月线索数据全量同步，自动分页抓取

### 🗄️ 结构化数据存储
- MySQL 持久化存储
- 动态表结构生成（按报表主题自动创建字段）
- 独立飞鱼线索表 `marketing_feiyu_leads`
- ClickHouse 数据仓库支持（可选）

### 🤖 AI 驱动的工具调用
- 集成 DeepSeek AI 模型
- MCP Server 协议支持
- 模糊工具名匹配（容错 AI 简化调用）
- HTTP 请求/响应观测

### 🎛️ 管理后台
- Vue 3 + TypeScript 前端
- 报表同步任务管理
- 实时同步日志流
- OAuth 授权配置

## 快速启动

### 前置要求
- Go 1.21+
- Node.js 18+
- Docker & Docker Compose（用于依赖服务）

### 1. 启动依赖服务
```bash
# Windows
scripts\start-all.bat

# Linux/macOS
docker-compose -f deploy/docker-compose.deps.yml up -d
```

启动 MySQL（3306）、Redis（6379）、ClickHouse（8123）。

### 2. 配置环境变量
创建 `.env` 文件：
```env
# 巨量引擎应用凭证
OCEANENGINE_AD_APP_ID=your_ad_app_id
OCEANENGINE_AD_APP_SECRET=your_ad_app_secret
OCEANENGINE_QIANCHUAN_APP_ID=your_qianchuan_app_id
OCEANENGINE_QIANCHUAN_APP_SECRET=your_qianchuan_app_secret

# DeepSeek AI（可选）
DEEPSEEK_API_KEY=your_deepseek_api_key

# 数据库连接
MYSQL_DSN=root:password@tcp(localhost:3306)/mcp_platform?parseTime=true
REDIS_ADDR=localhost:6379
CLICKHOUSE_DSN=http://localhost:8123
```

### 3. 初始化数据库
```bash
# 自动执行 deploy/mysql/001_init.sql
go run cmd/gateway/main.go
```

### 4. 启动网关服务
```bash
# Windows
scripts\run-gateway.bat

# 直接运行
go run cmd/gateway/main.go
```

服务默认监听 `http://localhost:8080`。

### 5. 启动前端（可选）
```bash
# Windows
scripts\run-web.bat

# 手动启动
cd web/admin-web
pnpm install
pnpm dev
```

前端访问 `http://localhost:5173`。

## 架构概览

```
┌─────────────────────────────────────────────────────────────┐
│                         Admin Web UI                        │
│                    (Vue 3 + TypeScript)                     │
└─────────────────────────────────────────────────────────────┘
                              ▼
┌─────────────────────────────────────────────────────────────┐
│                      Gateway Server                         │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐     │
│  │ OAuth Handler│  │ Report Sync  │  │ AI Chat API  │     │
│  └──────────────┘  └──────────────┘  └──────────────┘     │
└─────────────────────────────────────────────────────────────┘
                              ▼
┌─────────────────────────────────────────────────────────────┐
│                      Local MCP Tools                        │
│  ┌──────────────────────────────────────────────────────┐  │
│  │ qianchuan_custom_report_by_topic                     │  │
│  │ ad_custom_report_by_topic                            │  │
│  │ ad_feiyu_leads_sync                                  │  │
│  │ + 200+ 自动扫描 API 工具                              │  │
│  └──────────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────────────┘
                              ▼
┌─────────────────────────────────────────────────────────────┐
│                    Ocean Engine API                         │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐     │
│  │ 巨量营销 AD  │  │ 巨量千川     │  │ 飞鱼线索     │     │
│  └──────────────┘  └──────────────┘  └──────────────┘     │
└─────────────────────────────────────────────────────────────┘
                              ▼
┌─────────────────────────────────────────────────────────────┐
│                    Persistent Storage                       │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐     │
│  │ MySQL        │  │ Redis        │  │ ClickHouse   │     │
│  └──────────────┘  └──────────────┘  └──────────────┘     │
└─────────────────────────────────────────────────────────────┘
```

## 技术栈

### 后端
- **Go 1.21+**：高性能并发处理
- **Gin**：HTTP 路由框架
- **GORM**：ORM 与数据库迁移
- **巨量引擎 OpenAPI SDK**：官方 Go SDK 支持

### 前端
- **Vue 3**：渐进式 JavaScript 框架
- **TypeScript**：类型安全
- **Vite**：快速构建工具

### 数据存储
- **MySQL 8.0+**：结构化数据存储
- **Redis**：缓存与会话管理
- **ClickHouse**（可选）：分析型数据仓库

### AI & MCP
- **DeepSeek API**：大语言模型
- **Model Context Protocol**：工具调用协议

## 目录结构

```
mcp-platform/
├── cmd/                    # 可执行程序入口
│   ├── gateway/           # 网关服务
│   ├── mock-mcp/          # MCP 协议测试服务
│   └── export-tools/      # 工具导出命令
├── internal/              # 内部业务逻辑
│   ├── admin/            # 管理后台逻辑
│   ├── gateway/          # 网关路由
│   ├── localtools/       # 本地 MCP 工具实现
│   ├── proxy/            # 数据仓储层
│   ├── model/            # 数据模型
│   └── ai/               # AI 集成
├── pkg/                   # 公共包
│   ├── mcpproto/         # MCP 协议定义
│   ├── config/           # 配置管理
│   └── middleware/       # 中间件
├── deploy/                # 部署配置
│   ├── mysql/            # MySQL 初始化脚本
│   ├── clickhouse/       # ClickHouse DDL
│   └── docker-compose.*.yml
├── web/                   # 前端项目
│   └── admin-web/        # 管理后台
├── scripts/               # 自动化脚本
└── README.md
```

## 核心模块说明

### 报表同步流程
1. **工具注册**：`internal/localtools/service.go` 加载报表同步工具
2. **授权展开**：自动获取所有已授权客户 ID
3. **配置查询**：调用 `/report/custom/config/` 获取可用维度和指标
4. **分页拉取**：按维度组合逐个拉取报表数据
5. **冲突处理**：遇到 `apiCode=40000` 时自动剔除冲突指标重试
6. **数据入库**：
   - 动态创建/扩展表结构（`qianchuan_report_{topic}`、`marketing_report_{topic}`）
   - 存储原始 JSON 和结构化字段
   - 按 `(advertiser_id, stat_datetime, dimension_values)` 去重

### 飞鱼线索同步
- **工具名**：`ad_feiyu_leads_sync`
- **时间窗**：当前时间向前 22 个月
- **分页**：`page_size=100`，自动抓取全部分页
- **入库表**：`marketing_feiyu_leads`
- **去重键**：`(advertiser_id, clue_id)`

### OAuth 授权流程
1. 前端跳转 `/admin/oceanengine/oauth/start?provider=ad`
2. 网关生成授权 URL 并重定向到巨量引擎
3. 用户授权后回调 `/admin/oceanengine/oauth/callback`
4. 网关用 `auth_code` 换取 `access_token` 和 `refresh_token`
5. 存储凭证到 `oceanengine_oauth_credentials` 表
6. 后台定时任务自动刷新 Token

## API 端点

### OAuth 授权
- `GET /admin/oceanengine/oauth/start?provider={ad|qianchuan}` - 开始授权
- `GET /admin/oceanengine/oauth/callback` - 授权回调
- `GET /admin/oceanengine/oauth/status` - 授权状态

### 报表同步
- `POST /admin/report-sync/run` - 执行同步任务
- `GET /admin/report-sync/run-stream` - SSE 实时日志流
- `GET /internal/report-sync` - 内部触发接口

### AI 对话
- `POST /admin/deepseek/chat` - DeepSeek 对话接口

## 测试

```bash
# 运行所有测试
go test ./...

# 运行特定模块测试
go test ./internal/localtools
go test ./internal/admin
go test ./internal/proxy

# 查看覆盖率
go test -cover ./...
```

## 部署

### Docker Compose 部署
```bash
# 构建镜像
docker-compose -f deploy/docker-compose.yml build

# 启动服务
docker-compose -f deploy/docker-compose.yml up -d
```

### 生产环境建议
- 使用外部 MySQL/Redis 集群
- 配置 HTTPS 证书
- 启用日志持久化
- 设置合理的 API 频控限制
- 定期备份数据库

## 常见问题

### Q: 报表同步失败提示 `apiCode=40000`？
A: 部分指标组合冲突，系统会自动剔除冲突指标重试。检查日志确认最终成功同步的指标列表。

### Q: OAuth 授权后无法获取数据？
A: 确认应用已在巨量引擎开发者平台配置正确的回调地址，且授权 scope 包含所需权限。

### Q: 飞鱼线索同步数据为空？
A: 确认授权账户已开通飞鱼线索管理功能，且近 22 个月内有线索数据。

### Q: 数据库连接失败？
A: 检查 `.env` 中的 `MYSQL_DSN` 配置，确保 MySQL 服务已启动且网络可达。

## 贡献指南

欢迎提交 Issue 和 Pull Request！

1. Fork 本仓库
2. 创建特性分支 (`git checkout -b feature/amazing-feature`)
3. 提交更改 (`git commit -m 'Add amazing feature'`)
4. 推送到分支 (`git push origin feature/amazing-feature`)
5. 提交 Pull Request

## 许可证

本项目仅供学习和研究使用。

## 联系方式

- Issues: [GitHub Issues](https://github.com/your-username/mcp-platform/issues)

---

**注意**：本项目需要有效的巨量引擎开发者账号和应用凭证才能正常使用。请遵守巨量引擎 API 使用规范和频控限制。
