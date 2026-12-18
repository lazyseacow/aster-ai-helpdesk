# 第十四轮增量：渠道人工回复签名回调（双向网关）

> **历史审计记录（已归档）**：本文记述当时的实现与验证状态，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

日期：2026-12-17。本轮补齐通用邮件/企业 IM 网关的出站方向：渠道可选 `reply_url`，管理员人工回复经 `channel_outbox` 异步签名 POST 回网关，含退避重试、去重和 SSRF 防护，并用本地 receiver 容器做了真实 HTTP 验证。仍未完成：具体 SMTP/飞书/企微 provider 协议适配与回执、远端 CI 记录、租户配额。

## 1. 实现

- 新迁移 `012_channel_outbound.sql`：
  - `channel_integrations.reply_url`（默认空 = 仅入站）；
  - `channel_outbox`（workspace RLS、`aster_app` 授权）：channel/conversation/message 关联、外部会话/用户 ID、content、status (`pending/processing/sent/failed`)、attempts、next_attempt_at、last_error、时间戳；`message_id` 部分唯一索引防同一条人工回复重复入队。
- 管理 API：`POST /api/admin/channels` 增加可选 `reply_url`，复用 Webhook 安全校验（默认拒绝私网/回环、http(s)、无凭证）；管理端 IntegrationsPage 增加回复回调 URL 输入与列表展示。
- 入队：`AddAgentMessage` 在同一事务中，为映射到带 `reply_url` 且启用的渠道的会话插入 outbox；无映射/无回调的普通客户会话不产生记录。
- worker `StartChannelOutboxWorker`（`CHANNEL_OUTBOX_POLL_INTERVAL_SECONDS` 默认 2 秒）：
  - 按工作区遍历 `ClaimChannelOutbox`（`FOR UPDATE SKIP LOCKED`，5 分钟卡死 processing 回收）；
  - POST JSON `{event:"channel.reply",channel_id,conversation_id,message_id,external_conversation_id,external_user_id,content,sent_at}` 到 `reply_url`；
  - 头 `X-Aster-Event: channel.reply`、`X-Aster-Timestamp`、`X-Aster-Signature = hex(HMAC-SHA256(secret, "<timestamp>.<raw_body>"))`（与入站/Webhook 相同规则）；
  - 2xx 标记 `sent`（sent_at）且不重复；失败 attempts+1、10s×attempt 退避，最多 5 次后 `failed`；
  - 成功/失败事件计数 `aster_events_total{event="channel_reply",label="sent"|"failed"}`；
  - 出站客户端 `webhook.NewSafeHTTPClient`：拨号时拒绝私网/回环/链路本地、禁止重定向、10s 超时；`CHANNEL_REPLY_ALLOW_PRIVATE_ADDRESSES` 默认 false，仅 CI/本地隔离 receiver 临时为 true。
- 新增 E2E `scripts/e2e-channel-reply.mjs` + `scripts/test-channel-receiver.mjs`：
  - 临时启动 `node:22-alpine` receiver 容器并加入 Compose 网络；
  - 创建带 `reply_url` 的渠道 → 签名入站 → 管理员 claim → 发送人工回复 → 轮询 receiver；
  - 校验回调内容、外部会话/用户、消息 ID、HMAC 签名/时间戳、等待后不重复；清理渠道与 receiver 容器。

## 2. 同行业对照

沿用 Chatwoot 渠道 inbox 的“入站消息→会话→人工回复→出站投递”闭环与 Dify/Webhook 的 HMAC 回调约定；Aster 把出站作为持久化 outbox 而非同步调用，避免人工回复因网关故障失败。未复制上游代码；许可证不变。

## 3. 验证（实际执行）

| 检查 | 结果 |
| --- | --- |
| 新增渠道回复 E2E | **8 项通过**：带回调渠道创建、签名入站建工单、管理员接入、人工回复、签名回调内容/外部会话/消息 ID、HMAC 校验、成功后不重复 |
| Go build / vet / test | 通过；`conversation`/`webhook`/`platform/config` 相关单测通过；89 个顶层测试函数 |
| 前端 test / build | 15 tests；`tsc --noEmit && vite build` 通过（IntegrationsPage 回调 URL 输入/展示） |
| Docker API/Web 重建 | 通过，迁移 001→012 应用成功；`channel_outbox` 存在 |
| 备份恢复 | **30 张表行数一致，合计 2313 行，`schema_migrations=12`**（含 `channel_outbox`） |

**未验证 / 风险**：

- 仍是通用网关协议，不直接调用 SMTP/飞书/企微 API；receiver 只证明 HTTP 回调的签名、内容、重试/去重基元，没有真实 provider 回执。
- outbox 成功后不重复已验证；失败重试/5 次 failed 路径未在 E2E 中拉长等待验证（代码实现，未做故障注入）；processing 崩溃恢复窗口 5 分钟。
- `reply_url` 仅创建时可设置，无管理端编辑/停用单渠道回调；没有 outbox 管理页面，失败需查日志/指标或数据库。
- `CHANNEL_REPLY_ALLOW_PRIVATE_ADDRESSES=true` 会放开私网回调，生产必须 false；CI 仅在隔离 job 临时启用。
- 远端 CI 仍未运行（无 remote/凭据、未提交）；真实 provider 双向适配、租户配额/跨区成员仍待补。

## 4. 下一步

1. 至少一个真实邮件/企业 IM provider 双向适配与回执（需真实沙箱凭据）。
2. 具备 remote 后提交、推送、打 tag，运行 CI/Release 并保存证据。
3. 可选：outbox 管理页、失败重试人工重放、SLA 预警/升级、对象存储导出、多副本压测、浏览器自动化。
