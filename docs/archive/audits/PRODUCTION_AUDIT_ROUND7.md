# 第七轮增量：人工团队、工单分配与 SLA

> **历史审计记录（已归档）**：本文记述当时的实现与验证状态，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

日期：2026-12-17。本轮完成「渠道与人工 SLA」中的人工协作/SLA 部分：团队、成员、工单团队/个人分配、默认 SLA 首响/解决时限、逾期计算与工单展示。**尚未完成**：邮件/企业 IM 渠道、幂等入站、SLA 定时通知/自动升级、发布工程（release notes/覆盖率/远端 CI 记录）、前端多工作区切换器。

## 1. 实现

- 新迁移 `010_teams_sla.sql`：
  - `teams`（workspace 作用域，名称/ slug/描述/启用）与 `team_members`（仅管理员成员，复合主键）；
  - `sla_policies`（workspace 默认策略，首响/解决分钟数，部分唯一索引保证一个默认策略）；现有工作区回填默认 SLA 60/240 分钟，并建 `workspaces AFTER INSERT` 触发器为新工作区自动种默认 SLA；
  - `handoff_tickets` 新增 `team_id, priority, sla_policy_id, first_response_due_at, resolution_due_at, first_response_breach_notified_at, resolution_breach_notified_at`，已有工单按创建时间和默认 SLA 回填；
  - 新表全部 workspace RLS + `aster_app` DML 授权。
- 新 API：
  - `GET /api/admin/teams`、`POST /api/admin/teams`、`PUT /api/admin/teams/{id}`；
  - `POST/DELETE /api/admin/teams/{id}/members[/{userId}]`；
  - `GET/PUT /api/admin/sla-policy`；
  - `POST /api/admin/handoffs/{id}/assign` 分配团队/管理员；校验团队属于当前工作区且启用、管理员属于当前工作区且未停用。
- `MarkHandoff` 创建或重开等待工单时读取当前工作区默认 SLA，计算首响/解决截止时间，重置 team/priority/通知时间；分配接口超时判定：首次响应超截止（或未响应且已过期）/解决超截止（或未解决且已过期）。
- 工单列表与详情 JSON 返回 `team_id/team_name/priority/sla_policy_id/first_response_due_at/resolution_due_at/first_response_breached/resolution_breached`；管理端 HandoffsPage 显示团队、首响逾期、解决逾期标记。SLA/团队配置目前主要通过 API 管理，尚无专门设置页面。
- 单元测试 `TestApplyTicketSLA` 覆盖未响应过期、按时首响但解决逾期、全部达标三类。

## 2. GitHub 对照与许可证

沿用 2026-12-17 查看的 Chatwoot `v4.20.3` 与 MaxKB `v3.0.0` 等：

- Chatwoot 把对话按 inbox/团队/assignee 组织，SLA 作为独立策略计时（在其社区/企业功能组合中）；MaxKB 的权限/用户组按工作空间隔离。本轮借鉴“工单有团队与责任人、SLA 是有截止时间的策略”的行为，不照搬 Chatwoot 企业版 SLA 代码或工单自动化平台。
- 没有复制上游代码；许可证边界不变（Chatwoot 社区 MIT，enterprise 目录单独许可；MaxKB GPL-3.0）。

## 3. 验证（实际执行）

| 检查 | 结果 |
| --- | --- |
| 扩展 E2E | **92 项通过**（真实模型；新增团队/SLA 更新、成员、新工单 SLA 截止、工单分配等 6 项） |
| 核心 E2E | 41 项通过（真实模型） |
| 多工作区隔离 E2E | 15 项通过（团队/SLA 改动后回归） |
| 保留期 E2E | 12 项通过（数据生命周期回归，上一轮） |
| Go build / vet / test | 通过，88 个顶层测试函数；新增 `TestApplyTicketSLA` |
| 前端 | HandoffsPage SLA/团队标记已随 web 镜像构建通过；现有 12 项单测通过 |
| 迁移 | 001→010 全部应用成功；默认 SLA 已为现有 4 个工作区回填 |
| 备份恢复 | **25 张表行数一致，合计 2159 行，schema_migrations=10**，临时库清理 |

**未验证 / 边界**：

- SLA 目前是**计算与展示**，不是通知/自动升级系统；`first_response_breach_notified_at` 字段已预留，但 worker 尚未发送逾期 Webhook/邮件/IM。没有 SLA 达标率时序报表或目标 SLO 告警。
- 没有团队自动路由/轮询/技能匹配/工作量；仅支持手动分配团队和具体管理员。`assigned_to` 与团队可独立设置，claim 仍会把工单分配给自己。
- 没有团队删除（仅可停用）；没有团队配置管理 UI；跨工作区成员/前端切换器仍未实现。
- 没有渠道入站（邮件/企业 IM）及幂等外部消息 ID；外部客户仍通过网站嵌入/API 进入。
- 未触发远端 GitHub Actions，race 未在本机运行（无 gcc）。

## 4. 下一步

1. **发布工程**：释放说明/版本标签、覆盖率门禁、Issue/PR 模板、远端 CI 实跑记录；补齐 GitHub Actions 的租户/保留期步骤记录。
2. **邮件/企业 IM 渠道**：至少一个幂等入站（外部消息 ID 去重、签名/来源校验、会话映射），以及必要时的出站通知；需要真实或本地模拟的 provider 验证，不能只 mock。
3. **SLA 主动通知/升级**：基于已预留通知字段的 worker 发 `sla.breached` Webhook/邮件/IM，避免重复通知；加入指标/测试。
4. 前端团队/SLA 设置页与多工作区切换器；租户配额。
