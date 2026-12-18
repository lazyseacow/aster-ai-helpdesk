# Aster v1.1.3 发布说明

> **历史发布说明（已归档）**：本文描述该版本发布时的状态；后续版本可能已修改或移除其中能力。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

发布日期：2026-12-18。本版本按用户要求**移除钉钉/飞书/企微专用对接并清理全部相关代码、依赖、配置与前端入口**，只保留通用 `email/im/webhook` 签名渠道；同时记录远端分支整理结果（仅保留 `main`）。代码已推送至 `https://github.com/lazyseacow/aster-ai-helpdesk`，GitHub Actions CI 全绿（run `50217761563`，commit `aa4824f`），详见 `docs/archive/evidence/remote-ci-v1.1.3.md`。

## 移除内容

- 渠道类型仅允许 `email` / `im` / `webhook`；`dingtalk` / `feishu` / `wecom` 的创建、校验、管理端选项全部删除。
- 删除企业 IM 专用出站格式/加签（钉钉机器人、飞书机器人、企微机器人）与 `provider_secret` 等字段。
- 删除飞书/钉钉/企微原生 HTTP 入站回调路由及 AES/SHA1/签名验证代码。
- 删除官方 SDK WebSocket/Stream 长连接管理器及 `connection_mode=stream` / `provider_app_id` 配置。
- 删除 Go 依赖：`open-dingtalk/dingtalk-stream-sdk-go`、`larksuite/oapi-sdk-go/v3`、`go-sphere/wecom-aibot-go-sdk`（`go mod tidy` 后 `go.mod` 已无相关模块，Go 版本保持 1.25.0）。
- 删除专用 E2E 脚本（`e2e-im-providers.mjs`、`e2e-im-native-inbound.mjs`）、CI 步骤、相关文档与前端表单字段。
- 历史发布说明 v1.1.1/v1.1.2 与旧审计文档仅作为已发布历史保留说明，不再属于当前代码路径；当前 README/API/架构/部署/安全文档均已同步为“不内置具体供应商 SDK/协议”。

## 保留内容（通用渠道）

- 通用签名入站 `POST /api/channels/inbound/{id}`：时间戳 HMAC、外部消息 ID 幂等、外部身份/线程映射、人工工单/默认 SLA。
- 通用人工回复 outbox：`reply_url` 可选，签名回调、退避重试、去重；`CHANNEL_REPLY_ALLOW_PRIVATE_ADDRESSES` 生产默认 false。
- 管理端「集成与 API」渠道区：只选择 邮件 Email / 企业 IM / Webhook 网关 + 可选回复回调 URL。
- 外部企业 IM/邮件可通过自己的网关适配到上述通用签名协议。

## 数据库迁移

- 新迁移 `016_remove_im_provider_adapters.sql`：
  - 删除 `channel_type IN ('dingtalk','feishu','wecom')` 或 `connection_mode='stream'` 的渠道记录（级联其映射/去重/outbox）；
  - 删除 `connection_mode`、`provider_app_id`、`provider_secret`、`provider_verify_token`、`provider_encrypt_key`、`provider_corp_id` 列与相关约束；
  - 恢复 `channel_type IN ('email','im','webhook')` 约束。
- 013–015 为已发布历史迁移，按“不修改已有迁移”的约定保留为历史文件；016 负责清理。

## 分支整理

- 远端原有 `main` + 15 个 Dependabot 分支/PR；已逐个评论、关闭 PR、删除分支。
- 调整 Dependabot 配置后其按分组又创建 4 个 PR/分支，也已关闭并删除；最终远端仅 `main`，open PR=0。
- 最终远端仅 `origin/main`，open PR=0。
- `.github/dependabot.yml` 改为按月、按生态分组、每生态最多 1 个 open PR，减少分支噪声；未改写 `main` 历史。

## 验证

| 检查 | 结果 |
| --- | --- |
| Go build / vet / test | 通过，**89 个顶层测试函数** |
| Go 覆盖率门禁 | **20.7%**（阈值 20%） |
| 前端 test / build | 15 tests；`tsc --noEmit && vite build` 通过 |
| 通用渠道 E2E | 入站 **14 项**、回复回调 **8 项** 通过（清理后本地回归） |
| 迁移 | 001→016 应用成功；数据库已无 `provider_*`/`connection_mode` 列，渠道约束仅 `email/im/webhook` |
| 备份恢复 | **30 张表行数一致，合计 2490 行，`schema_migrations=16`** |
| 本机版本 | `/api/version` = `1.1.3` |
| 远端 CI | run `50217761563` 全绿（commit `aa4824f`，4 job success），见 `docs/archive/evidence/remote-ci-v1.1.3.md` |

## 已知边界

- 不再包含任何钉钉/飞书/企微专用 SDK、签名算法、长连接或原生回调代码；这些能力需由外部网关实现。
- 未做原生云厂商重新联调（已按要求移除）。通用渠道原先的边界不变：无附件/富文本/卡片/回执；SMTP 等具体供应商协议不在本服务内。
- 历史 release notes/evidence 仍描述旧版本曾包含的功能，仅用于追溯；当前版本以本文件与 `CHANGELOG.md` 的 `[1.1.3]` 为准。
