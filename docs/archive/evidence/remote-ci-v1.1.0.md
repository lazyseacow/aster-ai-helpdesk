# v1.1.0 远端 CI 记录

> **历史验证记录（已归档）**：以下数据与结论对应当时的代码和运行环境，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

仓库：<https://github.com/lazyseacow/aster-ai-helpdesk>（`main`）

## 最终实现提交

- commit：`c723ff0`（`feat(channels): add DingTalk, Feishu and WeCom bot webhook adapters`）
- 父提交：`afb75c3`（`feat: production readiness (workspaces, knowledge sources, lifecycle, observability, channels/SLA, release)`）
- CI run：<https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50206187372>
- 结果：**completed / success**（2026-12-18）

| Job | 结果 | 链接 |
| --- | --- | --- |
| Backend (Go) | success（含 Go build/vet/test、覆盖率门禁 ≥20%、race） | <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50206187372/job/154839125971> |
| Frontend (Node) | success（npm test + tsc/vite build） | <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50206187372/job/154839126420> |
| Docker builds | success（Compose config + API/Web 镜像构建） | <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50206187372/job/154839518414> |
| API integration (extended E2E) | success（真实 Postgres/Redis/Qdrant，含核心/扩展 E2E、RAG 固定集、隔离、保留期、入站渠道、SLA 通知、渠道回复回调、钉钉/飞书/企微机器人 E2E、备份恢复、Prometheus/Alertmanager 演练） | <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50206187372/job/154839518422> |

## 基线提交

- commit：`afb75c3`
- CI run：<https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50205595150>
- 结果：completed / success，4 个 job（Backend、Frontend、Docker builds、API integration）全部 success。

## 备注

- 该仓库同时启用了 Dependabot；它自动开的 PR 会各自触发 CI，部分早期 PR run 失败/重跑属于依赖升级分支，不是 `main` 的交付提交。此处记录的是 `main` push run。
- 发布：tag `v1.1.0`（指向 `daeda61`，含远端 CI 证据文档）已推送；Release workflow run <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50207003030> completed/success，GitHub Release 已创建：<https://github.com/lazyseacow/aster-ai-helpdesk/releases/tag/v1.1.0>。
- CI 使用 `CHANNEL_REPLY_ALLOW_PRIVATE_ADDRESSES=true` 仅用于隔离 job 内启动本地 receiver 容器验证签名回调/钉钉飞书企微协议；生产默认 false。
- Release workflow（`.github/workflows/release.yml`）由 `v*` tag 触发；记录见 GitHub Releases/Tags 页面。
- 本文件由 GitHub Actions API 的公开运行结果核对写入；没有编造日志行号或未执行的检查。
