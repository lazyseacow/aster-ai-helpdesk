简体中文 | [English](README.en.md)

# Aster AI Helpdesk

Aster AI Helpdesk 是一个可私有化部署的智能客服与人工协作平台。它用“服务画像 + 已发布知识 + 回答校验 + 人工兜底”完成从知识运营到工单协作的闭环，而不是一个只做闲聊的套壳聊天机器人。

它不绑定具体行业：品牌、助手身份、欢迎语、快捷问题、意图和知识分类都由后台配置；默认只提供通用服务模板和少量入门 FAQ。部署方需要配置自己的服务画像、导入并发布自己的知识，才能用于真实业务。常见场景包括企业内部 IT/HR 服务台、物业报修、政务咨询、教育或 SaaS 客户支持等。

> 技术栈：**Go + React/TypeScript + PostgreSQL + Qdrant + Redis + Docker Compose**，MIT License。当前版本见 [VERSION](VERSION) 与 [CHANGELOG.md](CHANGELOG.md)。

**适合：**需要私有化部署、希望回答基于已审核的 FAQ/文档、在低置信或超出范围时转人工，并且需要权限、审计、多工作区或开放集成的团队。

**不适合：**期待零配置开箱即用的行业知识包、开放域自由对话、自主执行业务操作，或希望直接内置 PDF/Word 解析、OCR 和各家 IM 供应商 SDK 的场景。

## 快速开始（本地验收）

前置条件：Docker 24+ 与 Docker Compose v2，`8088` 端口空闲。仅体验项目时不需要安装 Go 或 Node.js。以下命令均在仓库根目录执行。

### 1. 创建本地验收用 `.env`

下面的配置**仅用于本地验收**：使用离线确定性演示引擎、HTTP 本地 Cookie、固定示例管理员口令。`.env` 已被 `.gitignore` 忽略，不要把其中的示例值用于生产。如果仓库根目录已有 `.env`，请不要覆盖，只把下列本地验收项合并进去。

Bash / Git Bash / WSL：

```bash
cat > .env <<'EOF'
# 仅用于本地验收，禁止用于生产
APP_ENV=development
APP_PORT=8088
CORS_ORIGINS=http://localhost:8088,http://127.0.0.1:8088
COOKIE_SECURE=false
POSTGRES_PASSWORD=aster-local-db-password
DATABASE_URL=postgres://aster:aster-local-db-password@postgres:5432/aster?sslmode=disable
JWT_SECRET=local-only-jwt-secret-not-for-production-0123456789
ADMIN_NAME=Local Admin
ADMIN_EMAIL=admin@aster.local
ADMIN_PASSWORD=Admin@12345
LLM_PROVIDER=demo
EMBEDDING_PROVIDER=local
EMBEDDING_DIM=384
SEED_DEMO_DATA=false
EOF
```

Windows PowerShell：

```powershell
@'
# 仅用于本地验收，禁止用于生产
APP_ENV=development
APP_PORT=8088
CORS_ORIGINS=http://localhost:8088,http://127.0.0.1:8088
COOKIE_SECURE=false
POSTGRES_PASSWORD=aster-local-db-password
DATABASE_URL=postgres://aster:aster-local-db-password@postgres:5432/aster?sslmode=disable
JWT_SECRET=local-only-jwt-secret-not-for-production-0123456789
ADMIN_NAME=Local Admin
ADMIN_EMAIL=admin@aster.local
ADMIN_PASSWORD=Admin@12345
LLM_PROVIDER=demo
EMBEDDING_PROVIDER=local
EMBEDDING_DIM=384
SEED_DEMO_DATA=false
'@ | Set-Content -Path .env -Encoding ascii
```

### 2. 启动并确认健康

```bash
docker compose up -d --build
docker compose ps
curl -fsS http://localhost:8088/api/health
```

首次构建需要下载镜像与编译，耗时取决于网络。

### 3. 打开并体验

| 入口 | 地址 | 说明 |
| --- | --- | --- |
| 用户端 | <http://localhost:8088> | 注册或登录后提问、查看“我的对话”、转人工与评分 |
| 管理后台 | <http://localhost:8088/admin> | 本地示例管理员：`admin@aster.local` / `Admin@12345` |
| 健康检查 | <http://localhost:8088/api/health> | PostgreSQL / Redis / Qdrant / FAQ 同步状态 |

首次启动会自动执行数据库迁移、创建管理员、写入通用默认服务画像和少量入门 FAQ；这些 FAQ 只用于跑通流程，正式使用前请替换为自己的知识。

停止本地栈：`docker compose down`（保留数据卷）；`docker compose down -v` 会同时删除本地数据卷，请只在可丢弃数据的验收环境执行。

### 本地验收配置与生产配置的区别

仓库的 [.env.example](.env.example) 是**生产导向**的模板（`APP_ENV=production`、HTTPS Cookie、真实模型、强密钥占位值）。按原样复制到 `.env` 启动生产会被配置校验拒绝或缺少真实模型配置，不应把它直接当作本地验收配置使用。上面的最小 `.env` 和它不同：

| 配置项 | 本地验收（上面的 `.env`） | 生产配置（[docs/DEPLOYMENT.md](docs/DEPLOYMENT.md)） |
| --- | --- | --- |
| `APP_ENV` | `development` | `production` |
| `LLM_PROVIDER` | `demo`：离线确定性演示引擎，不调用模型 | `openai`：配置真实 OpenAI 兼容模型与密钥 |
| `COOKIE_SECURE` / 入口 | `false` / HTTP `localhost` | `true` / 仅 HTTPS，并精确配置 `CORS_ORIGINS` |
| 数据库、JWT、管理员凭据 | 固定示例值，仅本机使用 | 强随机密码/密钥与真实管理员邮箱，妥善保管 |
| 内部端口 | 默认仅 `web` 暴露 8088 | 不暴露 PostgreSQL/Redis/Qdrant/API；不使用开发覆盖文件 |
| 数据与备份 | 可丢弃的本地数据卷 | 按 [上线流程](docs/DEPLOYMENT.md) 备份、恢复演练、升级与安全加固 |

### 接入真实模型

本地验收想用真实模型时，把 `.env` 中的 `LLM_PROVIDER` 改为 `openai`，并提供任意 OpenAI 兼容的 `/chat/completions` 服务：

```env
LLM_PROVIDER=openai
LLM_BASE_URL=https://api.deepseek.com/v1
LLM_API_KEY=sk-your-real-key
LLM_MODEL=deepseek-chat
```

默认使用内置 `local` 哈希嵌入（384 维），也可切换 OpenAI 兼容 Embedding；配置、超时、维度校验、故障回退和向量重建说明见 [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) 第 4 节。修改 `.env` 后执行 `docker compose up -d api` 让 API 按新环境重建；确认启动日志不再显示演示引擎。

## 核心能力

| 能力 | 说明 |
| --- | --- |
| 可配置服务与知识分类 | 管理端配置品牌、助手身份、欢迎语、快捷问题、业务范围、意图与知识分类、补充规则；每次保存生成不可变版本并支持回滚，无需重建镜像 |
| 可信知识问答 | FAQ 与来源文档分块进入混合检索（Qdrant 稠密向量 + BM25 词法）；回答必须引用本次实际提供的已发布知识，引用缺失/无效、低置信或超出范围会转人工；支持 SSE 流式回答 |
| 知识运营 | CSV/JSON 批量导入（最多 500 条）、草稿/发布/回滚/版本、来源 URL 与有效期；文本/Markdown/静态网页导入分块预览、冲突提示与审核发布；检索评测和端到端 RAG 回归集 |
| 人工协作与 SLA | 工单队列、接入、人工回复、结束评分；团队、成员、工单分配、默认首响/解决 SLA 与逾期标记；`sla.breached` Webhook 每阶段至多通知一次 |
| 权限、工作区与审计 | `owner / admin / supervisor / agent / analyst` 五类角色与动作级权限、可撤销会话、管理写操作审计；多工作区 RLS 隔离与非 superuser 应用角色 |
| 外部集成 | 网站嵌入组件（独立访客会话与来源白名单）、Scoped 服务端 API Key、HMAC 签名 Webhook、通用签名入站渠道（`email/im/webhook` 网关协议）及可选人工回复回调 outbox；不内置具体企业 IM 供应商 SDK/协议 |
| 客户数据权利 | 异步导出本人账号数据（24 小时产物、10 分钟下载令牌）、删除单条会话、密码确认后注销账号；法律保留阻止删除；运营保留期清理 CLI 默认 dry-run |
| 可观测性与运营 | `request_id`、Prometheus 指标、消息级 Token/估算成本/阶段耗时、管理端运营与用量面板、满意度与意图分析、告警规则示例与本地通知演练 |
| 工程化 | 单元测试、真实 PostgreSQL/Redis/Qdrant 集成 E2E、Docker Compose、CI、Dependabot、安全策略与架构文档 |

## 工作方式

```text
客户 / 网站访客 / 外部渠道
        │
        ▼
Nginx + React SPA ──► Go API ──► 会话编排（服务画像 → 意图 → 混合检索 → 模型 → 引用校验）
                                   ├─► 已发布 FAQ / 来源文档分块：PostgreSQL 为事实源，Qdrant 为向量索引
                                   ├─► 不可信、低置信或超出范围 ──► 人工工单（SLA、Webhook）
                                   ├─► Redis：缓存 / 限流 / 分布式锁 / SSE 跨实例广播
                                   └─► 外部集成 / 审计 / Prometheus 指标
```

一条消息先校验会话归属并限流，再读取最近上下文、按服务画像识别意图、混合检索已发布知识，模型基于检索内容作答并给出引用；服务端校验引用与实际检索结果是否一致，不通过则转人工。人工服务期间客户消息进入工单，不再触发 AI。客户提问需要登录或使用网站嵌入组件的访客会话。

## 已知限制与生产注意事项

- **演示引擎不是生产模型。** `LLM_PROVIDER=demo`（或 `auto` 且未配置 `LLM_API_KEY`）使用离线确定性引擎，只适合界面验收与固定回归；回答质量不代表真实模型。生产请显式配置真实模型并检查启动日志、健康状态与评测结果。
- **引用门禁不等于事实正确。** 服务端检查回答是否引用本次提供的有效知识，防止伪造引用，但不证明知识本身正确或不过期。请建立知识审核流程，用自己脱敏后的真实问题、真实模型扩充评测集；仓库自带的 `evals/golden/general-support.json` 是维护者固定回归集，不是真实流量或生产质量证明。
- **渠道是通用协议，不是现成供应商适配器。** 入站/回复回调只提供签名协议与通用网关语义，真实邮件/企业 IM 需要部署方自己的外部网关适配；没有附件、富文本、卡片或出站回执能力。
- **知识来源范围有限。** 支持文本/Markdown 与静态网页抓取，不解析 PDF/Word/OCR，也不执行 JavaScript；冲突提示只是词面相似度，不能替代人工审核。
- **多工作区仍有边界。** 用户当前属于单一工作区，登录/注册可按 workspace slug 进入；尚无顶栏工作区切换器、跨区成员管理界面与租户配额。应用连接必须使用非 superuser 的 `aster_app` 角色执行 RLS；托管 PostgreSQL 若不能创建角色需由 DBA 预先配置。
- **SLA 通知只到 Webhook outbox。** 没有自动升级、邮件/IM 直发、预警阈值或管理端 outbox 页面；`sla.breached` 每工单阶段至多入队一次，外部投递与重试由 Webhook outbox 负责。
- **在线删除不等于删除所有副本。** 客户导出产物存于 PostgreSQL JSONB，尚未使用对象存储/分片流式；已投递到外部接收方、客户设备、人工留存或备份的数据不在在线级联删除范围内。生产需按隐私政策处理备份保留与外部副本。
- **Token/成本是运营近似值。** 供应商未返回 usage 时记为 0，配置单价后的成本是估算值，不是财务账本。
- **生产上线不能省安全步骤。** 使用强随机密钥、真实管理员邮箱、HTTPS、`COOKIE_SECURE=true`、精确 `CORS_ORIGINS`、不暴露内部端口、`SEED_DEMO_DATA=false`，并完成备份恢复演练与安全加固清单。完整检查见 [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) 与 [SECURITY.md](SECURITY.md)。

## 文档导航

| 文档 | 内容 |
| --- | --- |
| [docs/README.md](docs/README.md) | **文档中心**：当前有效文档与历史记录的导航 |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | 模块边界、后端/前端依赖规则、新增功能应放在哪里 |
| [docs/API.md](docs/API.md) | HTTP/SSE 接口、认证方式、错误格式与兼容性约定 |
| [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) | 生产配置、模型接入、HTTPS、备份恢复、升级回滚、安全加固、排障与验收清单 |
| [docs/archive/README.md](docs/archive/README.md) | **历史记录**：生产审计、版本发布说明与验证证据；不代表当前状态 |
| [CHANGELOG.md](CHANGELOG.md) | 版本变更索引 |
| [CONTRIBUTING.md](CONTRIBUTING.md) | 开发环境、提交前验证与 PR 流程 |
| [SECURITY.md](SECURITY.md) | 漏洞报告与部署者安全责任 |
| [AGENTS.md](AGENTS.md) | 仓库级开发约定与验证命令（面向贡献者与编码代理） |

## 项目结构

```text
aster-ai-helpdesk/
├── backend/
│   ├── cmd/server/                  # 启动与依赖装配：配置 → 迁移 → 种子 → HTTP
│   ├── cmd/retention/               # aster-retention 保留期清理 CLI
│   └── internal/
│       ├── app/                     # 路由与中间件装配
│       ├── identity/                # 用户、双会话认证、RBAC、可撤销会话
│       ├── profile/                 # 服务画像及版本历史
│       ├── knowledge/               # FAQ/来源文档、发布回滚、检索、评测、向量同步
│       ├── conversation/            # 会话编排、消息、工单、评分、导出、渠道、SSE
│       ├── analytics/               # 只读运营聚合
│       ├── audit/                   # 管理写操作审计
│       ├── apikey/                  # 只读 Scoped API Key
│       ├── widget/                  # 网站嵌入组件与访客会话
│       ├── webhook/                 # Webhook 订阅、签名 outbox 与投递 worker
│       ├── demo/                    # 可选演示数据夹具
│       └── platform/                # ai/cache/config/database/httpx/observability/realtime/vector 等基础设施
├── frontend/
│   ├── public/embed.js              # 网站嵌入 SDK
│   └── src/
│       ├── app/                     # 入口、路由与 Providers
│       ├── features/                # auth / conversation / embed / admin
│       └── shared/                  # 无业务语义的通用基础设施
├── docs/
│   ├── README.md                    # 文档中心
│   ├── ARCHITECTURE.md / API.md / DEPLOYMENT.md
│   └── archive/                     # 历史审计、发布说明与验证证据（已归档）
├── scripts/                         # API E2E、RAG 评测、备份恢复与告警演练
├── evals/golden/                    # 固定 RAG 回归问题集
├── ops/prometheus/                  # 可选 Prometheus 告警规则示例
├── .github/workflows/               # CI 与 tag 发布 workflow
├── docker-compose.yml               # 默认编排（仅 web 对外暴露端口）
├── docker-compose.dev.yml           # 本地开发端口覆盖（仅绑定 127.0.0.1）
├── .env.example                     # 环境变量样例（不含真实密钥）
├── CHANGELOG.md / CONTRIBUTING.md / SECURITY.md / AGENTS.md
└── LICENSE (MIT)
```

## 开发与验证

需要 Go 1.25+、Node.js 22+ 与 npm（运行完整容器栈只需 Docker）。首次运行前端检查前先安装依赖：`npm --prefix frontend ci`。

```bash
# 后端
go -C backend build ./...
go -C backend vet ./...
go -C backend test ./...
node scripts/check-go-coverage.mjs 20

# 前端
npm --prefix frontend test
npm --prefix frontend run build   # tsc --noEmit && vite build
```

前端本地联调：

```bash
# 基础服务与 API（开发覆盖：API 暴露到 127.0.0.1:18088，依赖端口见 docker-compose.dev.yml）
docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d --build postgres redis qdrant api

# Vite 开发服务器将 /api 代理到 127.0.0.1:18088
npm --prefix frontend install
npm --prefix frontend run dev
```

API E2E 与 RAG/备份演练需要已运行的一次性环境（见 [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) 第 10 节或 [.github/workflows/ci.yml](.github/workflows/ci.yml)）和管理员凭据，并会写入测试数据，**不要对生产库运行**。示例：

```bash
node --env-file=.env scripts/e2e-api.mjs http://127.0.0.1:18088
node --env-file=.env scripts/e2e-extended.mjs http://127.0.0.1:18088
node --env-file=.env scripts/eval-rag.mjs http://127.0.0.1:18088 \
  --dataset evals/golden/general-support.json --seed-fixtures
node scripts/verify-backup-restore.mjs
```

更多脚本、期望检查项与注意事项见 [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) 与 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 参与贡献

欢迎 Issue 和 PR。开始前请阅读 [CONTRIBUTING.md](CONTRIBUTING.md)、[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) 与 [AGENTS.md](AGENTS.md)。接口或 schema 变更需同步更新文档、测试与调用方；安全漏洞请按 [SECURITY.md](SECURITY.md) 私密报告，不要公开利用细节。

## 许可证

本项目基于 [MIT License](LICENSE) 开源。
