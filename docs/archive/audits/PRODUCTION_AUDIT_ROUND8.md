# 第八轮增量：签名邮件/企业 IM 网关入站与幂等

> **历史审计记录（已归档）**：本文记述当时的实现与验证状态，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

日期：2026-12-17。本轮完成「渠道与人工 SLA」的外部入站部分：通用 email/im/webhook 网关签名入站、时间戳防重放、外部消息 ID 幂等、外部发件人/会话映射，以及入站直接进入人工队列并按默认 SLA 计时。**尚未完成**：具体邮件服务/飞书/企微 provider 适配器与出站回执、SLA 主动通知/升级、发布工程（release notes/覆盖率/远端 CI 记录）、前端渠道管理 UI、多工作区切换器。

## 1. 实现

- 新迁移 `011_inbound_channels.sql`：
  - `channel_integrations`：workspace 绑定、名称、类型（email/im/webhook）、HMAC 密钥、启用状态、创建人；
  - `channel_identities`：`(channel_id, external_user_id) → user_id`，外部发件人映射到一个工作区访客；
  - `channel_threads`：`(channel_id, external_conversation_id) → conversation_id`，外部会话线程映射到内部会话；
  - `channel_messages`：`(channel_id, external_message_id)` 主键去重，关联内部消息/会话；
  - 四表全部 workspace RLS + `aster_app` 授权。
- 管理 API（`integration:manage`）：`GET/POST /api/admin/channels`、`DELETE /api/admin/channels/{id}`。创建响应只返回一次 `secret`（`chsec_` 前缀，32 字节随机）与 `inbound_url`；列表不返回密钥。删除渠道级联清理映射/去重记录，后续入站返回 404。
- 公开入站 `POST /api/channels/inbound/{id}`：
  - 请求头 `X-Aster-Timestamp`（Unix 秒，±5 分钟窗口）+ `X-Aster-Signature = hex(HMAC-SHA256(secret, "<timestamp>.<raw_body>"))`，使用 `hmac.Equal` 常量时间比较；签名后篡改请求体、错误签名、过期时间戳均拒绝。
  - 请求体上限 1 MiB；校验外部会话 ID/消息 ID/发件人 ID（≤200 字符）、内容（1–5000 字）。
  - 先按渠道 ID `System` 取密钥/所属工作区（唯一跨区引导），验签后切到渠道工作区执行后续全部写入。
- 入站事务 `IngestChannelMessage`：
  - 锁渠道行串行化该渠道的并发消息；先查 `channel_messages`，重复外部消息 ID 返回原 `conversation_id/message_id/ticket_id` 与 `duplicate=true`（HTTP 200），不重复建消息/工单；
  - 发件人不存在时创建该工作区访客（`users.is_guest=true`）并写映射；线程不存在时创建内部会话并写映射；同一线程/发件人后续消息归入同一会话；
  - 写入 `user` 消息，打开/重开 `handoff_tickets`（`reason=external_channel`, `status=waiting`），采用默认 SLA 计算首响/解决截止时间；会话状态 `handoff_pending`、`handoff_reason=external_channel`；返回 201。
- 这是**网关协议**而非 provider SDK：邮件服务/企业 IM 的适配器（如 Mailgun 路由、企业机器人回调、自建 SMTP→HTTP bridge）需把消息转换为该 JSON 并签名投递；没有直接连接 IMAP/SMTP/飞书/企微 API。

## 2. GitHub 对照与许可证

沿用 2026-12-17 查看到的 Chatwoot `v4.20.3` 与 Dify `1.21.0`：

- Chatwoot 的渠道模型把外部 inbox 的消息归入 contact/conversation/inbox，外部消息 ID 用于去重；Dify 服务 API 用签名/密钥鉴权。本轮借鉴“渠道绑定 + 外部会话/联系人映射 + 幂等外部 ID”的通用模式，不照搬 Chatwoot 的 provider SDK 或 Dify 工作流服务实现。
- 没有复制上游代码；许可证不变（Chatwoot 社区 MIT/enterprise 单独许可；Dify 修改版 Apache 2.0）。

## 3. 验证（实际执行）

| 检查 | 结果 |
| --- | --- |
| 新增入站渠道 E2E | **13 项通过**：创建渠道/密钥只回显一次、有效签名入站、重放幂等、同线程归并、错误签名、过期时间戳、篡改请求体、人工工单+SLA、两条消息详情、删除渠道后拒绝 |
| 多工作区隔离 E2E | **16 项通过**（新增渠道绑定隔离检查） |
| 核心 E2E | 41 项通过（真实模型） |
| 扩展 E2E | 92 项通过（上一轮，团队/SLA 回归） |
| 保留期 E2E | 12 项通过（上一轮，数据生命周期回归） |
| Go build / vet / test | 通过，88 个顶层测试函数 |
| 迁移 | 001→011 全部应用成功；`channel_integrations` 新表 RLS |
| 备份恢复 | **29 张表行数一致，合计 2199 行，schema_migrations=11**，临时库清理 |

**未验证 / 风险**：

- 未连接真实邮件服务/飞书/企微，只验证了签名网关协议；真实 provider 的字段映射、附件、富文本、批量/重试和出站回执未实现。入站后不会自动 AI 回复或回发邮件；当前进入人工队列。
- 渠道密钥以明文存于数据库（类似 Webhook signing secret），依赖数据库访问控制；若生产合规要求，可改为 KMS/加密列。
- 没有入站附件/图片、HTML 清洗、退信/垃圾邮件防护、速率限制（仅依赖签名与 1 MiB 上限）；公开端点被攻破密钥后需删除重建渠道。
- 没有渠道管理前端；管理员通过 API 创建/删除，列表不显示密钥。
- 每渠道事务锁串行化入站，吞吐未做高并发压测；外部消息 ID 去重映射随消息增长，未做归档。
- 未触发远端 GitHub Actions；本地无 gcc，race 未运行。

## 4. 下一步

1. **发布工程**：release notes/版本标签、覆盖率门禁、Issue/PR 模板、真实远端 CI 运行记录。
2. **SLA 主动通知/升级**：利用预留字段发 `sla.breached` Webhook/邮件/IM，防重复通知并加指标/测试。
3. provider 适配与出站回执：至少一个真实邮件或企业 IM 的双向适配（需真实沙箱凭据），并记录验证证据。
4. 前端渠道管理/SLA 设置页、多工作区切换器与租户配额；按工作区导出对象存储优化。
