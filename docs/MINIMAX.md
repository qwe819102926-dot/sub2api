# MiniMax 接入

在管理后台创建账号时选择 **MiniMax**，填写 API Key，并选择按量付费或 Coding Plan。支持 Chat Completions、Anthropic Messages、Responses，以及按入站协议选择端点的自适应模式。

| 站点 | Chat / Responses 基址 | Anthropic 基址 |
| --- | --- | --- |
| 国内 | `https://api.minimaxi.com/v1` | `https://api.minimaxi.com/anthropic` |
| 国际 | `https://api.minimax.io/v1` | `https://api.minimax.io/anthropic` |

创建 MiniMax 分组并关联账号后即可分发密钥。Composite 分组也可把模型路由到 MiniMax；密钥使用说明提供 Claude Code、Codex 和 OpenCode 配置。

Coding Plan 使用官方只读额度接口，展示 5 小时窗口，以及上游启用时的每周窗口。额度达到系统或账号设置的停调阈值后暂停调度，窗口重置后恢复。账号阈值关闭表示跟随系统设置，设为 100 表示禁用该账号的自动停调。

按量付费账号支持推理转发；MiniMax 没有接入公开余额查询接口，因此不提供按量余额监控。自定义中转端点支持转发，但不向 MiniMax 官方查询其套餐额度。开启出站域名白名单的部署须允许实际使用的官方域名。

本次移植官方 MiniMax 功能及额度、监控、调度快照、原生 Responses 生图工具隔离和账号阈值入口的后续修复。为兼容本分支的既有迁移，新增迁移使用 `261_add_minimax_platform.sql`，不修改已发布的迁移文件。
