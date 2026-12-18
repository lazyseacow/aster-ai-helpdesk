# 第十一轮增量：前端工作区选择与公开画像联动

> **历史审计记录（已归档）**：本文记述当时的实现与验证状态，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

日期：2026-12-17。本轮补上多工作区隔离的前端入口：客户/管理员登录与注册可填写工作区 slug、记住选择并携带到认证请求；公开 `/api/meta` 按所选工作区加载品牌/意图/分类。仍未完成：顶栏工作区切换器/租户管理界面、跨区成员与配额、渠道/团队/SLA 管理页、真实邮件/IM provider 出站、远端 CI 记录。

## 1. 问题

前几轮服务端已支持 `workspace` slug 登录与 `/api/meta?workspace=slug`，但现有前端只使用默认工作区，导致非 `default` 工作区的 owner/客户无法从 UI 登录或看到自己的画像；这是多工作区功能端到端可用性的缺口。

## 2. 实现

- 新增 `frontend/src/features/auth/workspace.ts`（由 `features/auth/index.ts` 公开导出）：
  - `normalizeWorkspaceSlug`：trim/lower，空值回落 `default`；
  - `isValidWorkspaceSlug`：`^[a-z][a-z0-9-]{1,31}$`；
  - `getStoredWorkspace`/`setStoredWorkspace`：localStorage key `aster.workspace`，禁用存储/非法值回落 `default`；
  - `workspaceQuery()`：生成 `?workspace=<slug>`。
- 客户认证：
  - `authApi.login/register` 必带 `workspace`（默认读取已存值）；
  - `AuthContext.login/register` 增加可选 workspace；**仅在认证成功后**写入本地存储，若工作区相对之前发生变化则 reload 页面，让公开画像与工作区 taxonomy 刷新；失败登录不会改掉之前记忆的工作区；
  - `AuthModal` 新增「工作区」输入（默认 `default`）、slug 校验，提供提示文案。
- 管理员认证：
  - `adminApi.login` 携带 workspace；`AdminAuthContext.login` 成功后写入存储；
  - `AdminLoginPage` 新增「工作区」字段与校验，登录成功后 `window.location.assign(from)` 重新加载管理端，避免沿用旧工作区的缓存列表/画像。
- 公开画像：`app/App.tsx` 使用 `/meta` + `workspaceQuery()`，加载当前记忆工作区的品牌/意图/分类。
- 测试：新增 `workspace.test.ts` 3 项（归一化/校验/query），前端总测试 15 项；构建（`tsc --noEmit && vite build`）通过。

## 3. 验证（实际执行）

| 检查 | 结果 |
| --- | --- |
| `npm --prefix frontend test -- --run` | **15 tests 通过**（新增 3 项 workspace 工具测试） |
| `npm --prefix frontend run build` | 通过，2043 modules |
| Docker web 镜像重建 | 通过，`http://127.0.0.1:8088/` 返回 200 |
| 服务端工作区/认证回归 | 既有 16 项隔离 E2E、核心 41 项、扩展 92 项在迁移 011 后均通过（上一轮） |
| Go | 本轮无后端改动；88 个测试函数、覆盖率 20.9% 保持 |

**未验证**：未做真实浏览器中的登录/切换点击自动化（无 Playwright/Cypress 配置，未新增依赖）；仅通过 TypeScript/构建、工具单测与已通过的工作区 API E2E 验证。浏览器本地存储不可用时会回落 `default`。

## 4. 已知边界

- 没有顶栏工作区切换器：切换工作区需在登录表单填写另一 slug 并登录（客户仅在 slug 变化时 reload；管理员登录后总是 reload）。
- 同一浏览器 Cookie 是单个管理员/客户会话，切换工作区是重新登录，不是跨区成员切换；用户仍单工作区。
- 没有租户配额、工作区设置/成员管理界面；渠道、团队/SLA 仍通过 API 管理。
- 真实邮件/企业 IM 双向 provider、SLA 直发/升级、对象存储导出、远端 CI 记录仍待补。

## 5. 下一步

1. 具备 remote/凭据后提交、推送、打 `v1.1.0` tag 并运行 CI/Release，补远端证据。
2. 真实邮件或企业 IM provider 双向适配（含出站回执）。
3. 管理端渠道/团队/SLA 配置页与顶栏工作区切换器；租户配额。
4. 可选：对象存储导出、SLA 预警/升级、指标、多副本压测。
