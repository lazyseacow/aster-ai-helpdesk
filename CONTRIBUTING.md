# 贡献指南

感谢你愿意改进 Aster AI Helpdesk。提交 Issue 或 Pull Request 前，请先阅读 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) 和 [AGENTS.md](AGENTS.md)。

## 开发环境

- Go 1.25+
- Node.js 22+ 与 npm
- Docker 24+ 与 Docker Compose v2（用于本地 PostgreSQL、Redis、Qdrant）

```bash
# 1. 准备本地环境变量（.env 不会被提交，不要写入真实生产密钥）
# 本地验收/开发直接使用 README「快速开始（本地验收）」中的 .env 片段；
# 需要完整模板时再 cp .env.example .env，并把生产导向的占位值改为本机值。

# 2. 启动本地基础服务（端口见 docker-compose.dev.yml）
docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d postgres redis qdrant api

# 3. 启动前端开发服务器（Vite 将 /api 代理到 127.0.0.1:18088）
cd frontend && npm install && npm run dev

# 4. 或在本机运行后端（需本机 Go 1.25+，并确保数据库/Redis/Qdrant 地址本机可访问）
cd backend && go run ./cmd/server
```

## 提交前验证

请在本地依次执行并确保通过：

```bash
go -C backend build ./...
go -C backend vet ./...
go -C backend test ./...
node scripts/check-go-coverage.mjs 20
npm --prefix frontend test
npm --prefix frontend run build
```

如果改动了 API 行为，且本地已有可用的完整服务，可以运行 `node --env-file=.env scripts/e2e-api.mjs` 做端到端验证；脚本需要 `ADMIN_EMAIL` / `ADMIN_PASSWORD`，并会写入测试数据，不要对生产库运行。
涉及知识运营、管理员 RBAC/审计、API Key、Webhook 或网站嵌入组件时，还应在本地 18088 API 上运行 `node --env-file=.env scripts/e2e-extended.mjs`；CI 会在真实 PostgreSQL/Redis/Qdrant 上同时运行这两个脚本。
涉及数据库迁移、备份或删除逻辑时，还应在一次性 Compose 环境运行 `node scripts/verify-backup-restore.mjs`，确认 `pg_dump`/`pg_restore` 后各应用表行数一致。
涉及多工作区、入站渠道、SLA 通知或保留期时，还应在一次性环境运行：

```bash
node --env-file=.env scripts/e2e-tenant-isolation.mjs http://127.0.0.1:18088
node --env-file=.env scripts/e2e-retention.mjs http://127.0.0.1:18088
node --env-file=.env scripts/e2e-channel-inbound.mjs http://127.0.0.1:18088
node --env-file=.env scripts/e2e-sla-notify.mjs http://127.0.0.1:18088
```

这些脚本会写入工作区/渠道/会话/工单等测试数据，不要对生产库运行。`e2e-sla-notify.mjs` 需要主机可执行 `docker compose`（用于回拨测试工单 SLA 截止时间）。

改动检索、意图、提示词、引用校验或转人工策略时，还必须运行固定 RAG 回归集，并在 PR 中写出改动前后指标与阈值：

```bash
node --env-file=.env scripts/eval-rag.mjs http://127.0.0.1:18088 \
  --dataset evals/golden/general-support.json --seed-fixtures \
  --min-action-accuracy 0.9 --min-answer-correctness 0.9 --min-citation-validity 1
```

评测集只能用于一次性测试库（会创建临时 FAQ 和会话）；新增真实业务问题前先脱敏。不得用模型自评置信度代替命中、拒答/转人工、答案要点与引用支撑指标，也不得把演示引擎或本地样本的分数写成真实生产流量上的效果。

## 代码与架构约定

- 后端按 `identity / profile / knowledge / conversation / analytics / audit / apikey / widget / webhook / demo` 业务模块组织，基础设施在 `internal/platform`；装配只在 `cmd/server/main.go` 与 `internal/app`。
- 业务模块之间只通过公开类型或消费方定义的窄接口交互，禁止循环依赖；不要把业务规则放进 `platform` 或 `shared`。
- 前端按 `features/auth / conversation / embed / admin` 组织，跨 feature 只从对方的 `index.ts` 导入；通用且无业务语义的代码才放 `shared/`。
- 不修改已有数据库迁移文件；新增 schema 使用 `internal/platform/database/migrations/` 中下一个编号的新文件。
- 不提交 `.env`、真实密钥、生产数据、`node_modules/`、`dist/` 或本地私有目录。
- 不无故升级依赖、更换框架或改变 Docker/Nginx 语义；必要的变更请在 PR 中说明原因和影响。

详细规则与新增功能示例见 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)。

## Pull Request

- 一个 PR 聚焦一个主题，说明背景、改动内容、兼容性影响与验证结果。
- 涉及界面变化时附上截图或录屏；涉及接口、环境变量或部署方式变化时同步更新 README、架构文档或部署文档。
- 修复问题时尽量补充回归测试；没有运行过的检查请如实说明。
- 请保持提交与 PR 描述中不包含任何敏感信息。
- 提交贡献即表示你同意该贡献按项目的 [MIT License](LICENSE) 发布。

## 报告问题

提交 Issue 时请尽量提供复现步骤、期望结果、实际结果、运行环境与相关日志（请先脱敏）。安全漏洞请不要在公开 Issue 中披露细节，报告方式见 [SECURITY.md](SECURITY.md)。

## 发布流程

- 版本号维护在 `VERSION` 与 `frontend/package.json`；构建镜像可通过 `APP_VERSION` / `APP_COMMIT` / `APP_BUILD_DATE` 注入 `/api/version`。
- 发布前：全部 CI + E2E 通过、Go 覆盖率不低于 20%、备份恢复演练通过、更新 `CHANGELOG.md`，并新增 `docs/archive/releases/RELEASE_NOTES_vX.Y.Z.md`（与 tag 同名）。
- 具备 remote 后按 `docs/archive/releases/RELEASE_NOTES_v1.1.0.md` 末尾步骤提交、打 `vX.Y.Z` tag 并推送；`.github/workflows/release.yml` 会校验 `VERSION` 与 release notes 并创建 GitHub Release。将 run URL、commit SHA、镜像 digest 与日期保存到 `docs/archive/evidence/`。
- 没有实际推送/运行的 CI 不得写成已通过；本仓库当前无 remote 时应明确标注远端 CI 待补。
