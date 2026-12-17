# 安全策略

## 支持范围

安全修复默认提供给 `main` 分支的最新代码。请在报告中注明你使用的提交、版本或部署方式。

## 报告安全问题

请**不要**为安全漏洞创建公开 Issue，也不要在 Issue、PR 或日志中粘贴真实密钥、访问令牌、管理员口令或用户数据。

请通过本仓库托管平台提供的私密漏洞报告渠道联系维护者（例如 GitHub 的 Security Advisories / "Report a vulnerability"；在仓库启用该功能后即可使用）。报告尽量包含：

- 受影响的组件、版本或提交；
- 复现步骤、影响范围与可能的攻击条件；
- 已知的缓解措施或修复建议；
- 可安全公开的最小复现（请先脱敏）。

## 部署者的安全责任

- 必须设置强随机的 `JWT_SECRET`、`POSTGRES_PASSWORD`、`ADMIN_PASSWORD` 和真实的 `ADMIN_EMAIL`；`docker-compose.yml` 会校验这些必填项，生产环境也会拒绝已知演示值、占位值和过短密码。
- 不要把 `.env` 提交到版本库；只保留 [.env.example](.env.example)。如果密钥曾进入版本库，请立即轮换。
- 生产环境请设置 `APP_ENV=production`、`SEED_DEMO_DATA=false` 和 `COOKIE_SECURE=true`（仅 HTTPS）。不要在公网暴露 PostgreSQL、Redis、Qdrant 或 API 内部端口。
- 验收脚本 `scripts/e2e-api.mjs` 会写入测试数据，不要对生产库运行；运行它时需要显式提供 `ADMIN_EMAIL` 与 `ADMIN_PASSWORD`。
- 按 [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) 的安全加固清单完成上线检查；依赖更新可关注 Dependabot 或定期重建镜像。
