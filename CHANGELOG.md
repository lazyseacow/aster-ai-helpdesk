# Changelog

本项目遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/) 的结构，历史生产审计、发布说明与验证证据见 [docs/archive/README.md](docs/archive/README.md)。

## [1.1.3] - 2026-12-18

按用户要求移除企业 IM 供应商专用对接，清理代码、依赖、配置与前端入口；保留通用 `email/im/webhook` 签名渠道（外部网关适配）。仓库远端分支已整理为仅 `main`，Dependabot 改为按月分组/限额。

### Removed

- 渠道类型 `dingtalk` / `feishu` / `wecom` 及其管理端选项、API 字段与校验。
- 企业 IM 机器人 Webhook 专用出站格式/加签、飞书/钉钉/企微原生入站回调路由与加密验签、官方 SDK WebSocket/Stream 长连接管理器。
- 相关 Go 依赖：`open-dingtalk/dingtalk-stream-sdk-go`、`larksuite/oapi-sdk-go/v3`、`go-sphere/wecom-aibot-go-sdk` 及其传递依赖。
- 前端企业 IM 专用的 Secret/Verify Token/Encrypt Key/CorpID/连接模式输入。
- 相关专用 E2E 脚本、CI 步骤与文档；历史发布说明（v1.1.1/v1.1.2）保留为发布历史。

### Changed

- 迁移 `016_remove_im_provider_adapters.sql` 删除 `dingtalk/feishu/wecom` 渠道记录与 `connection_mode/provider_*` 列/约束，恢复 `channel_type IN ('email','im','webhook')`。
- 通用签名入站 `/api/channels/inbound/{id}`、回复 outbox/`reply_url` 与 `CHANNEL_REPLY_ALLOW_PRIVATE_ADDRESSES`/`CHANNEL_OUTBOX_POLL_INTERVAL_SECONDS` 保留。
- 渠道管理 UI 只保留 邮件/企业 IM/Webhook 网关 + 可选回复回调 URL。

## [1.1.2] - 2026-12-18

这是 Aster 五项生产改造、企业 IM 原生入站回调与官方 SDK WebSocket/Stream 长连接的整合版本，已推送至 `https://github.com/lazyseacow/aster-ai-helpdesk`；远端 CI 记录见 `docs/archive/evidence/remote-ci-v1.1.2.md`，历史记录见 [remote-ci-v1.1.1.md](docs/archive/evidence/remote-ci-v1.1.1.md) / [remote-ci-v1.1.0.md](docs/archive/evidence/remote-ci-v1.1.0.md)。升级前请先备份并阅读 [RELEASE_NOTES_v1.1.2.md](docs/archive/releases/RELEASE_NOTES_v1.1.2.md)。

### Added

- **多工作区隔离**：`workspaces`、19 张业务表 `workspace_id`、FORCE RLS、非 superuser `aster_app`、工作区化唯一约束；JWT/session workspace claim；工作区创建 API；`/api/meta?workspace=`；问答缓存、索引锁、Qdrant payload/filter、realtime topic、presence key、FAQ/Webhook worker 全工作区化。
- **来源文档与 chunk 引用**：文本文档与 SSRF-safe 静态网页导入、分块预览、草稿/新版本、审核发布、过期/过短/重复/相似提示、FAQ chunk 回溯与引用卡片。
- **数据生命周期**：异步账号导出任务、24 小时产物与 10 分钟下载令牌；法律保留（会话/审计）；`aster-retention` dry-run/分批清理 CLI；保留期与外部副本删除流程文档。
- **可观测性**：持久化消息用量/成本/阶段耗时、usage API/页面、真实 p95 直方图、队列积压 gauge、Prometheus 规则、Alertmanager 通知演练。
- **人工协作与 SLA**：团队/成员、工单团队/个人分配、默认 SLA 首响/解决时限、动态逾期标记、`sla.breached` Webhook 通知与每阶段去重。
- **外部渠道入站与回复**：`email` / `im` / `webhook` 网关签名入站、±5 分钟时间戳窗口、HMAC 校验、外部消息 ID 幂等、外部发件人/会话映射、入站即进入人工队列；可选 `reply_url` 将人工回复经持久化 outbox 异步签名回调网关（退避重试、去重）；`dingtalk` / `feishu` / `wecom` 官方群机器人 Webhook 文本发送与钉钉/飞书加签。
- **官方 IM SDK 长连接**：渠道 `connection_mode=stream` 时，服务端按渠道凭据启动长连接客户端：钉钉官方 `open-dingtalk/dingtalk-stream-sdk-go`、飞书官方 `larksuite/oapi-sdk-go/v3/ws`、企微智能机器人 `go-sphere/wecom-aibot-go-sdk`（官方 Node SDK 的 Go 复刻）；自动重连/增删渠道对账，收到文本消息统一进入外部渠道会话/人工队列。
- **发布工程**：`VERSION`、`/api/version` 构建信息、Docker build args、Go 覆盖率门禁（≥20%）、PR/Issue 模板、tag 发布 workflow、`docs/archive/releases/RELEASE_NOTES_v1.1.0.md`。

### Changed

- Webhook 支持事件新增 `sla.breached`；管理端 HandoffsPage 展示团队与 SLA 逾期；客户导出前端改为异步任务轮询后凭短时令牌下载。
- 客户与管理员登录/注册表单新增工作区 slug 输入并记住选择；公开 `/api/meta` 按所选工作区加载画像（切换需重新登录/重新加载）。
- 备份恢复演练扩展到 30 张表，包含工作区、异步导出、团队/SLA、渠道绑定/映射/outbox。

### Security

- 工作区 RLS 在非 superuser 角色上强制；应用不能以 superuser 连接绕过隔离。
- 渠道入站使用常量时间 HMAC 比较、时间戳防重放、1 MiB 请求体上限；导出令牌只存哈希、`Cache-Control: no-store`。
- 法律保留阻止客户删除会话/注销账号与保留期清理。

### Known limitations

- 钉钉/飞书/企微支持官方群机器人 Webhook 文本发送与加签，以及飞书加密事件/URL challenge、钉钉 outgoing、企微 AES XML/echostr 原生 HTTP 回调入站；官方 SDK 长连接、附件/富文本/卡片与投递回执未实现。
- SLA 通知仅到 Webhook outbox，没有自动升级、邮件/IM 直发、预警阈值或 `aster_sla_*` 指标。
- 导出 payload 存 PostgreSQL JSONB，尚未对象存储/分片流式；worker 多副本大 backlog 未压测。
- 前端登录/注册表单已支持工作区 slug 并记忆选择；管理端「集成与 API」可管理入站渠道，「团队与审计」可管理团队/成员与默认 SLA；尚无顶栏工作区切换器与租户配额；每个用户仍属单一工作区。
- 远端 GitHub Actions 未实跑（工作树无 remote/未推送）；`go test -race` 仅在 CI 配置、未在本机验证（无 gcc）。

## Earlier increments

第 1–4 轮的引用证据门禁、画像版本/回滚、FAQ 有效期与来源 URL、备份恢复演练基础、可观测性持久化等增量记录见 [docs/archive/audits/](docs/archive/audits/) 与 [docs/archive/evidence/](docs/archive/evidence/)。
