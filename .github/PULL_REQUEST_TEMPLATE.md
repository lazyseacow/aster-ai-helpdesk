## 变更摘要

- 解决了什么问题 / 对应的需求或 Issue：
- 影响范围（模块 / API / 迁移 / 前端路由）：

## 验证证据

- [ ] `go -C backend build ./...`
- [ ] `go -C backend vet ./...`
- [ ] `go -C backend test ./...`（或 `node scripts/check-go-coverage.mjs 20`）
- [ ] `npm --prefix frontend test` / `npm --prefix frontend run build`
- [ ] 相关真实依赖 E2E / 迁移 / 备份恢复演练（列出命令与结果）
- [ ] 若涉及多工作区隔离：确认新表/查询使用 `Pool(ctx)`、带 RLS 与 workspace 唯一约束

## 兼容性与风险

- 是否修改已有 API/JSON/路由/schema/环境变量？是否更新 `docs/API.md` 与调用方？
- 是否新增迁移？迁移不可改历史文件，只新增下一个编号；是否演练升级与恢复？
- 回滚方案与已知边界：

## 发布说明

- [ ] 已更新 `CHANGELOG.md`；若是正式版本，已准备 `docs/archive/releases/RELEASE_NOTES_vX.Y.Z.md` 并保持 `VERSION` 一致
