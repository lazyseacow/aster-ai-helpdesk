# 第九轮增量：SLA 逾期通知与每阶段去重

> **历史审计记录（已归档）**：本文记述当时的实现与验证状态，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

日期：2026-12-17。本轮完成人工 SLA 的主动通知链路：新增 `sla.breached` Webhook 事件、逾期扫描 worker、首响/解决每阶段至多通知一次。仍未完成：真实邮件/企业 IM provider 的出站直发与回执、发布工程（release notes/版本标签/覆盖率门禁/Issue 模板/远端 CI 记录）、前端渠道与 SLA 配置页、多工作区切换器。

## 1. 实现

- Webhook 支持事件新增 `sla.breached`（后端 `SupportedEvents`、管理端事件选择列表同步）。
- 新 worker `conversation.Handler.StartSLAWorker`（`SLA_POLL_INTERVAL_SECONDS`，默认 5 秒）：
  - 每轮遍历 `DB.WorkspaceIDs`，用 `ClaimSLABreaches` 按工作区查询未通知的逾期阶段；
  - 逾期判断：`first_response_due_at < now()` 且（未响应或首次响应晚于截止）且该阶段未通知；解决同理；
  - `FOR UPDATE SKIP LOCKED` 在事务内原子设置 `first_response_breach_notified_at` / `resolution_breach_notified_at`，返回本轮新逾期阶段（同一轮可同时产生首响与解决两个通知）；
  - 每个阶段 `Enqueue("sla.breached", payload)` 到现有 Webhook outbox；入队失败时清空对应通知标记以便下轮重试；
  - payload：`ticket_id, conversation_id, reason, team_id, stage, due_at, notified_at`。
- 现有 Webhook 投递（签名、重试、deliveries API）复用，不新增出站通道；通知记录可在 `GET /api/admin/webhook-deliveries?webhook_id=` 查看。
- 测试脚本 `scripts/e2e-sla-notify.mjs` 接入 CI：创建 `sla.breached` Webhook → 签名入站生成工单 → SQL 将首响/解决截止时间回拨 → 等待 worker → 校验两个阶段各 1 条事件、再等一轮仍不重复。

## 2. GitHub 对照与许可证

沿用 Chatwoot `v4.20.3` SLA/自动化思路（SLA 事件在阶段接近或逾期时触发）与 Dify 工作流 Webhook 的签名出站方式。本轮仅实现“SLA 逾期 → 已签名 Webhook outbox”这一可靠通知基元，不照搬 Chatwoot 企业版 SLA 升级策略引擎或 Dify 工作流编排；无上游代码复制，许可证边界不变。

## 3. 验证（实际执行）

| 检查 | 结果 |
| --- | --- |
| 新增 SLA 通知 E2E | **9 项通过**：订阅事件、入站工单、首响逾期入队 1 次、解决逾期入队 1 次、下一轮不重复、清理 |
| 入站渠道 E2E | 13 项通过（上一轮；本轮回归 webhook 事件兼容） |
| 多工作区隔离 E2E | 16 项通过（上一轮，9 条迁移后无结构变化） |
| 核心 E2E | 41 项通过（上一轮，渠道改动后回归） |
| 扩展 E2E | 92 项通过（第 7 轮，SLA/团队） |
| 保留期 E2E | 12 项通过（第 6 轮） |
| 前端 | 事件列表已加入 `sla.breached`，web 镜像构建通过；12 tests PASS |
| Go build / vet / test | 通过，88 个顶层测试函数 |
| 备份恢复 | **29 张表行数一致，合计 2280 行，schema_migrations=11**，临时库清理 |

**未验证 / 边界**：

- 通知是 **Webhook outbox**，不是邮件/企业 IM 直发；接收方投递失败由 Webhook 重试机制处理，本轮未验证公网接收端真实送达。
- 先标记后入队：入队失败会回滚标记重试；若进程在标记后、入队前崩溃，可能丢失该阶段通知（没有独立 SLA 通知 outbox 事务）。当前是“每阶段至多一次”，不是严格 exactly-once。
- 没有 SLA 接近阈值预警（仅逾期后）、没有自动升级/改派、没有通知接收人偏好或告警抑制/维护窗口；`priority` 不影响 SLA 策略。
- 没有新增指标（`aster_sla_*`）；可继续通过 Webhook deliveries 与工单 overdue 状态观测。
- 未触发远端 GitHub Actions（仓库当前无 remote、改动均未提交），未做远端 CI 记录。

## 4. 下一步（剩余）

1. **发布工程**：CHANGELOG/版本标签、覆盖率门禁、Issue/PR 模板；在有 remote 且允许提交/推送后实跑远端 CI 并保存记录。
2. provider 双向适配：至少一个真实邮件或企业 IM 的入站+出站回执（需真实沙箱凭据），当前只有通用签名网关协议。
3. 前端渠道管理、团队/SLA 设置页、多工作区切换器；租户配额。
4. 可选：SLA 通知 outbox 化、预警阈值、`aster_sla_*` 指标与升级策略。
