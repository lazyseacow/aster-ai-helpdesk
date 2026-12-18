# Aster v1.1.2 发布说明

> **历史发布说明（已归档）**：本文描述该版本发布时的状态；后续版本可能已修改或移除其中能力。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

发布日期：2026-12-18。v1.1.2 在 v1.1.1 基础上接入钉钉/飞书/企微**官方 SDK WebSocket/Stream 长连接**（`connection_mode=stream`），并清理远端历史 Dependabot 分支与 PR。代码已推送至 `https://github.com/lazyseacow/aster-ai-helpdesk`；GitHub Actions CI 全绿（run `50211262208`，commit `26cab0a`），详见 `docs/archive/evidence/remote-ci-v1.1.2.md`。

本版本汇集五项生产改造及企业 IM 双向适配。详细实现与逐轮验收见 `docs/archive/audits/`；变更索引见 `CHANGELOG.md`。

## 升级前

1. 阅读 `docs/DEPLOYMENT.md` §6，完成 PostgreSQL 备份并演练恢复；确认当前版本可回滚到上一镜像。
2. 确认数据库迁移账号可执行 `CREATE ROLE`/`SET ROLE`（或由 DBA 预建 `aster_app` 并授权，见部署文档 §7 迁移说明）。应用连接不能以 superuser 绕过 RLS。
3. 确认 `DATABASE_URL`、`JWT_SECRET`、管理员凭据等配置已按 `.env.example` 设置；新增可选项：
   - `KNOWLEDGE_FETCH_ALLOW_PRIVATE_ADDRESSES=false`（生产保持 false）
   - `DATA_EXPORT_POLL_INTERVAL_SECONDS=2`
   - `SLA_POLL_INTERVAL_SECONDS=5`
   - `APP_VERSION=1.1.0`、`APP_COMMIT`、`APP_BUILD_DATE`（镜像构建信息）
4. 升级会按顺序应用迁移 001→013。旧数据归入默认工作区 `default`；旧 JWT 缺少 workspace claim 时按默认工作区处理，重新登录获得新 claim。

## 升级步骤

```bash
docker compose up -d --build
# 等待健康检查
curl -fsS http://127.0.0.1:18088/api/health
curl -fsS http://127.0.0.1:18088/api/version
```

`/api/version` 应返回 `version=v1.1.2`（或构建时注入的版本）与 commit/build_date。随后按 `docs/DEPLOYMENT.md` 跑核心 E2E、备份恢复演练与关键隔离检查；生产按实际模型配置运行 RAG 固定集。

## 主要能力

### 1. 多工作区隔离

- 迁移 007/008：19 张业务表 `workspace_id` + FORCE RLS；`aster_app` 非 superuser 强制隔离；邮箱/画像版本/主键按工作区唯一。
- owner 可 `POST /api/admin/workspaces` 创建工作区及首个 owner；登录/注册可传 `workspace` slug；`/api/meta?workspace=slug`；当前每个用户属于单一工作区。
- 客户与管理员登录/注册表单已支持填写工作区 slug 并记住选择；公开画像按记住的工作区加载（切换需重新登录/重新加载，暂无顶栏切换器）。
- FAQ 缓存/索引锁、Qdrant payload/search/reconcile、realtime 管理 topic、presence、FAQ/Webhook/SLA/导出 worker 全部按工作区；API Key/Widget/入站渠道按所属工作区解析。
- 证据：`scripts/e2e-tenant-isolation.mjs` 16 项通过（含渠道绑定隔离、Qdrant 跨区 Hit@K 0 vs 1）。

### 2. 来源文档与 chunk 引用

- 迁移 006：来源文档/分块表；FAQ 增加 document/chunk/source 字段。
- 文本/Markdown 与静态 URL 导入；SSRF 防护默认拒绝私网/回环、不跟随重定向、2 MiB 上限；分块预览、草稿、新版本、审核发布；过期/过短/重复来源/相似 FAQ 提示。
- 已发布 chunk 生成 FAQ 参与混合检索；引用带来源标题、chunk ID、URL；前端引用卡片展示。
- 边界：不支持 PDF/OCR、JS 渲染页面、登录态抓取；相似提示是 bigram Jaccard，不自动阻断。

### 3. 数据生命周期自动化

- 迁移 009：异步导出任务表、会话/审计 `legal_hold`。
- `POST /api/account/exports` → worker → 24 小时产物 → 10 分钟下载令牌；前端已切换；同步旧接口保留兼容。
- `aster-retention` 默认 dry-run；`-conversation-days/-audit-days/-batch/-apply`；法律保留会话/审计跳过；`-hold-conversation/-release-hold`；清理写 `retention.purge` 审计。
- 外部 Webhook、已下载文件、人工副本、离线备份不在在线清理范围，按部署手册备份保留/销毁流程处理。

### 4. 可观测性深化

- 消息用量/成本/阶段耗时持久化与 usage API/页面；真实 p95 直方图；队列 backlog gauge；Prometheus 规则与 Alertmanager 通知演练；保留期和客户数据导出可观测。

### 5. 渠道、人工 SLA 与发布工程

- 迁移 010–013：团队/成员/默认 SLA（首响 60 分钟/解决 240 分钟，新工作区自动种默认策略）；工单团队/个人分配、动态首响/解决逾期；入站渠道、回复 outbox、钉钉/飞书/企微机器人类型与签名密钥。
- 入站渠道：管理员创建 `email/im/webhook` 绑定，一次返回密钥；`POST /api/channels/inbound/{id}` 时间戳+HMAC 校验、外部消息 ID 幂等、外部发件人/会话映射、入站即建人工工单并按默认 SLA 计时。
- 出站回复：渠道可选 `reply_url`；人工回复与消息同事务写入 `channel_outbox`，worker 2 秒轮询签名 POST `channel.reply` 到网关，2xx 标记 sent，失败 10s×attempt 退避最多 5 次；默认拒绝私网/回环回调。
- 企业 IM：渠道类型支持 `dingtalk` / `feishu` / `wecom`。出站按官方群机器人 Webhook 文本协议发送人工回复（钉钉毫秒 timestamp 加签、飞书 timestamp/sign 加签、企微无签名）；入站支持飞书加密事件/URL challenge、钉钉 outgoing、企微 AES XML/echostr 原生回调，归一化进入人工队列；创建时配置 `provider_secret`/`provider_verify_token`/`provider_encrypt_key`/`provider_corp_id`（不回显）。仅文本消息，无附件/卡片/回执。
- 官方 SDK 长连接：`connection_mode=stream` 时按渠道 `provider_app_id` + `provider_secret` 启动长连接客户端（钉钉官方 `open-dingtalk/dingtalk-stream-sdk-go`；飞书官方 `larksuite/oapi-sdk-go/v3/ws`；企微智能机器人 `go-sphere/wecom-aibot-go-sdk`，官方 Node SDK 的 Go 复刻），自动重连并按 `CHANNEL_STREAM_RECONCILE_SECONDS` 对账增删渠道；收到的文本消息归一化进入外部渠道会话/人工队列。长连接用于入站收消息；人工回复仍通过 `reply_url`/outbox 发送，需配置群机器人或回调地址。
- `sla.breached` Webhook：worker 每 5 秒扫描，每工单/阶段至多入队一次；入队失败回退标记重试。
- 发布工程：`VERSION=1.1.2`、`/api/version`、镜像 build args、Go 覆盖率门禁（≥20%）、PR/Issue 模板、tag 触发 GitHub Release workflow；远端仅保留 `main`，15 个 Dependabot PR/分支已关闭删除，Dependabot 改为按月分组、每生态最多 1 个 PR。

## 验证矩阵（本机真实依赖）

| 检查 | 结果 |
| --- | --- |
| 核心 E2E | 41 项通过（真实模型 `openai:deepseek-v4.1-flash`） |
| 扩展 E2E | 92 项通过 |
| 多工作区隔离 E2E | 16 项通过 |
| 保留期/法律保留 E2E | 12 项通过 |
| 入站渠道 E2E | 14 项通过（含入站事件计数指标） |
| SLA 通知 E2E | 10 项通过（含通知计数与逾期 gauge） |
| 渠道回复回调 E2E | 8 项通过（签名回调、内容/外部 ID、去重） |
| 企业 IM 机器人 E2E | 11 项通过（含 stream 配置、钉钉/飞书/企微文本体与加签） |
| IM 原生入站回调 E2E | 13 项通过（飞书 challenge/加密事件、钉钉 outgoing、企微 AES XML/echostr、幂等/错误签名） |
| Go build / vet / test | 通过，93 个顶层测试函数 |
| Go 覆盖率门禁 | 20.0%（阈值 20%） |
| 前端 test / build | 15 tests 通过；`tsc --noEmit && vite build` 通过 |
| 迁移 | 001→015 在现有数据卷应用成功 |
| 备份恢复 | 30 张表行数一致，合计 2463 行，`schema_migrations=15` |

## 回滚

- 首选：恢复升级前 PostgreSQL 备份并回滚到上一镜像/Compose 版本；迁移是增量加列/表/策略，不要手工删列回滚。
- 旧版本镜像遇到新列通常可忽略，但 RLS/`aster_app` 角色仍在时旧连接需仍可 `SET ROLE`；未验证跨版本混跑，不建议长期保留混合版本。

## 已知问题与未完成项

- **远端 CI**：v1.1.0 CI 全绿记录见 `docs/archive/evidence/remote-ci-v1.1.0.md`；v1.1.1 全绿（run `50208704663`）见 `docs/archive/evidence/remote-ci-v1.1.1.md`；v1.1.2 全绿（run `50211262208`，commit `26cab0a`）见 `docs/archive/evidence/remote-ci-v1.1.2.md`。
- **企业 IM 边界**：支持官方群机器人 Webhook 出站、飞书/钉钉/企微原生 HTTP 回调入站，以及官方 SDK WebSocket/Stream 长连接入站；未实现长连接出站回复（回复仍走 `reply_url`/outbox）、附件/富文本/@提醒/卡片/撤回/回执；入站后进入人工队列，不自动 AI 回复。官方 SDK 长连接需真实企业应用/机器人凭据才能完成云端握手验证，本机仅验证到编译、配置 API 与渠道对账逻辑，未做真实云端长连接联调。
- **SLA 通知边界**：仅 Webhook outbox；无预警阈值、自动升级、直发邮件/IM、`aster_sla_*` 指标；先标记后入队，崩溃窗口可能丢一次通知。
- **前端边界**：客户/管理员登录与注册已支持工作区 slug 输入并记住选择（切换需重新登录/重新加载，暂无顶栏切换器）；管理端「集成与 API」支持创建/删除入站渠道，「团队与审计」支持团队/成员与默认 SLA 管理，HandoffsPage 展示团队/逾期标记；尚无顶栏工作区切换器与租户配额。浏览器 UI 交互未自动化。
- **租户边界**：每个用户单一工作区，无跨区成员/邀请/切换、无租户配额/按租户计费。
- **导出规模**：JSONB 存 PostgreSQL，大账号未对象存储/分片流式压测；worker 多副本大 backlog 未压测。
- **验证缺口**：未做真实浏览器下载点击/渠道/团队/SLA 管理 UI 交互测试；未做高并发/大数据量保留期清理压测；race 仅 CI 配置未本机运行（无 gcc）。

## 发布流程（已用于 v1.1.0–v1.1.2）

```bash
git add -A && git commit -m "release: v1.1.0"
git remote add origin <repo-url>           # 若尚未配置
git push origin main
git tag -a v1.1.0 -m "Aster v1.1.0"
git push origin v1.1.0                     # 触发 .github/workflows/release.yml
```

推送后核对：`backend`（含覆盖率门禁与 race）、`frontend`、`containers`、`integration` 全绿；将 run URL、commit SHA、日期、镜像 digest 写入 `docs/archive/evidence/remote-ci-v1.1.0.md` 或 PR 记录，再在 GitHub Release 中发布本文件。
