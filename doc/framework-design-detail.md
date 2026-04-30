# Framework 详细开发计划（v0）

## 1. 总体原则

目标：在不引入 IoC 框架的前提下，采用“启动期初始化资源、运行期直接复用”的方式，减少每次请求的资源准备开销。

结论：可以做，而且很适合当前阶段。但需要明确区分两类上下文：

- 应用级上下文（全局共享，进程生命周期）
- 请求级上下文（每次请求独立）

## 2. 上下文分层设计

### 2.1 应用级上下文（AppContext）

`AppContext` 由 `main` 在启动时构建并注入到各层（handler/service/repository）。

建议包含：

- `BaseCtx`：进程级 `context.Context`（用于优雅退出、后台任务控制）
- `Config`：全局配置对象（环境变量解析结果）
- `DB`：PostgreSQL 连接池（`*sql.DB` 或 `*gorm.DB`）
- `Redis`：Redis 客户端（如 `*redis.Client`）
- `Logger`：统一日志对象（后续可替换为 zap/slog）
- `NowFn`（可选）：时间函数注入，方便测试

说明：这些资源都适合“用空间换时间”，在启动时初始化一次，失败就 fail fast。

### 2.2 请求级上下文（RequestContext）

请求级数据不进入全局 `AppContext`，由中间件在每个请求中设置。

建议包含：

- `uid`（登录用户 ID）
- `request_id`
- trace/span 信息（后续接可观测性时扩展）

结论：`uid` 不应放进全局大 context；应放在 `gin.Context` 或从 `r.Context()` 派生的 request context 中。

## 3. Handler 封装方式

建议使用依赖注入式 Handler：

- 定义 `type Handler struct { app *AppContext }`
- 提供 `func NewHandler(app *AppContext) *Handler`
- 路由注册阶段把 `Handler` 实例挂载到路由

这样可以做到：

- 所有 handler 共享启动期初始化资源
- 依赖显式，代码可测
- 不需要 IoC 容器也能清晰组织依赖

## 4. main 进程启动顺序（建议）

1. 读取并校验配置（Config）
2. 初始化日志（Logger）
3. 初始化 PostgreSQL 连接并 ping
4. 初始化 Redis 连接并 ping
5. 创建 `BaseCtx`（支持 signal cancel）
6. 组装 `AppContext`
7. 构建 Router、Middleware、Handler
8. 启动 HTTP Server
9. 监听退出信号，执行优雅关停（HTTP shutdown + DB/Redis close）

## 5. 当前阶段可接受的取舍

- 先不引入 IoC：可接受
- 先用手工注入依赖：推荐
- 先集中在 `main` 做资源装配：可接受

后续复杂度上来后再演进：

- `bootstrap`/`wire` 分层
- 按模块拆分 provider
- 引入配置热更新或更细粒度生命周期管理

## 6. 立即落地任务（下一步）

1. 在 `framework/internal` 新增 `appctx`（或 `bootstrap`）包定义 `AppContext`
2. 在 `config` 增加 PG/Redis 配置项
3. 在 `main` 中接入 PG/Redis 初始化和健康检查
4. 增加鉴权中间件：把 `uid` 写入请求上下文
5. 提供读取 `uid` 的 helper，供 handler/service 使用

## 7. 中间件与基础组件选型（当前结论）

- PostgreSQL：`sqlx` + `pgx/v5/stdlib`
- Redis：`github.com/redis/go-redis/v9`
- Kafka：`github.com/segmentio/kafka-go`

消息队列抽象策略：

- 在 `internal/mq` 定义业务语义接口 `Publisher`
- 在 `pkg/mq/kafka` 实现 Kafka 适配
- 后续上阿里云 RocketMQ 时，新增 `pkg/mq/rocketmq` 适配，不改业务层调用

## 8. 模块依赖最小化原则（新增）

为降低耦合与后续替换成本，框架按“能力下沉、编排上浮”的原则组织依赖：

- `pkg/*` 负责复杂基础能力实现（如 PG/Redis/Kafka 客户端细节）
- `internal/bootstrap` 只做初始化编排，不承载底层实现细节
- `main` 负责启动时参数收集与生命周期管理（如 CPU core 数、signal、shutdown）

实践示例（PostgreSQL）：

- 由 `main` 获取 CPU core 数并放入 `AppContext`
- `bootstrap.InitPostgres` 只转发配置参数，不再持有或构造底层复杂配置结构体
- `pkg/db/postgres.Open(...)` 接收显式参数并完成连接池计算（按核数缩放）

收益：

- 减少 `bootstrap` 与 `pkg` 的结构体级双向耦合
- 降低模块间隐式依赖，参数边界清晰
- 后续替换实现（如连接池策略、驱动版本）时对上层影响更小
