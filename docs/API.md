# API 约定

所有业务接口位于 `/api`。除健康检查、元信息、注册登录、嵌入会话和只读 API Key 接口外，均需对应会话。响应统一为 JSON；错误统一返回：

```json
{"error":{"code":"validation_error","message":"可读说明"}}
```

- 客户会话：HttpOnly Cookie `aster_token`，JWT scope 为 `customer`；只有注册客户可用。
- 管理会话：HttpOnly Cookie `aster_admin_token`，JWT scope 为 `admin`；与客户会话互不通用。
- 访客会话：嵌入组件签发的 `visitor` scope token，使用 `Authorization: Bearer <token>`，仅可访问 `/api/embed/conversations*`。
- 服务 API Key：`X-API-Key: ak_...` 或 `Authorization: Bearer ak_...`，按 scope 授权。
- 每个响应携带 `X-Request-ID`；服务端日志、审计记录使用同一 ID。
- 日期时间为 RFC 3339（数据库为 TIMESTAMPTZ）；分页参数无效时回退到默认值。
- 多工作区：客户/管理员登录与注册可附加可选 `workspace`（slug，默认 `default`）；JWT 与服务端会话绑定 workspace。API Key、嵌入组件 public key 自身绑定工作区，后续请求自动限定到该工作区。所有资源查询/写入在主库通过 RLS 与作用域连接强制隔离。

## 公共与元信息

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/health` | `postgres / redis / qdrant / faq_sync` 状态；数据库不可用返回 503 |
| GET | `/api/version` | 公开构建信息 `{version,commit,build_date,go_version}`；镜像构建可通过 `APP_VERSION/APP_COMMIT/APP_BUILD_DATE` 注入 |
| GET | `/api/meta?workspace=slug` | 引擎、检索配置与指定工作区（省略为 `default`）的公开服务画像 `profile`（品牌、欢迎语、快捷问题、意图标签、分类） |
| GET | `/metrics` | Prometheus 文本指标（API 进程；仅监控网络访问） |

## 认证与管理员

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| POST | `/api/auth/register` | 公开 | `{name,email,password,workspace?}` 注册指定工作区（默认 `default`）客户并建立会话 |
| POST | `/api/auth/login` `/logout` | 公开 | 客户登录 / 只撤销当前会话 |
| GET | `/api/auth/me` | 客户 | 当前客户 |
| GET | `/api/account/export` | 客户 | 兼容的同步导出：下载本人账号、会话、消息、引用、评分与工单 JSON；不包含密码哈希或会话令牌。前端已改用异步导出 |
| POST | `/api/account/exports` | 客户 | 创建本人异步导出任务（202），同一用户最多 3 个 pending/processing 任务 |
| GET | `/api/account/exports` | 客户 | 本人导出任务列表（`limit` 默认 20） |
| GET | `/api/account/exports/{id}` | 客户 | 本人导出任务状态：`pending/processing/completed/failed/expired` |
| POST | `/api/account/exports/{id}/token` | 客户 | 为已完成的本人导出生成 10 分钟下载令牌，返回 `{token,expires_at,download_url,export}`；重复调用会使旧令牌失效 |
| GET | `/api/account/exports/download?token=` | 公开（短时令牌） | 下载已完成且未过期的导出 JSON 附件；令牌无效/过期返回 404 `download_expired` |
| DELETE | `/api/auth/account` | 客户 | `{password,confirm:"DELETE"}`；再次校验当前密码后永久注销账号，级联删除会话、消息、评分、工单与登录会话 |
| POST | `/api/admin/auth/login` `/logout` | 公开 | 管理员独立登录（可带 `workspace` slug）/ 只撤销当前会话 |
| POST | `/api/admin/workspaces` | `admin:manage` | 创建新工作区及首个 owner：`{slug,name,admin_name,admin_email,admin_password}` |
| POST | `/api/admin/auth/logout-all` | 管理员 | 撤销该管理员全部管理会话 |
| GET | `/api/admin/auth/me` | 管理员 | 当前管理员，包含 `admin_role` 与 `permissions` |
| GET/POST | `/api/admin/users` | `admin:manage` | 管理员列表 / 创建（`name,email,password,admin_role`） |
| PUT | `/api/admin/users/{id}` | `admin:manage` | 修改角色或停用；不能操作自己、不能移除最后可用 owner |
| POST | `/api/admin/users/{id}/password` | `admin:manage` | 重置密码并撤销其全部会话 |
| GET | `/api/admin/audit-logs` | `audit:read` | 审计分页/按 action、actor_id 过滤 |

角色与权限：`owner` 全部；`admin` 除管理员管理外的全部；`supervisor` 含知识发布、工单、分析、评测、审计；`agent` 含知识读、对话读、工单处理；`analyst` 含知识读、对话读、分析、评测、审计。接口从服务端校验，不依赖前端隐藏。

## 服务画像

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| GET | `/api/admin/settings/profile` | `settings:manage` | 完整配置（含 `system_guidance` 和意图 `keywords`） |
| PUT | `/api/admin/settings/profile` | `settings:manage` | 保存并校验配置，立即生效并追加一个画像版本；可选附加顶层 `note` |
| POST | `/api/admin/settings/profile/reset` | `settings:manage` | 恢复通用默认画像并追加版本 |
| GET | `/api/admin/settings/profile/revisions?limit=&offset=` | `settings:manage` | 画像完整快照历史（新→旧），`limit` 默认 20、最大 100 |
| POST | `/api/admin/settings/profile/rollback` | `settings:manage` | `{version,note?}`；复制指定历史快照并追加新版本，不删除历史 |

服务画像结构：

```json
{
  "brand_name": "Aster",
  "assistant_name": "Aster 智能助手",
  "service_scope": "面向多行业、多业务团队的通用智能客服",
  "welcome_message": "您好……",
  "placeholder": "请描述您的问题…",
  "quick_questions": ["如何转接人工客服？"],
  "intents": [
    {"key":"question","label":"信息咨询","description":"……","keywords":["怎么","如何"]},
    {"key":"other","label":"其他","description":"兜底"}
  ],
  "categories": [
    {"key":"general","label":"综合知识","description":"……"}
  ],
  "system_guidance": "可选：只提交给回答模型的业务规则"
}
```

约束：`intents` 1–16 个且必须含 `other`；`categories` 1–32 个且必须含 `general`；key 为小写 slug（`^[a-z][a-z0-9_-]{0,31}$`）；意图和分类 key 相互独立。修改 key 不会迁移历史数据中的旧值。

画像保存响应在原有 `profile` 之外增加 `revision`（`id,version,profile,action,note,created_by,created_by_name,created_at`）；`action` 为 `initial / updated / reset / rolled_back` 之一。PUT/回滚的 `note` 最长 200 字。历史接口返回 `{items,total}`。版本快照包含 `system_guidance`，因此与当前画像读取一样要求 `settings:manage`，不能用于公开元信息。

## 客户对话

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| POST | `/api/conversations` | 创建会话 |
| GET | `/api/conversations?limit=&offset=` | 我的会话 |
| GET | `/api/conversations/{id}` | 会话详情：消息、评分、工单 |
| DELETE | `/api/conversations/{id}` | 仅会话所有者可永久删除该会话，级联删除消息、评分与工单 |
| POST | `/api/conversations/{id}/messages` | `{content}` → `{conversation,handoff,handoff_reason,engine}` |
| POST | `/api/conversations/{id}/handoff` | 主动要求人工 |
| POST | `/api/conversations/{id}/resolve` | 结束会话 |
| POST | `/api/conversations/{id}/rating` | `{score:1..5,comment}`，同会话可更新 |
| GET | `/api/conversations/{id}/events` | SSE：`message / conversation / stage / delta / ready / ping` |

`conversation.intent` 是服务画像配置的 key。`message.retrieval[]` 为引用快照：`faq_id, question, score, category, version, answer_excerpt`；`version` 与 `answer_excerpt` 为后续兼容新增字段。

工单（`HandoffTicket` / `TicketSummary`）新增 `team_id,team_name,priority,sla_policy_id,first_response_due_at,resolution_due_at,first_response_breached,resolution_breached`。breached 为服务端按当前时间/首次响应/解决时间动态计算，不是客户端可信字段；新工单使用工作区默认 SLA，重开也重置 SLA 截止时间。

模型调用产生的消息可选持久化字段：`prompt_tokens`、`completion_tokens`、`total_tokens`、`estimated_cost_usd`、`model`、`stage_timings{classify_ms, retrieval_ms, answer_ms, first_token_ms}`。Token 只来自供应商实际返回的 usage；旧消息和未计费调用为 0/空；`estimated_cost_usd` 是部署方价格配置下的估算值，不是供应商账单。

回答进入会话前会做确定性校验：模型必须声明 `grounded=true`、`need_human=false`，并引用至少一条本次实际提供的已发布 FAQ；所有被引用的 ID 都必须有效，缺失或伪造引用不会被自动补齐。校验失败时返回转人工结果，新增的 `handoff_reason` 为 `citation_invalid`；其他既有原因保持不变。流式回答在完整引用列表通过同一校验前不会发送 `delta`。

## 管理端对话与知识

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| GET | `/api/admin/events` | `conversation:read` | 工单队列 SSE |
| GET | `/api/admin/overview?days=` | `analytics:read` | 总览、趋势、动态意图分布、评分分布 |
| GET | `/api/admin/analytics/usage?days=` | `analytics:read` | 持久化模型用量：Token、估算成本、平均首字/回答延迟、按日与按模型分布；`days` 1–90 |
| GET | `/api/admin/conversations` | `conversation:read` | `intent,status,rating,q,from,to,page,page_size` |
| GET | `/api/admin/conversations/{id}` | `conversation:read` | 详情与客户信息 |
| POST | `/api/admin/conversations/{id}/legal-hold` | `settings:manage` | `{held:boolean,reason}`；法律保留会阻止客户删除会话/注销账号和保留期清理；设置时 reason 必填（≤300 字） |
| GET | `/api/admin/handoffs?status=` | `conversation:read` | 工单列表 |
| POST | `/api/admin/handoffs/{id}/claim` | `handoff:manage` | 接入 |
| POST | `/api/admin/handoffs/{id}/messages` | `handoff:manage` | `{content}` 人工回复 |
| POST | `/api/admin/handoffs/{id}/resolve` | `handoff:manage` | 结束并邀请评分 |
| POST | `/api/admin/handoffs/{id}/assign` | `handoff:manage` | `{team_id,assigned_to}` 分配/转派工单到团队与管理员；空字符串可解除对应分配 |
| GET | `/api/admin/teams` | `handoff:manage` | 团队列表，含成员管理员信息 |
| POST/PUT | `/api/admin/teams` `/api/admin/teams/{id}` | `settings:manage` | `{name,slug,description,is_active}` 创建/更新团队；slug 2–32 位小写字母/数字/连字符 |
| POST/DELETE | `/api/admin/teams/{id}/members` `/api/admin/teams/{id}/members/{userId}` | `settings:manage` | 添加/移除团队管理员成员（`{user_id}`） |
| GET | `/api/admin/sla-policy` | `conversation:read` | 当前工作区默认 SLA（首响/解决分钟数） |
| PUT | `/api/admin/sla-policy` | `settings:manage` | `{name,first_response_minutes,resolution_minutes}` 更新默认 SLA；新工单按当前策略计算截止时间 |
| GET | `/api/admin/analytics/satisfaction?days=` | `analytics:read` | 满意度聚合 |
| GET/POST | `/api/admin/faqs` | `faq:read` / `faq:write` | FAQ 列表 / 新增（即时发布） |
| PUT/DELETE | `/api/admin/faqs/{id}` | `faq:write` | 更新（产生新版本）/ 删除 |
| POST | `/api/admin/faqs/reindex` | `faq:write` | 全量重建向量 |
| POST | `/api/admin/faqs/import` | `faq:write` | `{items:[FAQInput],mode:"draft"|"publish",note}`，最多 500 行；返回逐行 `errors` |
| GET | `/api/admin/faqs/revisions?faq_id=&status=` | `faq:read` | 版本/草稿列表 |
| POST | `/api/admin/faq-revisions/{id}/publish` | `faq:publish` | 发布草稿 |
| POST | `/api/admin/faqs/{id}/rollback` | `faq:publish` | `{version}`，回滚生成新版本，不删除历史 |
| POST | `/api/admin/evaluations/retrieval` | `evaluation:manage` | `{cases:[{query,expected_faq_ids,expected_intent?}],top_k,min_hit_rate}` → Hit@K、Recall、MRR |
| GET | `/api/admin/knowledge-documents` | `faq:read` | 来源文档列表（草稿/已发布/已归档） |
| POST | `/api/admin/knowledge-documents` | `faq:write` | 导入文本或网页来源，生成草稿与分块预览 |
| GET | `/api/admin/knowledge-documents/{id}` | `faq:read` | 文档详情、分块、有效期与冲突/治理提示 |
| PUT | `/api/admin/knowledge-documents/{id}` | `faq:write` | 仅草稿可编辑；重新分块生成预览 |
| POST | `/api/admin/knowledge-documents/{id}/new-version` | `faq:write` | 从已有文档复制一个新版本草稿，旧发布版本继续在线 |
| POST | `/api/admin/knowledge-documents/{id}/publish` | `faq:publish` | 发布草稿：归档同组旧发布版本、为 chunk 生成 FAQ 检索单元 |

`FAQInput`：`question(3–200), answer(10–5000), category(slug), keywords[], similar_questions[], is_active`，并可选 `source_url`（空或有效 http/https，最多 500 字符）与 `valid_until`（RFC 3339 时间，留空表示长期有效）。分类可以不在当前画像列表中（用于兼容自定义和历史知识），但必须符合 slug 规则。

FAQ 响应新增 `source_url`、`valid_until` 和只读 `is_expired`。`valid_until <= now()` 的 FAQ 即使 `is_active=true` 也立即从检索、检索评测与重建向量候选中排除，但保留在管理列表与版本历史中；延长或清空有效期即可重新参与检索。草稿、发布、编辑和回滚快照都会保存来源与有效期。版本历史响应（`FAQRevision`）同样包含 `source_url` 与 `valid_until`。

### 来源文档（文本/网页）

`POST/PUT /api/admin/knowledge-documents` 请求：

```json
{
  "title": "退款政策",
  "source_type": "text",
  "source_url": "https://example.com/policy/refund",
  "content": "# 申请时限\n\n请在 7 个工作日内提交……",
  "category": "policy",
  "chunk_size": 600,
  "chunk_overlap": 80,
  "valid_until": "2027-01-01T00:00:00Z",
  "note": "运营审核通过后发布"
}
```

- `source_type=text` 使用 `content`；`source_type=url` 在 `content` 为空时由服务端抓取静态网页（默认拒绝回环/私网/链路本地、不跟随重定向、2 MiB 上限、12 秒超时、仅支持 text/html/plain/markdown），也可直接粘贴 `content` 覆盖抓取。`KNOWLEDGE_FETCH_ALLOW_PRIVATE_ADDRESSES=true` 仅用于本地联调。
- 文档响应包含 `status(draft|published|archived)`、`version`、`group_id`、`chunks[]`（`id,ordinal,heading,content,char_count,faq_id`）及 `warnings[]`（`expired / too_short / duplicate_source / similar_faq`）。冲突提示是基于字符 bigram Jaccard 的确定性相似度信号，不自动阻断发布，也不等于语义重复证明。
- 发布后每个长度 ≥10 字符的 chunk 生成一条 FAQ 检索单元：`answer` 为 chunk 内容，`question` 为文档标题 + 标题/段号，`source_url`/`valid_until` 继承文档，`document_id`/`chunk_id`/`source_title` 写入 FAQ。检索引用 `message.retrieval[]` 和评测命中会携带 `document_id, chunk_id, source_title, source_url`，可回溯到具体 chunk。
- 发布新版本时同一 `group_id` 下旧发布版本转为 `archived`，对应 FAQ 停用并进入向量 outbox；新版本成为唯一发布版本。草稿编辑/新版本均在事务中重建分块，已发布版本在审核发布前保持在线。

## 嵌入组件

管理端（`integration:manage`）：`GET/POST /api/admin/widgets`、`PUT/DELETE /api/admin/widgets/{id}`，字段 `name, allowed_origins[], greeting, is_active`。

| 方法 | 路径 | 认证 | 说明 |
| --- | --- | --- | --- |
| POST | `/api/embed/session` | 公开（key） | `{key,visitor_name,origin}`；校验组件、来源与限流后返回 `{token,expires_at,user,greeting}`；token 最长 24h |
| GET/POST | `/api/embed/conversations` | visitor | 与普通客户对话语义相同，前缀为 `/api/embed` |
| GET | `/api/embed/conversations/{id}` | visitor | 会话详情 |
| POST | `/api/embed/conversations/{id}/messages` | visitor | `{content}` |
| POST | `/api/embed/conversations/{id}/handoff` `/resolve` `/rating` | visitor | 转人工/结束/评分 |
| GET | `/api/embed/conversations/{id}/events` | visitor | SSE |

普通客户 Cookie 会话不能直接访问 `/api/embed/*`，visitor token 也不能访问 `/api/conversations*` 或 `/api/admin/*`。

## API Key、Webhook 与只读 API

管理端（`integration:manage`）：

- `GET/POST /api/admin/api-keys`，`DELETE /api/admin/api-keys/{id}`；创建输入 `{name,scopes[],expires_at?}`，完整 `key` 仅创建响应返回一次；
- `GET/POST /api/admin/webhooks`，`DELETE /api/admin/webhooks/{id}`；创建输入 `{name,url,events[],is_active?}`，`signing_secret` 仅创建响应返回一次；
- Webhook 事件新增 `sla.breached`：负载 `{ticket_id,conversation_id,reason,team_id,stage:"first_response"|"resolution",due_at,notified_at}`；每个工单的首响/解决阶段各自至多入队一次，`GET /api/admin/webhook-deliveries?webhook_id=` 可查投递。`SLA_POLL_INTERVAL_SECONDS` 控制扫描间隔（默认 5 秒）。
- `GET/POST /api/admin/channels`（`integration:manage`）：创建 `{name,channel_type:"email"|"im"|"webhook"|"dingtalk"|"feishu"|"wecom",reply_url?,provider_secret?,provider_verify_token?,provider_encrypt_key?,provider_corp_id?,connection_mode?:"http"|"stream",provider_app_id?}`，`secret`/`inbound_url` 仅创建响应返回一次；`reply_url` 为可选的人工回复回调地址（默认拒绝内网/回环，需 http(s)）；钉钉/飞书/企微 HTTP 类型必填 `reply_url` 为官方群机器人 Webhook URL；`connection_mode=stream` 时必填 `provider_app_id`（钉钉 ClientID/飞书 AppID/企微 BotID）与 `provider_secret`（应用/机器人 Secret），由服务端官方 SDK 长连接接收消息，不再需要 HTTP 入站回调（`reply_url` 仍用于人工回复出站）；`provider_secret`/验证与加密配置列表不回显；`DELETE /api/admin/channels/{id}` 删除绑定并级联映射/去重/outbox 记录。
- `POST /api/channels/inbound/{channelId}`（公开，HMAC）：外部邮件/IM 网关入站。头 `X-Aster-Timestamp`（Unix 秒，±5 分钟）、`X-Aster-Signature` = `hex(HMAC-SHA256(secret, "<timestamp>.<raw_body>"))`；体 `{external_conversation_id,external_message_id,sender_id,sender_name,content}`；新消息 201，重复外部消息 ID 200 且 `duplicate=true`，签名/时间戳错误 401，删除渠道后 404。成功入站会按 sender/thread 映射到工作区访客与会话，并进入人工队列（reason=`external_channel`，使用默认 SLA）。
- 出站回调：配置了 `reply_url` 的渠道，管理员发送人工回复（`POST /api/admin/handoffs/{id}/messages`）时，在同一事务写入 `channel_outbox`；worker 异步向 `reply_url` POST 签名 JSON `{event:"channel.reply",channel_id,conversation_id,message_id,external_conversation_id,external_user_id,content,sent_at}`，头同样为 `X-Aster-Timestamp` + `X-Aster-Signature`（同一 HMAC 规则）。失败按 10s×attempt 退避，最多 5 次；成功标记 sent 且不重复。`CHANNEL_OUTBOX_POLL_INTERVAL_SECONDS` 默认 2，`CHANNEL_REPLY_ALLOW_PRIVATE_ADDRESSES` 生产必须 false。
- 企业 IM 机器人：`channel_type=dingtalk` 发送 `{"msgtype":"text","text":{"content":...}}` 到机器人 Webhook，配置 `provider_secret` 时在 URL 追加毫秒 `timestamp` 与 `sign=urlencode(base64(HMAC-SHA256(secret, timestamp+"\n"+secret)))`；`feishu` 发送 `{"msg_type":"text","content":{"text":...},timestamp?,sign?}`，`sign=base64(HMAC-SHA256(key=timestamp+"\n"+secret, msg=""))`（秒级）；`wecom` 发送 `{"msgtype":"text","text":{"content":...}}`。响应业务码非 0 视为失败并进入重试。
- 企业 IM **原生入站回调**（除通用 `/api/channels/inbound/{id}` 外）：
  - `POST /api/channels/inbound/{id}/feishu`：支持 URL verification `challenge` 与事件 v2 `im.message.receive_v1`；配置 `provider_encrypt_key` 时校验 `X-Lark-Signature=sha256(timestamp+nonce+encrypt_key+raw_body)` 并 AES-256-CBC 解密 `encrypt`；`provider_verify_token` 校验 token；文本消息按 `chat_id/message_id/open_id` 归一化。
  - `POST /api/channels/inbound/{id}/dingtalk`：钉钉 outgoing robot 回调；头 `timestamp`（毫秒，±1 小时）与 `sign`，以 `provider_secret` 校验 `base64(HMAC-SHA256(secret, timestamp+"\n"+secret))`；读取 `conversationId/msgId/senderStaffId|senderId/senderNick/text.content`。
  - `GET/POST /api/channels/inbound/{id}/wecom`：企微自建应用回调。GET 用 `msg_signature/timestamp/nonce/echostr` 验证并 AES 解密 echostr 返回明文；POST XML `<Encrypt>` 验签（SHA1 排序 token/timestamp/nonce/encrypt）、AES-256-CBC（IV=key 前 16 字节）解密，读取明文 XML 的 `FromUserName/MsgId/MsgType/Content`，`provider_corp_id` 校验 receiveid；应答 `success`。配置字段 `provider_verify_token`、`provider_encrypt_key`、`provider_corp_id` 创建时写入、不回显。
- `GET /api/admin/webhook-deliveries?webhook_id=&limit=` 查看投递结果。

Scope 与只读接口：

| scope | 路径 |
| --- | --- |
| `knowledge:read` | `GET /api/v1/faqs` |
| `conversations:read` | `GET /api/v1/conversations`（管理筛选参数） |
| `analytics:read` | `GET /api/v1/analytics/overview?days=` |
| `analytics:read` | `GET /api/v1/analytics/usage?days=` |

Webhook 事件：`conversation.updated`、`message.created`、`faq.published`。请求体为 JSON，签名按原始请求体计算：`sha256=hex(HMAC_SHA256(secret, unix_timestamp + "." + raw_body))`。默认拒绝回环/私网/链路本地目标，不跟随重定向；失败按指数退避重试，5 次后标记 `failed`。

## 兼容性

路径、方法、JSON 字段、SSE 事件、错误码与文案、数据库 schema、环境变量名和默认端口均视为契约。确需破坏性变更时，请同步迁移、文档、测试与调用方；优先新增字段/接口而不是删除旧行为。匿名客服入口只通过嵌入组件提供，普通客户接口要求已登录客户会话。
