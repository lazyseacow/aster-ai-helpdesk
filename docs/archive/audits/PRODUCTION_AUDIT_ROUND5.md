# 第五轮增量：多工作区/租户隔离

> **历史审计记录（已归档）**：本文记述当时的实现与验证状态，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

日期：2026-12-17。本轮完成「多租户/工作区隔离」的服务端闭环：迁移、RLS、作用域连接、认证、缓存、Qdrant、Webhook、唯一约束与隔离 E2E。剩余未完成项：数据生命周期自动化（异步导出/保留期/法律保留/外部副本流程）、渠道与人工 SLA/发布工程；前端工作区切换器尚未提供。

## 1. 数据模型与强制执行

- 新迁移 `007_multi_workspace.sql`：
  - `workspaces(id,slug,name,created_at)` + 默认工作区 `default`（ID `00000000-0000-4000-8000-000000000001`）；
  - 19 张业务表全部加 `workspace_id NOT NULL DEFAULT app_current_workspace()`：用户、会话、对话、消息、工单、评分、FAQ/版本/outbox/index state、画像/画像版本、审计、API Key、Webhook/投递、Widget、来源文档/分块；
  - 所有表启用 **FORCE ROW LEVEL SECURITY**，策略使用连接级 `app.workspace_id` 与受控 `app.bypass_rls`；
  - 作用域唯一约束：`users` 邮箱为 `(workspace_id, lower(email))`，画像版本为 `(workspace_id, version)`，`service_profile`/`faq_index_state` 主键改为 `(workspace_id,id)`；
  - 工作区复合索引：对话、消息、FAQ、审计、Webhook due、FAQ outbox due。
- 新迁移 `008_workspace_app_role.sql`：创建 NOLOGIN 且非 superuser 的 `aster_app`，授予 public schema 表/序列 DML 权限与未来对象默认权限。应用连接通过 `SET ROLE aster_app` 执行，避免默认 Compose owner `aster` 作为 superuser 绕过 FORCE RLS。
- `database` 新增 `WithWorkspace(ctx,id)`、`WorkspaceID(ctx)`、`Pool(ctx)`、`System(ctx)`、`WorkspaceIDs(ctx)`：
  - `Pool(ctx)` 每次从连接池取连接后设置 `app.workspace_id`、`app.bypass_rls=off` 并 `SET ROLE aster_app`；
  - 所有 113 处原 `db.Pool()` 调用机械改为 `db.Pool(ctx)`，让 RLS 在仓储层无需重复拼接 `WHERE workspace_id`；
  - `System(ctx)` 只用于工作区发现、登录按邮箱查找、public API Key/Widget 反向查找与后台 worker 遍历，明确标记为跨区引导；`System` 不能用于普通业务查询。

## 2. 认证、API 与工作区管理

- JWT `wid`、服务端 `auth_sessions` 绑定 workspace；`userFromRequest` 用 claims 的 workspace 设置上下文后校验会话和用户，中间件把 scope 上下文传给所有 handler。
- 登录/注册 `authInput` 可带可选 `workspace` slug，省略为 `default`；客户注册、客户登录、管理员登录均按工作区解析邮箱；同一邮箱可在不同工作区独立注册。
- 新增 `POST /api/admin/workspaces`（`admin:manage`，即 owner）：输入 `{slug,name,admin_name,admin_email,admin_password}`，创建新工作区及首个 owner；新 owner 用带 `workspace` slug 的登录接口登录。新工作区画像在首次访问时按工作区懒初始化，不复制/污染其他工作区。
- 新增 `GET /api/meta?workspace=slug`：按指定工作区读取公开画像；省略保持默认工作区兼容。
- 缓存/检索/实时按工作区：
  - FAQ Redis 缓存 key 带 workspace；FAQ 索引 Redis 锁按 workspace；
  - Qdrant point payload 写 `workspace_id`，Search 与 scroll/reconcile 都带 workspace filter，避免跨租户召回或对账误删；
  - presence ZSET key、管理员实时 `admin:<workspace>` topic 带工作区；
  - FAQ 向量 outbox worker 与 Webhook worker 每轮遍历 `DB.WorkspaceIDs`，分别用工作区上下文处理；
  - API Key/Widget 的公开 key 先 `System` 查所属 workspace，再切回普通租户上下文；API Key、Widget、Webhook 的列表与创建均由 RLS 限定在当前工作区。

## 3. GitHub 对照与许可证

沿用 2026-12-17 查看的 Dify `1.21.0`、RAGFlow `v1.1.0`、MaxKB `v3.0.0`、Chatwoot `v4.20.3`：

- 四个项目都以 workspace/account 作为知识、会话、配置与权限资源的边界；Dify/RAGFlow/MaxKB 的工作空间/租户与 Chatwoot 的 account 证明“隔离必须在查询与存储层，不应只靠前端隐藏”。
- 本轮借鉴其“工作区/账户范围是资源主边界”和“管理员/客户、外部集成都在同一 scope 内授权”的行为；未复制任何上游代码，也没有照搬重型企业权限包。许可证边界不变：Dify 修改版 Apache 2.0、RAGFlow Apache-2.0、MaxKB GPL-3.0、Chatwoot 社区 MIT/enterprise 单独许可。

## 4. 验证

- **隔离 E2E**：新增 `scripts/e2e-tenant-isolation.mjs` 并接入 CI；实跑 **15 项通过**，覆盖：
  - owner 创建工作区与新 owner、按 slug 登录并绑定 workspace；
  - 画像保存隔离与 `/api/meta?workspace=slug`；
  - FAQ 列表隔离、同邮箱跨工作区注册、租户客户回答只检索本区 FAQ；
  - 默认管理员读取/搜索租户会话 404/不泄露；
  - 检索评测跨区 Hit@K：默认区 0、本区 1（验证缓存与 Qdrant filter）；
  - API Key、Widget、Webhook 列表隔离。
- **完整回归**：核心 E2E **41 项通过**；扩展 E2E **78 项通过**，真实模型；说明默认工作区下的既有能力未回退。
- **数据库验证**：`schema_migrations` 含 001→008；19 张业务表均有 `workspace_id`、FORCE RLS 与策略（查询 pg_class/columns 无缺失）；角色 `aster` 为 superuser，`aster_app` 非 superuser/无 bypass。
- **备份恢复**：`verify-backup-restore.mjs` 扩展到 **21 张表**（新增 `workspaces`），实跑行数一致，合计 1892 行，`schema_migrations=8`，临时库清理。
- **Go**：`build`/`vet`/`test` 通过；测试函数数量本轮未增加（隔离由 E2E 与 RLS 结构验证）；前端无改动，沿用上一轮构建通过。

### 关键失败与修复

初次隔离 E2E 失败 8 项：原数据卷的 `aster` 是 superuser，**superuser 会绕过 FORCE RLS**。修复方案是迁移 008 建立非 superuser `aster_app` 并在每个连接上 `SET ROLE aster_app`；重跑隔离 E2E 15/15，核心/扩展 E2E 也继续通过。该问题不能降级为“可选加固”：若数据库账号仍是 superuser，隔离不成立。

**未验证**：未用独立第二台 API 实例验证多副本 worker/实时 topic 的跨实例行为（代码按工作区循环/命名，但只在本机单实例跑通）；未测跨区 worker 在大 backlog/高并发下的吞吐；未做 SQL 注入形式的工作区伪造攻击测试（RLS 上下文来自签名 JWT/服务端，不来自请求体）；未运行远端 GitHub Actions。

## 5. 生产边界

- 当前每个用户属于单一工作区（`users.workspace_id`）；没有跨工作区成员表、邀请/切换、工作区删除或租户配额。owner 创建工作区时同时创建其首个 owner；其余管理员由该 owner 在自己的工作区管理。
- 前端尚未加 workspace slug 输入/切换器，现有 UI 仍使用 `default` 工作区；多工作区 API 已可用，前端接入是后续增量。
- 托管 PostgreSQL 必须允许应用连接 `SET ROLE aster_app`（或由 DBA 预建角色并授权）；否则 RLS 不生效或启动失败。不可把应用连接改回 superuser。
- 离线/外部副本（备份、导出文件、已发送 Webhook、外部接收系统）仍需按工作区做运维隔离，本轮没有新增租户级备份恢复或保留期删除。
- 多工作区 schema 只增列/约束与策略，旧数据全部归入默认工作区；旧 JWT 没有 `wid` 时按默认工作区处理，重新登录后获得新 claim。

## 6. 下一步

1. 前端工作区 slug 输入/记忆与管理员切换器（当前默认区 UI 可用）。
2. 数据生命周期自动化：异步导出状态机/短时下载、运营 dry-run/分批保留期、法律保留、备份与外部副本删除流程。
3. 渠道与人工 SLA、邮件/企业 IM 幂等入站、团队/SLA 与发布工程（release notes、覆盖率、远端 CI）。
