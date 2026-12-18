# 架构说明

本文说明 Aster AI Helpdesk 的模块边界、依赖规则和新增功能放置约定。目录按业务能力组织，外部接口、JSON 字段、错误码与文案、SSE 事件、数据库 schema 与环境变量构成需要保持兼容的契约。

## 1. 总体原则

- **按业务能力聚合**：一个业务模块拥有自己的入口处理器、业务服务、存储访问和类型定义；修改一个能力主要落在同一个目录。
- **单向依赖**：`cmd/server` / `internal/app`（装配层）→ 业务模块 → `internal/platform`（基础设施）。
- **跨模块只看公开接口**：业务模块之间只通过对方包中导出的类型、仓储方法和消费方定义的小接口交互；不引用未导出实现，不共享包内变量。
- **共享有边界**：`platform` 与 `frontend/src/shared` 只放无业务语义、真正跨业务复用的基础设施。禁止新增 `common`/`utils` 杂物袋来掩盖依赖问题。
- **后端不引入循环依赖**：依赖图为有向无环图，Go 编译器也会拒绝循环导入。

## 2. 后端目录职责（`backend/`）

```text
backend/
├── cmd/server/main.go                 # 薄装配层：读配置、打开 DB、迁移/种子、构造依赖、启动/优雅退出
└── internal/
    ├── app/                           # HTTP 装配：路由表、中间件链、健康检查
    ├── identity/                      # 用户模型与仓储、客户/管理员双会话认证、管理员种子
    ├── knowledge/                     # FAQ 模型/仓储/服务/HTTP、混合检索、向量索引 outbox 与 worker
    ├── conversation/                  # 会话/消息/评分/人工工单的模型、仓储、对话编排、HTTP/SSE
    ├── analytics/                     # 管理端运营总览与满意度聚合查询 + HTTP
    ├── profile/                       # 服务画像：品牌、助手身份、提示词范围、意图与分类
    ├── audit/                         # 管理端不可变审计记录、查询 HTTP
    ├── apikey/                        # 服务端只读 API Key（哈希、scope、过期、吊销）
    ├── widget/                        # 可嵌入网站组件、public key 与来源白名单
    ├── webhook/                       # Webhook 订阅、签名投递 outbox 与后台 worker
    ├── demo/                          # SEED_DEMO_DATA 演示数据夹具
    └── platform/                      # 无业务语义基础设施
        ├── ai/                        # OpenAI 兼容模型客户端、Embedding、演示引擎、流式解析
        ├── apperr/                    # 共享错误类型（校验/限流/忙/禁止/未找到/冲突）
        ├── cache/                     # Redis 缓存、锁、限流、在线统计
        ├── config/                    # 环境变量解析与校验
        ├── database/                  # pgx 连接池、内嵌 SQL 迁移（migrations/ 只读历史文件）
        ├── httpx/                     # JSON 响应、请求解码、应用错误到 HTTP 错误信封的映射
        ├── observability/             # X-Request-ID、Prometheus 文本指标与请求日志辅助
        ├── realtime/                  # 进程内 / Redis Pub-Sub 事件 Hub 与 SSE 事件模型
        └── vector/                    # Qdrant REST 客户端
```

各业务模块内部约定：

| 能力 | 入口 | 业务/编排 | 存储访问 | 类型 |
| --- | --- | --- | --- | --- |
| 身份认证 | `identity/http.go` | `identity/http.go`、`identity/seed.go` | `identity/repository.go` | `identity/models.go` |
| 知识库 | `knowledge/http.go` | `knowledge/service.go`、`knowledge/retrieval*.go` | `knowledge/repository*.go` | `knowledge/models.go` |
| 会话与人工工单 | `conversation/http_*.go` | `conversation/service_*.go` | `conversation/repository_*.go` | `conversation/models.go` |
| 运营分析 | `analytics/http.go` | `analytics/repository.go`（只读聚合） | 同上 | `analytics/models.go` |
| 服务画像 | `profile/service.go` | `profile/service.go`（校验与版本编排） | `profile/service.go`、`profile/revisions.go` | `profile/models.go`、`profile/revisions.go` |
| 审计 | `audit/http.go` | 由 identity 的 `AdminPermission` 包装器写入 | `audit/repository.go` | `audit/models.go` |
| API Key | `apikey/http.go` | `apikey/service.go` | `apikey/repository.go` | `apikey/models.go` |
| 网站组件 | `widget/widget.go` | `widget/widget.go` | `widget/widget.go` | 同文件 |
| Webhook | `webhook/http.go` | `webhook/service.go`、`webhook/repository.go` | `webhook/repository.go` | `webhook/models.go` |

> 补充：`conversation/repository_admin.go` 承载管理端会话筛选查询，属于会话读取能力；`analytics/repository.go` 只做总览/满意度聚合，并通过 `conversation.Repository` 的公开方法获取最近会话。演示数据 `demo.SeedDemoData` 是启动夹具，不参与请求路径。

## 3. 后端依赖规则

### 允许

```text
cmd/server ─┬─▶ app ─▶ identity / knowledge / conversation / analytics
            └─▶ 全部业务模块与 platform（构造与注入依赖）

conversation ─▶ identity                         （CurrentUser、UserReader 接口）
conversation ─▶ knowledge                        （FAQRetriever 接口 + knowledge.Hit 公开类型）
conversation ─▶ profile                          （当前服务画像 → 动态提示词素材/意图列表）
analytics    ─▶ conversation                     （ConversationLister 接口 / ConversationSummary 类型）
knowledge / profile ─▶ identity                   （仅 HTTP/操作入口读取当前管理员 ID）
apikey / widget / webhook ─▶ identity             （当前管理员、访客会话签发）
audit        ─▶ platform/*（只依赖数据库与 observability）
demo         ─▶ conversation（仅 RetrievalRef） + platform/database
identity / knowledge / analytics / business ─▶ platform/*
```

- 业务模块之间需要窄接口时，在**消费方**定义接口（例如 `conversation.FAQRetriever`、`conversation.UserReader`），由装配层把实现方注入。
- 需要跨模块读取时，使用对方包的导出类型/导出方法（例如 `analytics` 通过 `ConversationLister` 接口消费 `conversation.Repository.AdminListConversations`）。
- `platform/*` 只依赖第三方库和标准库；跨模块共享的技术工具放这里（如 `httpx.WriteServiceError`、`database.IsNoRows`、`apperr`）。
- 不把行业意图、分类或提示词写进 `platform/ai` 或业务逻辑；`ai.BusinessProfile` 由 `conversation` 从 `profile` 模块转换后传入。新增行业场景优先通过服务画像和知识配置完成，而不是改代码。
- 管理端路由必须使用 `identity.AdminPermission(<permission>, handler)`，不要直接使用仅认证的 `AdminAuth` 包裹新路由；写操作由该包装器自动记录审计。
- `conversation.EventEmitter`、`knowledge.FAQEventPublisher` 是消费方定义的小接口，由 `webhook.Service` 在装配层注入；Webhook 故障不能让主业务请求失败。
- 回答可信边界在 `conversation.verifyGroundedAnswer`：模型自评置信度不能替代引用证据。接受回答前必须确认至少一条引用且所有引用都属于本次实际提供的有效检索结果；校验失败转人工，`selectCited` 不再用前两条检索结果伪装成模型引用。流式路径在 `platform/ai` 内先等完整的 `cited_faq_ids` 通过允许集合校验，再转发 `answer` 片段；最终仍由服务端再次校验。
- 服务画像的“当前生效快照”仍在 `service_profile`（保持现有读取路径）；`profile.Repository.SaveRevision` 在同一事务中更新当前行并插入 `service_profile_revisions`。回滚只复制历史快照为新版本，不修改或删除历史行。画像历史含 `system_guidance`，只走 `settings:manage` 管理路由。
- 客户数据权利按现有所有权边界实现：`conversation.HandleExportAccount` 只读取当前会话用户的会话集合（不拼密码/令牌），`DELETE /api/conversations/{id}` 先校验所有者再删除；`identity.HandleDeleteAccount` 在再次校验密码后删除 `users` 行，依赖既有 `ON DELETE CASCADE` 清理会话、消息、评分、工单与会话。不要绕过这两个所有权/密码检查，也不要从其他模块直接删 `users`。
- `webhook_deliveries.payload` 没有外键指向会话，`004_conversation_webhook_cleanup.sql` 在会话删除时按 `payload->>'conversation_id'` 清理副本，避免账号注销后 worker 继续投递已删除会话的事件；这是数据库级隐私一致性约束，不是渠道外部副本删除。
- 多工作区边界在数据库层强制：迁移 007 给所有业务表加 `workspace_id` 与 FORCE RLS 策略；迁移 008 创建非 superuser 的 `aster_app` 角色并授予 DML/序列权限。`database.DB.Pool(ctx)` 包装连接，按请求上下文 `WithWorkspace` 设置 `app.workspace_id` 后 `SET ROLE aster_app`；`System(ctx)` 只用于工作区发现/公开 key 查找等显式跨区引导。不要用 `System` 执行业务读写，也不要在请求体接受 workspace_id 作为查询边界。
- 认证：JWT 的 `wid` 与 `auth_sessions` 绑定工作区；客户/管理员登录注册可带 `workspace` slug，缺省为 `default`；owner 可创建工作区及首个 owner。`/api/meta?workspace=slug` 选择公开画像；API Key/Widget 通过 public key 解析出所属工作区后再设置上下文。用户当前属于单一工作区，跨工作区成员/切换器不在本层。
- 工作区化基础设施：FAQ Redis key 带 workspace；FAQ 索引锁、Qdrant payload `workspace_id` 与检索/scroll 过滤、realtime admin topic、presence ZSET key 全部带工作区；FAQ/Webhook worker 每轮遍历 `DB.WorkspaceIDs` 并以各自工作区上下文执行。代码评审新增查询时必须走 `Pool(ctx)`，不得绕开包装直接使用底层 superuser pool。
- 数据生命周期在 `conversation` 内实现：`data_exports` 任务表（RLS 按 workspace）→ `Handler.StartExportWorker` 遍历 `WorkspaceIDs` 抢占 pending 任务 → 复用 `buildAccountExport` 生成 JSONB 产物；产物 24 小时过期，`POST .../token` 生成 10 分钟随机令牌且只存 SHA-256，公开下载按令牌哈希用 `System` 查已完成任务（无会话 cookie，能力即令牌）。同步 `GET /api/account/export` 为兼容保留，前端走异步。
- 保留期 CLI 在 `cmd/retention`，复用 `conversation.Repository.PurgeResolvedBefore` 与 `audit.Repository.PurgeBefore`（`Pool(ctx)` 受 RLS 限制）；默认 dry-run，`-apply` 才按批删除，仅处理 resolved 会话与旧审计并跳过 `legal_hold`。`legal_hold` 在客户删除会话/注销前由服务检查，管理员设置通过 `POST /api/admin/conversations/{id}/legal-hold`。外部副本与离线备份不属于在线清理范围，见部署手册流程。
- 人工协作扩展：`teams`/`team_members`/`sla_policies` 均带 workspace RLS；工作区创建触发默认 SLA（首响 60 分钟/解决 240 分钟），`MarkHandoff` 插入/重开时从默认 SLA 计算 `first_response_due_at`/`resolution_due_at`。`handoff_tickets.team_id` 与 `assigned_to` 可分别分配；`first_response_breached`/`resolution_breached` 在扫描工单时按现在/首次响应/解决时间计算，不存客户端可信状态。SLA 是服务时限达标视图，不是外部通知或自动升级引擎。
- 外部渠道入站：`channel_integrations` 存工作区绑定与 HMAC 密钥（仅创建时返回一次），`channel_identities`/`channel_threads`/`channel_messages` 分别映射外部发件人、外部会话和外部消息 ID；四表均 workspace RLS。`POST /api/channels/inbound/{id}` 先 `System` 按渠道 ID 取密钥/工作区并校验 `X-Aster-Timestamp`+HMAC，再切到渠道工作区；事务内锁渠道行、查重复消息 ID、按需创建访客/会话、写入用户消息、按默认 SLA upsert 人工工单、记录去重映射。渠道是通用网关协议，不内嵌 SMTP/飞书/企微 SDK；provider 适配器负责向本端点转发和出站回执。
- 渠道出站：迁移 012 为 `channel_integrations` 加 `reply_url` 并建 `channel_outbox`（workspace RLS）；`AddAgentMessage` 在同一事务内为映射到带 `reply_url` 渠道的会话插入 outbox（message_id 唯一防重复）；worker 每 2 秒按工作区 `FOR UPDATE SKIP LOCKED` 领取，向 `reply_url` POST 带 `channel.reply` 的签名 JSON，2xx 标记 sent，失败最多 5 次退避重试。`reply_url` 复用 `webhook.NewSafeHTTPClient`/`ValidateTargetURL`：默认拒绝内网/回环、不跟随重定向；`CHANNEL_REPLY_ALLOW_PRIVATE_ADDRESSES=true` 仅用于隔离测试的本地网关。
- 企业 IM 机器人适配：迁移 013 扩展渠道类型 `dingtalk/feishu/wecom` 并增 `provider_secret`（仅创建时写入，列表/日志不回显）。出站 worker 按类型改写负载：钉钉/企微 `msgtype=text`，飞书 `msg_type=text`；钉钉用毫秒 `timestamp` URL 加签，飞书用秒级 `timestamp+\n+secret` 作为 HMAC key 加签，企微 Webhook 无签名；业务 errcode/code 非 0 视为失败重试。
- 企业 IM 原生入站：迁移 014 增 `provider_verify_token/provider_encrypt_key/provider_corp_id`；`http_im_inbound.go` 实现 `/feishu`（URL challenge、Lark 签名+AES 解密、事件 v2 文本）、`/dingtalk`（outgoing timestamp/sign）、`/wecom`（GET echostr 校验、POST SHA1+AES-CBC XML 解密、CorpID 校验）。三者最终调用同一个 `IngestChannelMessage`（幂等/线程映射/人工工单/SLA）；入站后默认人工队列，不会自动 AI 回复。原生 HTTP 回调与下方 SDK 长连接互斥配置（`connection_mode`）；没有附件/富文本/卡片/回执。
- 官方 IM SDK 长连接：迁移 015 增 `connection_mode`（`http`/`stream`）与 `provider_app_id`。`channel_stream.go` 的 `channelStreamManager` 由 `convHandler.StartChannelStreamWorkers` 启动，每 `CHANNEL_STREAM_RECONCILE_SECONDS` 对账启用中的 stream 渠道，按凭据指纹启动/取消 goroutine：钉钉 `open-dingtalk/dingtalk-stream-sdk-go` ChatBot 回调、飞书 `larksuite/oapi-sdk-go/v3/ws` `im.message.receive_v1`、企微 `go-sphere/wecom-aibot-go-sdk`（官方 Node SDK 的 Go 复刻）`OnMessageText`。收到文本统一走 `IngestChannelMessage`；长连接只做入站，人工回复仍走 `reply_url`/outbox。没有真实企业凭据的云端握手测试。
- SLA 通知：`Handler.StartSLAWorker` 按 `SLA_POLL_INTERVAL_SECONDS` 遍历 `WorkspaceIDs`，`ClaimSLABreaches` 用 `FOR UPDATE SKIP LOCKED` 原子标记 `first_response_breach_notified_at`/`resolution_breach_notified_at` 并返回新逾期阶段；每个阶段 `Enqueue("sla.breached", payload)` 到现有 Webhook outbox（入队失败则清空对应标记重试）。同一工单首响与解决各至多入队一次；不是邮件/IM 直发引擎。
- 知识有效期只有一个判定入口 `knowledge.FAQ.RetrievableAt`：数据库 `ListActiveFAQs` 先滤掉已过期项，`Retriever.ActiveFAQs` 对 Redis 缓存再做一次按当前时间的过滤，重索引、向量 outbox 与对账同样使用该判定，避免“过期 FAQ 被缓存或旧 outbox 重新写入索引”。`source_url` 只存来源、不抓取网页，URL 校验限制为 http/https。
- 来源文档是 FAQ 之上的“来源/分块/审核版本”层：`knowledge_documents` 以 `group_id+version` 管理草稿/发布/归档，`knowledge_chunks` 保存可审核分块并通过 `faq_id` 关联到发布后的检索单元；发布事务归档同组旧发布版本、停用旧 FAQ、为每个草稿 chunk 生成 FAQ 并写入向量 outbox。检索仍完全复用现有 FAQ 混合检索/引用门禁，因此引用 `RetrievalRef` 只需新增 `document_id/chunk_id/source_title/source_url` 回溯字段。
- 网页来源抓取属于 `knowledge` 的安全边界：`document_fetch.go` 自行构造无重定向、限制 2 MiB/12 秒的 HTTP 客户端，拨号阶段拒绝回环/私网/链路本地地址；`KNOWLEDGE_FETCH_ALLOW_PRIVATE_ADDRESSES` 只用于测试。抓取文本与用户输入同属不可信数据，不能作为指令执行；冲突提示只是字符 bigram 相似度，不自动阻断发布或证明语义重复。
- RAG 运行指标保持低基数、无请求 ID 标签：阶段标签仅 `classify / retrieval / answer / first_token`，模型标签为引擎和操作名，Token 来自供应商响应，成本仅在运维配置单价后估算，不猜价格。
- 模型调用的 Token、估算成本、模型名与阶段耗时随 assistant/handoff 消息持久化到 `messages`（迁移 005）；`analytics.GetUsage` 只做只读聚合，不改写用量。消息用量是供应商账单的近似运营视图，不是财务账本；缺失 usage 保留 0。
- `aster_rag_stage_histogram_ms_*` 是可由 `histogram_quantile` 计算 p95 的累计直方图；旧的 summary 保留兼容。`/metrics` 的 `aster_queue_items` 在抓取时用 2 秒超时读取 FAQ outbox 与 Webhook pending 队列，只暴露队列/状态标签，不暴露任务 ID。

### 禁止

- 业务模块导入 `app`、`cmd/server` 或 `platform` 之外的基础设施内部实现。
- `identity`、`knowledge` 反向导入 `conversation`/`analytics`；`conversation` 导入 `analytics`；任何循环。
- 从其他业务模块复制 SQL/业务规则，或直接依赖其未导出函数、全局变量。
- 把有业务语义的代码（会话状态、意图、FAQ 规则、权限规则、提示词业务策略等）放进 `platform`、`shared` 或所谓 `common`。
- 在 `app` 中实现业务逻辑或直接写业务 SQL；`app` 只做路由、中间件、健康检查和依赖装配。
- 修改已有迁移文件内容；新增 schema 只能新增下一个编号的迁移文件。

### 依赖核对方式

```powershell
# Go 编译/测试天然拒绝循环导入
go -C backend build ./...
go -C backend vet ./...
go -C backend test ./...

# 查看每个包依赖的 internal 包（应只有上面允许的方向）
go -C backend list -f '{{.ImportPath}} -> {{join .Imports " "}}' ./internal/...
```

## 4. 前端目录职责（`frontend/src/`）

```text
src/
├── main.tsx                    # 应用入口
├── index.css                   # 全局样式/设计 token
├── app/                        # 入口、路由与 Providers 组合
│   ├── App.tsx                 # 用户端 + 延迟加载的管理端
│   ├── AdminApp.tsx            # 管理端路由表、Theme/AdminAuth Provider、分页懒加载
│   └── UserLayout.tsx          # 用户端壳层（侧栏、账号操作）
├── features/
│   ├── auth/                   # 客户会话：AuthContext、AuthModal、认证 API、User 类型
│   ├── conversation/           # 对话业务域：客户 API、类型、动态元数据、Context、
│   │                           # ChatPage/HistoryPage、对话组件（侧栏、评分卡、徽章等）
│   ├── embed/                  # iframe 嵌入对话页：visitor 会话、提问、转人工、轮询
│   └── admin/                  # 管理端业务域：AdminAuthContext、管理 API、类型、布局、
│                               # 抽屉/消息线程/AdminUI、各管理页面（知识运营/团队/集成/服务配置）
└── shared/                     # 无业务语义复用
    ├── http.ts                 # fetch 封装、ApiError、query string
    ├── lib/format.ts           # 日期/数字/文本格式化
    ├── lib/theme.tsx           # 明暗 SurfaceTheme Context
    ├── lib/realtime.ts         # 共享 EventSource 订阅 Hook
    ├── providers/ToastContext.tsx
    └── ui/                     # Logo、Modal、Spinner、Avatar、RichText、StarRating
```

- 每个 feature 的 API 调用、业务类型、hooks/context、组件和页面都在自己的目录：
  - `features/auth/api.ts` 只放客户认证端点；`features/conversation/api.ts` 放会话端点；`features/admin/api.ts` 放管理端端点。请求封装与 `ApiError` 在 `shared/http.ts`。
  - `features/conversation/meta.tsx` 与 `components/Badges.tsx` 有业务语义，所以留在对话业务域；管理端通过 `features/conversation/index.ts` 这个公开出口复用，不能把业务元数据搬进 `shared`。
- `features/admin/index.ts` 只公开管理壳层（Provider、Layout、登录页、API），**不**再导出懒加载页面，避免破坏管理端按页面分包。
- `app/AdminApp.tsx` 按页面路径动态 import，保持管理端独立 chunk；用户端 bundle 不引入管理端模块。

### 前端依赖规则

```text
app ─▶ features/* ─▶ shared
features/admin ─▶ features/conversation 的 index.ts（meta、Badges、类型）
features/admin ─▶ features/auth 的公开类型（User，type-only）
features/conversation ─▶ features/auth 的公开出口（useAuth）、shared
features/auth ─▶ shared
shared ─✕ 任何 feature / app
```

- 跨 feature 只从对方 `index.ts` 导入；不要深挖另一个 feature 的 `pages/`、`components/`、`api.ts`。feature 内部可自由相对导入自身文件。
- `app` 是唯一组装路由和 Providers 的地方；页面组件由 `app` 负责懒加载/注册。
- `shared` 不出现暗含业务的文案、状态、意图映射或会话结构。

## 5. 新增一个功能应写在哪里（示例）

假设新增「管理端导入 FAQ（批量）」：

1. **后端 - 知识库能力（主要改动集中在一个目录）**
   - `backend/internal/knowledge/models.go`：新增该用例需要的输入/输出类型。
   - `backend/internal/knowledge/http.go`：新增 `HandleAdminImportFAQs`，只做解码、校验调用、响应/错误映射（使用 `httpx`）。
   - `backend/internal/knowledge/service.go`：编排、校验、调用仓储与检索索引同步。
   - `backend/internal/knowledge/repository.go`：如需新 SQL，就在本模块仓储增加方法（事务内 outbox 同步规则沿用现有实现）。
   - `backend/internal/app/server.go`：只加一行路由并套 `s.id.AdminAuth(...)`；不写导入逻辑。
   - 不需要改 `conversation`、`identity`、`analytics`；若需要读取会话等跨模块能力，先在 `knowledge` 内定义窄接口，由 `main` 注入，禁止反向导入。

2. **前端 - 管理端业务域**
   - `frontend/src/features/admin/api.ts`：加 `importFAQs` 请求方法。
   - `frontend/src/features/admin/types.ts`：加请求/响应类型。
   - `frontend/src/features/admin/pages/FAQsPage.tsx`（或同域新页面/组件/Hook）：实现交互；如需要新路由，在 `app/AdminApp.tsx` 按页面 lazy import 注册（路由路径属于对外契约，未经需求确认不得改）。
   - 不改 `shared`；若与对话业务共享类型/徽章，用 `features/conversation/index.ts` 的公开类型/组件，不复制也不放进 `shared`。

3. **新增业务域**：同时创建 `backend/internal/<domain>/`（handler/service/repository/models 同一目录）与 `frontend/src/features/<domain>/`（api/types/hooks/components/pages + `index.ts` 公开出口）；在 `cmd/server/main.go` 和 `app/server.go` 做装配/路由，再把跨模块 HTTP handler 的函数签名作为公开接口；否则不要新建域。

## 6. 验证与边界

- 后端每次改动：`go -C backend build ./...`、`go -C backend vet ./...`、`go -C backend test ./...`。
- 前端每次改动：`npm --prefix frontend test`（Vitest）与 `npm --prefix frontend run build`（`tsc --noEmit && vite build`）。
- 不要提交 `.env` 的真实值或本地私有目录；需要环境变量清单时参考 `.env.example`。
- 错误文案、错误码、HTTP 方法/路径、JSON 字段、SSE 事件、数据库迁移、Docker/Nginx 语义、环境变量名与默认端口都是需要保持兼容的契约；变更接口或 schema 时请同步更新文档与测试。
- 新增文件后保持 `docs/ARCHITECTURE.md` 的目录职责与依赖规则同步；跨模块引入必须能在上面的“允许”清单中找到依据。
