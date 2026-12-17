# 架构说明

本文说明 Aster 智能客服 Agent 的模块边界、依赖规则和新增功能放置约定。目录按业务能力组织，外部接口、JSON 字段、错误码与文案、SSE 事件、数据库 schema 与环境变量构成需要保持兼容的契约。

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
    ├── demo/                          # SEED_DEMO_DATA 演示数据夹具
    └── platform/                      # 无业务语义基础设施
        ├── ai/                        # OpenAI 兼容模型客户端、Embedding、演示引擎、流式解析
        ├── apperr/                    # 共享错误类型（校验/限流/忙/禁止/未找到/冲突）
        ├── cache/                     # Redis 缓存、锁、限流、在线统计
        ├── config/                    # 环境变量解析与校验
        ├── database/                  # pgx 连接池、内嵌 SQL 迁移（migrations/ 只读历史文件）
        ├── httpx/                     # JSON 响应、请求解码、应用错误到 HTTP 错误信封的映射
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

> 补充：`conversation/repository_admin.go` 承载管理端会话筛选查询，属于会话读取能力；`analytics/repository.go` 只做总览/满意度聚合，并通过 `conversation.Repository` 的公开方法获取最近会话。演示数据 `demo.SeedDemoData` 是启动夹具，不参与请求路径。

## 3. 后端依赖规则

### 允许

```text
cmd/server ─┬─▶ app ─▶ identity / knowledge / conversation / analytics
            └─▶ 全部业务模块与 platform（构造与注入依赖）

conversation ─▶ identity                         （CurrentUser、UserReader 接口）
conversation ─▶ knowledge                        （FAQRetriever 接口 + knowledge.Hit 公开类型）
analytics    ─▶ conversation                     （ConversationLister 接口 / ConversationSummary 类型）
demo         ─▶ conversation（仅 RetrievalRef） + platform/database
identity / knowledge / analytics / business ─▶ platform/*
```

- 业务模块之间需要窄接口时，在**消费方**定义接口（例如 `conversation.FAQRetriever`、`conversation.UserReader`），由装配层把实现方注入。
- 需要跨模块读取时，使用对方包的导出类型/导出方法（例如 `analytics` 通过 `ConversationLister` 接口消费 `conversation.Repository.AdminListConversations`）。
- `platform/*` 只依赖第三方库和标准库；跨模块共享的技术工具放这里（如 `httpx.WriteServiceError`、`database.IsNoRows`、`apperr`）。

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
│   ├── conversation/           # 对话业务域：客户 API、类型、业务元数据、Context、
│   │                           # ChatPage/HistoryPage、对话组件（侧栏、评分卡、徽章等）
│   └── admin/                  # 管理端业务域：AdminAuthContext、管理 API、类型、布局、
│                               # 抽屉/消息线程/AdminUI、各管理页面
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
