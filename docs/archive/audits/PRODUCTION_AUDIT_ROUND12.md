# 第十二轮增量：管理端渠道与团队/SLA 配置界面

> **历史审计记录（已归档）**：本文记述当时的实现与验证状态，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

日期：2026-12-17。本轮补齐管理端缺失的运维入口：在「集成与 API」创建/删除邮件/企业 IM 入站渠道并查看一次性签名密钥/入站地址；在「团队与审计」管理人工团队、成员和默认 SLA 时限。仍未完成：真实邮件/企业 IM provider 双向适配与出站回执、顶栏工作区切换器、跨区成员/租户配额、远端 CI 实际运行记录。

## 1. 实现

- 类型/API：`ChannelIntegration`、`ChannelCreated`、`Team`、`TeamMember`、`SLAPolicy`；`adminApi` 新增 channels/teams/sla 方法。
- 「集成与 API」`IntegrationsPage`：
  - 新 Section「邮件 / 企业 IM 入站渠道」：名称 + 类型（email/im/webhook）+ 创建；
  - 创建成功后展示一次性的 `chsec_` 签名密钥与完整入站 URL（可复制）、签名头说明；刷新后密钥不再回显；
  - 渠道列表显示名称、类型、启用状态、ID、创建时间；删除需确认，提示映射/去重会一并删除；
  - 加载失败/空列表有原有 Loading/Empty 状态。
- 「团队与审计」`TeamPage`：
  - 有 `handoff:manage` 或 `settings:manage` 时显示「人工团队与 SLA」；
  - SLA 表单：名称、首次响应分钟、解决分钟；`settings:manage` 可保存，其他角色只读；更新成功提示仅影响新建/重开票；
  - `settings:manage` 可创建团队（name/slug/description），查看成员；从管理员列表中选择并添加成员、移除成员；
  - 管理员列表仍只对 `admin:manage` 拉取，非 owner 不显示成员添加候选；原有管理员/审计功能不变。
- 所有调用复用既有后端 API 与权限（`integration:manage` / `handoff:manage` / `settings:manage`）；无新依赖、无新迁移。

## 2. 验证（实际执行）

| 检查 | 结果 |
| --- | --- |
| `npm --prefix frontend test -- --run` | 15 tests 通过（4 文件） |
| `npm --prefix frontend run build` | `tsc --noEmit && vite build` 通过，2043 modules |
| Docker web 重建 | 通过，`http://127.0.0.1:8088/` 返回 200 |
| 管理端 API 支撑 | 扩展 E2E 92 项（团队/SLA 6 项）、入站 E2E 13 项、隔离 E2E 16 项、SLA 通知 9 项均已在对应轮次通过 |
| Go | 本轮无后端改动；88 个测试函数、覆盖率 20.9% |

**未验证**：未做真实浏览器点击/表单提交的自动化或人工截图验收（无 Playwright/Cypress，未新增依赖）；界面正确性由 TypeScript 编译、构建与后端 API E2E 支撑。`TeamPage` 非 owner 角色的候选成员下拉为空是预期（管理员列表权限限制），未做多角色浏览器交互验证。

## 3. 边界

- 渠道页面只管理绑定；真实 SMTP/IMAP/飞书/企微适配器、附件、HTML 清洗、出站回执仍未实现；入站后进入人工队列。
- 团队不可删除，只能通过 API 停用（页面展示状态但暂未提供停用 toggle）；SLA 只支持默认策略，未提供多策略/按优先级/团队覆盖。
- 没有顶栏工作区切换器；切换工作区仍需重新登录。没有租户配额。
- 远端 CI 仍未运行（无 remote/凭据/未提交），本轮仅本地构建验证。

## 4. 下一步（剩余）

1. 在具备 GitHub remote 与凭据后提交、推送、打 tag，实跑 CI/Release 并补远端证据。
2. 真实邮件或企业 IM 双向 provider 适配（入站+出站回执，需要真实沙箱凭据）。
3. 租户配额/跨区成员；团队停用/删除与多 SLA 策略；顶栏工作区切换器。
4. 可选：对象存储导出、SLA 预警/升级/指标、多副本压测、浏览器自动化。
