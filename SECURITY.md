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
- 管理员应按最小角色使用独立账号；`owner` 不要共用。停用管理员、重置密码、退出登录会撤销对应 `auth_sessions` 记录。
- API Key 只保留哈希，完整值只显示一次；请按最小 scope 发放、设置过期时间并及时吊销。Webhook 签名密钥用于 HMAC，必须妥善保存；生产环境不要开启 `WEBHOOK_ALLOW_PRIVATE_ADDRESSES`。
- 网站嵌入组件的 public key 不是机密，真正的权限边界是短的 `visitor` scope 会话；不要把嵌入组件用于需要身份认证的高风险操作，不要绕过来源白名单。
- **回答可信边界**：模型输出和检索到的知识文本都按不可信数据处理。服务端在落库/流式发出前要求回答声明 grounded、无需人工，且至少一条引用、所有引用 ID 都属于本次实际提供的有效检索结果；缺失/伪造引用会以 `citation_invalid` 转人工，不会复用检索前两条“补引用”。流式回答也要等完整引用列表通过校验才会发送 `delta`。该门禁防止伪造引用，不等同于对每个事实做语义蕴含证明；知识本身仍可能过期或错误，应对发布权限（`faq:publish`）做审核分离并用固定评测集监控。
- **知识投毒与提示注入**：`system_guidance` 和已发布知识可能含恶意指令。提示词要求模型把历史、用户输入和知识内容当作数据而非系统规则，且服务端不执行模型给出的工具调用；当前没有高风险工具执行面。限制能发布知识/画像的账号，定期审阅版本历史与审计日志，不把管理员账号给内容贡献者共用。
- **画像版本与审计**：每次画像保存、重置、回滚保留不可变快照（含不公开的 `system_guidance`）。历史读取与写入都要求 `settings:manage` 并进入审计；不要在公开 Issue/日志中粘贴画像历史或 `system_guidance`。
- **Token 与成本指标**：`/metrics` 只含引擎/操作/结果等低基数标签和供应商返回的 Token，不含请求 ID、客户内容或密钥；仍只应向监控网络开放。配置成本单价后仍是估算值，实际账单以供应商为准。
- **客户数据导出/删除**：`GET /api/account/export` 只返回当前登录客户自己的数据，绝不包含密码哈希、会话令牌或管理数据；`DELETE /api/conversations/{id}` 做所有权检查，`DELETE /api/auth/account` 要求再次校验当前密码并输入 `DELETE`，随后依赖外键级联删除账号、会话、对话、消息、工单与评分。删除会话/账号会通过数据库触发器清理 `webhook_deliveries` 中对应 `conversation_id` 的副本；**已投递到外部接收方、导出到客户设备、备份文件或人工留存的数据不在在线删除范围内**。生产必须按隐私政策规定备份保留与外部副本删除流程。
- **FAQ 有效期与来源**：`valid_until` 到期后立即从检索、检索评测、重索引与向量重试候选中排除；该字段是检索治理，不是内容真实性校验。`source_url` 只存审计信息，不抓取网页，限制为 http/https 且最多 500 字符，避免把任意来源字段做成 SSRF/存储滥用入口。来源仍可能过期或错误，应结合发布审核与固定评测集。
- **来源文档/网页抓取**：`KNOWLEDGE_FETCH_ALLOW_PRIVATE_ADDRESSES` 生产必须为 `false`。服务端抓取只允许 http/https、不跟随重定向（防重定向绕过）、10 秒级超时、2 MiB 上限，并在实际 DNS 解析/拨号阶段拒绝回环、私网、链路本地、未指定和组播地址；仅 text/html/plain/markdown 内容进入提取，不执行 JavaScript。网页文本与用户输入均视为不可信数据，提示词中只作为知识参考；发布前需管理员审核分块、有效期与冲突提示。相似度提示是词面信号，不是安全/事实保证。
- **chunk 引用**：发布后的检索单元仍受原有 `verifyGroundedAnswer` 门禁约束；`RetrievalRef` 新增的 `document_id/chunk_id/source_title/source_url` 只来自服务端数据库中的已发布 chunk，不采用模型输出中的来源字段，也不允许模型指定任意 URL。
- **多工作区隔离**：所有租户业务表启用 FORCE RLS；应用连接使用非 superuser 的 `aster_app`（NOLOGIN）执行，不能把 `DATABASE_URL` 改回 superuser 后仍宣称隔离有效。`System(ctx)` 仅用于登录/API Key/Widget 的工作区发现和后台 worker 遍历，禁止用于业务读写；请求体里的 ID 不是信任边界。JWT 绑定 workspace；管理员/客户不能跨工作区访问资源。用户当前属于单一工作区，跨区成员管理和前端工作区切换器尚未实现。
- **工作区创建**：`POST /api/admin/workspaces` 仅 `admin:manage`（owner）在已认证工作区可调用；创建的新 owner 只能通过带 `workspace` slug 的登录入口进入新工作区。slug 必须唯一、验证邮箱/密码/名称；不创建跨区邀请链接。
- **异步导出令牌**：只能由已登录客户为自己的已完成任务生成；令牌为 32 字节随机数，服务端只存 SHA-256，10 分钟有效，重复生成会覆盖旧令牌；产物 24 小时后过期并清空 payload。下载端点无 Cookie 鉴权，拿到令牌即可下载，因此令牌等同短期能力凭证，禁止写入日志/Referer；响应 `Cache-Control: no-store`。数据库使用 `System` 按哈希查找跨工作区任务，这是受控的 token capability 查询，不能泛化到业务查询。
- **保留期与法律保留**：`aster-retention` 默认 dry-run；`-apply` 才删除。只清理已结束（resolved）会话和超期审计，active/human 会话与 `legal_hold=true` 永不在自动清理范围；法律保留会话会阻止客户自删会话与注销账号。清理操作写入 `retention.purge` 审计但记录本身也受审计保留期约束，生产应外部留存 CLI 输出。在线清理不覆盖 Webhook 已投递副本、客户下载副本、人工留存与加密备份，需按部署方备份/销毁流程处理。
- **入站渠道签名**：`POST /api/channels/inbound/{id}` 公开但要求 `HMAC-SHA256(secret, "<unix_timestamp>.<raw_body>")`，时间戳仅在 ±5 分钟内有效，常量时间比较；密钥只存数据库并在创建时返回一次，列表不返回。每个渠道在事务内串行处理，外部消息 ID 唯一约束保证重放幂等；删除渠道后返回 404。请求体上限 1 MiB、内容 ≤5000 字。当前没有出站回执/provider 协议适配，网关必须自行验证并安全保存渠道密钥；不要将该端点暴露为无签名通用消息 API。
- **SLA 通知**：worker 在发送前原子标记通知时间，每工单/阶段至多入队一次；入队失败会清空标记以便重试，但标记后进程崩溃可能丢失该次通知。外部投递仍由签名 Webhook/接收方负责；不要把 `sla.breached` 当作法律或合同告警的唯一通道。
- **渠道回复回调（SSRF/密钥）**：`reply_url` 与 Webhook 使用同一安全客户端（默认拒绝私网/回环/链路本地、解析时校验、禁止重定向、10s 超时）；生产必须保持 `CHANNEL_REPLY_ALLOW_PRIVATE_ADDRESSES=false`，只有隔离 CI 的本地接收容器可临时为 true。回复负载包含客户对话内容与外部发件人 ID，回调网关必须验证 `X-Aster-Signature`/`X-Aster-Timestamp` 并妥善存储；渠道密钥明文存库（类似 Webhook secret），泄露后应删除重建渠道。outbox 重试 5 次后标记 failed，需通过日志/指标排查，当前无管理端 outbox 页面。
- **企业 IM 机器人密钥**：`provider_secret`（钉钉/飞书加签 Secret）与渠道 `secret` 一样明文存数据库但不在列表/日志/API 响应回显；`reply_url` 应使用官方 HTTPS Webhook 地址，生产保持禁止私网回调。群机器人消息会包含人工回复正文及可能的外部会话/客户上下文，发送到第三方平台前需确认企业数据合规；当前未实现附件、富文本、@提醒、卡片与投递回执。
- **企业 IM 原生入站验签/解密**：飞书路由校验 `X-Lark-Signature` 与 Verify Token 后 AES 解密，钉钉路由校验毫秒时间戳（±1h）与 outgoing `sign`，企微路由校验 SHA1 签名、AES-CBC 解密并可选校验 CorpID；未配置密钥的渠道返回配置错误、拒绝明文绕过；错误签名 401。`provider_verify_token/provider_encrypt_key/provider_corp_id` 创建后不回显。原生回调仍要求公网 HTTPS 可达（或企业内网隧道）；不在本代码内终止 TLS，需由反向代理提供 HTTPS。
- **IM SDK 长连接**：stream 模式使用渠道 `provider_app_id` + `provider_secret` 主动向钉钉/飞书/企微官方 WebSocket 端点发起 TLS 连接，不开放公网入站回调；凭据存数据库、列表/日志不回显，需防止数据库/备份泄露。长连接只负责入站收消息，人工回复仍通过 outbox + `reply_url` 发送；如未配置 `reply_url`，回复不会回传到 IM。SDK 自动重连，需监控日志中的认证失败/断线；当前未用真实企业凭据验证云端握手。

## 安全更新注意事项

- 管理端写操作会写入 `audit_logs`；审计记录可能包含操作者、IP、路由与状态码，应按企业日志合规要求限制访问和保留期限。
- JWT 会话绑定服务端 `auth_sessions`。升级后旧 token 会失效一次，用户重新登录即可；这属于预期的会话安全收紧。
