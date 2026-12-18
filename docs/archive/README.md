# 历史记录索引（已归档）

本目录归档生产审计、版本发布说明与验证证据，便于追溯当时的实现、决策和验证结果。**这些内容不是当前状态说明**；当前有效文档请回到 [文档中心](../README.md)，项目入口见 [README.md](../../README.md) / [README.en.md](../../README.en.md)。

归档约定：

- 保留原始结论、数据与上下文，不改写历史；
- 仅因目录迁移修正路径和相对链接，并在文首补充归档提示；
- 当时存在的已移除能力、已删除文件或已变更配置，不代表当前仓库仍支持。

## 生产审计记录

| 文档 | 主题 |
| --- | --- |
| [PRODUCTION_AUDIT.md](audits/PRODUCTION_AUDIT.md) | 第一轮：生产可用性审计与 P0 交付（引用门禁、固定 RAG 回归集、画像版本、FAQ 有效期/来源、备份恢复演练与可观测性基线） |
| [PRODUCTION_AUDIT_ROUND2.md](audits/PRODUCTION_AUDIT_ROUND2.md) | 客户数据权利、FAQ 来源与有效期、备份恢复演练验证 |
| [PRODUCTION_AUDIT_ROUND3.md](audits/PRODUCTION_AUDIT_ROUND3.md) | 可观测性深化：持久化用量、直方图、队列积压指标与告警演练 |
| [PRODUCTION_AUDIT_ROUND4.md](audits/PRODUCTION_AUDIT_ROUND4.md) | 来源文档/网页知识源、分块审核发布与 chunk 引用 |
| [PRODUCTION_AUDIT_ROUND5.md](audits/PRODUCTION_AUDIT_ROUND5.md) | 多工作区隔离 |
| [PRODUCTION_AUDIT_ROUND6.md](audits/PRODUCTION_AUDIT_ROUND6.md) | 数据生命周期自动化：异步导出、保留期清理与法律保留 |
| [PRODUCTION_AUDIT_ROUND7.md](audits/PRODUCTION_AUDIT_ROUND7.md) | 人工团队、工单分配与 SLA |
| [PRODUCTION_AUDIT_ROUND8.md](audits/PRODUCTION_AUDIT_ROUND8.md) | 签名邮件/企业 IM 网关入站与幂等去重 |
| [PRODUCTION_AUDIT_ROUND9.md](audits/PRODUCTION_AUDIT_ROUND9.md) | SLA 逾期通知与每阶段去重 |
| [PRODUCTION_AUDIT_ROUND10.md](audits/PRODUCTION_AUDIT_ROUND10.md) | 发布工程：版本信息、覆盖率门禁、发布说明与模板 |
| [PRODUCTION_AUDIT_ROUND11.md](audits/PRODUCTION_AUDIT_ROUND11.md) | 前端工作区选择与公开画像联动 |
| [PRODUCTION_AUDIT_ROUND12.md](audits/PRODUCTION_AUDIT_ROUND12.md) | 管理端入站渠道与团队/SLA 配置界面 |
| [PRODUCTION_AUDIT_ROUND13.md](audits/PRODUCTION_AUDIT_ROUND13.md) | SLA 与入站渠道可观测性指标 |
| [PRODUCTION_AUDIT_ROUND14.md](audits/PRODUCTION_AUDIT_ROUND14.md) | 渠道人工回复签名回调（双向网关） |
| [PRODUCTION_AUDIT_ROUND18.md](audits/PRODUCTION_AUDIT_ROUND18.md) | 移除企业 IM 专用对接与代码清理 |

> `ROUND15`–`ROUND17` 的记录在本次归档之前已按 `ROUND18` 的记录删除，仓库中不再提供；这里不补写或改写这些记录。

## 版本发布说明

| 文档 | 发布日期 | 摘要 |
| --- | --- | --- |
| [RELEASE_NOTES_v1.1.0.md](releases/RELEASE_NOTES_v1.1.0.md) | 2026-12-18 | 五项生产改造的整合发布与升级说明 |
| [RELEASE_NOTES_v1.1.1.md](releases/RELEASE_NOTES_v1.1.1.md) | 2026-12-18 | 原生入站回调；专用企业 IM 能力已在 v1.1.3 移除 |
| [RELEASE_NOTES_v1.1.2.md](releases/RELEASE_NOTES_v1.1.2.md) | 2026-12-18 | 官方 IM SDK 长连接与分支清理；专用企业 IM 能力已在 v1.1.3 移除 |
| [RELEASE_NOTES_v1.1.3.md](releases/RELEASE_NOTES_v1.1.3.md) | 2026-12-18 | 移除企业 IM 专用对接，仅保留通用签名渠道 |

各版本发布说明描述发布当时的状态；后续版本可能已修改或移除其中能力。当前版本号与变更索引以 `VERSION` 和 [CHANGELOG.md](../../CHANGELOG.md) 为准。

## 验证证据

- [evidence/README.md](evidence/README.md)：RAG 评测原始 JSON 报告（基线、改造后及第 2–4 轮复测）与发布验证记录说明。
- [release-v1.1.0-local.md](evidence/release-v1.1.0-local.md)：v1.1.0 本地验证记录。
- [remote-ci-v1.1.0.md](evidence/remote-ci-v1.1.0.md)、[remote-ci-v1.1.1.md](evidence/remote-ci-v1.1.1.md)、[remote-ci-v1.1.2.md](evidence/remote-ci-v1.1.2.md)、[remote-ci-v1.1.3.md](evidence/remote-ci-v1.1.3.md)：各自版本的远端 CI 记录。

这些验证结果对应当时的代码、模型与运行环境，不能当作当前版本或生产环境的质量保证。
