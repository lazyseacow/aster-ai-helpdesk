# 第十轮增量：发布工程（版本、覆盖率门禁、发布说明、Issue/PR 模板）

> **历史审计记录（已归档）**：本文记述当时的实现与验证状态，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

日期：2026-12-17。本轮补齐发布工程中可在本地/仓库内完成的部分：版本号与构建信息、Go 覆盖率门禁、发布说明/CHANGELOG、PR/Issue 模板、tag 发布 workflow、本地发布验证证据。**未完成**：远端 GitHub Actions 实跑记录（仓库无 remote、无 `gh`/token、改动未提交/推送）、真实邮件/企业 IM provider 双向适配/出站回执、前端多工作区切换器/渠道/SLA/团队设置页、租户配额。

## 1. 实现

- 版本与构建信息：
  - 根目录 `VERSION=1.1.0`；前端 `package.json`/lock 根版本同步 1.1.0；
  - `internal/platform/buildinfo` + `GET /api/version` 返回 `{version,commit,build_date,go_version}`；
  - Dockerfile 接受 `VERSION/COMMIT/BUILD_DATE` build args 并通过 `-ldflags -X` 注入；`docker-compose.yml` API build args 使用 `APP_VERSION/APP_COMMIT/APP_BUILD_DATE`；`.env.example` 增补；
  - 实测重建后 `/api/version` 返回 `1.1.0 / unknown / unknown / go1.25.14`。
- 覆盖率门禁：
  - 新增 `scripts/check-go-coverage.mjs`：运行 `go test -covermode=atomic -coverprofile`，解析 `go tool cover -func` 总语句覆盖率并强制最低阈值（默认 20%）；
  - 实测当前 **20.9%**，门禁 20% 通过；CI backend job 在 Test 后执行该步骤。
- 发布资料：
  - `CHANGELOG.md`（Keep a Changelog 结构）；
  - `docs/archive/releases/RELEASE_NOTES_v1.1.0.md`：升级前检查、迁移/配置变化、五项能力摘要、验证矩阵、回滚、已知问题、无 remote 时的发布流程；
  - `docs/archive/evidence/release-v1.1.0-local.md`：本地版本/迁移/测试/备份证据，并明确标注远端 CI 未运行。
- 协作模板：`.github/PULL_REQUEST_TEMPLATE.md`、`.github/ISSUE_TEMPLATE/{bug_report.yml,feature_request.yml,config.yml}`。
- 发布 workflow：`.github/workflows/release.yml` 在推送 `v*` tag 时校验 `VERSION` 与 tag 匹配、要求 `docs/archive/releases/RELEASE_NOTES_vX.Y.Z.md`、用 `gh release create --verify-tag` 创建 GitHub Release。未触发。
- 文档：README 版本入口、CONTRIBUTING 发布流程/新 E2E 列表、API `/api/version`。

## 2. 同行业对照

沿用 Dify / Chatwoot 等项目的发布实践：版本与 build info 可追踪、release notes 与 tag 一致、PR/Issue 模板强制验证证据、CI 覆盖率底线。未复制其具体模板或代码；项目仍 MIT。

## 3. 验证（实际执行）

| 检查 | 结果 |
| --- | --- |
| `node scripts/check-go-coverage.mjs 20` | **20.9%**，通过 |
| Go build / vet / test | 通过，88 个顶层测试函数 |
| Docker 重建 API + Web（带 build args） | 通过；`/api/version` 返回 1.1.0；web 构建 `aster-ai-helpdesk-web@1.1.0` 成功 |
| 前端 test | 12 tests 通过 |
| 迁移 / 备份 | 001→011；29 张表行数一致，2280 行，`schema_migrations=11`（最近一次演练） |
| YAML/脚本语法 | `node --check` 覆盖既有 E2E 脚本；GitHub workflow YAML 未用 actionlint 验证（无该工具/网络依赖） |

### 未完成 / 无法验证

- **远端 CI 记录**：`git remote -v` 为空，无 `gh`，`GITHUB_TOKEN` 未设置，所有改动未提交。无法推送/打 tag，也未运行 GitHub Actions。`release.yml`/`ci.yml` 是仓库配置，不等于远端通过记录；需在具备 remote 后推送并保存 run URL、commit SHA、镜像 digest。
- **本地版本 tag**：未创建。tag 若指向不含这些改动的旧 HEAD 会误导，待提交后按发布说明创建。
- `go test -race` 本机无 gcc 未运行；只在 CI 中配置。
- 覆盖率门禁为总语句覆盖率，不设单模块阈值；前端未做覆盖率统计（不新增依赖）。

## 4. 剩余范围

1. 在具备 GitHub remote/凭据的环境中提交、推送、打 `v1.1.0` tag，运行 CI 与 Release workflow，并补齐远端证据。
2. 真实邮件或企业 IM provider 的双向适配/回执（至少一个，需要真实沙箱凭据）；当前只有通用签名网关入站。
3. 前端多工作区切换器、渠道管理、团队/SLA 设置页；租户配额/跨区成员。
4. 可选：对象存储导出、多副本 worker 压测、SLA 预警/升级与指标。
