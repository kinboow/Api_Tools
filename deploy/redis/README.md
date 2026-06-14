# Redis 使用说明

当前阶段 Redis 已作为部署组件加入，用于后续承载：

- MCP Session 映射
- 上游工具列表缓存
- API Key / Token 缓存
- 限流计数器
- 幂等键
- Redis Stream 日志队列

当前代码中 MySQL 已作为主业务库接入，Redis 先作为配置与部署占位，后续会在 Gateway 中接入 Session、限流和缓存逻辑。
