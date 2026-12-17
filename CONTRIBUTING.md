# 贡献指南

感谢你愿意改进 Aster 智能客服 Agent。提交 Issue 或 Pull Request 前，请先阅读 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) 和 [AGENTS.md](AGENTS.md)。

## 开发环境

- Go 1.25+
- Node.js 22+ 与 npm
- Docker 24+ 与 Docker Compose v2（用于本地 PostgreSQL、Redis、Qdrant）

```bash
# 1. 准备本地环境变量（.env 不会被提交）
cp .env.example .env
# 按 README 与 docs/DEPLOYMENT.md 修改 JWT_SECRET、数据库密码、管理员账号等必改项

# 2. 启动本地基础服务（端口见 docker-compose.dev.yml）
docker compose -f docker-compose.yml -f docker-compose.dev.yml up -d postgres redis qdrant api

# 3. 启动前端开发服务器
cd frontend && npm install && npm run dev

# 4. 或在本机运行后端（需本机 Go 1.25+）
cd backend && go run ./cmd/server
```

## 提交前验证

请在本地依次执行并确保通过：

```bash
go -C backend build ./...
go -C backend vet ./...
go -C backend test ./...
npm --prefix frontend test
npm --prefix frontend run build
```

如果改动了 API 行为，且本地已有可用的完整服务，可以运行 `node --env-file=.env scripts/e2e-api.mjs` 做端到端验证；脚本需要 `ADMIN_EMAIL` / `ADMIN_PASSWORD`，并会写入测试数据，不要对生产库运行。

## 代码与架构约定

- 后端按 `identity / knowledge / conversation / analytics` 业务模块组织，基础设施在 `internal/platform`；装配只在 `cmd/server/main.go` 与 `internal/app`。
- 业务模块之间只通过公开类型或消费方定义的窄接口交互，禁止循环依赖；不要把业务规则放进 `platform` 或 `shared`。
- 前端按 `features/auth / conversation / admin` 组织，跨 feature 只从对方的 `index.ts` 导入；通用且无业务语义的代码才放 `shared/`。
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
