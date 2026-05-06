# Gin AI Starter

Gin AI Starter 是一个面向 AI Coding 的 Gin API 启动模板。

它不仅是一个简单的 Gin 后端项目，还内置了可运行的业务 Demo、本地 Docker Compose 开发环境，以及适合 Cursor、Claude Code、Codex 等 AI 编程工具读取的项目上下文文件，帮助 AI 更稳定、更规范地生成代码。

## 项目定位

这个项目的目标是提供一个简单、清晰、可运行、AI 友好的 Gin 后端模板。

适合用于：

- 快速启动一个 Gin API 项目
- 学习 Gin 后端项目的基础结构
- 演示用户注册、登录、JWT 鉴权等常见功能
- 作为 Cursor / Claude Code / Codex 的 AI Coding 示例项目
- 沉淀 Go 后端项目的工程规范和上下文规则

## 初版目录结构（可迭代）

```text
gin-ai-starter/
├── doc/
│   ├── framework-design.md          # 本文件：高层结构与约定
│   └── framework-design-detail.md   # 安全/API/配置等细化设计
├── infra/
│   ├── docker-compose.yml           # 本地 Postgres / Redis / Kafka
│   └── deploy/
│       └── rundev.sh                # 仅启动本机 Go API（依赖需已就绪）
└── framework/
    ├── go.mod
    ├── go.sum
    ├── cmd/
    │   └── server/
    │       └── main.go
    ├── internal/
    │   ├── appctx/        # 请求级外依赖（DB、Redis、Config…）
    │   ├── bootstrap/
    │   ├── config/        # Load() 与 env 映射；`common_default.go` 集中**非环境变量**的默认常量（新增同类常量优先放此文件）
    │   ├── handler/       # Gin 路由注册；`user_handler.go` 为注册/登录/会话等用户相关 HTTP 处理
    │   ├── i18n/
    │   ├── middleware/
    │   ├── model/         # 与 migrations 表一一对应的持久化模型（见下节）
    │   └── repository/    # 基于 model 的 SQL 访问（按表或聚合根分包，如 user.go）
    ├── pkg/
    │   ├── email/         # 发信抽象（dev 日志模式等）
    │   ├── httputil/      # JSON 响应封装
    │   ├── jwtaccess/     # JWT 签发与校验（HS256）
    │   └── mq/            # 消息总线抽象（Publisher）；`mq/kafka/` 为 Kafka 实现
    ├── prompt/
    │   ├── templates/
    │   │   ├── chat/
    │   │   └── summary/
    │   └── embed.go
    └── migrations/
```

说明：

- `infra/` 放本地开发依赖（PostgreSQL、Redis、Kafka）的 Compose 配置。
- `framework/` 作为 Go module 根目录，承载业务代码。
- `cmd/server` 是服务启动入口。
- `internal/` 按职责分包；**细化安全与接口约定以 `doc/framework-design-detail.md` 为准**。
- `internal/config/common_default.go`：**不写进 `.env` 的默认常量**（固定阈值、计时对齐用字符串等）统一放这里，避免散落在 handler / middleware；需要按环境可调时再改为 env 并迁入 `config.go` 的 `Load()`。
- `pkg/` 放可跨模块复用、**也可被本仓库外 import** 的库代码（`email` / `httputil` / `jwtaccess` / `mq` 等）；用户注册/登录等 HTTP 处理放在 `internal/handler`（如 `user_handler.go`）。
- `prompt` 是一级重要目录，独立于 `pkg`；`prompt/templates` 放模版文件，`prompt/embed.go` 使用 Go `embed` 在构建时打包模版。
- `migrations/` 放数据库结构迁移脚本；**新增表或列时须同步更新 `internal/model` 下对应文件**。

## `internal/model` 约定（表 → Go 类型）

目标：**PostgreSQL 里每一张业务表，在 `framework/internal/model` 下都有对应的 Go 结构体**，便于 `sqlx` / `pgx` 扫描、文档化字段与迁移对齐。

约定细则：

1. **文件命名**：一张表一个文件；表名 `users` → `user.go`（单数），包名统一 `model`。
2. **类型命名**：表 `users` → 导出类型 `User`；若将来有 `user_sessions` 等多词表名，可用 `UserSession` 等可读形式，文件名仍建议 `user_session.go`。
3. **`db` struct tag**：与 **PostgreSQL 列名**一致，使用 **snake_case**（与迁移脚本中列名一致），便于 `sqlx` `StructScan` / `Get`。
4. **可空列**：使用 `database/sql` 的 `NullString`、`NullTime` 等；非空列用普通 `string`、`time.Time`、`int64` 等。
5. **枚举 / 状态**：在 model 包内用 `const` 给出与 `COMMENT ON COLUMN` / 设计文档一致的常量（如 `UserStatusActive`）。
6. **变更流程**：`migrations/*.sql` 变更 → 更新对应 `model/*.go` → 更新 `framework-design-detail.md` 如涉及行为；必要时再改 `repository` / `handler` 中用户相关逻辑。

当前已落库的表与模型文件：

| 迁移 | 表 | Model |
|------|----|--------|
| `0001_create_users` + `0002_users_token_version` | `users` | `internal/model/user.go` → `User` |

后续每新增一张表，应同时增加 `migrations/00xx_*.sql` 与 `internal/model/<表>.go`。

## `repository` / `service`（可选分层）

用户相关 SQL 经 `internal/repository` 访问；若项目变大，可再拆：

- `internal/service/*`：用例与领域规则，调用 repository。

本文件中的目录树**不强制**已存在 `service/` 目录；引入时按上表扩展即可。
