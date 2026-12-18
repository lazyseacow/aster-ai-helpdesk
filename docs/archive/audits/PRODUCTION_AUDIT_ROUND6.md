# 第六轮增量：数据生命周期自动化

> **历史审计记录（已归档）**：本文记述当时的实现与验证状态，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

日期：2026-12-17。本轮完成第 3 项「数据生命周期自动化」：异步导出 + 短时下载、运营侧保留期 dry-run/分批清理、法律保留、备份/外部副本删除流程。仍未完成：渠道与人工 SLA、邮件/企业 IM、团队/SLA、发布工程（release notes/覆盖率/远端 CI 记录）；前端多工作区切换器也尚未实现。

## 1. 实现

### 1.1 异步客户导出

- 新迁移 `009_data_lifecycle.sql` 新增 `data_exports`（RLS 按 workspace），字段含 `user_id,status,payload,download_token_hash,download_token_expires_at,expires_at,created_at,started_at,completed_at,error_message`；产物 24 小时过期，令牌 10 分钟有效，只存 SHA-256，重复生成使旧令牌失效。
- 新 API（详见 `docs/API.md`）：
  - `POST /api/account/exports`：创建本人 pending 任务（同用户最多 3 个进行中）；返回 202。
  - `GET /api/account/exports`、`GET /api/account/exports/{id}`：只读本人任务。
  - `POST /api/account/exports/{id}/token`：仅为本人 completed 任务生成短时能力令牌。
  - `GET /api/account/exports/download?token=`：公开能力下载；无效/过期返回 404；响应 `no-store`。
- `conversation.Handler.StartExportWorker` 在每个 API 实例按 `DB.WorkspaceIDs` 遍历工作区：
  - `ClaimPendingExport`（`FOR UPDATE SKIP LOCKED`）抢占 pending；
  - 复用 `buildAccountExport` 生成账号、会话、消息、引用、评分、工单 JSONB；
  - 完成/失败写回任务；到期任务清理 payload 与令牌。
- 同步 `GET /api/account/export` 为向后兼容保留；前端改为 POST 任务 → 轮询（最多 30 秒）→ 申请 10 分钟令牌 → 无 Cookie 下载。`DATA_EXPORT_POLL_INTERVAL_SECONDS` 默认 2s。

### 1.2 保留期、法律保留与批处理

- `conversations`、`audit_logs` 增 `legal_hold`（会话还有 reason/at）；管理员 `POST /api/admin/conversations/{id}/legal-hold`（`settings:manage`）设置/解除法律保留；设置时原因必填 ≤300 字。
- 客户删除单条会话、注销账号在存在法律保留会话时分别返回 400/409；法律保留不会被保留期自动清理。
- 保留期仓储：
  - `conversation.Repository.PurgeResolvedBefore(ctx,cutoff,batch,dryRun)`：只清理 `status='resolved'` 且 `COALESCE(resolved_at,updated_at) < cutoff` 且 `legal_hold=false`；按 id `LIMIT batch` 删除；FK 级联清消息/工单/评分，004 触发器清 Webhook 副本。
  - `audit.Repository.PurgeBefore`：清理超期且非 `legal_hold` 的审计日志。
- 新 CLI `backend/cmd/retention`（并构建在 API 镜像 `/usr/local/bin/aster-retention`）：
  - 默认 dry-run；只有 `-apply` 才删除；`-batch` 1–5000；`-workspace` 指定工作区/默认全部；
  - `-conversation-days`、`-audit-days` 两个保留期；`-hold-conversation`/`-release-hold` + `-hold-reason` 运维法律保留；
  - `-apply` 后为每个工作区写 `retention.purge` 审计记录；输出 JSON 汇总（eligible/deleted/held）。
- 文档给出 dry-run → 人工复核 → `-apply` 的 cron/流程、法律保留命令，以及外部副本/离线备份删除矩阵：在线删除不覆盖已投递 Webhook、客户下载的导出文件、人工留存副本与加密备份；备份按保留期轮换/销毁并保留记录。

## 2. GitHub 对照

沿用 2026-12-17 查看到的 Dify `1.21.0` `api/commands/retention.py`（分批、dry-run、按时间范围清理）与 Chatwoot `v4.20.3` DataExport（按 account 授权、状态机、下载过期、异步生成）：

- 借鉴了 Dify 的“清理必须默认可演练、分批执行”和 Chatwoot 的“导出异步、受账号范围限制、下载短期有效”；Aster 用 PostgreSQL 任务表 + 内存 JSONB，不引入对象存储依赖。
- 未照搬 Dify 的清理调度平台/Elasticsearch 依赖，也未照搬 Chatwoot 的 ActiveStorage/附件与后台队列；许可证边界不变（Dify 修改版 Apache 2.0、Chatwoot 社区 MIT/enterprise 单独许可，无代码复制）。

## 3. 验证（实际执行）

| 检查 | 结果 |
| --- | --- |
| 扩展 E2E | **86 项通过**（真实模型；新增异步导出 4 项 + 法律保留 4 项） |
| 保留期/法律保留 E2E | **12 项通过**：CLI dry-run 不删、按批 `-apply`、跳法律保留、重复执行仍跳过、解除后可清理、清理账号 |
| 核心 E2E | **41 项通过**（真实模型） |
| 多工作区隔离 E2E | **15 项通过**（生命周期改动后回归） |
| Go build / vet / test | PASS（87 个顶层测试函数；前端构建通过） |
| 备份恢复 | **22 张表行数一致，合计 2018 行，schema_migrations=9**，临时库已清理 |
| 数据生命周期迁移 | 001→009 在现有数据卷应用成功；`data_exports` 存在且 RLS |

**未验证 / 风险**：

- 未做真实浏览器下载点击（前端 API 编排由构建和接口 E2E 验证，浏览器下载未自动化）。
- 导出 payload 以 JSONB 保存在 PostgreSQL，大账号（数万消息）会造成表膨胀/写放大；尚未归档到对象存储或流式下载。保留 24 小时会清理 payload，但任务元数据保留。
- 导出 worker 在单实例内每 2 秒轮询；多副本未做并发/大 backlog 压测，`FOR UPDATE SKIP LOCKED` 防重复抢占但未实测吞吐。
- 保留期 CLI 未在超大数据量上压测锁/IO；审计清理会删除旧审计，`retention.purge` 新记录也会按审计保留期自然过期，生产应外部保留 CLI 输出。
- 法律保留只覆盖会话与审计行；用户、导出副本、外部系统副本、离线备份的保留/销毁仍需运维流程；没有独立 legal-hold 管理界面。
- 未触发远端 GitHub Actions；本机仍无 gcc，race 未运行。

## 4. 下一步（剩余范围）

1. 渠道与人工 SLA：邮件/企业 IM（至少一个）幂等入站、团队/技能队列、SLA 计时/逾期与通知；不先做工作流画布。
2. 发布工程：发布说明/版本标签、覆盖率门禁、Issue/PR 模板，并在真实远端 CI 运行并保留记录。
3. 多租户收尾：前端 workspace slug 输入/切换、跨工作区成员、租户配额；当前每个用户单工作区。
4. 数据导出大账号优化：对象存储/分片下载/压缩与导出任务清理保留策略。
