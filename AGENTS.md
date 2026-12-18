# AGENTS.md

本仓库是 Go 后端 + React/TypeScript 前端的模块化单体。开始工作前先读 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)；完整文档入口见 [docs/README.md](docs/README.md)，面向用户的说明见 [README.md](README.md) / [README.en.md](README.en.md)。

## 开发约定

- 保持现有 HTTP 方法/路径、JSON 字段、错误码与文案、SSE 事件、数据库 schema、环境变量名、默认端口、前端路由与文案的兼容性；确实需要改变契约时，同步更新文档、测试与调用方，并在 PR 中说明。
- 不升级依赖、不更换框架或构建工具、不改变 Docker/Nginx 语义，除非任务明确要求并在 PR 中说明原因。
- 不修改已有数据库迁移文件；新增 schema 只新增下一个编号的迁移。
- 不提交 `.env` 真实值、密钥、本地私有目录或构建产物；变量名参考 `.env.example`。
- 不随意删除导出符号或功能；破坏性变更先讨论。
- 避免 `reset --hard`、`clean -fd`、`rebase`、`force push` 等破坏性 Git 操作。

## 后端（`backend/`）

- 分层方向：`cmd/server`、`internal/app`（薄路由/装配）→ 业务模块 → `internal/platform`（无业务语义基础设施）。
- 业务模块：`identity`（用户与双会话认证）、`profile`（服务画像与版本）、`knowledge`（FAQ 管理/检索/索引同步/来源文档）、`conversation`（会话/消息/评分/人工工单/SLA/外部渠道/数据导出/SSE）、`analytics`（只读运营聚合）、`audit`（管理写操作审计）、`apikey`（只读 API Key）、`widget`（网站嵌入组件）、`webhook`（Webhook outbox 与投递）、`demo`（演示数据夹具）。
- 同一能力的 HTTP、服务、仓储、类型放同一业务目录；路由只在 `internal/app/server.go` 注册，依赖只在 `cmd/server/main.go` 与 `app` 装配。
- 跨模块只走公开接口/导出类型：`conversation` 可依赖 `identity` 与 `knowledge` 的公开出口；`analytics` 可依赖 `conversation`；`identity`、`knowledge` 不得反向依赖；禁止循环。窄接口定义在消费方并注入（见 `conversation.FAQRetriever`、`conversation.UserReader`）。
- `platform` 只放 `ai/cache/config/database/httpx/observability/buildinfo/apperr/realtime/vector` 这类无业务语义代码；禁止新增 `common` 杂物袋来消除依赖，也禁止把业务规则搬进 `platform`。
- 新功能：先在对应业务模块内加 handler/service/repository/models，再在 `app` 注册路由、`main` 注入依赖。示例见架构文档。
- 数据库迁移只放 `internal/platform/database/migrations/`。

## 前端（`frontend/src/`）

- `app/` 只做入口、路由与 Providers（`App.tsx`、`AdminApp.tsx`、`UserLayout.tsx`）；管理端页面必须在 `app/AdminApp.tsx` 中保持按页面懒加载，不要把页面从 barrel 里静态导出。
- `features/auth`（客户会话）、`features/conversation`（对话/历史及业务元数据、徽章）、`features/embed`（嵌入 iframe 对话页）、`features/admin`（管理端）各自拥有 API、类型、hooks/context、组件与页面。
- 跨 feature 只从对方 `index.ts` 导入公开出口；不能深挖另一个 feature 的 pages/components/api。`features/conversation/index.ts` 只导出 meta/Badges/类型，不导出页面。
- `shared/` 只放无业务语义的 http 封装、通用 UI（Modal/Logo/Avatar/RichText/StarRating）、格式化、主题、SSE Hook、Toast；业务状态/意图元数据不能放 `shared/`。
- 新功能：在对应 feature 加 API 方法、类型、Hook/组件/页面；只有新路由才改 `app` 路由表。API 调用必须跟业务页面在同一 feature 内。

## 验证

```powershell
go -C backend build ./...
go -C backend vet ./...
go -C backend test ./...
npm --prefix frontend test
npm --prefix frontend run build   # tsc --noEmit && vite build
```

可选：`node --env-file=.env scripts/e2e-api.mjs`（需要已运行的 API/依赖基础设施与管理员凭据；不要在未执行时声称通过）。
