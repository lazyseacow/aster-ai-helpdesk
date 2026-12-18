# v1.1.1 远端 CI 记录

> **历史验证记录（已归档）**：以下数据与结论对应当时的代码和运行环境，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

仓库：<https://github.com/lazyseacow/aster-ai-helpdesk>（`main`）

## 最终提交

- commit：`a30fcf3`（`test(e2e): reuse admin session in channel cleanup to avoid login throttling`），包含 `b1cfeac` 的飞书/钉钉/企微原生入站回调、迁移 014 与 v1.1.1 版本信息。
- CI run：<https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50208704663>
- 结果：**completed / success**（2026-12-18）

| Job | 结果 | 链接 |
| --- | --- | --- |
| Backend (Go) | success（含 build/vet/test、覆盖率门禁 ≥20%、race） | <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50208704663/job/154847543560> |
| Frontend (Node) | success | <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50208704663/job/154847544073> |
| Docker builds | success | <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50208704663/job/154847897395> |
| API integration (extended E2E) | success（含新增“Feishu / DingTalk / WeCom native inbound callback E2E”步骤） | <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50208704663/job/154847897342> |

## 失败与修复记录

- 首次 v1.1.1 实现提交 `b1cfeac` 的 run <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50208015253> 中，API integration 在最后新增的 `Feishu / DingTalk / WeCom native inbound callback E2E` 步骤失败：管理员登录被账号级登录限流拦截（各脚本 cleanup 重复登录，累计超过 10 次/5 分钟）。
- 修复提交 `a30fcf3` 让 channel-reply / im-providers / native-inbound 脚本复用首次管理员会话做清理，不再重复登录；重跑 run 50208704663 四个 job 全部 success。

## 备注

- 该记录来自 GitHub Actions API 的公开 run/job 结果；CI 步骤实际包含原生入站测试与之前所有 E2E/备份/告警演练。
- `v1.1.1` tag 已推送；Release workflow run <https://github.com/lazyseacow/aster-ai-helpdesk/actions/runs/50209444202> completed/success，GitHub Release 已创建：<https://github.com/lazyseacow/aster-ai-helpdesk/releases/tag/v1.1.1>。
