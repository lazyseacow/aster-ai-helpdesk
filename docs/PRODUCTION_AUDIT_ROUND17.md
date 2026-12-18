# 第十七轮增量：官方 IM SDK WebSocket/Stream 长连接与仓库分支清理

日期：2026-12-18。本轮完成两项用户要求：1）钉钉/飞书/企微官方 SDK（或官方协议的 Go 实现）WebSocket/Stream 长连接入站；2）关闭并删除全部历史 Dependabot 分支/PR，远端只保留 `main`，并收紧 Dependabot 策略。

## 1. 官方 SDK 长连接

- 新迁移 `015_im_stream_mode.sql`：`channel_integrations` 增 `connection_mode`（`http`/`stream`，默认 http）与 `provider_app_id`；stream 模式凭据为 `provider_app_id` + `provider_secret`。
- 管理 API/UI：`POST /api/admin/channels` 支持 `connection_mode`、`provider_app_id`；钉钉/飞书/企微类型下可选择「WebSocket/Stream 长连接」，填写 AppID/ClientID/BotID、Secret（provider_secret）与可选 Verify/Encrypt/CorpID。stream 模式必填 AppID+Secret，不要求 HTTP 回调/群机器人 URL（`reply_url` 仍用于回复出站，可选）。
- 长连接管理器 `channel_stream_manager`（`channel_stream.go`）：
  - 由 `convHandler.StartChannelStreamWorkers` 启动，按 `CHANNEL_STREAM_RECONCILE_SECONDS`（默认 15）遍历 `connection_mode='stream'` 的启用渠道；
  - 以 `channel_type + app_id + secret` 指纹判断变化，新增/变更启动 goroutine，删除/停用/变更取消旧连接并重连；
  - 三类客户端：
    - **钉钉**：官方 `github.com/open-dingtalk/dingtalk-stream-sdk-go v0.9.1`，`NewStreamClient(WithAppCredential(...), WithAutoReconnect(true))`，`RegisterChatBotCallbackRouter` 接收 ChatBot 文本消息；
    - **飞书**：官方 `github.com/larksuite/oapi-sdk-go/v3 v3.14.0` 的 `ws.NewClient(appID, appSecret, WithEventHandler(dispatcher), WithAutoReconnect(true))`，`OnP2MessageReceiveV1` 领取 `im.message.receive_v1`；
    - **企微**：`github.com/go-sphere/wecom-aibot-go-sdk v1.0.4`（官方 `WecomTeam/aibot-node-sdk` 的 Go 复刻，非腾讯官方 Go 包），`WSClientOptions{BotID, Secret, MaxReconnectAttempts:-1}` + `OnMessageText`。
  - 收到的文本消息统一转换为 `ChannelInboundInput`，调用现有 `IngestChannelMessage`（外部身份/线程映射、消息 ID 幂等、人工工单/SLA）；入站后进入人工队列，不自动 AI 回复。
- 依赖：新增上述 3 个 Go 模块；企微 SDK 固定 v1.0.4 以保持 `go 1.25.0`（v1.0.5+ 要求 Go 1.26.8），未升级项目 Go 版本。
- 边界：长连接仅用于**入站收消息**；人工回复仍通过 `reply_url` + `channel_outbox`（群机器人/回调），stream 模式若未配置 `reply_url` 则回复不会回传 IM。没有官方 SDK 长连接出站、附件/卡片/回执；未用真实企业凭据做云端握手/收发测试，本机只验证编译、渠道配置 API、Secret 不回显、对账/取消逻辑单测与既有 E2E 回归。

## 2. GitHub 分支整理

- 远端原状态：`main` + 15 个 `dependabot/*` 分支，15 个 Dependabot PR 全部 open（依赖/镜像/Actions 大版本升级）。
- 处理：逐个评论说明（当前只保留 `main`，依赖升级不自动合并）、关闭 15 个 PR、删除 15 个远端分支；`git fetch --prune` 后远端分支只剩 `origin/main`，GitHub open PR=0。
- 防复发：`.github/dependabot.yml` 改为按月（monthly）、每个生态 `open-pull-requests-limit: 1`，并按生态分组（`backend-go` / `frontend-npm` / `github-actions` / `backend-docker` / `frontend-docker`），避免同时产生大量分支/PR。
- 未强制推送、未改写 `main` 历史；删除的仅是 Dependabot 自动生成分支（用户未在其中提交），全部已通过 GitHub API 核对。

## 3. 验证

| 检查 | 结果 |
| --- | --- |
| Go build / vet / test | 通过，**93 个顶层测试函数**；新增 stream fingerprint/文本边界/stopAll 单测 |
| Go 覆盖率门禁 | **20.0%**（阈值 20%，通过） |
| 前端 test / build | 15 tests；`tsc --noEmit && vite build` 构建通过 |
| IM provider E2E | **11 项通过**（含创建 stream 渠道、配置不回显密钥、原有出站/加签） |
| 迁移 | 001→015 应用成功 |
| 备份恢复 | 30 张表行数一致，合计 2463 行，`schema_migrations=15` |
| 本机版本 | `/api/version` = `1.1.2` |
| 远端分支 | 仅 `origin/main`；open PRs=0 |
| 远端 CI | run `50211262208` completed/success（commit `26cab0a`，4 job 全绿），见 `docs/evidence/remote-ci-v1.1.2.md` |

## 4. 剩余

1. 使用真实钉钉 ClientID/ClientSecret、飞书 AppID/AppSecret、企微 BotID/Secret 验证长连接握手与收发；无凭据时无法完成云端验收。
2. 长连接出站回复（钉钉 sessionWebhook/chatbot replier、飞书 OpenAPI reply、企微 SDK `SendMessage(chatID)`）与失败重试/outbox 路由；当前仍靠 `reply_url`。
3. 附件/图片/卡片/@/回执支持；长连接断线/认证失败指标与告警。
