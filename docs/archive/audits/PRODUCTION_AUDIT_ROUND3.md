# 第三轮增量：可观测性深化

> **历史审计记录（已归档）**：本文记述当时的实现与验证状态，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

日期：2026-12-17。用户一次性提出五项后续方向；本轮按“先完成一个可独立验收的垂直切片”推进，**本轮完成第 4 项「观测深化」的实现与验证**，其余四项尚未开始，不把它们计为已交付：

1. 多租户/工作区隔离：未开始。
2. 文档/网页知识源与 chunk 引用：未开始。
3. 数据生命周期自动化（异步导出、保留期 dry-run/分批、法律保留、外部副本删除）：未开始；当前仍是同步导出。
4. 观测深化：**本轮已实现**，见下文。
5. 渠道与人工 SLA、邮件/企业 IM、幂等入站、团队/SLA、发布工程：未开始。

## 1. 审计到的观测差距

- Token/阶段指标只在进程内，重启丢失；没有按时间/模型的持久化用量。
- `aster_rag_stage_duration_ms_sum/count` 是 summary，无法可靠计算 p95；缺少真实累计直方图。
- `/metrics` 没有 FAQ 向量 outbox 与 Webhook 待投递队列积压、重试量、最老任务年龄。
- 告警规则未用 `promtool` 验证；没有通知路由演练；固定 RAG 评测只跑了一次，未观察措辞波动。

## 2. 本轮实现

### 2.1 持久化模型用量

- 新迁移 `005_message_usage.sql`：`messages` 增 `prompt_tokens`、`completion_tokens`、`total_tokens`、`estimated_cost_usd`、`model`、`stage_timings`，并建 `(model, created_at DESC)` 部分索引。
- `MessageTelemetry` 随 assistant/handoff 消息落库，包含分类 + 回答的供应商 usage、估算成本、模型名，以及 classify/retrieval/answer/first_token 毫秒数；旧消息保持 0 空值，不伪造历史 usage。
- `conversation.Service` 在成功回答、低置信/引用失败转人工、超范围、LLM 不可用等已发生模型调用的路径写入实际 usage；仅人工主动转人工等无模型调用路径保持零值。
- 新增只读接口 `GET /api/admin/analytics/usage?days=`（`analytics:read`）与同 scope 的 `GET /api/v1/analytics/usage?days=`，返回 Token、估算成本、平均首字/回答延迟、按日和按模型分布。
- 管理端「运营总览」新增「模型用量与成本」面板，显示 Token、估算成本、平均首字延迟、模型消息数及模型分布。

### 2.2 真正直方图与队列积压

- 在保留旧 summary 指标兼容性的同时，新增 `aster_rag_stage_histogram_ms` 直方图（50/100/250/500/1000/2000/5000/10000/30000/+Inf buckets），可用 `histogram_quantile` 计算 p95。
- `/metrics` 抓取时更新 `aster_queue_items{queue,state}`：`faq_vector` 与 `webhook` 的 `pending`、`retrying`、`oldest_pending_seconds`；仅低基数标签，查询有 2 秒超时，失败不影响已有指标输出。
- 告警规则新增 p95 首字延迟、Webhook 队列积压/最老任务、FAQ 向量队列积压；9 条规则经 `promtool check rules` 验证。
- 新增 `scripts/drill-alert-notifications.mjs`：临时启动 Alertmanager 容器与本地 webhook 接收端，发送合成 `AsterNotificationDrill`，验证真实路由，不连接生产渠道，容器/临时配置自动清理；CI integration job 加步骤。

## 3. 验证（实际执行）

- `go -C backend build ./...`、`vet ./...`：PASS。
- `go -C backend test ./...`：PASS，82 个顶层测试函数（无新增函数，扩展了 observability 断言）。
- `npm --prefix frontend test`：PASS（12 tests）；`npm run build`：PASS。
- 核心 E2E：PASS 41 项；扩展 E2E：PASS **71 项**（新增阶段直方图/队列指标、持久化用量接口 2 项）。
- 迁移 001→005 在已有数据卷上全部应用成功，`messages` 用量列存在。
- 真实模型（`openai:deepseek-v4.1-flash`）本地核心 E2E 后查 `GET /api/admin/analytics/usage?days=14`：5 条模型消息、prompt 3010、completion 1002、total 4012、估算成本 0（未配置价格）、平均首字 1365.5ms、平均回答 1462.5ms；模型分布为 `openai:deepseek-v4.1-flash`。
- `/metrics` 实测产生首字直方图累计 bucket、FAQ/Webhook 队列 gauge（当时队列为 0）。
- `docker run ... promtool check rules ...`：`SUCCESS: 9 rules found`。
- `node scripts/drill-alert-notifications.mjs`：Alertmanager 1 秒内把合成告警路由到本地 webhook，校验 `alertname=AsterNotificationDrill` 通过。
- 备份恢复演练：18 张表行数一致，合计 1200 行，`schema_migrations=5`，scratch DB 清理。
- 第三轮再次运行真实模型 RAG 固定集：检索 Hit@4/Recall/MRR=1.0，意图=1.0，动作=1.0，转人工召回=1.0，误转人工=0，引用有效=1.0，但 `answer_correctness=0.9`/`citation_faithfulness=0.9`——一条答案语义正确（“最多可以使用一张满减券和一张折扣券”）但未被固定词的 `required_facts` 匹配，门禁按 0.9 阈值通过。这再次验证词面断言存在误报，不能把单次 1.0/0.9 当语义真值；报告 `docs/archive/evidence/rag-round3-2026-12-17.json`。

**未验证**：本地仍无法运行 `go test -race ./...`（Windows 无 gcc）；没有触发远端 GitHub Actions；未接生产 Alertmanager/On-call 渠道，只做了本地合成路由演练；没有独立真实高并发压测。

## 4. 边界与下一步

- 持久化用量只覆盖已调用模型并写入消息的路径；供应商不返回 usage 时为 0，不估算。成本依赖运维配置单价，默认 0；不是财务账单。
- `/metrics` 仍是**进程内**指标，queue gauge 是抓取时数据库快照，多副本由 Prometheus 聚合；队列积压不提供逐任务详情。
- 没有新增依赖；迁移 005 只新增列/索引，旧代码显式列可忽略。
- 下一增量按依赖顺序优先：**多租户/工作区隔离**（必须整体改造，不使用 RLS 或作用域的零散补丁）；之后是文档/网页来源与 chunk 引用、异步导出/保留期/法律保留、渠道/SLA/发布工程。
