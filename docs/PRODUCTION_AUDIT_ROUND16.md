# 第十六轮增量：飞书 / 钉钉 / 企微原生入站回调

日期：2026-12-18。本轮补齐三家企业的原生入站事件协议，使 `dingtalk` / `feishu` / `wecom` 机器人渠道可与第 15 轮出站机器人 Webhook 组合成双向路径；仍为公开 HTTP 回调协议实现（未引入官方 SDK 长连接/WebSocket），未使用真实企业凭据联调。

## 1. 实现

- 新迁移 `014_im_native_inbound.sql`：`channel_integrations` 增 `provider_verify_token`、`provider_encrypt_key`、`provider_corp_id`（创建时写入，列表/日志不回显）。
- 三个原生回调路由（仍保留通用签名 `/api/channels/inbound/{id}`）：
  - **飞书** `POST /api/channels/inbound/{id}/feishu`：
    - 支持 `type=url_verification` 返回 `challenge`；
    - 配置 `provider_verify_token` 校验事件 token；
    - 配置 `provider_encrypt_key` 时校验 `X-Lark-Signature = sha256(timestamp + nonce + encrypt_key + raw_body)`，按 AES-256-CBC（key=sha256(encrypt_key)、IV=密文前 16 字节、PKCS7）解密 `encrypt`；
    - 处理事件 v2 `im.message.receive_v1` 文本消息：`message_id/chat_id/open_id/content` 归一化为 `IngestChannelMessage`；重复 `message_id` 幂等。
  - **钉钉** `POST /api/channels/inbound/{id}/dingtalk`：
    - 校验头 `timestamp`（毫秒，±1 小时）与 `sign` = `base64(HMAC-SHA256(provider_secret, timestamp+"\n"+provider_secret))`（与钉钉 outgoing/机器人加签约定一致）；
    - 读取 `conversationId/msgId/senderStaffId|senderId/senderNick/text.content`，归一化入站；错误签名 401。
  - **企业微信** `GET/POST /api/channels/inbound/{id}/wecom`：
    - GET URL 验证：`msg_signature/timestamp/nonce/echostr`，SHA1 排序签名校验，AES-CBC 解密 echostr，校验 receiveid（CorpID）后返回明文；
    - POST XML：解析 `<Encrypt>`，校验 `sha1(sort(token,timestamp,nonce,encrypt))`，AES-256-CBC（key=base64(EncodingAESKey+"="), IV=key 前 16 字节，PKCS7，明文=random16+4 字节长度+msg+receiveid）解密，校验 CorpID；读取 `FromUserName/MsgId/MsgType/Content`；文本消息入站，重复 MsgId 幂等；响应 `success`。
- 所有原生入站统一走现有 `IngestChannelMessage`（渠道行锁、外部身份/会话映射、幂等、人工工单与默认 SLA）；入站后进入人工队列，不自动 AI 回复。
- 管理 API `POST /api/admin/channels` 接受上述 provider 配置；IntegrationsPage 在 provider 类型下显示 Verify Token、Encrypt Key、CorpID 输入。
- 测试：`scripts/e2e-im-native-inbound.mjs` 模拟飞书加密事件/URL challenge、钉钉 outgoing 签名、企微 echostr/加密 XML，覆盖幂等与错误签名拒绝；接入 CI。

## 2. 对照与边界

- 协议按飞书开放平台事件订阅 v2、钉钉机器人 outgoing、企业微信自建应用回调的公开算法实现；未引入官方 SDK 依赖，便于私有化部署和审计。
- 未实现官方 SDK 长连接（飞书 WebSocket、钉钉 Stream、企微无长连接）、事件订阅全量事件类型、附件/图片/语音/富文本/卡片/@提醒/撤回、被动回复加密 XML（企微返回 `success` 后由出站回调发送）。
- 钉钉/飞书/企微原生入站后的人工回复仍通过 outbox 发往渠道 `reply_url`（群机器人 Webhook）。若需精确回复到原会话/私聊用户（如企微应用消息 API、钉钉 sessionWebhook、飞书 OpenAPI 租户 token），需进一步按 provider 应用凭据适配；当前建议把原生入站群与群机器人绑定在同一会话/群。
- 需要公网 HTTPS（或企业内网隧道）可达；TLS 由反向代理终止，本服务只处理 HTTP 回调。verify token/encrypt key 存数据库，创建后不回显。
- 仅协议级模拟验证，未用真实企业应用/机器人联调；真实回调字段/加签如有差异需以真实凭据联调修正。

## 3. 验证（实际执行）

| 检查 | 结果 |
| --- | --- |
| 新增原生入站 E2E | **13 项通过**：飞书 challenge、加密事件验签/解密、消息入队、幂等、错签；钉钉 outgoing 验签、消息入队、错签；企微 URL 验证、加密 XML 入队、错签 |
| 企业 IM 机器人 E2E | 10 项通过（第 15 轮） |
| Go build / vet / test | 通过，91 个顶层测试函数；覆盖率 20.3% |
| 前端 test / build | 15 tests；`tsc --noEmit && vite build` 通过 |
| 迁移 | 001→014 应用成功 |
| 备份恢复 | **30 张表行数一致，合计 2431 行，`schema_migrations=14`** |

**未验证**：真实飞书/钉钉/企微企业凭据下的回调投递；官方 SDK 长连接；被动回复/回执；附件/富文本/卡片。

## 4. 下一步

1. 用真实企业应用进行联调：飞书事件订阅（Encrypt Key/Verification Token）、钉钉机器人 outgoing（appSecret）、企微自建应用（Token/EncodingAESKey/CorpID），并记录真实请求。
2. 按需支持 provider 应用消息 API 的私聊回复（企微 message/send、钉钉 sessionWebhook、飞书 im/v1/messages）。
3. 远端 CI：已推送 `b1cfeac`/`a30fcf3`，最终 run `50208704663` 全绿（含新增原生入站 E2E），记录见 `docs/evidence/remote-ci-v1.1.1.md`。
