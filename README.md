# Aster AI Helpdesk

Aster AI Helpdesk 是一个可私有化部署、可配置行业场景的开源智能客服平台。它把「知识运营 → 可信回答 → 人工接管 → 团队协作 → 对外集成」做成完整闭环，而不是绑定某一个行业的聊天 Demo。

它不预设任何特定行业的词汇或流程：品牌、助手身份、快捷问题、意图和知识分类都由「服务画像」配置驱动。同一套系统可用于物业报修、企业 IT 服务台、政务咨询、金融服务、教育培训、SaaS 客户支持等场景；切换场景主要改配置和导入自己的知识，而不是改代码。

> 技术栈：**Go + React/TypeScript + PostgreSQL + Qdrant + Redis + Docker Compose**，MIT License。

当前版本：**v1.1.2**，已推送至 [lazyseacow/aster-ai-helpdesk](https://github.com/lazyseacow/aster-ai-helpdesk)。见 [CHANGELOG.md](CHANGELOG.md)、[v1.1.2 发布说明](docs/RELEASE_NOTES_v1.1.2.md)、[v1.1.1 发布说明](docs/RELEASE_NOTES_v1.1.1.md) 与远端 CI 记录。

## 核心能力

| 能力 | 说明 |
| --- | --- |
| 通用服务画像 | 管理端配置品牌、助手名称、业务范围、欢迎语、输入提示、快捷问题和业务补充规则；无需重建镜像即可切换场景，每次保存生成不可变版本并支持回滚 |
| 可配置意图与分类 | 意图（如信息咨询、问题报障、业务办理、投诉建议）和知识分类都在后台配置；分类与意图是独立 taxonomy，不要求 key 相同 |
| 可信知识问答 | OpenAI 兼容模型 + FAQ 混合检索（Qdrant 稠密 + BM25 词法）；回答必须引用实际提供的已发布知识，缺失/伪造引用直接转人工，低置信或超出知识范围也自动转人工 |
| 知识运营 | CSV/JSON 批量导入（单次最多 500 条、逐行校验）；文本/Markdown 与静态网页来源 → 分块预览 → 冲突提示 → 审核发布 → chunk 引用；FAQ 可记录来源 URL 与有效期，过期后自动退出检索；检索评测接口给出 Hit@K、Recall、MRR |
| 人工协作 | 工单队列、接入、人工回复、结束并邀请评分；人工团队与成员、工单分配、默认 SLA 首响/解决时限与逾期标记；逾期阶段通过 `sla.breached` Webhook 每阶段至多通知一次；用户端保存完整上下文与满意度 |
| 权限与审计 | `owner / admin / supervisor / agent / analyst` 五类角色、动作级权限、管理员生命周期、可撤销会话、管理写操作审计 |
| 多工作区隔离 | 工作区可创建独立 owner；用户、会话、知识/来源文档、画像、审计、API Key、嵌入组件、Webhook 与用量按 workspace 隔离；PostgreSQL RLS + 非 superuser 应用角色、独立缓存 key 与 Qdrant payload 过滤 |
| 外部渠道入站与回复 | 签名入站渠道（email/im/webhook 网关）：时间戳 HMAC、外部消息 ID 幂等、外部发件人/会话映射、入站即进入人工队列并按默认 SLA 计时；可选 `reply_url` 将人工回复经签名 outbox 异步回调通用网关；内置钉钉/飞书/企微官方群机器人 Webhook 文本发送与加签、原生 HTTP 入站回调，以及官方 SDK WebSocket/Stream 长连接入站（`connection_mode=stream`）；管理端可创建/删除渠道绑定 |
| 客户数据权利 | 客户可创建异步导出任务（24 小时产物、10 分钟下载令牌）导出本人账号/会话/消息/引用/评分；可删除单条对话，或在再次输入密码确认后永久注销账号并级联清理；法律保留会话禁止客户删除/注销 |
| 网站嵌入组件 | 在「集成与 API」创建组件并复制嵌入代码；访客使用独立 `visitor` scope、来源白名单和 24 小时内有效的短期会话，与登录客户隔离 |
| 开放 API 与 Webhook | 服务端只读 API（`knowledge:read / conversations:read / analytics:read`）；HMAC 签名 Webhook outbox 与自动重试 |
| 运营可观测性 | 带 `request_id` 的日志、`/metrics`（HTTP、LLM 成败、RAG 阶段 summary 与真实直方图、首字 p95 基础、队列积压、SLA 逾期队列、入站渠道/SLA 通知事件计数、Token/成本）、消息级持久化 Token/成本/阶段耗时、管理端用量面板、告警规则与本地通知演练、审计、满意度与意图分析 |
| 开源工程化 | 单元测试、真实 PostgreSQL/Redis/Qdrant 集成 E2E、Docker Compose、CI、Dependabot、安全策略与架构文档 |

## 工作方式

```text
客户 / 网站访客 / 外部系统
        │
        ▼
Nginx + React SPA ──► Go API ──► 会话编排 ──► 意图识别 ──► 知识检索 ──► 大模型回答
                         │                         │              │
                         │                         ▼              ▼
                         │                  service_profile   PostgreSQL（已发布 FAQ + 版本 + 引用快照）
                         │                                        │ 事务 outbox / worker
                         │                                        ▼
                         │                                     Qdrant
                         ├── Redis：缓存 / 限流 / 分布式锁 / SSE 跨实例广播
                         ├── 人工工单、评分、管理员 RBAC、审计日志、API Key、Webhook
                         └── Prometheus 指标与请求追踪 ID
```

**回答流程：** 校验会话归属 → 限流与并发锁 → 读取最近上下文 → 按服务画像做意图识别 → 混合检索已发布知识 → 模型基于检索内容生成回答并给出引用 → 不满足可信条件则创建/重开工单并转人工。人工服务期间，客户消息直通工单，不再触发 AI。

## 快速开始

前置：Docker 24+ 与 Docker Compose v2。

```bash
git clone <repo-url> aster-ai-helpdesk && cd aster-ai-helpdesk

cp .env.example .env
# 必填：JWT_SECRET、POSTGRES_PASSWORD、DATABASE_URL、ADMIN_EMAIL、ADMIN_PASSWORD
# 未配置 LLM_API_KEY 时默认使用离线确定性演示引擎（仅适合验收，不适合生产问答）

docker compose up -d --build
docker compose ps
docker compose logs -f api
```

打开：

| 入口 | 地址 | 说明 |
| --- | --- | --- |
| 用户端 | http://localhost:8088 | 在线咨询、我的对话；提问需登录或注册 |
| 管理后台 | http://localhost:8088/admin | 服务配置、知识运营、人工工单、团队与审计、集成与 API |
| 健康检查 | http://localhost:8088/api/health | postgres / redis / qdrant / faq_sync 状态 |
| 监控指标 | API 进程 `/metrics` | Prometheus 文本格式；web 容器不代理，不对公网暴露 |

首次启动会自动执行数据库迁移、创建管理员、写入**通用型**默认服务画像与少量入门 FAQ（如何使用智能客服、如何转人工、引用信息是什么等），这些 FAQ 仅用于跑通流程，生产前请替换为你的知识。

### 接入真实模型

```env
LLM_PROVIDER=openai
LLM_BASE_URL=https://api.deepseek.com/v1
LLM_API_KEY=sk-xxxxxxxx
LLM_MODEL=deepseek-chat

# 默认使用内置 local-hash 嵌入；也可切换 OpenAI 兼容 Embedding
EMBEDDING_PROVIDER=local
EMBEDDING_DIM=384
```

任意 OpenAI 兼容的 `/chat/completions` 与 `/embeddings` 接口均可接入（OpenAI、DeepSeek、通义千问兼容模式、vLLM、Ollama 等）。模型输出 JSON 模式不被支持时会自动降级重试；配置、超时、维度校验与故障回退见 [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md)。

## 把 Aster 变成你的客服

### 1. 配置服务画像

管理员进入 `/admin/settings`：

- 品牌名称、助手名称、业务范围与欢迎语；
- 输入框提示语与最多 8 个快捷问题；
- `intents`：每个意图的 `key / label / description / keywords`，必须保留 `other`；
- `categories`：知识分类，必须保留 `general`；
- `system_guidance`：只提交给回答模型的业务补充规则，不公开展示。

每次保存、恢复默认或回滚都会记录完整画像版本、变更说明、操作者和时间。管理端「版本历史与回滚」可选择历史版本恢复；回滚会复制历史快照并追加为新版本，不删除中间版本。写入操作仍要求 `settings:manage` 权限并进入审计日志。

例如物业报修场景可以配置 `repair / complaint / question / other` 意图和 `general / building / parking / emergency` 分类；企业 IT 服务台可以配置 `incident / request / access / question / other`。这些只是配置示例，项目不内置任何行业规则。

### 2. 导入并发布知识

管理后台「知识运营」支持粘贴/导入 CSV：

```csv
question,answer,category,keywords,similar_questions,is_active
如何申请访客停车证？,请在服务台提交车牌号和来访时间，通常 1 个工作日内审核。,parking,停车证|访客|车牌,怎么办停车证|访客停车,true
```

- 表头固定为 `question,answer,category,keywords,similar_questions,is_active`；
- 多个关键词/相似问法用 `|` 分隔，支持带引号的字段与字段内换行；
- 单次最多 500 行，逐行返回校验错误；
- 默认生成草稿，草稿不进入检索；发布后写入线上 FAQ 并同步向量索引；
- 编辑、发布、回滚都会产生版本；回答引用保存发布时的 FAQ 版本与答案原文片段。
- FAQ 可选填写 `source_url`（仅记录来源，不抓取网页）与 `valid_until`；到期后立即从检索、检索评测和重建索引用候选中排除，延长或清空有效期后恢复。草稿、编辑、发布和回滚都会保留这两个字段。

「来源文档」页面支持导入粘贴文本/Markdown 或静态网页 URL。服务端先分块并保存为草稿，预览每个分块、有效期与可能的来源/内容相似冲突；审核发布后，每个 chunk 成为一个可检索知识条目，答案引用会携带 `source_url`、`source_title`、`document_id` 与 `chunk_id`。已发布文档修改需创建新版本草稿，旧发布版本在新版本发布前继续在线；发布同组新版本会归档旧版本并停用其知识条目。

检索评测接口 `POST /api/admin/evaluations/retrieval` 接收真实（脱敏）问题集：

```json
{
  "cases": [
    {"query": "访客停车证怎么办理？", "expected_faq_ids": ["<faq-uuid>"], "expected_intent": "question"}
  ],
  "top_k": 4,
  "min_hit_rate": 0.8
}
```

返回 Hit@K、Recall、MRR 及逐条排名。**请使用自己业务的真实问法构建评测集**，项目自带的种子问题只用于冒烟测试。

端到端 RAG 基准进一步驱动真实检索、意图分类、回答、引用校验与转人工，对固定用例计算检索命中、意图准确率、动作/转人工准确率、答案要点覆盖、引用有效率和引用事实支撑率：

```bash
# 在一次性测试环境执行；会创建并清理 8 条临时 FAQ 和 15 个评测会话
node --env-file=.env scripts/eval-rag.mjs http://127.0.0.1:18088 \
  --dataset evals/golden/general-support.json --seed-fixtures \
  --min-action-accuracy 0.9 --min-answer-correctness 0.9 \
  --min-citation-validity 1 --min-citation-faithfulness 0.9
```

`evals/golden/general-support.json` 是维护者维护的**固定回归集，不是真实用户流量**；生产验收应改用同一 JSON 结构中的 `expected_faq_ids` 指向部署方自己的已验证 FAQ，并用真实脱敏问题扩充用例（固定的 `expected_faq_keys` 只在 `--seed-fixtures` 的一次性测试环境可用）。采样口径、基线/改造后结果及局限见 [docs/PRODUCTION_AUDIT.md](docs/PRODUCTION_AUDIT.md)。

第二轮补齐的客户数据导出/删除/注销、FAQ 来源与有效期、PostgreSQL 备份恢复演练及验证证据见 [docs/PRODUCTION_AUDIT_ROUND2.md](docs/PRODUCTION_AUDIT_ROUND2.md)。

第三轮增量完成了模型用量持久化、真实延迟直方图、队列积压指标与告警通知演练，见 [docs/PRODUCTION_AUDIT_ROUND3.md](docs/PRODUCTION_AUDIT_ROUND3.md)。五项路线的其余四项仍在后续增量中。

第四轮增量完成了文本/Markdown/静态网页来源、分块预览、审核发布、版本草稿与 chunk 引用，见 [docs/PRODUCTION_AUDIT_ROUND4.md](docs/PRODUCTION_AUDIT_ROUND4.md)。第五轮完成了多工作区隔离，见 [docs/PRODUCTION_AUDIT_ROUND5.md](docs/PRODUCTION_AUDIT_ROUND5.md)。

第六轮完成了异步导出/短时下载、保留期 dry-run/分批清理、法律保留与外部副本删除流程文档，见 [docs/PRODUCTION_AUDIT_ROUND6.md](docs/PRODUCTION_AUDIT_ROUND6.md)。渠道/SLA/发布工程仍在后续增量中。

第七轮完成了人工团队、成员、工单分配与 SLA 首响/解决时限/逾期计算，见 [docs/PRODUCTION_AUDIT_ROUND7.md](docs/PRODUCTION_AUDIT_ROUND7.md)。邮件/企业 IM 渠道、SLA 通知与发布工程仍在后续增量中。

第八轮完成了签名邮件/企业 IM 网关入站、幂等去重与外部会话映射，见 [docs/PRODUCTION_AUDIT_ROUND8.md](docs/PRODUCTION_AUDIT_ROUND8.md)。真实 provider 出站回执、SLA 主动通知与发布工程仍在后续增量中。

第九轮完成了 SLA 逾期阶段扫描、`sla.breached` Webhook 通知与每阶段去重，见 [docs/PRODUCTION_AUDIT_ROUND9.md](docs/PRODUCTION_AUDIT_ROUND9.md)。真实 provider 出站回执、发布工程与前端多工作区切换器仍在后续增量中。

第十轮完成了发布工程中的版本/构建信息、覆盖率门禁、发布说明与 Issue/PR 模板，见 [docs/PRODUCTION_AUDIT_ROUND10.md](docs/PRODUCTION_AUDIT_ROUND10.md)。远端 CI 记录因仓库无 remote/未推送尚未产生；真实 provider 出站与前端管理缺口仍待补。

第十一轮完成了客户/管理员登录与注册的工作区 slug 输入、选择记忆与公开画像按工作区加载，见 [docs/PRODUCTION_AUDIT_ROUND11.md](docs/PRODUCTION_AUDIT_ROUND11.md)。

第十二轮完成了管理端入站渠道管理页与团队/成员/默认 SLA 配置界面，见 [docs/PRODUCTION_AUDIT_ROUND12.md](docs/PRODUCTION_AUDIT_ROUND12.md)。

第十三轮完成了 SLA 通知/入站渠道 Prometheus 事件计数与 SLA 逾期队列 gauge，见 [docs/PRODUCTION_AUDIT_ROUND13.md](docs/PRODUCTION_AUDIT_ROUND13.md)。

第十四轮完成了渠道人工回复回调 outbox：管理员回复经签名异步 POST 到网关 `reply_url`，含退避重试与去重，见 [docs/PRODUCTION_AUDIT_ROUND14.md](docs/PRODUCTION_AUDIT_ROUND14.md)。

第十五轮完成了钉钉/飞书/企微官方群机器人 Webhook 文本发送与加签适配，见 [docs/PRODUCTION_AUDIT_ROUND15.md](docs/PRODUCTION_AUDIT_ROUND15.md)。

第十六轮完成了飞书加密事件/URL challenge、钉钉 outgoing、企微 AES XML 原生入站回调，见 [docs/PRODUCTION_AUDIT_ROUND16.md](docs/PRODUCTION_AUDIT_ROUND16.md)。

第十七轮接入了钉钉官方 Stream SDK、飞书官方 WebSocket SDK 与企微智能机器人 WebSocket SDK 长连接（stream 模式），并清理了远端历史 Dependabot 分支/PR，见 [docs/PRODUCTION_AUDIT_ROUND17.md](docs/PRODUCTION_AUDIT_ROUND17.md)。

### 3. 接入渠道

**网站嵌入组件。**在「集成与 API」创建组件并配置允许的来源，在目标页面加入：

```html
<script src="https://support.example.com/embed.js" data-aster-key="wk_xxx"></script>
```

访客得到独立的 `visitor` scope 会话，可提问、转人工和评分；不能调用普通客户或管理端 API。组件 public key 是公开标识，不是管理凭据；来源白名单用于约束浏览器嵌入，服务端真正的权限边界是短期 visitor token。

**服务端 API Key。**创建时只显示一次完整密钥，数据库仅保存 SHA-256 哈希，可设 scope、过期时间并立即吊销：

```bash
curl -H "X-API-Key: ak_xxx" https://support.example.com/api/v1/faqs
```

**Webhook。**订阅 `conversation.updated`、`message.created`、`faq.published`，请求带：

```text
X-Aster-Event, X-Aster-Delivery, X-Aster-Timestamp, X-Aster-Signature
signature = "sha256=" + hex(HMAC_SHA256(secret, timestamp + "." + raw_body))
```

接收方需校验签名与时间戳新鲜度，并按 `X-Aster-Delivery` 幂等去重。Webhook 默认拒绝回环、私网、链路本地地址且不跟随重定向；仅本地联调可设 `WEBHOOK_ALLOW_PRIVATE_ADDRESSES=true`。

## 权限模型

| 角色 | 典型能力 |
| --- | --- |
| `owner` | 全部能力，包括创建/停用管理员、分配角色、重置密码；至少保留一名可用 owner |
| `admin` | 服务配置、知识发布、工单、评测、接口集成的管理；不能管理管理员账号 |
| `supervisor` | 发布知识、查看对话与满意度、处理工单、查看审计 |
| `agent` | 查看知识、查看对话、接入并回复工单；不能改知识或看全量分析 |
| `analyst` | 只读对话、分析与审计，可运行评测；不能处理工单或改知识 |

管理端写操作会写入 `audit_logs`（操作者、角色、路由、状态码、IP、request_id）。JWT 绑定 `auth_sessions`：退出只撤销当前会话；管理员被停用或重置密码会撤销其全部会话。

## 配置与部署

主要环境变量（完整清单见 [.env.example](.env.example) 与 [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md)）：

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `LLM_PROVIDER` | `auto` | `auto / openai / demo`；`demo` 只做离线验收 |
| `LLM_BASE_URL / LLM_API_KEY / LLM_MODEL` | — | OpenAI 兼容接口 |
| `EMBEDDING_PROVIDER / EMBEDDING_DIM` | `local` / `384` | 本地哈希嵌入或 OpenAI 兼容嵌入 |
| `RETRIEVAL_TOP_K` / `RETRIEVAL_MIN_SCORE` | `4` / `0.40` | 检索返回数与转人工阈值，需要用评测集调整 |
| `HANDOFF_CONFIDENCE_THRESHOLD` | `0.55` | 模型自评低置信转人工阈值 |
| `CHAT_RATE_LIMIT` / `CHAT_RATE_WINDOW_SECONDS` | `30` / `60` | 单用户限流 |
| `WEBHOOK_POLL_INTERVAL_SECONDS` | `3` | Webhook worker 轮询间隔 |
| `WEBHOOK_ALLOW_PRIVATE_ADDRESSES` | `false` | 默认拒绝内网目标 |
| `KNOWLEDGE_FETCH_ALLOW_PRIVATE_ADDRESSES` | `false` | 网页来源抓取默认拒绝回环/内网；仅本地联调可设为 true |
| `LLM_INPUT_PRICE_PER_1M_USD` / `LLM_OUTPUT_PRICE_PER_1M_USD` | `0` | 可选估算成本单价（美元/百万 Token）；0 表示未定价，只统计供应商返回的 Token |
| `SEED_DEMO_DATA` | `false` | 是否写入通用示例会话（仅空库首次） |

生产建议：全站 HTTPS、`COOKIE_SECURE=true`、精确配置 `CORS_ORIGINS`、`SEED_DEMO_DATA=false`、强随机密钥、仅通过 web 容器对外暴露端口。完整清单与备份/恢复/升级/排障见 [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md)。

当前版本支持**多工作区隔离**：默认工作区为 `default`，owner 可通过 `POST /api/admin/workspaces` 创建工作区及首个 owner；用户当前属于一个工作区。客户/管理员登录与注册表单已支持填写工作区 slug 并记住上次选择（跨区访问需重新登录，暂无顶栏工作区切换器或跨区成员管理）；租户配额尚未实现。客户数据导出、单条对话删除和账号注销已由登录客户自助完成；已发送给外部系统的 Webhook、人工留存副本或数据库备份不在在线级联删除范围内，需按部署方隐私政策另行处理。

**数据生命周期**：客户导出为异步任务，worker 生成后保留 24 小时，下载链接使用 10 分钟令牌；运营使用容器内 `aster-retention` CLI 对已结束会话与审计日志按保留期做默认 dry-run、分批清理，`legal_hold` 会话/审计不会被自动清理。命令与 cron 示例见 [docs/DEPLOYMENT.md](docs/DEPLOYMENT.md) §6.5。

## 开发与验证

```bash
# 后端
go -C backend build ./...
go -C backend vet ./...
go -C backend test ./...

# 前端
npm --prefix frontend test
npm --prefix frontend run build

# API E2E（需要完整本地服务与管理凭据；会写入测试数据）
node --env-file=.env scripts/e2e-api.mjs http://127.0.0.1:18088
node --env-file=.env scripts/e2e-extended.mjs http://127.0.0.1:18088
node --env-file=.env scripts/e2e-tenant-isolation.mjs http://127.0.0.1:18088
node --env-file=.env scripts/e2e-retention.mjs http://127.0.0.1:18088
node --env-file=.env scripts/eval-rag.mjs http://127.0.0.1:18088 --dataset evals/golden/general-support.json --seed-fixtures
node scripts/verify-backup-restore.mjs
node scripts/drill-alert-notifications.mjs   # Docker + Alertmanager 本地合成告警通知演练
```

CI 在真实 PostgreSQL / Redis / Qdrant 上运行这两套 E2E、固定 RAG 回归集与 PostgreSQL 备份恢复演练，并执行 race test、前端类型检查与构建、Compose 配置校验和前后端镜像构建。核心 E2E 覆盖注册登录、知识准备、检索回答与引用、人工接管、评分、权限隔离、评测、版本、会话撤销与限流；扩展 E2E 覆盖知识发布/回滚与有效期、来源文档分块/发布/chunk 引用、管理员 RBAC/审计、API Key、嵌入访客、Webhook 管理、服务画像版本、客户数据导出/删除/注销、持久化用量与指标。CI 的 RAG 回归使用演示引擎，意图准确率仅作报告；生产验收应在一次性测试环境用真实模型补测。

## 项目结构

```text
aster-ai-helpdesk/
├── backend/
│   ├── cmd/server/                  # 薄装配：配置 → 迁移 → 种子 → 依赖 → HTTP
│   └── internal/
│       ├── app/                     # 路由与中间件装配
│       ├── identity/                # 用户、双会话认证、管理员 RBAC、可撤销会话
│       ├── profile/                 # 服务画像：品牌、提示词范围、意图、分类
│       ├── knowledge/               # FAQ、草稿/发布/回滚、检索、评测、索引同步
│       ├── conversation/            # 会话编排、消息、工单、评分、SSE
│       ├── analytics/               # 运营总览与满意度聚合
│       ├── audit/                   # 管理写操作审计
│       ├── apikey/                  # Scoped API Key
│       ├── widget/                  # 网站嵌入组件与访客会话
│       ├── webhook/                 # Webhook outbox、签名、投递 worker
│       ├── demo/                    # 可选通用示例会话
│       └── platform/                # ai / cache / config / database / httpx / observability / realtime / vector
├── frontend/
│   ├── public/embed.js              # 网站嵌入 SDK
│   └── src/
│       ├── app/                     # 入口、路由、Providers
│       ├── features/
│       │   ├── auth/                # 客户会话
│       │   ├── conversation/        # 对话、历史、动态元数据
│       │   ├── embed/               # 嵌入 iframe 对话页
│       │   └── admin/               # 管理端（配置/知识/工单/团队/集成）
│       └── shared/                  # 无业务语义的通用基础设施
├── docs/ARCHITECTURE.md             # 模块边界、依赖规则、扩展指南
├── docs/DEPLOYMENT.md               # 部署、升级、备份、安全、排障
├── docs/API.md                      # 接口约定
├── scripts/                         # 两套 API E2E、RAG 评测与备份恢复演练
├── evals/golden/                    # 可复现、固定版本的 RAG 回归问题集
├── ops/prometheus/                  # 可选的 Prometheus 告警规则示例
├── docker-compose.yml               # 生产编排
├── docker-compose.dev.yml           # 开发端口覆盖
├── .env.example
├── CONTRIBUTING.md / SECURITY.md
└── LICENSE (MIT)
```

架构约束与新增功能放置规则见 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)。

## 参与贡献

欢迎 Issue 和 PR。开始前请阅读 [CONTRIBUTING.md](CONTRIBUTING.md) 与 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)。接口或 schema 变更需同步更新文档、测试与调用方；安全漏洞请按 [SECURITY.md](SECURITY.md) 私密报告，不要公开利用细节。

## 许可证

本项目基于 [MIT License](LICENSE) 开源。
