# v1.1.0 本地发布验证记录

> **历史验证记录（已归档）**：以下数据与结论对应当时的代码和运行环境，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

日期：2026-12-17（Asia/Shanghai），环境：Windows 本机 Docker Compose `aster-ai-helpdesk`，真实 PostgreSQL 16 / Redis 7 / Qdrant v1.12.5，模型 `openai:deepseek-v4.1-flash`，Embedding `local-hash`。

> 这是**本地**验证记录；GitHub Actions 远端结果另见 `docs/archive/evidence/remote-ci-v1.1.0.md`（`main` push run 全绿）。

## 构建与版本

- `VERSION=1.1.0`；`frontend/package.json` 与 lock 根版本 1.1.0。
- `docker compose ... up -d --build api web` 成功；镜像构建注入 `VERSION=1.1.0 COMMIT=unknown BUILD_DATE=unknown`。
- `GET /api/version` 返回：`{"version":"1.1.0","commit":"unknown","build_date":"unknown","go_version":"go1.25.14"}`。
- web 构建：`npm run build`（`tsc --noEmit && vite build`）通过，2042 modules。

## 迁移与备份

- `schema_migrations` 顺序 001→014（含 007 多工作区/RLS、008 `aster_app`、009 生命周期、010 团队/SLA、011 入站渠道、012 回复回调 outbox、013 企业 IM 机器人类型、014 IM 原生入站配置）。
- `node scripts/verify-backup-restore.mjs`：最近一次为 **30 张表行数一致，合计 2431 行，`schema_migrations=14`**；scratch database 自动清理。

## 自动化测试（最近实际运行）

| 命令 | 结果 |
| --- | --- |
| `go build ./...` / `go vet ./...` / `go test ./...` | 通过；91 个顶层测试函数 |
| `node scripts/check-go-coverage.mjs 20` | **20.3%**，阈值 20% 通过 |
| `npm --prefix frontend test -- --run` | 15 tests 通过（新增 workspace slug 工具单测） |
| `node scripts/e2e-api.mjs` | 41 项通过（真实模型） |
| `node scripts/e2e-extended.mjs` | 92 项通过（真实模型） |
| `node scripts/e2e-tenant-isolation.mjs` | 16 项通过 |
| `node scripts/e2e-retention.mjs` | 12 项通过 |
| `node scripts/e2e-channel-inbound.mjs` | 14 项通过（含事件计数指标） |
| `node scripts/e2e-sla-notify.mjs` | 10 项通过（含通知计数/逾期 gauge） |
| `node scripts/e2e-channel-reply.mjs` | 8 项通过（本地 receiver 容器，真实 HTTP 签名回调） |
| `node scripts/e2e-im-providers.mjs` | 10 项通过（本地模拟钉钉/飞书/企微机器人 Webhook 与加签） |
| `node scripts/e2e-im-native-inbound.mjs` | 13 项通过（飞书加密事件/URL challenge、钉钉 outgoing、企微 AES XML，协议级模拟） |

说明：各 E2E 在不同时间点运行，后一轮改动后只回归核心/相关子集；最后 4 个新增 E2E 均在最新迁移 011 之后运行。RAG 固定集最近一次在本会话第 4 轮记录（检索/意图/动作/引用 1.0，答案/引用支撑 0.9，已知固定词断言误报）；本版本未重新运行 RAG 固定集。前端页面通过构建/类型检查、workspace 工具单测与接口 E2E，未做浏览器自动化；工作区 slug 表单/记忆逻辑见 `frontend/src/features/auth/workspace.ts`，渠道管理位于 IntegrationsPage，团队/SLA 管理位于 TeamPage。

## 未运行/未满足

- `go test -race`：仅 CI 配置；本机 Windows 无 gcc，未运行。
- 真实企业租户机器人/应用（钉钉/飞书/企微）联调与投递回执、官方 SDK 长连接、SLA 邮件/IM 直发、对象存储导出、多副本大 backlog 压测、浏览器 UI 交互：未实现/未验证（本地用模拟 receiver/事件验证协议、加签与加密）。
