# RAG 评测证据

> **历史验证记录（已归档）**：以下数据与结论对应当时的代码和运行环境，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

本目录保留 `scripts/eval-rag.mjs` 在 2026-12-17 的原始 JSON 报告，用于核对 `docs/archive/audits/PRODUCTION_AUDIT.md` 与 `docs/archive/audits/PRODUCTION_AUDIT_ROUND2.md` 中的指标。运行环境为本地 Compose 的真实 PostgreSQL/Redis/Qdrant，真实模型 `openai:deepseek-v4.1-flash`，`local-hash` Embedding，15 条固定用例，每次创建 8 条临时 fixture FAQ 并在结束后删除。

- `rag-baseline-2026-12-17.json`：P0 引用门禁改造前的实现（旧代码允许缺失/未知引用回退到前两条检索结果，但该日用例没有触发伪造引用路径，故指标为 1.0）。
- `rag-after-2026-12-17.json`：引用门禁实现后，使用同一数据集和同一模型配置。门禁后的指标保持 1.0。
- `rag-round2-2026-12-17.json`：第二轮数据生命周期、FAQ 有效期/来源与备份演练改动后再次运行；检索、意图、动作、答案、引用指标均保持 1.0，平均延迟 2583ms、p95 4156ms。
- `rag-round3-2026-12-17.json`：第三轮可观测性持久化改动后再次运行；检索/意图/动作/引用有效=1.0，答案要点与引用支撑=0.9（一条语义正确回答未命中固定词断言），门禁阈值 0.9 通过。保留该次结果以提示词面评测的波动。
- `rag-round4-2026-12-17.json`：来源文档/网页知识源与 chunk 引用改动后复测；动作/转人工/引用有效=1.0，答案要点与引用支撑=0.9（固定词断言误报），另有一条动作正确但 `handoff_reason` 期望为 `llm_insufficient`、实际为 `out_of_scope`；门禁仍通过，说明固定回归集需进一步做语义/原因校准。

报告包含模型生成的回答片段，**不包含管理员邮箱、密码、Cookie、API Key 或真实用户数据**。这些固定 fixture 是回归样本，不是生产流量；单次运行也不构成统计显著性或生产质量保证。

## 发布验证记录

- `release-v1.1.0-local.md`：v1.1.0 的本地构建、迁移、测试与备份恢复验证；明确区分本地结果与尚未运行的远端 CI。
- `remote-ci-v1.1.0.md`：v1.1.0 在 GitHub Actions 上的真实运行记录（run 50205595150 / 50206187372，main push 全绿）。
- `remote-ci-v1.1.1.md`：v1.1.1 原生入站回调的远端 CI 记录（run 50208704663 全绿；首次 run 50208015253 因测试清理重复登录触发限流，修复后通过）。
- `remote-ci-v1.1.2.md`：v1.1.2 官方 IM SDK 长连接与分支清理的远端 CI 记录（run 50211262208 全绿）。
- `remote-ci-v1.1.3.md`：v1.1.3 移除企业 IM 专用适配后的远端 CI 记录（run 50217761563 全绿）。
