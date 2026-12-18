# 生产可用性审计与本轮 P0 交付记录

> **历史审计记录（已归档）**：本文记述当时的实现与验证状态，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

审计日期：2026-12-17（Asia/Shanghai）。代码基线为当前仓库工作树：最近提交 `bb2b5ce`，并在其上包含上一阶段已存在、尚未提交的服务画像、知识版本、RBAC/审计、嵌入组件、API Key、Webhook 与可观测性改动；本次没有回退这些改动。新增 schema 从下一个可用编号 `002_profile_revisions.sql` 开始，没有修改 `001_init.sql`。

后续客户数据权利、FAQ 来源/有效期与备份恢复演练见 [PRODUCTION_AUDIT_ROUND2.md](PRODUCTION_AUDIT_ROUND2.md)。

## 1. 基线结论

已有能力以代码和实际运行为准：

- **知识闭环已有基础**：CSV/JSON 批量导入（500 行上限、逐行校验）、草稿、发布、版本、回滚、停用、混合检索、Qdrant outbox/重试/对账均已实现（`backend/internal/knowledge/`）。
- **会话与人工协作已有基础**：会话、消息、引用快照、阈值/超范围转人工、工单队列、接入、人工回复、结束与评分、SSE 均已实现（`backend/internal/conversation/`）。
- **治理已有基础**：五类管理员角色、动作级权限、可撤销会话、管理写操作审计、只读 API Key、网站组件访客隔离、HMAC Webhook、请求 ID 与基础 Prometheus 指标均已实现。
- **已有自动化**：后端单元测试、前端 Vitest、CI（build/vet/race/test、Compose 校验、镜像构建、真实 PostgreSQL/Redis/Qdrant 上的两套 E2E）已存在。审计时本地实跑基线全部通过（详情见 §5）。
- **真实依赖**：本地 Compose 栈的 PostgreSQL、Redis、Qdrant 均健康；当前测试环境配置了真实 OpenAI 兼容模型 `deepseek-v4.1-flash`，Embedding 为 `local-hash`，不是演示引擎。没有使用或写出模型密钥。

最影响私有化生产的差距（按本轮判断排序）：

1. **引用可信边界不成立**：回答前仅检查模型自评的 `grounded / need_human / confidence`；模型没有给引用或给错 ID 时，`selectCited` 会自动补前两条检索结果，客户看到的是被伪装成“模型引用”的证据。检索评测只有 Hit@K/Recall/MRR，没有动作、答案要点与引用质量回归。
2. **提示词/taxonomy 变更不可追溯**：服务画像可直接覆盖保存，虽会进入审计日志，却无法重建“当时模型看到了什么”，也没有回滚能力。
3. **可观测性不足以定位与核算**：只有 HTTP 总量/耗时、LLM 成败计数和转人工计数；没有阶段延迟、首字延迟、Token/成本，也没有可行动的阈值示例。
4. **缺少文档/网页知识源、分块、有效期与冲突处理**：当前线上单元是 FAQ，不是带来源/分块的长文档。
5. **单组织与数据生命周期仍不完整**：没有 workspace/tenant 隔离，也没有面向客户的导出、删除或可配置保留期；这是本轮未做的高影响项，不能用“已有 RBAC”替代租户隔离。

## 2. 差距矩阵

| 生产维度 | 当前实现与代码证据 | 真实风险 / 影响 | GitHub 对照 | 建议动作 | 优先级 / 成本 |
| --- | --- | --- | --- | --- | --- |
| 回答可信度与评测 | `knowledge/evaluation.go` 仅算 Hit@K/Recall/MRR；`conversation/service_chat.go` 以模型自评阈值决策，旧 `selectCited` 在缺失/错误引用时补前两条；没有真实问题的固定回归集 | 模型可能凭借“自信”给出无依据回答；伪造引用被系统补齐，审计与客户无法分辨；无法比较改动前后质量 | Dify RAGAS 适配器支持 faithfulness / answer correctness / context precision/recall；RAGFlow 检索页按典型问题检查 chunk、排序与阈值；MaxKB 有 hit test 与知识版本 | 先做确定性引用门禁，再做固定回归集与动作/答案/引用指标；真实问题由部署方脱敏补充 | **P0，本轮已做**；中 |
| 知识运营 | `knowledge/revisions.go`、`service.go`、`operations.go` 已有 FAQ 草稿/发布/回滚/索引；无文档/网页来源、分块、有效期、冲突与过期提示 | 长政策文档只能拆 FAQ 手工维护；过期或冲突知识会继续被检索；无法追溯来源片段 | RAGFlow 有解析/分块/检索测试与 chunk 版本；Dify 有数据集文档导入与异步处理；MaxKB 有知识版本与发布说明 | 下一轮做“来源文档 → 分块预览 → 审核发布 → 引用来源/有效期”最小闭环；不引入重型解析引擎 | P1；高 |
| 通用场景配置 | `profile/models.go` 校验品牌/意图/分类；`profile/service.go` 与后台页面可立即保存；审计只记路由，不保存模型当时看到的完整快照 | 改提示词/意图后效果变化无法归因，也不能安全回滚；不同管理员无法审阅差异 | Dify 应用草稿/发布与 workflow version；MaxKB 知识与工作流版本；Chatwoot 用账号范围隔离配置 | 每次保存/重置/回滚追加不可变完整快照，列表可查、回滚生成新版本而非删除历史 | **P0，本轮已做**；低 |
| 权限、审计、隔离与安全 | 五角色 + 路由权限 + `auth_sessions` + 审计 + API Key + Webhook SSRF + 访客隔离已有；单组织 schema，无租户/工作空间，无 PII 导出/删除/保留期 | 无法安全服务多个相互隔离的业务方；无法按隐私法规导出、删除或按期清理会话；提示注入只能靠提示词约束与引用门禁 | Dify/RAGFlow/MaxKB 都以 workspace/tenant 为资源边界；Chatwoot 按 account 授权导出；Dify 有分批、dry-run 的日志清理命令 | 本轮先补引用门禁并写清威胁模型；租户/workspace 与数据生命周期作为下一轮独立迁移与验收，不在本轮硬塞 | P0（引用门禁本轮已做）；租户/生命周期 P1，高 |
| 稳定性与可观测性 | `platform/observability` 有 HTTP、LLM 成败、转人工计数；没有阶段耗时、首字延迟、Token/成本；`service_chat.go` 仅日志记录各阶段 | 无法区分慢在分类、检索还是生成；无法发现模型错误率升高、首字变慢、成本尖峰或检索大面积未命中 | Dify 1.21 发布说明包含模型错误重试/追踪与用量控制；Chatwoot 有 SLA 与指标；RAGFlow 把检索未命中作为质量诊断入口 | 增加低基数阶段 summary、供应商 Token 与可选成本计数、转人工原因；提供 Prometheus 告警规则示例；不虚构缺失 usage | **P0，本轮已做**；中 |
| 集成与渠道 | 网站嵌入、API Key、Webhook HMAC outbox 已有；没有企业 IM/邮件渠道、CRM/工单系统适配、自动分配、SLA 计时 | 真实组织仍需人工搬工单；仅“接入后由客服领取”，没有 SLA 违约预警 | Chatwoot 的 omnichannel、团队分配、SLA/自动分配主要在 Community + Enterprise 组合中；其账号范围和附件/导出经验可借鉴 | 下轮先定义渠道适配器边界与幂等入站，再做 SLA 事件；不复制企业版代码，不先做工作流画布 | P1/P2；高 |
| 部署与升级 | Compose 5 服务、健康检查、备份/恢复/升级文档、自动迁移已有；升级只测过 happy path；无恢复演练自动化、无多副本容量压测 | 迁移失败或备份不可恢复时无法证明可回滚；单 API 进程和 Qdrant 索引健康仍是单点 | Dify 1.21 升级说明强调备份、匹配版本与逐迁移；Chatwoot 有数据清理/保留任务 | 本轮新增 002 迁移并在已有库上验证回填；CI 继续从空库验证。下轮补恢复演练与迁移失败测试 | P1；中 |
| 开源工程 | CI 覆盖 build/vet/race/test、前端、Compose、镜像和两套真实依赖 E2E；无 release/changelog、Issue/PR 模板、覆盖率门禁、迁移/恢复专项 | 外部贡献者体验和发布可追溯性不足；集成通过不等于升级/恢复可通过 | 四个对照项目都有版本发布、升级迁移说明与贡献流程；Dify 1.21.0 发布说明单列 Breaking changes 与 Migration | 本轮把 RAG 固定回归集放进 CI；下轮补 release notes、迁移/恢复专项和依赖审计 | P1；低到中 |

## 3. GitHub 对照（实际查看日期：2026-12-17）

以下只借鉴设计和行为；**没有复制任何上游代码**。许可证结论来自对应仓库 LICENSE：

| 项目与查看版本 | 它验证了什么做法 | 对 Aster 是否适合 / 借鉴什么 | 不照搬什么及原因 |
| --- | --- | --- | --- |
| **langgenius/dify**；最新 release [`1.21.0`](https://github.com/langgenius/dify/releases/tag/1.21.0)（2026-12-11）；查看 main 提交 `809df2ac454857e636b3f005dc8dd7c487ae8d9a` | RAGAS 适配器把 `Faithfulness / AnswerCorrectness / ContextPrecisionWithRecall` 作为独立指标，需要 reference/context 时显式校验输入；`retention.py` 的命令支持分批、dry-run、按时间清理。见 [`ragas_evaluator.py`](https://github.com/langgenius/dify/blob/809df2ac454857e636b3f005dc8dd7c487ae8d9a/api/core/evaluation/frameworks/ragas/ragas_evaluator.py)、[`retention.py`](https://github.com/langgenius/dify/blob/809df2ac454857e636b3f005dc8dd7c487ae8d9a/api/commands/retention.py) | 适合：评测必须区分检索/回答/引用，不用模型自评代替；运维清理必须可演练。借鉴了指标分层和“不伪造输入”的思路 | 不采用其 RAGAS/DeepEval 依赖与异步评测平台（会引入重型依赖，且 1.21.0 的 Evaluation 是 Enterprise/Cloud 开关功能）；不做其工作流/Agent/MCP 平台。许可证是**修改版 Apache 2.0**，带多租户商业授权和前端 Logo 保留条件，不能直接复制进 MIT 项目；见 [`LICENSE`](https://github.com/langgenius/dify/blob/809df2ac454857e636b3f005dc8dd7c487ae8d9a/LICENSE) |
| **infiniflow/ragflow**；最新 release [`v1.1.0`](https://github.com/infiniflow/ragflow/releases/tag/v1.1.0)（2026-12-07）；查看 main 提交 `fb53dc9b4515fb79956d733e13055fe73e605869` | 官方 Retrieval 指南建议用典型问题先确认正确 chunk 被召回、内容完整、排序合理，再区分“chunk 没召回”和“召回但回答不好”；参数调整只用于本次测试，不自动改线上应用。见 [`retrieval_testing.md`](https://github.com/infiniflow/ragflow/blob/fb53dc9b4515fb79956d733e13055fe73e605869/docs/guides/dataset/retrieval_testing.md) | 适合：我们保留现有检索评测接口，并增加端到端固定回归集，让“检索命中”与“回答/转人工/引用”分开报告；不把单个分数当质量结论 | 不引入其 DeepDoc/OCR/分块引擎、图/RAPTOR/Agent 和多向量库配置。它是 **Apache-2.0**（见 [`LICENSE`](https://github.com/infiniflow/ragflow/blob/fb53dc9b4515fb79956d733e13055fe73e605869/LICENSE)），但工程体积与部署复杂度不符合本轮 P0 |
| **1Panel-dev/MaxKB**；最新 release [`v3.0.0`](https://github.com/1Panel-dev/MaxKB/releases/tag/v3.0.0)（2026-12-11）；查看该 tag 源码 | 知识/工作流有独立版本 API 与发布更新说明；检索页提供 hit test；v3 强调用户组按工作空间隔离、门户权限与用量管理。见 [`knowledge_version.py`](https://github.com/1Panel-dev/MaxKB/blob/v3.0.0/apps/knowledge/api/knowledge_version.py) | 适合：画像也要有“当时生效内容”的版本历史，而不是只靠审计路由；评测应在发布前可重复。借鉴了版本化和 hit test 的产品行为 | 不照搬其工作流画布、MCP、Agent 记忆、X-Pack 配额和复杂门户。许可证是 **GPL-3.0**（见 [`LICENSE`](https://github.com/1Panel-dev/MaxKB/blob/v3.0.0/LICENSE)），不复制代码，避免把 MIT 项目整体拖入 copyleft 约束 |
| **chatwoot/chatwoot**；最新 release [`v4.20.3`](https://github.com/chatwoot/chatwoot/releases/tag/v4.20.3)（2026-12-02）；查看 main 提交 `d3f8bf191593941f60be2a722082aa94308be75f` | `DataExport` 受 account 范围和 Pundit 策略授权，记录 pending/processing/completed/failed、发起人、过期时间，后台异步生成并可重新运行；下载 URL 短时过期。见 [`data_export.rb`](https://github.com/chatwoot/chatwoot/blob/v4.20.3/app/models/data_export.rb)、[`data_exports_controller.rb`](https://github.com/chatwoot/chatwoot/blob/v4.20.3/app/controllers/api/v1/accounts/data_exports_controller.rb) | 适合：未来做数据导出时应先授权、按账号范围、异步状态机、过期下载；不应同步一次性输出所有会话阻塞请求 | 本轮没做导出/租户；不照搬其完整 Rails 多租户/客服台能力、企业版 SLA 和多渠道。许可证：社区目录是 **MIT**，`enterprise/` 目录另有许可（见 [`LICENSE`](https://github.com/chatwoot/chatwoot/blob/v4.20.3/LICENSE)），不能把企业目录当 MIT 使用 |

## 4. 本轮范围与验收标准

### P0-1 回答证据门禁与固定 RAG 回归集

- **问题**：模型自评可能“自信地错”，缺失/错误引用还会被 `selectCited` 补齐为前两条检索结果；现有评测只看检索。
- **本轮做什么**：在 `conversation.verifyGroundedAnswer` 强制“回答声明 grounded、无需人工、至少一条引用、所有引用 ID 都在本次有效检索内”；失败转人工并返回 `citation_invalid`，不再补引用；流式输出在完整引用列表通过允许集合校验前不转发 `delta`；新增 `scripts/eval-rag.mjs` 和 `evals/golden/general-support.json`，覆盖检索、意图、动作/转人工、答案要点、引用有效率与引用事实支撑率，并可设阈值退出非零。
- **不做什么**：不把语义蕴含判断交给另一个模型自评，不做 RAGAS 重型依赖、在线自动调参或“答案一定正确”的承诺。门禁只证明引用来源合法，不证明每个事实都被引用内容蕴含。
- **验收**：单元测试覆盖缺失引用、未知引用、低置信、模型要求转人工、流式未知引用不输出；真实模型固定 15 条用例动作/答案/引用指标达到门禁；基线/改造后报告可复现；CI 用演示引擎跑相同脚本并设门禁。
- **风险与回滚**：最坏情况是模型偶尔不给合法引用，回答从“可能错误”变成“转人工”，这是有意的 fail-closed；若上线误拒率高，可先降 `HANDOFF_CONFIDENCE_THRESHOLD`/修提示词，但不要恢复自动补引用。回滚代码版本即可；无新 schema。

### P0-2 服务画像不可变版本与回滚

- **问题**：修改品牌/意图/分类/`system_guidance` 直接覆盖，无法还原当时模型配置，也没有安全回滚。
- **本轮做什么**：新迁移 `002_profile_revisions.sql` 创建带 FK 的 `service_profile_revisions`，升级时回填当前画像为版本 1；保存、恢复默认、回滚在同一事务内先锁当前行、后写当前配置、再追加不可变快照；`PUT` 兼容现有 JSON，只新增可选顶层 `note` 与响应里的 `revision`；新增 `GET .../revisions` 与 `POST .../rollback`；管理端页面展示最近 20 个版本并支持回滚，仍保持页面懒加载。
- **不做什么**：不引入草稿/审批流，不改变现有“保存立即生效”的默认行为；不做跨租户画像、不把 `system_guidance` 暴露到 `/api/meta`。
- **验收**：真实 PostgreSQL 上迁移成功并回填版本 1；连续保存/回滚产生递增版本、历史仍存在、回滚后 `/api/meta` 立即反映；画像接口受 `settings:manage` 保护且写入进入审计；扩展 E2E 验证保存、回滚、恢复默认与版本历史。
- **风险与回滚**：表只新增，不重写现有配置；旧代码可继续读 `service_profile`。回滚用 git 退回不需要删表；如需清理由 DBA 在备份后删除新表。历史会持续增长，P1 再补保留策略。

### P0-3 RAG/LLM 低基数可观测性与行动告警

- **问题**：只看到 HTTP 和 LLM 成败，无法定位首字慢、Token 成本、检索 miss，也无法告警。
- **本轮做什么**：`observability` 增加 `aster_rag_stage_duration_ms_sum/count`（classify、retrieval、answer、first_token）、`aster_rag_stage_total{outcome}`、`aster_llm_tokens_total{kind=prompt|completion}` 与 `aster_llm_estimated_cost_usd_total`；OpenAI 客户端解析非流式与流式 usage，流式请求带 `stream_options.include_usage` 且对不支持的网关按 400 自动降级；只记录供应商实际返回的 Token，新增可选 `LLM_INPUT_PRICE_PER_1M_USD/LLM_OUTPUT_PRICE_PER_1M_USD`（默认 0，不猜价）；提供 `ops/prometheus/aster-alerts.yml`。
- **不做什么**：不把 Token 持久化到消息表、不接账单 API、不声称进程内累计值就是跨副本总量、不把缺 usage 的网关估算成 Token；不做队列积压、分布式 tracing 或日志平台。
- **验收**：单测覆盖指标渲染、缺失 usage 不伪造、流式 usage/stream_options 降级、未知引用不流式；真实模型调用后 `/metrics` 出现阶段、Token 与首字计数；扩展 E2E 在演示引擎下至少验证阶段指标存在；告警规则作为运维起始模板并在文档明确阈值需按 SLO 调。
- **风险与回滚**：`stream_options` 由客户端按 400 反馈自适应关闭，已有网关兼容性测试；新环境变量默认 0，不改变计费行为；回滚代码即可，无 schema。多副本地部署由 Prometheus 按实例聚合，告警规则使用 `sum(rate(...))`。

## 5. 验证结果

### 5.1 审计时基线

实际执行，日期 2026-12-17：

```text
go -C backend build ./...                    PASS
go -C backend vet ./...                      PASS
go -C backend test ./...                     PASS
npm --prefix frontend test                   PASS（3 files，12 tests）
npm --prefix frontend run build              PASS（tsc + vite）
node --env-file=.env scripts/e2e-api.mjs     PASS（41 项，真实模型）
node --env-file=.env scripts/e2e-extended.mjs PASS（44 项，真实模型）
```

基线固定 RAG 评测（真实 `openai:deepseek-v4.1-flash`，local-hash embedding，top_k=4，15 条用例）：检索 Hit@4 / Recall / MRR = 1.0；意图 1.0；动作 1.0；转人工召回 1.0；误转人工率 0；答案要点覆盖 1.0；引用有效率 1.0；引用事实支撑率 1.0；平均延迟 2578ms，p95 3449ms。原始报告见 [`docs/archive/evidence/rag-baseline-2026-12-17.json`](../evidence/rag-baseline-2026-12-17.json)。

### 5.2 实现后

- 最终实跑：`go -C backend build ./...` PASS；`go -C backend vet ./...` PASS；`go -C backend test ./...` PASS（80 个顶层 Go `Test` 函数，子测试另计）；`npm --prefix frontend test` PASS（3 文件、12 tests）；`npm --prefix frontend run build` PASS（`tsc --noEmit && vite build`）；`scripts/eval-rag.mjs` 与 `scripts/e2e-extended.mjs` 的 `node --check` PASS；Compose 配置校验 PASS；`docker compose ... up -d --build web` PASS，API 与 web 容器 healthy。
- 用于真实依赖验证的最终 E2E：核心 API 41 项、扩展 50 项全部 PASS（真实模型 `openai:deepseek-v4.1-flash`；PostgreSQL/Redis/Qdrant 均健康）；API 镜像重建后迁移 `002_profile_revisions.sql` 已应用且旧配置回填成功。
- **未执行及原因**：本地 `go test -race ./...` 未通过执行环境准备（Windows 的 `CGO_ENABLED=0` 或缺少 `gcc`，不是测试断言失败）；GitHub Actions 工作流仍配置 Ubuntu 上执行 `go test -race ./...`，但本次没有实际触发远端 CI。未在真实 Prometheus/Alertmanager 上执行告警通知演练，也未做容量/性能压测。
- 改造后固定 RAG 评测（同一数据集、真实模型、同一 embedding）：检索、意图、动作、转人工、答案、引用均保持 1.0；误转人工 0；平均延迟 2428ms，p95 3515ms。样本量只有 15，延迟差异不具统计显著性，不能当成性能提升证据。报告见 [`docs/archive/evidence/rag-after-2026-12-17.json`](../evidence/rag-after-2026-12-17.json)。
- **显式对比（含基线未暴露的伪造引用路径）**：旧行为在“回答 `grounded=true` 但引用为空或为未知 ID”时 `selectCited` 返回前两条检索结果，回答会以带引用的成功结果落库；新行为在两个条件都失败关闭为 `citation_invalid` 并创建等待工单。对应单测为 `TestVerifyGroundedAnswerRequiresValidCitations`、`TestOpenAIAnswerStreamWithholdsUnknownCitation`（未知引用时零 `delta`），并保留有效引用的正向用例。
- **迁移实测**：在已有 Compose 数据卷的 API 容器上重建后，`schema_migrations` 同时包含 `001_init.sql` 与 `002_profile_revisions.sql`；`service_profile_revisions` 自动回填版本 1（action=initial，note=迁移时记录当前生效画像）。服务启动健康检查通过；没有清空数据卷。
- **演示引擎门禁实测（模拟 CI）**：将 API 切到 `LLM_PROVIDER=demo` 后运行同一固定集，检索 Hit@4=1.0、动作=1.0、答案要点=1.0、引用有效=1.0、引用支撑=1.0；演示规则的意图准确率仅 0.4615，因此 **CI 不对演示引擎的意图准确率设阈值**，只对检索/动作/答案/引用设阈值。真实模型验证时意图准确率为 1.0。评测后已恢复真实模型配置。
- **指标实测**：恢复真实模型后 `/metrics` 同时出现 `aster_rag_stage_duration_ms_count{stage="classify|retrieval|answer|first_token"}`、`aster_llm_tokens_total{kind="prompt|completion"}`（真实供应商 usage 累计）与 `aster_llm_estimated_cost_usd_total`（未配置单价时为 0）。请求数少，未做性能基准。

### 5.3 本轮发现并修复的验证问题

- 旧单测 `TestSelectCited` 明确断言“空引用/未知引用回退到前两条”，这是旧行为的产品缺陷而非正确期望；改为断言不回退，并补了 `verifyGroundedAnswer` 的门禁单测。
- 真实模型评测最初把过窄词形（如“不可叠加”对“不能叠加/之间不可叠加”）记为答案错误，扩充了等价表达；这不改变“答案必须覆盖要点”的语义门禁，但暴露了确定性词面评测的局限，不能把分数解释为语义等价证明。
- 真实模型输出存在正常措辞波动；最终基线/改造后各保留一次完整报告，不选择性调高指标。模型调用温度非 0，后续 P1 应做多种子/多次重复的置信区间与 LLM-as-judge 校准，而不是把单次 1.0 当生产保证。
- 演示引擎不擅长意图判别，CI 若用真实模型的意图门禁会失败；已把 CI 的意图指标保留为报告、门禁只设演示引擎可稳定复现的项，并在文档中解释生产用真实模型补测。

## 6. 生产适用边界与剩余风险

本轮把“引用证据不可伪造”和“配置可回溯”补齐了，但 Aster 仍不是对所有私有化场景开箱即用的多租户 SaaS：

1. **仍是单组织部署**：没有 workspace/租户列与查询级隔离，也没有每租户配额。不要把它直接当成可服务多个互不信任业务方的多租户平台；需要单独的数据模型迁移、RBAC 作用域与隔离测试。
2. **引用门禁不是事实正确性证明**：它保证引用 ID 来自本次有效知识，且流式不会先泄露伪造引用回答；不保证知识本身正确、不过期，也不做语义蕴含证明。知识发布者仍是信任边界，模型仍可能遗漏限制条件。
3. **评测集是固定的 15 条内部回归集，不是真实流量**：8 条通用 fixture、15 条用例，真实模型单次温度为 0.2 的结果。它不能代表部署方行业分布；上线前必须补充脱敏真实问题并扩大样本，最好做多轮运行。演示引擎的意图分不能代表生产。
4. **没有文档/网页来源与有效期**：本轮没有改变知识单元仍为 FAQ 的事实，不能处理长文档分块、来源引用到 chunk、过期自动下架或冲突合并。
5. **可观测性是进程内、低基数最小集**：Token 只在供应商返回 usage 时存在；流式 usage 依赖 OpenAI 兼容的可选字段并已做降级；成本默认未定价；无持久化用量报表、队列积压、分布式 trace、日志平台接入。告警规则是模板，未在真实 Prometheus/Alertmanager 上跑过通知链路。
6. **画像版本没有审批流、保留期和差异对比 UI**：保存仍立即发布；版本历史全量保留，长时间运行需 DBA/后续任务归档。历史读取含 `system_guidance`，必须严格限制 `settings:manage`。
7. **没有新增渠道、自动分配、SLA 或备份恢复演练**：嵌入/API/Webhook 已可用，但企业 IM/邮件/CRM 适配、SLA 违约告警和恢复验证仍缺失。本轮没有升级依赖、更换框架或改默认端口。

## 7. 下一轮 P1 优先级建议

1. **数据生命周期与多租户边界（最高优先）**：先设计 `workspace_id`（或等价的稳定作用域）与所有查询/索引/唯一约束的隔离；再做客户导出/删除、会话与审计保留期、删除任务 dry-run/分批和状态机。没有这层，不应宣称“多租户生产可用”。
2. **知识来源与有效期**：文档/网页导入 → 分块预览 → 审核发布 → 引用到 chunk/来源 URL → 有效期与过期提示；保留现有 FAQ 版本兼容，不引入重型解析引擎。
3. **评测与成本深化**：真实脱敏问题集、重复运行/置信区间、可选 LLM-as-judge 校准（与确定性指标并列而非替代）、持久化 Token/成本运营报表、队列积压与真实 p95 直方图、Prometheus/Alertmanager 通知链路演练。
4. **人工协作与渠道**：先做可插拔渠道入站幂等、邮件/企业 IM 至少一个、团队/技能队列与 SLA 事件；不要先做工作流画布或插件市场。
5. **发布与恢复工程**：发布说明/版本标签、迁移升级与失败检测、Compose 备份恢复自动化演练、依赖安全扫描。本轮新增的固定回归集应继续作为每次发布的必过门禁。
