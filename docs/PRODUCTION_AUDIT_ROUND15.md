# 第十五轮增量：钉钉 / 飞书 / 企业微信机器人协议适配

日期：2026-12-18。本轮按用户要求接入常用企业 IM：为人工回复 outbox 增加钉钉、飞书、企业微信**官方群机器人 Webhook 文本消息**的载荷与加签适配，并在管理端渠道类型中选择。仍为协议级适配（官方 HTTP Webhook 格式，不引入第三方 SDK 依赖）；未验证真实企业租户/机器人凭据，未实现 provider 原生入站回调（加密事件/XML/长连接）。

> 后续：第 16 轮已补飞书加密事件、钉钉 outgoing、企微 AES XML 原生 HTTP 入站回调（见 `PRODUCTION_AUDIT_ROUND16.md`）；本文件保留当时增量记录。

## 1. 实现

- 新迁移 `013_im_providers.sql`：
  - `channel_integrations.channel_type` 允许 `dingtalk / feishu / wecom`；
  - 新增 `provider_secret`（机器人签名 Secret，创建时可传，列表/日志不回显）。
- 管理 API/UI：
  - `POST /api/admin/channels` 支持新类型与 `provider_secret`；钉钉/飞书/企微类型要求填写 `reply_url`（官方群机器人 Webhook URL）；
  - IntegrationsPage 类型下拉新增钉钉/飞书/企业微信；钉钉/飞书显示可选「机器人签名 Secret」输入（password，提交后不回显）；
  - 列表仍不回显 `secret`/`provider_secret`。
- 出站 worker（`channel_outbox_worker.go`）按类型发送：
  - **钉钉**：`{"msgtype":"text","text":{"content":...}}`；配置 `provider_secret` 时 URL 追加毫秒 `timestamp` + `sign = urlencode(base64(HMAC-SHA256(secret, timestamp + "\n" + secret)))`；
  - **飞书**：`{"msg_type":"text","content":{"text":...}, "timestamp":秒, "sign":base64(HMAC-SHA256(key=timestamp+"\n"+secret, msg=""))}`；
  - **企业微信**：`{"msgtype":"text","text":{"content":...}}`（群机器人 Webhook 无签名）；
  - 钉钉/企微校验响应 `errcode==0`，飞书校验 `code/StatusCode==0`；HTTP 非 2xx 或业务码非 0 均进入已有 outbox 退避重试（10s×attempt，最多 5 次）。
  - 发送仍通过 `webhook.NewSafeHTTPClient`，默认拒绝内网/回环、不跟随重定向、10s 超时；`CHANNEL_REPLY_ALLOW_PRIVATE_ADDRESSES` 生产 false。
- 入站：本轮未改动通用签名入站 `/api/channels/inbound/{id}`；钉钉/飞书/企微机器人渠道的客户消息仍需邮件/IM 网关转换为该签名 JSON 投递（企业自建应用原生回调涉及 AES/XML/事件订阅/长连接，需要真实 app 凭据另做适配）。
- 测试：新增 `scripts/e2e-im-providers.mjs` 并接入 CI：本地 receiver 模拟 `/dingtalk` `/feishu` `/wecom`，逐个创建渠道 → 签名入站建工单 → 管理员 claim → 发送人工回复 → 验证出站载荷文本、加签算法、URL timestamp/sign 与业务响应。

## 2. 同行业对照与边界

- 沿用钉钉、飞书、企微官方群机器人 Webhook 文档的文本消息与加签规则（钉钉毫秒 timestamp 查询参数；飞书 timestamp/sign 字段；企微无签名）。未引入官方/第三方 SDK 依赖，按公开 HTTP 协议实现，便于私有化部署和审计。
- 真实生产使用前必须用企业实际机器人 Webhook 与 Secret 做联调；当前只用本地模拟 receiver 验证协议格式，不能替代真实租户验收。
- 仅支持文本消息；不支持 Markdown/卡片/@提醒/图片/文件、撤回、消息去重回执。
- 入站 provider 原生事件订阅（飞书 URL challenge/加密事件、钉钉 outgoing 签名、企微 AES XML）未实现；通用签名网关注入仍可用。
- 远端 CI 与提交推送情况见下一节/`docs/evidence/remote-ci-v1.1.0.md`。

## 3. 验证（实际执行）

| 检查 | 结果 |
| --- | --- |
| 新增企业 IM 机器人 E2E | **10 项通过**：三类渠道创建、回调发送、钉钉/飞书加签正确、企微无签名、文本体正确 |
| Go build / vet / test | 通过，89 个顶层测试函数 |
| 前端 test / build | 15 tests；`tsc --noEmit && vite build` 通过 |
| 迁移 | 001→013 应用成功；`channel_integrations` 支持新类型与 `provider_secret` |
| 既有相关回归 | 渠道回复回调 8 项通过；入站渠道 14 项通过（第 14 轮） |
| 备份恢复 | **30 张表行数一致，合计 2358 行，`schema_migrations=13`**（迁移 013 仅加列/约束，不新增表） |

**未验证**：真实钉钉/飞书/企微租户的机器人 Webhook 投递、真实加签结果（需真实 Secret）；企业自建应用原生入站回调；消息回执。

## 4. 下一步

1. 使用真实企业机器人做联调并记录请求/响应（需用户提供机器人 Webhook/Secret 与允许的测试群）。
2. 如需要员工在钉钉/飞书/企微内直接发消息给 Aster：按 provider 实现原生事件回调（飞书加密事件/URL challenge、钉钉 outgoing、企微 AES XML）或官方 SDK 长连接，需 app 凭据。
