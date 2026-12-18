# v1.1.2 远端 CI 记录

> **历史验证记录（已归档）**：以下数据与结论对应当时的代码和运行环境，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

仓库：<https://github.com/lazyseacow/aster-ai-helpdesk>（`main`）

## 实现提交

- commit：`26cab0a`（`feat(channels): add official IM SDK WebSocket/Stream long connections; chore: tidy branches`）
- CI run：<https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50211262208>
- 结果：**completed / success**（2026-12-18）

| Job | 结果 | 链接 |
| --- | --- | --- |
| Backend (Go) | success（含 Go 1.25 下官方 SDK 构建、build/vet/test、覆盖率门禁、race） | <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50211262208/job/154856105857> |
| Frontend (Node) | success | <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50211262208/job/154856105482> |
| Docker builds | success | <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50211262208/job/154856980083> |
| API integration (extended E2E) | success（含更新后的 IM provider E2E：stream 渠道配置 + 钉钉/飞书/企微） | <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50211262208/job/154856979808> |

## 分支整理结果

- 远端 `main` 外原有 15 个 `dependabot/*` 分支，对应 15 个 open PR。
- 已逐个评论、关闭 PR、删除分支；`git fetch --prune` 后远端分支只剩 `origin/main`，GitHub open PR=0。
- `.github/dependabot.yml` 已改为 monthly + 分生态 groups + `open-pull-requests-limit: 1`。
- 以上为 GitHub API 实际核对结果。

## 备注

- 长连接代码已通过官方 SDK 编译与 CI 构建；**未使用真实企业凭据进行云端握手/消息收发**，因此只能确认构建、配置 API、密钥不回显、对账/取消逻辑单测与既有 E2E，不构成真实钉钉/飞书/企微云端验收。
- Release workflow 由 `v1.1.2` tag 触发：run <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50212073342> completed/success；GitHub Release 已创建：<https://github.com/lazyseacow/aster-ai-helpdesk/releases/tag/v1.1.2>。
