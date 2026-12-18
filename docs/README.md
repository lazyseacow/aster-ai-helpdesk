# 文档中心

本页是 Aster AI Helpdesk 的文档入口。请先阅读“当前有效文档”，了解系统现在是什么、如何使用和部署；“历史记录”只用于追溯当时的实现、验证与发布，不代表当前版本。

## 当前有效文档

| 文档 | 适合谁读 | 内容 |
| --- | --- | --- |
| [README.md](../README.md) · [README.en.md](../README.en.md) | 首次接触项目的人 | 项目定位、核心能力、本地体验、常用验证 |
| [ARCHITECTURE.md](ARCHITECTURE.md) | 开发者、架构维护者 | 模块边界、依赖方向、新增功能放置位置 |
| [API.md](API.md) | 前后端与集成方 | HTTP/SSE 接口、认证、错误格式、兼容性约定 |
| [DEPLOYMENT.md](DEPLOYMENT.md) | 运维、交付、部署方 | 生产配置、模型接入、HTTPS、备份恢复、升级、安全加固、排障、验收清单 |
| [.env.example](../.env.example) | 部署方与开发者 | 环境变量名、示例值与注释（不含真实密钥） |
| [CONTRIBUTING.md](../CONTRIBUTING.md) | 贡献者 | 开发环境、提交前验证、PR 与发布流程 |
| [SECURITY.md](../SECURITY.md) | 使用者、部署方、报告者 | 漏洞报告渠道与部署者安全责任 |
| [CHANGELOG.md](../CHANGELOG.md) | 所有读者 | 版本变更索引（历史条目保留原样） |
| [AGENTS.md](../AGENTS.md) | 贡献者、编码代理 | 仓库级开发约定与验证命令 |

代码、`VERSION` 与上述现行文档不一致时，请先核对实现，并通过 Issue/PR 修正文档；历史记录不能作为当前行为依据。

## 历史记录（已归档）

历史记录集中在 [`docs/archive/`](archive/README.md)，包括生产审计、版本发布说明和验证证据。它们保留当时的结论、数据与上下文，但其中描述的能力可能已在后续版本被修改或移除（例如企业 IM 专用适配已在 v1.1.3 移除）。

- [历史记录索引](archive/README.md)
- [生产审计记录](archive/audits/PRODUCTION_AUDIT.md)
- [发布说明索引](archive/README.md#版本发布说明)
- [验证证据索引](archive/evidence/README.md)

> 归档时只做目录迁移、必要的路径/链接修正和归档提示，不重写当时的结论与数据。
