# 第十三轮增量：SLA 与入站渠道可观测性指标

> **历史审计记录（已归档）**：本文记述当时的实现与验证状态，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

日期：2026-12-17。本轮把第八/九轮新增的 SLA 通知与渠道入站接入运维可观测性：Prometheus 事件计数、当前 SLA 逾期队列 gauge、单测与 E2E 断言。未新增迁移。

## 1. 实现

- `observability`：
  - 新增 `IncEvent(event,label)` 低基数事件计数器；`MetricsText()` 输出 `# TYPE aster_events_total counter` 与 `aster_events_total{event,label}`；
  - label 只能是固定应用标签，禁止 ID/用户输入/异常信息；
  - 单测 `TestEventCountersExposeFixedLabels` 覆盖固定标签递增与文本输出。
- 入站渠道：`HandleChannelInbound` 成功后记录 `aster_events_total{event="channel_inbound",label="created"|"duplicate"}`；签名失败/删除渠道不计数（未通过认证的请求不污染成功计数）。
- SLA：
  - `ProcessSLABreaches` 在 `sla.breached` 成功入队后记录 `aster_events_total{event="sla_breach_notification",label="first_response"|"resolution"}`；入队失败不计数并清标记重试；
  - `Repository.SLAOverdueCounts`（只读、`System` 聚合跨工作区，不输出租户标签）统计当前 waiting/active 工单中首响/解决已逾期数量；`/metrics` 每次抓取更新 `aster_queue_items{queue="sla_overdue",state="first_response"|"resolution"}`；
  - 该 gauge 是当前状态，不是历史累计；历史通知量看 `aster_events_total` 或 Webhook deliveries。
- 测试脚本更新：
  - `e2e-channel-inbound.mjs` 增加 `/metrics` 检查（created/duplicate 事件计数），共 **14 项**；
  - `e2e-sla-notify.mjs` 增加通知计数与 SLA 逾期 gauge 检查，共 **10 项**。

## 2. 验证（实际执行）

| 检查 | 结果 |
| --- | --- |
| 入站渠道 E2E | **14 项通过**（新增事件计数断言） |
| SLA 通知 E2E | **10 项通过**（新增通知计数 + 逾期 gauge 断言） |
| Go 单测 | `observability` 新增 `TestEventCountersExposeFixedLabels`；`go test ./internal/platform/observability ./internal/conversation ./internal/app` 通过 |
| Docker API 重建 | 通过，健康检查 OK |
| 服务端其他回归 | 最近已验证：隔离 16、核心 41、扩展 92、保留期 12、备份 29 表；本轮未改业务写路径 |

**未验证 / 边界**：

- 指标只在进程内累计，API 重启后事件计数归零；这是 Prometheus counter 的正常语义（依赖抓取存储），但本地 `/metrics` 不保留历史。未新增 Grafana 面板或告警规则针对 `aster_events_total`/`sla_overdue`。
- SLA 逾期 gauge 每次抓取执行一次跨工作区聚合查询；未做高并发抓取/大工单量压测。
- 渠道入站拒绝请求不计数；若要监控攻击/配置错误，可后续按原因增加低基数 label。
- 远端 CI、真实 provider 双向适配仍待补。

## 3. 下一步（剩余）

1. 真实邮件/企业 IM provider 双向适配与出站回执（需要真实沙箱凭据）。
2. 具备 remote/凭据后提交、推送、打 tag，实跑 CI/Release 并保存远端证据。
3. 可选：SLA 预警/升级策略、对象存储导出、多副本压测、浏览器自动化。
4. 前端顶栏工作区切换器、租户配额/跨区成员（当前登录页面已可选工作区）。
