# Aster 智能客服 Agent

一个可私有化部署的「智能客服 Agent」Web 应用：支持多轮对话上下文保持、基于 FAQ 知识库的语义检索问答、三类业务意图自动识别（退款申请 / 订单查询 / 技术支持），并在问题超出知识库范围或无法解决时自动转接人工客服、完整保留上下文。所有对话、评分与工单数据统一持久化到 PostgreSQL，配套运营管理后台与满意度分析。

> 技术栈：**React + Go + PostgreSQL + Qdrant（向量数据库）+ Redis + Docker Compose**

---

## 功能特性

| 能力 | 实现说明 |
| --- | --- |
| 多轮对话上下文 | 会话维度持久化消息，最近 `CONTEXT_MESSAGES`（默认 12）条作为上下文注入意图识别与回答生成；支持指代型追问（如「那大概多久能处理完？」） |
| FAQ 语义检索 | FAQ 写入 Qdrant（Cosine）；检索时融合 **Qdrant 稠密得分（0.6）+ BM25 词法得分（0.4）+ 意图先验（0.04）**，低于阈值 `RETRIEVAL_MIN_SCORE=0.40` 判定为超出知识库范围；词法分支会清理口语填充词、归一化常见变体并做低权重同义扩展，问题/关键词/相似问法优先于答案正文；若改写后的查询没有有效命中，会用用户原始消息再检索一次兜底 |
| 意图识别 | 大模型 JSON 模式输出 `intent`（`refund` / `order_query` / `tech_support` / `other`）+ 置信度 + 检索改写；无 API Key 时由内置演示引擎基于关键词权重与上下文规则完成。`INTENT_FAST_PATH=true`（默认）时，强信号且自包含的问句由本地规则直接判定，省去一次大模型往返，追问 / 模糊 / 多意图消息仍交给大模型 |
| 自动转人工 | 五种触发：超出知识库范围、模型自评信息不足、置信度低于阈值、大模型不可用、用户主动要求；转人工时事务内更新会话状态、创建/重开工单并写入带引用信息的提示消息 |
| 人工接管 | 管理后台工单队列（SSE 实时推送，断线自动降级为 5 秒轮询）→ 接入会话 → 查看完整上下文 → 回复（快捷话术）→ 结束工单并邀请评分；人工服务期间用户消息不触发 AI |
| 实时交互 | 会话级与管理端 SSE 事件流（`/api/conversations/{id}/events`、`/api/admin/events`），事件经 **Redis Pub/Sub** 跨实例广播（多副本部署时任意实例产生的事件都能送达各端订阅者，Redis 不可用时降级为进程内投递）；人工回复、接管/结束、AI 回复与处理阶段毫秒级送达；用户端发送队列支持连续输入、乐观渲染与按序投递，旧快照不会覆盖已显示的新消息 |
| 流式回答 | 大模型回答开启 `stream=true`，后端增量解析 JSON 回答信封（先判定 `grounded / need_human / confidence`，再流式输出 `answer`），经 SSE `delta` 事件逐段推送到对话窗口；判定需转人工时不流出中间文本，流式不可用时自动回退整段返回（`STREAM_ANSWER=true` 默认开启） |
| 对话历史 | 用户端「我的对话」按状态/关键词筛选并继续追问；未登录不展示历史，注册/登录后可查看本人全部会话 |
| 管理后台 | 运营总览（趋势/意图分布/状态与评分分布）、对话记录（意图/状态/满意度/日期/关键词组合筛选 + 详情抽屉）、人工工单、满意度分析（均值/好评率/覆盖率/趋势/分布/意图对比/最近评价）、FAQ 知识库 CRUD 与实时向量同步、重建索引 |
| 大模型接入 | 任意 OpenAI 兼容 `/chat/completions` 接口（DeepSeek、OpenAI、通义千问兼容模式、自建 vLLM 等），`response_format` 不支持时自动降级重试 |
| Redis | FAQ 列表缓存、会话级分布式锁、固定窗口限流（返回 `Retry-After`）、在线会话统计；Redis 故障时 fail-open，不阻塞主流程 |
| 可部署性 | `docker compose up -d --build` 一键启动全栈；Nginx 托管前端并反向代理 `/api`；健康检查、数据卷、备份与上线流程见 [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) |

---

## 架构

```
                    ┌──────────────────────────── Docker Compose ────────────────────────────┐
  浏览器 ──HTTPS──▶ │  web (Nginx)                                                            │
                    │   ├─ /             → React SPA (Vite 构建产物)                            │
                    │   └─ /api/*        → 反向代理到 api:8080                                  │
                    │                                                                         │
                    │  api (Go 1.25, net/http)                                                │
                    │   ├─ 认证：双会话 JWT (HS256) + HttpOnly Cookie，客户侧/管理端严格隔离  │
                    │   ├─ 对话编排：限流 → 会话锁 → 意图识别 → 混合检索 → 回答 → 持久化/转人工  │
                    │   ├─ 管理后台 API：总览、对话、工单、满意度、FAQ                         │
                    │   └─ 启动时自动迁移 + 种子数据 + 向量索引重建                            │
                    │        │                    │                   │                       │
                    │   postgres:5432        redis:6379        qdrant:6333                   │
                    │   业务数据持久化        缓存/锁/限流/在线    FAQ 向量 (Cosine)            │
                    └─────────────────────────────────────────────────────────────────────────┘
                                    │
                                    └─▶ 大模型 / Embedding（OpenAI 兼容接口，可选；未配置时用内置演示引擎）
```

**对话处理流水线（`backend/internal/conversation/service_chat.go`）**

1. 校验消息长度（≤ 2000 字符）与会话归属；
2. Redis 固定窗口限流（默认 30 条 / 60 秒），超限返回 `429 + Retry-After`；
3. 会话级分布式锁，避免并发写入交错；
4. 若会话处于人工模式（`handoff_pending` / `human`），消息直通持久化，不触发 AI；
5. 若会话已结束，用户再次发言自动重开为 `active`；
6. 读取最近上下文 → 意图识别（失败回退演示引擎）→ 更新用户消息的意图与置信度；
7. 检测显式转人工诉求（如「转人工」）→ 混合检索 FAQ → 低于阈值直接转人工（`out_of_scope`）；
8. 调用大模型基于 `<knowledge>` 与 `<history>` 生成回答并自评置信度；信息不足/低置信度/调用失败分别转人工；
9. 事务写入助手消息、检索引用、耗时与状态变更。

**混合检索得分**

```
score = 0.6 * dense(qdrant_cosine) + 0.4 * lexical(BM25 饱和归一化) + 0.04 * intent_prior
lexical = raw / (raw + 3)
raw = bm25(主索引：问题 3 / 相似问法 2 / 关键词 3) + 0.35 * bm25(答案正文索引)
# 查询先做全角归一化、常见错别字归一与口语填充词剔除，再对口语词补充低权重标准词（如 退钱→退款、快递→物流）
```

**数据模型（PostgreSQL，`backend/internal/platform/database/migrations/001_init.sql`）**

| 表 | 用途 |
| --- | --- |
| `users` | 注册客户 / 管理员（bcrypt 密码哈希）；`is_guest` 仅标记种子演示数据中的历史游客记录，游客已不能登录或提问 |
| `conversations` | 会话（标题、意图与置信度、状态 `active / handoff_pending / human / resolved`、转人工原因与时间） |
| `messages` | 消息（角色 `user / assistant / agent / system`、意图、检索引用 JSONB、是否转人工提示、耗时、`seq` 稳定排序） |
| `faqs` | FAQ 知识库（问题、答案、分类、关键词、相似问法、启用状态） |
| `handoff_tickets` | 人工工单（原因、状态 `waiting / active / resolved`、负责客服、首次响应/结束时间） |
| `ratings` | 会话满意度（1–5 星 + 评论，每会话唯一） |
| `schema_migrations` | 迁移版本记录（启动时自动执行） |

---

## 界面预览

以下截图取自实际运行的 Docker 全栈环境（1440px 桌面视口，演示数据）。界面采用双主题：用户端为浅色留白（`#F1F1ED` 画布 + 白卡 + 黑色胶囊按钮），管理后台为暗色等宽信息层（`#121212` 底 + 角色色标 + 等宽元信息），两套主题共用同一套设计 token，对话记录统一以对话消息流呈现。界面遵循「无需说明也能理解」的原则：只保留操作标签、状态与数据本身，不设解释性副标题与小字提示；用户端不出现任何管理入口，管理后台通过独立入口 `/admin` 与独立会话登录。

| 用户端 · 在线咨询 | 用户端 · 回答与知识库引用卡片 |
| --- | --- |
| ![在线咨询](docs/screenshots/01-chat-home.png) | ![对话回答](docs/screenshots/02-chat-answer.png) |

| 用户端 · 超出范围自动转人工 | 用户端 · 人工服务与满意度评价 |
| --- | --- |
| ![转人工](docs/screenshots/11-user-handoff.png) | ![评价](docs/screenshots/12-user-rated.png) |

| 管理后台 · 运营总览 | 管理后台 · 人工工单工作台 |
| --- | --- |
| ![运营总览](docs/screenshots/05-admin-overview.png) | ![人工工单](docs/screenshots/08-admin-handoffs.png) |

| 管理后台 · 满意度分析 | 管理后台 · FAQ 知识库 |
| --- | --- |
| ![满意度分析](docs/screenshots/09-admin-satisfaction.png) | ![FAQ 知识库](docs/screenshots/10-admin-faqs.png) |

更多截图（我的对话、用户登录弹窗、管理端登录、对话记录与详情抽屉）见 [`docs/screenshots/`](docs/screenshots/)：`03-history.png`、`13-user-auth-modal.png`、`04-admin-login.png`、`06-admin-conversations.png`、`07-admin-conversation-detail.png`。

---

## 快速开始（Docker Compose）

前置：Docker 24+ 与 Docker Compose v2。

```bash
# 1. 准备环境变量（.env 不入库；从模板复制后按需修改）
cp .env.example .env
# 必填：JWT_SECRET、POSTGRES_PASSWORD、DATABASE_URL、ADMIN_EMAIL、ADMIN_PASSWORD（Compose 会校验缺失项，不再提供演示默认凭据）

# 2. 构建并启动全栈（postgres / redis / qdrant / api / web）
docker compose up -d --build

# 3. 查看状态与日志
docker compose ps
docker compose logs -f api
```

启动完成后：

| 入口 | 地址 | 说明 |
| --- | --- | --- |
| 用户端 | http://localhost:8088 | 在线咨询、我的对话（未登录可看欢迎页，**提问需先登录或注册**） |
| 管理后台（独立入口） | http://localhost:8088/admin | 运营总览、对话记录、人工工单、满意度分析、FAQ 管理；未登录跳转 `/admin/login` |
| 健康检查 | http://localhost:8088/api/health | 返回 postgres / redis / qdrant 连通状态 |

用户端与管理端是**两个独立应用、两套独立认证体系**：用户端（`/`、`/history`）不出现在任何管理入口，只使用客户会话（Cookie `aster_token`，JWT `scope=customer`，**仅注册客户账号**）；管理端（`/admin/*`，暗色控制台）只使用管理会话（Cookie `aster_admin_token`，JWT `scope=admin`，仅 `role=admin` 账号），登录/登出走 `/api/admin/auth/*`，与客户会话互不影响、互不通用——同一浏览器可同时保持两边登录，客户会话不能调用管理端 API，管理会话也不能调用用户端 API；管理员账号不能从用户端登录，普通客户账号不能从管理端登录。管理端为独立代码分包，用户端不会加载管理端代码与接口。

**用户端提问需登录**：未登录访客可以浏览欢迎页与示例问题，但不创建任何会话，也不能调用对话接口（直接 `POST /api/conversations` 返回 401；`POST /api/auth/guest` 已关闭，返回 403 `login_required`）。点击示例问题、在输入框发送或打开「我的对话」时会弹出登录/注册框；登录/注册成功后，刚才被打断的那条问题会自动发送并开始回答。退出登录会清除客户 Cookie 并回到未登录态，不再自动创建游客。`users.is_guest` 仅用于兼容种子演示数据中的历史游客记录，游客会话不能登录、不能提问。

管理端账号使用你在 `.env` 中设置的 `ADMIN_EMAIL` / `ADMIN_PASSWORD` 创建；生产环境请勿使用示例占位值。

**关于大模型**：`LLM_PROVIDER=auto` 时，配置了 `LLM_API_KEY` 会使用 OpenAI 兼容接口，未配置则使用内置**演示引擎**（关键词意图分类 + 规则回答，零外部依赖，便于离线验收）；也可以显式设置 `LLM_PROVIDER=demo` 进行离线运行。填入任意 OpenAI 兼容 API Key 并重启 `api` 即自动切换为真实大模型，无需改代码：

```bash
# .env
LLM_PROVIDER=openai
LLM_BASE_URL=https://api.deepseek.com/v1
LLM_API_KEY=sk-xxxxxxxx
LLM_MODEL=deepseek-chat
```

向量化默认使用内置 `local` 特征哈希嵌入（384 维，支持中文同义词扩展与字符 n-gram），无需外部 Embedding 服务；也可切换为 OpenAI 兼容 `/embeddings` 接口（见部署文档）。

---

## 本地开发

```bash
# 仅启动基础服务（数据库/缓存/向量库/API 暴露到 127.0.0.1 非默认端口，避免与本机服务冲突）
docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d postgres redis qdrant api

# 前端热更新开发（Vite 代理 /api → http://127.0.0.1:18088）
cd frontend && npm install && npm run dev   # http://localhost:5173

# 后端本地运行（需本机安装 Go 1.25+，并让 .env 指向本地端口）
cd backend && go run ./cmd/server
```

开发覆盖文件 `docker-compose.dev.yml` 暴露端口：PostgreSQL `15433`、Redis `26380`、Qdrant `16333/16334`、API `18088`。

---

## 项目结构

```
scrm-agent/
├── backend/                     # Go 1.25 后端
│   ├── cmd/server/main.go       # 薄装配层：配置→迁移→种子→依赖组装→HTTP 服务
│   └── internal/
│       ├── app/                 # HTTP 装配：路由表、中间件、健康检查；不承载业务实现
│       ├── identity/            # 用户、客户/管理员双会话认证、用户仓储与种子
│       ├── knowledge/           # FAQ 管理、混合检索、向量索引同步、知识库种子
│       ├── conversation/        # 会话/消息/评分、AI 对话编排、人工工单、SSE
│       ├── analytics/           # 管理端运营总览与满意度聚合查询
│       ├── demo/                # SEED_DEMO_DATA 演示数据夹具
│       └── platform/            # 无业务语义基础设施
│           ├── ai/              # 大模型客户端、本地/OpenAI Embedding、演示引擎
│           ├── cache/           # Redis 缓存、分布式锁、限流、在线统计
│           ├── config/          # 环境变量解析与校验
│           ├── database/        # pgx 连接池、内嵌 SQL 迁移
│           ├── httpx/           # JSON 响应、请求解码、应用错误 → HTTP 错误映射
│           ├── apperr/          # 跨模块共享的错误类型
│           ├── realtime/        # 进程内/Redis Pub-Sub 事件 Hub
│           └── vector/          # Qdrant REST 客户端
├── frontend/                    # React 18 + Vite + TypeScript + Tailwind
│   ├── nginx.conf               # SPA 回退 + /api 反向代理 + 静态资源缓存
│   ├── Dockerfile               # 多阶段构建 → Nginx 运行时
│   └── src/
│       ├── app/                 # 入口与路由：App、AdminApp、UserLayout
│       ├── features/
│       │   ├── auth/            # 客户会话 Context、登录弹窗、认证 API 与类型
│       │   ├── conversation/    # 用户端对话/历史页面、组件、Context、API、类型与业务元数据
│       │   └── admin/           # 管理端独立认证、API、类型、布局、抽屉与各管理页面
│       └── shared/              # 无业务语义复用：http、通用 UI、格式化、主题、SSE、Toast
├── docs/ARCHITECTURE.md         # 目录职责、依赖规则与新增功能指南
├── docs/DEPLOYMENT.md           # 部署配置、上线流程、备份、安全与排障
├── scripts/e2e-api.mjs          # API 端到端验收脚本（演示引擎 68 项 / 真实大模型 70 项）
├── SECURITY.md                  # 安全策略与漏洞报告渠道
├── .github/workflows/ci.yml     # CI：后端/前端检查、Compose 校验与镜像构建
├── docker-compose.yml           # 生产编排（仅 web 对外暴露端口）
├── docker-compose.dev.yml       # 本地调试覆盖（基础服务映射到 127.0.0.1）
├── .env.example                 # 环境变量模板（复制为 .env 后按需修改，.env 不入库）
├── CONTRIBUTING.md              # 贡献指南
├── LICENSE                      # MIT 许可证
├── AGENTS.md                    # AI 协作约定
└── README.md
```

---

## API 一览

认证方式：两套互不通用的 JWT（HS256）会话，均写入 HttpOnly Cookie，同时支持 `Authorization: Bearer <token>`（仍需满足对应 scope）：

- **客户会话**：Cookie `aster_token`，JWT 含 `scope=customer`，**仅注册客户账号**（`role=customer` 且 `is_guest=false`）；用于 `/api/auth/*` 与 `/api/conversations/*`。未登录 / 游客账号 / 管理账号访问均返回 401；管理员账号从 `/api/auth/login` 登录返回通用 401。
- **管理会话**：Cookie `aster_admin_token`，JWT 含 `scope=admin`，仅 `role=admin` 账号；登录/登出/当前管理员走 `/api/admin/auth/login|logout|me`，其余 `/api/admin/*` 均要求该会话（客户 token 调用返回 401）。普通客户账号从管理端登录返回通用 401。未登录访问管理端只显示登录页，不会创建任何客户会话。

错误统一返回 `{ "error": { "code": "...", "message": "..." } }`。

| 方法 | 路径 | 权限 | 说明 |
| --- | --- | --- | --- |
| GET | `/api/health` | 公开 | 健康检查（postgres / redis / qdrant） |
| GET | `/api/meta` | 公开 | 当前引擎模式、向量维度、检索阈值等运行时信息 |
| POST | `/api/auth/guest` | — | 已关闭：游客会话不支持，返回 403 `login_required`（提问需先登录/注册） |
| POST | `/api/auth/register` | 公开 | 邮箱注册并写入客户会话 Cookie |
| POST | `/api/auth/login` | 公开 | 客户登录 |
| POST | `/api/auth/logout` | 公开 | 退出登录 |
| GET | `/api/auth/me` | 客户会话 | 当前客户信息（未登录 401） |
| POST | `/api/admin/auth/login` | 公开 | 管理员登录（独立会话 Cookie `aster_admin_token`，不改动客户会话） |
| POST | `/api/admin/auth/logout` | 公开 | 管理员退出（仅清除管理会话） |
| GET | `/api/admin/auth/me` | 管理员会话 | 当前管理员信息 |
| POST | `/api/conversations` | 登录 | 创建会话 |
| GET | `/api/conversations?limit=&offset=` | 登录 | 我的会话列表（仅含至少一条消息的会话） |
| GET | `/api/conversations/{id}` | 登录 | 会话详情（消息、评分、工单） |
| POST | `/api/conversations/{id}/messages` | 登录 | 发送消息（核心对话接口，返回 `conversation / handoff / handoff_reason / engine`） |
| POST | `/api/conversations/{id}/handoff` | 登录 | 主动转人工 |
| POST | `/api/conversations/{id}/resolve` | 登录 | 用户结束会话 |
| POST | `/api/conversations/{id}/rating` | 登录 | 提交/更新满意度评分（1–5 星 + 评论） |
| GET | `/api/conversations/{id}/events` | 登录 | SSE 事件流：新消息（`message`）、会话状态变化（`conversation`）、AI 处理阶段（`stage`）、流式回答增量（`delta`） |
| GET | `/api/admin/events` | 管理员会话 | SSE 事件流：工单队列变化（`tickets`），经 Redis Pub/Sub 跨实例广播，供工单页与待处理角标实时刷新 |
| GET | `/api/admin/overview?days=` | 管理员会话 | 运营总览（KPI、趋势、意图分布、状态/评分分布、最近对话） |
| GET | `/api/admin/conversations?intent=&status=&rating=&q=&from=&to=&page=&page_size=` | 管理员会话 | 对话记录筛选与分页 |
| GET | `/api/admin/conversations/{id}` | 管理员会话 | 会话详情 + 用户信息 |
| GET | `/api/admin/handoffs?status=` | 管理员会话 | 人工工单列表（`waiting / active / resolved`） |
| POST | `/api/admin/handoffs/{id}/claim` | 管理员会话 | 接入工单（会话进入人工模式） |
| POST | `/api/admin/handoffs/{id}/messages` | 管理员会话 | 人工回复（等待中的工单会自动转为服务中） |
| POST | `/api/admin/handoffs/{id}/resolve` | 管理员会话 | 结束工单（写入系统提示，邀请评分） |
| GET | `/api/admin/analytics/satisfaction?days=` | 管理员会话 | 满意度分析（均值、好评率、覆盖率、趋势、分布、意图维度、最近评价） |
| GET | `/api/admin/faqs` | 管理员会话 | FAQ 列表 |
| POST | `/api/admin/faqs` | 管理员会话 | 新增 FAQ 并同步向量索引 |
| PUT | `/api/admin/faqs/{id}` | 管理员会话 | 更新 FAQ 并同步向量索引 |
| DELETE | `/api/admin/faqs/{id}` | 管理员会话 | 删除 FAQ 并移除向量索引 |
| POST | `/api/admin/faqs/reindex` | 管理员会话 | 全量重建 FAQ 向量索引 |

---

## 交互性能设计

- **实时推送替代轮询**：会话内新消息、人工接入/结束、AI 回复通过 SSE 在毫秒级送达（原人工模式用户端 2.5s、管理端 5s 轮询）；事件经 Redis Pub/Sub（频道 `aster:realtime`）跨实例广播，支持 API 多副本横向扩展，Redis 不可用时自动降级为进程内投递；SSE 使用 `X-Accel-Buffering: no` 与 15s 心跳穿越 Nginx，浏览器端自动重连，连续失败 4 次后关闭连接并降级为轮询 + 30s 重试。
- **流式回答**：大模型请求使用 `stream=true`，增量解析器实时提取 JSON 回答信封中的 `answer` 字段；只有前缀已确认 `grounded=true && need_human=false && confidence>=阈值` 时才推送 `delta` 事件，否则整段抑制并走转人工，保证用户不会先看到将被撤回的回答；增量在服务端按 24 字 / 60ms 合并后发布，兼顾流畅度与 Redis 负载；网关不支持流式时自动回退非流式 JSON 解析；每次回复日志附带 `ttft`（首字耗时）。
- **发送队列与乐观渲染**：用户消息入队即显示（含新建会话首条消息），无需等待建会话/接口返回；回复期间输入框保持可编辑，连续发送的消息按序投递，失败时自动回填到输入框；服务端快照只增不减，避免旧响应回滚界面。
- **关键路径压缩**：强信号问句跳过 LLM 意图识别（少一次模型往返）；会话详情 3 个独立查询并发执行；消息写入合并为单条 CTE；意图/标题/消息分析合并为一次 SQL；每次回复输出 `[chat] ... classify/search/answer/total` 分段耗时日志便于定位瓶颈。
- **交互反馈**：等待期间展示阶段提示（识别意图 → 检索知识库 → 生成回答）；管理端回复本地即时上屏并与实时刷新去重；管理后台工单页与侧边角标实时更新并显示连接状态。

---

## FAQ 向量索引一致性（PG ↔ Qdrant 双写）

PostgreSQL 的 `faqs` 表是唯一事实源，Qdrant 索引按“立即写穿 + 后台最终一致”收敛，不改变现有 PG + Qdrant + Redis 架构：

- **事务性 Outbox**：FAQ 新增/更新/删除时，业务行与 `faq_vector_outbox` 任务在同一数据库事务提交（每 FAQ 一条合并任务，带递增 `revision`；删除保留墓碑任务），任何一步失败都不会出现“FAQ 已改但没人同步向量”的丢任务情况。
- **读己之写 + 自动重试**：写接口在事务提交后立即在索引锁内尝试同步 Qdrant（成功返回 `indexed:true`）；失败则返回 `indexed:false` 并提示“已进入后台自动重试队列”，worker 按 2s→4s→…→60s 指数退避重试，完成时仅清理与当前 `revision` 匹配的任务，不会误删并发产生的新写入。
- **串行化索引写**：FAQ 写穿、全量重建、对账统一经进程内互斥锁 + Redis 分布式锁（`aster:lock:faq-index`）串行执行，避免并发更新乱序覆盖或重建期间被旧快照覆盖；Redis 不可用时降级为进程内串行。
- **版本化向量 + 定期对账**：Qdrant payload 记录 `version = faqs.updated_at`（微秒）；启动时与每 `FAQ_RECONCILE_INTERVAL_SECONDS`（默认 300s）对账，缺失/过期向量自动重新入队补齐，非活跃或已删除 FAQ 的孤儿向量直接清理。
- **索引指纹**：`faq_index_state` 记录当前 Embedding 管线指纹（`provider:dim:collection`）；指纹变化（即使向量维度相同）或集合被重建时，启动自动全量重建并批量 Embedding，避免新旧模型向量混用。
- **可观测性**：`/api/health` 的 `checks.faq_sync` 报告 `ok / pending:N / retrying:N`（存在重试任务时整体状态为 `degraded`）；重建与对账日志以 `[faq-sync]` 前缀输出。

---

## 验证

```bash
# 1. 后端构建、静态检查与单元测试
cd backend && go build ./... && go vet ./... && go test ./...

# 2. 前端单元测试、类型检查与生产构建
cd frontend && npm test && npm run build

# 3. API 端到端验收（需要完整本地服务与 ADMIN_EMAIL/ADMIN_PASSWORD，会写入测试数据）
node --env-file=.env scripts/e2e-api.mjs                       # 默认 http://127.0.0.1:18088
node --env-file=.env scripts/e2e-api.mjs http://127.0.0.1:8088  # 也可直接针对 Nginx 入口
```

E2E 脚本覆盖范围：健康检查、未登录拦截（匿名创建会话 401、`/api/auth/guest` 403）、注册登录与退出会话失效、多轮上下文追问、三类意图识别、越界自动转人工、人工接管/回复/结束、评分与更新、历史记录与数据隔离、管理后台总览/筛选/搜索/满意度、FAQ 增删改实时向量同步与重建索引、会话持久化、Redis 限流 `429 + Retry-After`，以及客户/管理双会话隔离（管理员不能走用户端登录、客户不能走管理端登录、两种会话不能互调对方 API、管理端 `/api/admin/auth/me`）。脚本每次运行会注册 3 个客户账号（注册接口按 IP 限流 10 次/10 分钟），连续频繁运行时如遇注册 429 请等待窗口过期或清理 `aster:ratelimit:auth:register:*`。

脚本会读取 `/api/meta` 的 `llm_mode` 自动切换断言模式：`demo`（内置演示引擎）输出确定，内容断言严格比对固定文案；`openai:*`（真实大模型）措辞会波动，内容断言改为结构化校验（已作答、未转人工、知识库引用命中），并额外校验「带个人背景的政策问题正常作答」与「纯个人实时状态查询转人工」两项语义策略。

---

## 文档

- **[docs/DEPLOYMENT.md](docs/DEPLOYMENT.md)** — 生产部署配置、环境变量逐项说明、大模型/Embedding 接入、域名与 HTTPS、备份恢复、升级回滚、安全清单与故障排查。
- **[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)** — 前后端目录职责、模块依赖规则与新增功能放置指南。
- **[CONTRIBUTING.md](CONTRIBUTING.md)** — 本地开发、验证命令、提交规范与 Pull Request 清单。
- **[SECURITY.md](SECURITY.md)** — 安全策略、漏洞报告方式与部署者安全责任。

---

## 参与贡献

欢迎提交 Issue 和 Pull Request。开始之前请阅读 [CONTRIBUTING.md](CONTRIBUTING.md) 与 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)，遵循现有模块边界和验证要求：

```bash
go -C backend build ./...
go -C backend vet ./...
go -C backend test ./...
npm --prefix frontend test
npm --prefix frontend run build
```

CI 会执行与上面相同的检查，并校验 Compose 配置与前后端镜像构建；提交 Pull Request 前请确保本地检查通过。

## 安全提示

- 不要提交 `.env`、真实密钥、访问令牌或生产数据；仓库只保留 [.env.example](.env.example)。如密钥曾进入版本库，请立即轮换。
- 生产部署前请完成 [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) 中的上线前准备与安全加固清单；验收脚本会写入测试数据，不要直接对生产库运行。
- 发现安全问题请不要在公开 Issue 中披露可利用细节；报告方式见 [SECURITY.md](SECURITY.md)。

## 许可证

本项目基于 [MIT License](LICENSE) 开源。
