# v1.1.3 远端 CI 记录

> **历史验证记录（已归档）**：以下数据与结论对应当时的代码和运行环境，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

仓库：<https://github.com/lazyseacow/aster-ai-helpdesk>（`main`）

## 实现提交

- commit：`aa4824f`（`refactor: remove enterprise IM provider-specific adapters and clean up`）
- CI run：<https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50217761563>
- 结果：**completed / success**（2026-12-18）

| Job | 结果 | 链接 |
| --- | --- | --- |
| Backend (Go) | success（清理依赖后 build/vet/test、覆盖率门禁、race） | <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50217761563/job/154877611285> |
| Frontend (Node) | success | <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50217761563/job/154877611547> |
| Docker builds | success | <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50217761563/job/154878095804> |
| API integration (extended E2E) | success（已不含企业 IM 专用 E2E；通用渠道/其他 E2E、备份、告警演练保留） | <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50217761563/job/154878095932> |

## 分支状态

- 远端仅 `origin/main`；GitHub open PR = 0；15 个历史 Dependabot 分支/PR 已清理。
- 调整 Dependabot 配置后 Dependabot 又按分组创建了 4 个 PR/分支（backend-go、frontend-npm、backend-docker、frontend-docker）；已同样评论、关闭并删除，最终 `git ls-remote --heads origin` 只有 `refs/heads/main`，open PR=0。
- 本提交后 `.github/dependabot.yml` 仍为 monthly/groups/limit 1。

## 备注

- Release workflow 由 `v1.1.3` tag 触发：run <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50218382471> completed/success；GitHub Release：<https://github.com/lazyseacow/aster-ai-helpdesk/releases/tag/v1.1.3>。
