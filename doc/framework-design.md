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
│   └── framework-design.md
├── infra/
│   └── docker-compose.yml
└── framework/
    ├── go.mod
    ├── go.sum
    ├── cmd/
    │   └── server/
    │       └── main.go
    ├── internal/
    │   ├── config/
    │   ├── handler/
    │   ├── middleware/
    │   ├── model/
    │   ├── repository/
    │   └── service/
    ├── pkg/
    ├── prompt/
    │   ├── templates/
    │   │   ├── chat/
    │   │   └── summary/
    │   └── embed.go
    └── migrations/
```

说明：

- `infra/` 放本地开发依赖（PostgreSQL、Redis）的 Compose 配置
- `framework/` 作为 Go module 根目录，承载业务代码
- `cmd/server` 是服务启动入口
- `internal` 按 config/handler/service/repository 等职责分层
- `pkg` 先保留为空目录，后续按复用能力再逐步引入内容
- `prompt` 是一级重要目录，独立于 `pkg`；`prompt/templates` 放模版文件，`prompt/embed.go` 使用 Go `embed` 在构建时打包模版
- `migrations` 放数据库结构迁移脚本