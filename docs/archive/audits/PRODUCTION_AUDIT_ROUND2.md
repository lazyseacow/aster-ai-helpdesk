# 第二轮生产可用性优化记录

> **历史审计记录（已归档）**：本文记述当时的实现与验证状态，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

日期：2026-12-17（Asia/Shanghai）。本轮从第一轮交付后的状态继续：引用证据门禁、固定 RAG 回归集、画像版本、阶段/Token 指标已完成；仓库仍有上一阶段及本轮未提交改动。没有升级依赖、替换框架、修改已有迁移或改变默认端口。

## 1. 第二轮基线

- 第一轮结束时已实跑：Go 80 个顶层测试、前端 12 个测试、核心 E2E 41 项、扩展 E2E 50 项、真实模型 RAG 15 条用例全部通过；真实依赖为 PostgreSQL / Redis / Qdrant，模型为 `openai:deepseek-v4.1-flash`。
- 仍存在的高影响缺口：
  1. **客户没有数据权利入口**：不能导出自己的完整会话数据，不能删除单条对话，不能自助注销账号；删除会话后，`webhook_deliveries.payload` 里的 `conversation_id` 仍可能停留在待投递队列中。
  2. **知识没有有效期与来源**：FAQ 只能手动停用/删除；回答引用了错误或过期内容时，没有“到期自动退出检索”的治理手段，也没有来源 URL 可供审计。
  3. **备份恢复只有手工文档**：仓库有 `pg_dump`/`pg_restore` 命令说明，但 CI 和测试环境没有真正恢复并比对数据，无法证明备份可用。
- 本轮不把“多租户/工作区隔离”作为半成品加入：所有查询、缓存 key、Qdrant payload、Webhook、唯一约束都需要作用域，部分改造会形成虚假的隔离感；需要单独迁移和隔离测试。文档/网页分块导入同理，避免盲目引入大型解析引擎。

## 2. 差距矩阵（第二轮开始）

| 生产维度 | 当前实现与代码证据 | 真实风险 / 影响 | GitHub 对照 | 本轮动作 | 优先级 / 成本 |
| --- | --- | --- | --- | --- | --- |
| 回答可信度与评测 | 第一轮已有引用门禁、确定性固定集、RAG 指标；证据见 `backend/internal/conversation/service_chat.go`、`scripts/eval-rag.mjs` | 固定集只有 15 条，非真实流量；引用合法不等于语义蕴含成立 | Dify RAGAS 的 Faithfulness/AnswerCorrectness/Context Precision/Recall；RAGFlow 检索测试与典型问题 | 复跑固定集确认新改动无回归；不做在线模型裁判替代门禁 | 本轮无新增；P1 做真实脱敏问题和多次运行 |
| 知识运营 | 已有 FAQ 草稿/发布/回滚/版本；`knowledge/models.go` 无来源/有效期；过期知识只能人工停用 | 过期政策继续被回答；不能追溯来源；版本回滚也恢复不了“适用边界” | MaxKB 知识与工作流版本、发布说明；RAGFlow 文档解析/分块与检索测试 | FAQ 增 `source_url`、`valid_until`、`is_expired`；过期立即退出检索/评测/重索引/outbox；版本与回滚保存字段；管理端展示和编辑 | **P0，本轮已做**；中 |
| 通用场景配置 | 第一轮画像不可变版本、回滚、管理端历史已完成；`profile/revisions.go` | 画像快照会持续增长，尚无差异 UI/审批流 | Dify 发布版本、MaxKB 构建版本 | 本轮不改，避免扩展范围；保留现有权限与审计 | P1；低 |
| 权限、审计、数据隔离与安全 | RBAC、会话、审计、API Key、Webhook SSRF、访客隔离已有；没有客户导出/删除/注销；单组织；`webhook_deliveries` 无会话 FK | 不能响应客户查阅/删除请求；删除后待投递 outbox 仍含会话引用；单组织仍不可宣称多租户 | Chatwoot 按 account 授权、异步导出状态/过期下载；Dify retention 命令的分批/dry-run；Dify/RAGFlow/MaxKB workspace 边界 | 客户导出、单条对话删除、密码确认注销、所有权校验、FK 级联、Webhook outbox 清理触发器；管理端 UI 入口；不引入租户 | **P0，本轮已做**；中 |
| 稳定性与可观测性 | 第一轮已有 RAG 阶段 summary、首字、Token、可选成本、告警模板 | 指标仍是进程内、无持久化用量账单/队列积压；多副本需外部 Prometheus 聚合 | Dify 发布说明的使用量/观测机制、Chatwoot 指标/SLA | 本轮复测并记录指标未回归；不新增持久化账单 | P1；中到高 |
| 集成与渠道 | 网站嵌入、API Key、Webhook 已有；缺企业 IM/邮件/CRM、自动分配/SLA | 真实组织仍需外部搬运工单 | Chatwoot 多渠道、团队/SLA（社区+企业） | 本轮不扩张渠道；只在删除路径清理 Webhook 队列副本 | P1；高 |
| 部署与升级 | 第一轮文档有备份/恢复、迁移只前进；测试环境已实测 002 升级；无自动恢复校验 | 备份可能不可恢复；多副本/容量未压测；无异地和 PITR | Dify 1.21 升级指南强调升级前备份、逐迁移；Chatwoot 数据导出/清理任务 | 新增 `scripts/verify-backup-restore.mjs`：dump → scratch DB → restore → 18 表行数对比 → 自动清理；CI 加步骤；迁移 003/004 | **P0，本轮已做**；中 |
| 开源工程 | CI 已有 build/vet/race/test、前端、E2E、RAG 回归、Compose/镜像 | 无远端 CI 实际执行记录、无发布说明/模板/覆盖率门禁；race 本地受 gcc 限制 | 四个对照仓库的发布/迁移/贡献流程 | 本轮扩展 E2E 与 CI 加入数据权利、FAQ 有效期治理、备份恢复演练；不声称远端 CI 已跑 | P0 已做部分；P1 发布/覆盖率 |

## 3. GitHub 对照（沿用 2026-12-17 实际查看版本）

本轮继续参考第一轮查看到的官方仓库（Dify `1.21.0`、RAGFlow `v1.1.0`、MaxKB `v3.0.0`、Chatwoot `v4.20.3`），没有复制代码：

- **Chatwoot** 的数据导出（`app/models/data_export.rb`、`app/controllers/api/v1/accounts/data_exports_controller.rb`、`app/services/data_exports/creation_service.rb`）验证了“导出先按账号范围授权、记录状态、下载过期、异步生成”的设计。本轮没有照搬异步状态机，而是先做同步、只导出当前登录客户的 JSON 附件；适合 Aster 当前单库规模，后续数据量大时再迁移为异步导出。
- **Dify** 的 `api/commands/retention.py` 验证了清理任务应有分批、dry-run、可指定时间窗口；`1.21.0` 发布说明也把备份、全链路迁移和升级顺序列为升级前置。本轮只借鉴“可验证恢复”和“新迁移只增不删”，没有引入 Dify 的清理平台或企业评测功能。
- **RAGFlow** 的 Retrieval 指南验证了检索参数测试必须与实际回答效果分开；**MaxKB** 的知识版本与发布说明验证了知识变更必须可追溯。本轮把“来源/有效期”纳入同一条 FAQ 快照，而把文档解析/分块、冲突仲裁留给下一轮，避免把 FAQ 简单模型强行换成重型文档平台。
- 许可证边界不变：Dify 修改版 Apache 2.0（含多租户/Logo 条件）、MaxKB GPL-3.0、Chatwoot 社区 MIT / enterprise 单独许可、RAGFlow Apache-2.0；全部只借鉴行为。

## 4. 本轮 P0 与验收

### P0-R2-1 客户数据权利：导出、删除、注销

**问题**：客户无法获取自己的完整数据副本，无法删除单条对话，也无法自助销户；直接删会话会留下无 FK 的 Webhook outbox 副本。

**本轮做什么**：

- `GET /api/account/export`：客户会话鉴权，分页读取本人所有会话详情，返回账号资料、会话、消息、引用快照、评分和工单的 JSON 附件；不返回密码哈希、token、会话记录。
- `DELETE /api/conversations/{id}`：所有者校验后删除会话，FK 级联清理消息、工单、评分；移除 Redis 在线心跳；无权限用户只能得到 403。
- `DELETE /api/auth/account`：要求当前密码与 `confirm:"DELETE"`；用 `users` 的 FK 级联删除会话、消息、评分、工单与登录会话；清 Cookie。
- `004_conversation_webhook_cleanup.sql`：AFTER DELETE 会话触发器删除 `webhook_deliveries.payload->>'conversation_id'` 匹配的待投递/历史副本。
- 用户端「我的对话」增加导出、单条删除和注销模态框；注销需输入密码和 `DELETE`，明确说明不可恢复及外部副本边界。

**不做什么**：不做异步导出队列、分页下载、离线加密包；不做运营侧按保留期自动清理；不删除已发送到外部接收方的数据、客户自行保存的导出文件、备份文件或人工留存的副本；不做租户隔离。

**验收标准**：

- 导出 JSON 含本人两个会话、消息与引用，不含 `password_hash`/`aster_token`；未登录 401。
- 其他客户删除我的会话 403，原会话仍存在；本人删除后详情 404、导出不再含该会话。
- 错误确认词 400、错误密码 401；正确注销后旧 token 立即 401，邮箱密码不可再登录。
- 数据库触发器实测：带 `conversation_id` 的 `webhook_deliveries` 记录在会话删除前 `before=1`，删除后 `after=0`（在事务中回滚，不留测试数据）。

**风险与回滚**：删除/注销不可恢复，必须依赖备份；已通过密码+确认词+所有权测试降低误操作。代码回滚可恢复接口前的状态，但已经被 FK/触发器删除的数据只能从备份恢复；004 触发器可通过新迁移 `DROP TRIGGER`/`DROP FUNCTION` 回滚，不影响已有数据。

### P0-R2-2 FAQ 来源与有效期治理

**问题**：过期的政策 FAQ 只能靠人工停用，缺少来源记录；修改/回滚只保存问答，不保存适用边界。

**本轮做什么**：

- `003_faq_freshness.sql`：`faqs` 与 `faq_revisions` 增 `source_url text NOT NULL DEFAULT ''`、`valid_until timestamptz`；索引 `(is_active, valid_until)`。
- `FAQInput`/`FAQ`/`FAQRevision` 增可选字段；来源只允许 http/https、最多 500 字符；有效期统一转 UTC；`is_expired` 只读计算。
- `FAQ.RetrievableAt(at)` 作为唯一判定：未启用或 `valid_until <= at` 都不可检索。`ListActiveFAQs` SQL 过滤、`ActiveFAQs` 对 Redis 缓存再次过滤，`ReindexAll`、`ApplyOutboxItem`、`Reconcile` 使用同一判定。
- 草稿、发布、编辑、回滚快照都保存 `source_url`/`valid_until`；管理端新增来源链接、有效期输入、过期状态与来源展示；过期 FAQ 可编辑延长/清空。

**不做什么**：不抓取/解析来源 URL（不是文档导入/爬虫）；不做有效期临近提醒、审批、冲突相似度合并；不改变检索/意图 taxonomy。

**验收标准**：

- 单测覆盖到期边界、有效/未来/过期/停用组合、来源协议校验和 UTC 归一化。
- 扩展 E2E：创建未来有效期 FAQ → 检索命中；改为过去有效期 → `is_expired=true` 且来源保留 → 检索 Hit@K 立即为 0；版本列表保留两个快照的来源/有效期。
- 已有数据卷应用 003 成功；真实模型固定 RAG 集仍全部通过。
- 过期 FAQ 不再出现在管理端之外的检索/评测候选；Qdrant 中旧点到下一个对账周期才删除，但检索侧已经过滤，不会返回给回答模型。

**风险与回滚**：迁移是纯新增列，旧代码读取显式列时可忽略；旧应用可继续工作。业务风险是误填过期时间导致知识立即不可用，应发布前检查并在管理端显示严重着色；延长/清空即可恢复。撤销迁移需删列并保证回滚代码已部署，建议先备份；不要修改已应用的 003。

### P0-R2-3 PostgreSQL 备份恢复演练

**问题**：文档写了备份/恢复命令，但无实际 `pg_restore` 成功证据，迁移/备份损坏可能到事故时才暴露。

**本轮做什么**：

- `scripts/verify-backup-restore.mjs`：使用 Compose 内的 PostgreSQL，`pg_dump --format=custom --no-owner --no-privileges` 到 Node 内存；创建唯一 scratch database；`pg_restore --exit-on-error`；对比 `users/auth_sessions/conversations/messages/ratings/handoff_tickets/faqs/faq_revisions/faq_vector_outbox/faq_index_state/service_profile/service_profile_revisions/audit_logs/api_keys/webhooks/webhook_deliveries/widgets/schema_migrations` 共 18 张表行数；无论成功失败都在 finally 删除 scratch database。
- CI integration job 在两套 E2E、RAG 回归后运行该演练，之后才销毁数据卷。
- 文档新增 6.4 节、预发/CI 执行方式、内存 dump 和临时库磁盘限制；明确不替代异地、加密、PITR。

**不做什么**：不保存/加密/上传 dump；不做 PITR、跨主机恢复、二进制备份加密、备份保留策略或灾备定时调度；不以一次演练声称 RPO/RTO 达标。

**验收标准**：

- 本地真实 Compose：`18 张表行数一致，合计 1109 行；schema_migrations=4`，scratch database 自动清理。
- 演练在完整 E2E 后运行成功；dump 内容不落盘、不写入仓库。
- 数据库迁移 001→002→003→004 在已有数据卷上顺序成功；空库由 CI Compose 启动重新应用全部迁移。

**风险与回滚**：dump 暂存在内存，数据库大时需要更多 Node 内存；scratch 库需要可用磁盘/连接。脚本仅操作临时库，不写源库；失败保留诊断输出并清理临时库。它不是生产灾备本身，正式发布仍需按 §6 `pg_dump` 到加密异地存储并演练异机恢复。

## 5. 验证结果

### 5.1 实际执行（最终状态）

| 检查 | 结果 |
| --- | --- |
| `go -C backend build ./...` | PASS |
| `go -C backend vet ./...` | PASS |
| `go -C backend test ./...` | PASS，82 个顶层 Go `Test` 函数（子测试另计） |
| `npm --prefix frontend test` | PASS，3 个文件 / 12 tests |
| `npm --prefix frontend run build` | PASS（`tsc --noEmit && vite build`） |
| `node --env-file=.env scripts/e2e-api.mjs http://127.0.0.1:18088` | PASS，41 项，真实模型 |
| `node --env-file=.env scripts/e2e-extended.mjs http://127.0.0.1:18088` | PASS，69 项 |
| 真实模型固定 RAG 评测 | 15 条：检索 Hit@K/Recall/MRR、意图、动作、转人工、答案要点、引用有效、引用支撑均 1.0；平均延迟 2583ms，p95 4156ms；报告 `docs/archive/evidence/rag-round2-2026-12-17.json` |
| `node scripts/verify-backup-restore.mjs` | PASS：18 张表行数一致，schema_migrations=4，scratch DB 已清理 |
| 已有数据卷迁移 | `001_init.sql`、`002_profile_revisions.sql`、`003_faq_freshness.sql`、`004_conversation_webhook_cleanup.sql` 均已应用；`faqs.source_url`/`faqs.valid_until` 存在 |
| 数据删除触发器事务实测 | `before=1` → `after=0`，测试事务 `ROLLBACK` |
| API / web 容器 | 重建后健康检查 PASS；web 产物构建成功 |

### 5.2 未验证 / 限制

- `go test -race ./...` 在本机仍无法执行：Windows 缺少 gcc，`CGO_ENABLED=0` 时 Go 明确提示 race 需要 cgo。CI 的 Ubuntu workflow 仍包含 race 步骤，但本次没有触发远端 GitHub Actions，不能写成“race 已通过”。
- 未在真实多副本、Kubernetes、外部 Prometheus/Alertmanager 或生产大库上做容量/负载/恢复压测；本轮没有做多租户隔离，因此不声称可服务互不信任的多个租户。
- 备份演练只验证当前 Compose PostgreSQL 可恢复，不验证加密、异地、对象存储、时间点恢复或生产灾备 RPO/RTO。
- 数据删除不追溯已投递 Webhook、客户离线导出文件、人工留存副本和历史备份；需要部署方隐私政策和备份生命周期配合。
- 浏览器 UI 没有增加新的前端组件单测；前端由 TypeScript 构建、API E2E 与现有 Vitest 覆盖，UI 交互未用真实浏览器做自动化点击验证。

### 5.3 本轮发现与处理

- 新增的 FAQ 来源/有效期测试首次编译即通过；在 E2E 中验证“未来命中 → 过去失效”后，确认缓存过滤、检索评测和版本快照字段一致。
- 数据删除只靠 FK 级联仍会留下 `webhook_deliveries` 副本，补充了 004 触发器并在事务内实测清理；没有把触发器清理当成外部副本删除。
- 69 项扩展 E2E 覆盖了越权删除、错误确认词、错误密码、旧会话失效和旧账号不可再登录；没有用“接口返回 200”代替数据不可访问验证。
- 备份脚本首次运行即通过；其“行数一致”只说明当前数据完整恢复到 scratch DB，不说明备份文件长期可用或跨版本升级兼容。

## 6. 剩余风险与下一轮建议

1. **多租户/工作区隔离仍是最大未解项**：需要为 conversations/messages/faqs/revisions/audit/api keys/webhooks/widgets/service profile history 等所有资源定义 workspace，并在每条读写查询、缓存 key、向量 payload、唯一约束上加作用域；不要在当前单组织表上零散加 `workspace_id` 然后宣称隔离。
2. **文档/网页知识导入**：在现有 FAQ 基础上增加 source document → chunk → 审核发布 → 引用到 chunk → 有效期/冲突提示；不要直接引入重型全功能解析平台。
3. **数据生命周期自动化**：运营侧 dry-run、分批、可配置保留期、法律保留、备份/外部系统删除；客户导出目前同步读取全部会话，数据量大时改为异步任务与短时下载链接。
4. **观测与评测深化**：持久化 Token/成本用量、队列积压、真实 p95 直方图、SLO 告警通知演练；真实脱敏问题集、多轮运行、可选的 LLM-as-judge 校准（与确定性指标并列）。
5. **渠道与人工 SLA**：邮件/企业 IM、幂等入站、团队/技能队列、SLA 事件；以及发布说明、覆盖率、Issue/PR 模板、远端 CI 真实运行记录。
