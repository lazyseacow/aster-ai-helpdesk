# 第十八轮增量：移除企业 IM 专用对接与代码清理

> **历史审计记录（已归档）**：本文记述当时的实现与验证状态，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

日期：2026-12-18。按用户要求完整移除钉钉/飞书/企微专用渠道对接，只保留通用签名渠道（`email/im/webhook`）与人工回复 outbox；清理依赖、配置、前端入口、E2E/CI 与当前文档，并记录仓库分支整理。

## 1. 移除清单

### 后端代码/依赖
- 删除：`channel_stream.go`、`channel_stream_test.go`、`http_im_inbound.go`、`im_inbound_crypto_test.go`。
- 删除：`channel_outbox_worker.go` 中的 `deliverIMProviderReply` 与钉钉/飞书/企微负载/加签路径；仅保留通用 `channel.reply` 签名回调。
- 还原：`channels.go`、`repository_channels.go`、`repository_channel_outbox.go`、`http_channels.go`、`http_customer.go`（移除 streamManager/供应商配置字段）。
- 还原：`http_channels.go` 的 `channel_type` 仅 `email/im/webhook`；`provider_secret`/Verify/Encrypt/CorpID/connection_mode/provider_app_id 不再接受。
- 移除：`config.go` 的 `CHANNEL_STREAM_RECONCILE_SECONDS`、`main.go` 的 `StartChannelStreamWorkers`、`server.go` 的 `/feishu|/dingtalk|/wecom` 路由。
- 依赖：`go mod tidy` 移除 `open-dingtalk/dingtalk-stream-sdk-go`、`larksuite/oapi-sdk-go/v3`、`go-sphere/wecom-aibot-go-sdk` 及传递依赖；`go` 指令仍为 1.25.0。

### 迁移
- 新迁移 `016_remove_im_provider_adapters.sql` 删除供应商渠道记录（级联映射/去重/outbox）与 `provider_*`/`connection_mode` 列/约束，恢复 `email/im/webhook` 约束。013–015 按不可修改历史迁移的约定保留；新库会依次执行 013–016 最终得到相同干净结构。

### 前端
- `IntegrationsPage` 移除钉钉/飞书/企微选项、连接方式、机器人 Secret、Verify Token、Encrypt Key、CorpID、AppID 输入与相关文案；
- `admin/types.ts`/`api.ts` 还原 `channel_type` 联合与 `createChannel` 输入；仅保留通用回复回调 URL。

### 测试/CI/文档
- 删除 `e2e-im-providers.mjs`、`e2e-im-native-inbound.mjs`；`test-channel-receiver.mjs` 移除供应商专用响应分支。
- CI 移除两个企业 IM E2E 步骤；保留通用入站、SLA、渠道回复等步骤。
- 删除 `docs/PRODUCTION_AUDIT_ROUND15.md`、`ROUND16.md`、`ROUND17.md`；当前 README/API/ARCHITECTURE/DEPLOYMENT/SECURITY 清理供应商描述；CHANGELOG 新增 `[1.1.3]` Removed/Changed 记录；历史 release notes（v1.1.0–v1.1.2）与 evidence 仅保留为发布历史。

## 2. 分支整理（保留记录）

- 关闭 15 个 Dependabot PR，删除 15 个 `dependabot/*` 远端分支；`git fetch --prune` 后仅 `origin/main`，open PR=0。
- 调整 Dependabot 分组配置后其又生成 4 个分组 PR/分支（backend-go/frontend-npm/backend-docker/frontend-docker），也已关闭删除；最终远端仅 `main`，open PR=0。
- `.github/dependabot.yml`：monthly、按生态 groups、`open-pull-requests-limit: 1`。

## 3. 验证（实际执行）

| 检查 | 结果 |
| --- | --- |
| Go build / vet / test | 通过，89 个顶层测试函数 |
| Go 覆盖率门禁 | 20.7%（阈值 20%） |
| 前端 test / build | 15 tests；`tsc --noEmit && vite build` 通过 |
| 通用渠道入站 E2E | 14 项通过 |
| 通用渠道回复回调 E2E | 8 项通过 |
| 迁移/结构 | 001→016 应用；`channel_integrations` 无 provider/connection_mode 列，约束仅 email/im/webhook |
| 备份恢复 | 30 张表一致，2490 行，schema_migrations=16 |
| 残留扫描 | 运行时后端/前端/scripts 中无 dingtalk/feishu/wecom/provider_*/connection_mode 引用（仅 migrations 历史与历史文档/CHANGELOG 保留） |
| `/api/version` | 1.1.3 |
| 远端 CI | 见 `docs/archive/evidence/remote-ci-v1.1.3.md` |

## 4. 边界

- 不再提供任何企业 IM 供应商 SDK、加签/加密协议或长连接；需要时由外部网关接入通用签名协议。
- 历史 release/evidence 文件保留旧版本说明，不代表当前能力；当前版本以 `docs/archive/releases/RELEASE_NOTES_v1.1.3.md` 为准。
