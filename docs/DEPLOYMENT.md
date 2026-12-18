# 部署配置与上线流程

本文档面向运维与项目交付人员，说明 Aster AI Helpdesk 的生产部署配置、上线步骤、大模型接入、HTTPS、备份恢复、升级回滚与故障排查。所有配置项均与仓库代码保持一致。

---

## 1. 部署架构与端口

`docker-compose.yml` 定义 5 个服务，默认**只有 `web` 对宿主机暴露端口**，数据库、缓存、向量库与 API 均在内部桥接网络 `aster` 中通信：

| 服务 | 镜像 / 构建 | 容器端口 | 宿主机端口 | 持久化卷 | 说明 |
| --- | --- | --- | --- | --- | --- |
| `web` | `./frontend`（Nginx 1.27） | 80 | `${APP_PORT:-8088}` | 无 | 托管 React 构建产物，`/api/*` 反代到 `api:8080` |
| `api` | `./backend`（Go 1.25） | 8080 | 不暴露 | 无 | 业务 API，启动时自动迁移、种子、建索引 |
| `postgres` | `postgres:16-alpine` | 5432 | 不暴露 | `pgdata` | 业务数据主存储（唯一需要备份的数据源） |
| `redis` | `redis:7-alpine` | 6379 | 不暴露 | `redisdata` | 缓存、分布式锁、限流、在线统计（可丢失） |
| `qdrant` | `qdrant/qdrant:v1.12.5` | 6333 / 6334 | 不暴露 | `qdrantdata` | FAQ 向量索引（可由 PostgreSQL 数据重建） |

请求链路：`浏览器 → 宿主机 Nginx/Caddy (443) → web:80 → /api/* → api:8080 → postgres / redis / qdrant / 大模型`。

**建议服务器规格**：2 核 4 GB 起步（4 核 8 GB 更稳妥），系统盘 40 GB+，Ubuntu 22.04 / 24.04 LTS 或同等发行版；Docker Engine 24+ 与 Compose v2。

---

## 2. 上线前准备

### 2.1 服务器与网络

1. 安装 Docker 与 Compose 插件：
   ```bash
   curl -fsSL https://get.docker.com | sh
   docker --version && docker compose version
   ```
2. 云安全组 / 防火墙仅放行 `22`（运维）、`80`、`443`；**不要**放行 5432 / 6379 / 6333。
3. 域名解析：将 `support.example.com` 的 A 记录指向服务器公网 IP（HTTPS 需要）。

### 2.2 生成密钥

```bash
openssl rand -hex 32   # 用作 JWT_SECRET
openssl rand -base64 24 | tr -d '/+=' # 可用作数据库 / 管理员密码
```

### 2.3 生产 `.env` 配置

复制 `.env.example` 为 `.env` 并逐项修改。**以下为上线必改项**；其中 `POSTGRES_PASSWORD`、`DATABASE_URL`、`JWT_SECRET`、`ADMIN_EMAIL`、`ADMIN_PASSWORD` 由 `docker-compose.yml` 强制校验，未设置时 Compose 会直接拒绝启动，不提供演示默认凭据：

| 变量 | 生产建议值 | 说明 |
| --- | --- | --- |
| `APP_ENV` | `production` | 生产模式：启用 JWT 密钥长度（≥ 16 字符）校验，启动日志标注 `env=production` |
| `APP_PORT` | `127.0.0.1:8088` | 若由宿主机 Nginx/Caddy 终结 HTTPS，绑定到回环地址避免绕过反向代理直连；不使用宿主机反代时设为 `8088` |
| `CORS_ORIGINS` | `https://support.example.com` | 允许携带凭证跨域访问 API 的来源（同源经 Nginx 访问时主要用于兜底） |
| `COOKIE_SECURE` | `true` | 生产走 HTTPS 必须为 `true`；若暂时用 HTTP 验收请设为 `false`，否则浏览器不会回传登录 Cookie |
| `POSTGRES_PASSWORD` | 强随机密码 | 首次启动写入数据卷；**初始化后再改该变量不会同步到已有数据卷**（见 §11 排障） |
| `DATABASE_URL` | `postgres://aster:<同上密码>@postgres:5432/aster?sslmode=disable` | 与 `POSTGRES_USER/PASSWORD/DB` 保持一致；使用托管数据库时改为托管连接串 |
| `JWT_SECRET` | `openssl rand -hex 32` 的结果 | 生产环境长度至少 16 字符；更换后所有已签发会话失效 |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD` | 企业邮箱 + 强密码 | **必须在首次启动前设置**：管理员仅在邮箱不存在时按该密码创建，后续修改环境变量不会覆盖已有密码（见 §9.3） |
| `LLM_API_KEY` 等 | 见 §4 | 接入真实大模型；不配置则运行演示引擎 |
| `SEED_DEMO_DATA` | `false` | 生产必须关闭，避免写入演示对话与评分 |

其余可调参数：

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `APP_TIMEZONE` | `Asia/Shanghai` | 统计趋势按该时区分日聚合，容器与 PostgreSQL 同步使用 |
| `REDIS_PASSWORD` / `REDIS_DB` | 空 / `0` | Redis 开启密码时填写（compose 中 Redis 默认无密码，仅内网可达） |
| `QDRANT_API_KEY` | 空 | 使用托管 Qdrant 且开启鉴权时填写 |
| `QDRANT_COLLECTION` | `aster_faq` | 向量集合名 |
| `JWT_TTL_HOURS` | `168` | 会话有效期（小时） |
| `RETRIEVAL_TOP_K` | `4` | 每次回答注入的知识片段上限 |
| `RETRIEVAL_MIN_SCORE` | `0.40` | 混合检索得分低于该值判定超出知识库范围并转人工 |
| `HANDOFF_CONFIDENCE_THRESHOLD` | `0.55` | 大模型自评置信度低于该值转人工 |
| `LLM_INPUT_PRICE_PER_1M_USD` / `LLM_OUTPUT_PRICE_PER_1M_USD` | `0` | 可选：模型输入/输出 Token 单价（美元/百万 Token），仅用于 `/metrics` 估算成本；0 表示未定价，Aster 不猜测价格 |
| `CONTEXT_MESSAGES` | `12` | 注入意图识别与回答生成的最近消息条数 |
| `INTENT_FAST_PATH` | `true` | 强信号、自包含的问句用本地规则完成意图识别，省去一次大模型往返；追问 / 模糊 / 多意图消息仍交给大模型。设为 `false` 可强制全部由大模型识别 |
| `STREAM_ANSWER` | `true` | 大模型回答以流式逐段推送（SSE `delta` 事件）；需转人工时抑制中间文本，网关不支持 `stream=true` 时自动回退整段返回。设为 `false` 关闭流式 |
| `FAQ_SYNC_INTERVAL_SECONDS` | `2` | FAQ 向量 outbox 重试 worker 轮询间隔；失败任务按 2s→4s→…→60s 指数退避 |
| `FAQ_RECONCILE_INTERVAL_SECONDS` | `300` | PG 与 Qdrant 定期对账间隔（秒），自动补齐缺失/过期向量并清理孤儿向量；`0` 关闭定期对账（启动时仍会校验） |
| `CHAT_RATE_LIMIT` / `CHAT_RATE_WINDOW_SECONDS` | `30` / `60` | 单用户固定窗口限流；超限返回 `429` 与 `Retry-After` |
| `WEBHOOK_POLL_INTERVAL_SECONDS` | `3` | Webhook 投递 worker 轮询间隔 |
| `WEBHOOK_ALLOW_PRIVATE_ADDRESSES` | `false` | 默认拒绝回环/内网/链路本地 Webhook 且不跟随重定向；仅本地联调时开启 |
| `KNOWLEDGE_FETCH_ALLOW_PRIVATE_ADDRESSES` | `false` | 来源文档抓取网页时默认拒绝回环/内网/链路本地；仅本地联调时开启，生产保持 false |

---

## 3. 首次部署步骤

```bash
# 1) 获取代码
git clone <repo-url> /opt/aster-ai-helpdesk && cd /opt/aster-ai-helpdesk

# 2) 配置生产环境变量
cp .env.example .env && vim .env      # 按 §2.3 修改

# 3) 构建并启动全栈
docker compose up -d --build

# 4) 等待健康检查通过（api 为 healthy 后 web 才会启动）
docker compose ps
docker compose logs -f api            # 观察启动日志，确认出现 "API listening on :8080"

# 5) 验证
curl -fsS http://127.0.0.1:8088/healthz && echo
curl -fsS http://127.0.0.1:8088/api/health
curl -fsS http://127.0.0.1:8088/api/meta
```

`api` 启动日志应依次出现（示例）：

```
postgres connected; migrations applied
admin account ensured: admin@your-domain.com
faq seed ensured (20 entries)
redis connected: redis:6379
embedding provider: local-hash (dim=384)
llm provider: openai (model=deepseek-chat)
qdrant ready: http://qdrant:6333 / collection=aster_faq (recreated=true)
faq vector index built: 20 active documents
API listening on :8080 (env=production, timezone=Asia/Shanghai)
```

启动顺序与自愈机制：

- `api` 等待 `postgres`、`redis` 健康后启动，对 PostgreSQL 连接做 30 次 × 2 秒重试，对 Qdrant 做 15 次重试；
- 迁移文件通过 `embed.FS` 内嵌，按版本自动执行，幂等；
- FAQ 种子仅在 `faqs` 表为空时写入 20 条默认知识；
- Qdrant 集合不存在、为空或**维度与当前 Embedding 不一致**时自动重建并全量重索引（日志 `recreated=true`）；
- Redis 不可用时 API 仅告警并降级（限流/缓存失效，不阻塞对话）。

---

## 4. 大模型与向量化接入

系统通过 OpenAI 兼容协议访问大模型，`LLM_BASE_URL` 指向服务根路径（含 `/v1`），无需改代码即可切换供应商。

### 4.1 对话大模型（`/chat/completions`）

| 供应商 | `LLM_BASE_URL` | `LLM_MODEL` 示例 |
| --- | --- | --- |
| DeepSeek | `https://api.deepseek.com/v1` | `deepseek-chat` |
| OpenAI | `https://api.openai.com/v1` | `gpt-4o-mini` / `gpt-4.1-mini` |
| 通义千问（DashScope 兼容模式） | `https://dashscope.aliyuncs.com/compatible-mode/v1` | `qwen-plus` |
| 智谱 GLM（兼容模式） | `https://open.bigmodel.cn/api/paas/v4` | `glm-4-flash` |
| 自建 vLLM / Ollama | `http://<宿主机内网IP>:8000/v1` | 部署的模型名 |

```env
LLM_PROVIDER=openai          # auto：有 Key 用 openai，无 Key 退 demo；demo：强制演示引擎
LLM_BASE_URL=https://api.deepseek.com/v1
LLM_API_KEY=sk-xxxxxxxx
LLM_MODEL=deepseek-chat
LLM_TEMPERATURE=0.2
LLM_TIMEOUT_SECONDS=45
LLM_MAX_TOKENS=900
```

接入要点：

- 意图识别与回答生成均使用 JSON 模式（`response_format={"type":"json_object"}`）；若供应商不支持该参数，客户端会自动去掉后重试一次；
- 修改 `.env` 后执行 `docker compose up -d api` 重建容器使其生效（环境变量在容器创建时注入）；
- 调用失败（超时、鉴权、限流、5xx）时该轮对话自动降级为**转人工**（原因 `llm_unavailable`），不会把错误暴露给用户；可在 `docker compose logs api` 中检索 `llm` 关键字排查；
- 未配置 Key 时使用内置演示引擎（规则意图 + 检索首条 FAQ 回答），用于离线验收与演示，**不建议作为生产问答引擎**。

### 4.2 向量化（Embedding）

| 模式 | 配置 | 说明 |
| --- | --- | --- |
| `local`（默认） | `EMBEDDING_PROVIDER=local`，`EMBEDDING_DIM=384` | 内置中文同义词扩展 + 字符 n-gram 特征哈希，零外部依赖、零成本，同义改写召回效果良好 |
| `openai` | `EMBEDDING_PROVIDER=openai` + `EMBEDDING_BASE_URL/API_KEY/MODEL/DIM` | 调用兼容 `/embeddings` 接口，语义精度更高；**`EMBEDDING_DIM` 必须等于模型实际输出维度** |

常见模型维度：`text-embedding-3-small` = 1536，`text-embedding-3-large` = 3072，`bge-m3` = 1024，通义 `text-embedding-v3` = 1024。

```env
EMBEDDING_PROVIDER=openai
EMBEDDING_BASE_URL=https://api.openai.com/v1
EMBEDDING_API_KEY=sk-xxxxxxxx
EMBEDDING_MODEL=text-embedding-3-small
EMBEDDING_DIM=1536
```

- 客户端会优先传递 `dimensions` 参数并按 `EMBEDDING_DIM` 校验返回向量；若返回维度不符会记录错误并回退到内置嵌入器（保证服务不中断，但日志会出现 `embedding` 告警）；
- 切换 Embedding 模型或维度后重启 `api`：若 Qdrant 集合维度不一致会自动删除重建并全量重索引（日志 `recreated=true`、`faq vector index built`）。**注意这会重建集合，请避免在业务高峰执行**；也可登录管理后台在「FAQ 知识库 → 重建向量索引」手动触发。

---

## 5. 域名与 HTTPS

### 5.1 方案 A：宿主机 Nginx 反向代理（推荐）

1. `.env` 设置 `APP_PORT=127.0.0.1:8088`、`COOKIE_SECURE=true`、`CORS_ORIGINS=https://support.example.com`，执行 `docker compose up -d`。
2. 安装 Nginx 与 certbot：`apt install -y nginx certbot python3-certbot-nginx`。
3. 新建 `/etc/nginx/sites-available/aster`：

```nginx
server {
    listen 80;
    server_name support.example.com;

    location /.well-known/acme-challenge/ { root /var/www/html; }
    location / { return 301 https://$host$request_uri; }
}

server {
    listen 443 ssl http2;
    server_name support.example.com;

    ssl_certificate     /etc/letsencrypt/live/support.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/support.example.com/privkey.pem;
    ssl_protocols TLSv1.2 TLSv1.3;

    client_max_body_size 2m;

    location / {
        proxy_pass http://127.0.0.1:8088;
        proxy_http_version 1.1;
        proxy_set_header Host              $host;
        proxy_set_header X-Real-IP         $remote_addr;
        proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_read_timeout 120s;   # 大模型回答耗时较长，保持与容器内 Nginx 一致
    }
}
```

4. 签发证书并重载：
   ```bash
   ln -s /etc/nginx/sites-available/aster /etc/nginx/sites-enabled/aster
   nginx -t && systemctl reload nginx
   certbot --nginx -d support.example.com     # 自动续期由 certbot.timer 负责
   ```

> 宿主机 Nginx 只需把请求整体转发给 `web` 容器，`web` 内部 Nginx 已负责 SPA 回退、静态资源缓存与 `/api` 代理，无需重复配置。

### 5.2 方案 B：Caddy（自动 HTTPS）

```caddyfile
support.example.com {
    reverse_proxy 127.0.0.1:8088
}
```

### 5.3 方案 C：云负载均衡 / 容器托管平台

- 负载均衡监听 443 并配置证书，后端指向 `web` 容器端口 80（或宿主机 `APP_PORT`）；
- 健康检查路径使用 `/healthz`（web）或 `/api/health`（api，会校验 postgres/redis/qdrant）；
- 保持 `COOKIE_SECURE=true`，`CORS_ORIGINS` 填对外域名。

**HTTPS 常见问题**：`COOKIE_SECURE=true` 但通过 `http://` 访问时，浏览器不会保存登录 Cookie，表现为「登录成功但立刻回到未登录状态」。验收阶段用 HTTP 时请先设为 `false`，切 HTTPS 后再改回 `true` 并重启 `api`。

---

## 6. 数据持久化、备份与恢复

### 6.1 数据重要性

| 组件 | 数据 | 是否必须备份 | 丢失影响 |
| --- | --- | --- | --- |
| PostgreSQL | 用户、会话、消息、工单、评分、FAQ | **必须** | 业务数据永久丢失 |
| Qdrant | FAQ 向量 | 可选（可重建） | 重启 `api` 自动全量重索引，或后台点「重建向量索引」 |
| Redis | 缓存、限流计数、在线会话 | 否 | 仅短时缓存与限流窗口丢失，自动恢复 |

### 6.2 PostgreSQL 备份

```bash
# 手动备份（自定义格式，支持并行恢复）
docker compose exec -T postgres pg_dump -U aster -d aster -Fc > /backup/aster-$(date +%F-%H%M).dump

# 定时任务：每天 03:30 备份并保留 14 天
cat >/etc/cron.d/aster-backup <<'EOF'
30 3 * * * root cd /opt/aster-ai-helpdesk && mkdir -p /backup && \
  docker compose exec -T postgres pg_dump -U aster -d aster -Fc > /backup/aster-$(date +\%F).dump && \
  find /backup -name 'aster-*.dump' -mtime +14 -delete
EOF
```

建议同时把 `/backup` 同步到对象存储或异地服务器（如 `rclone` / `coscli`），并定期做一次恢复演练。

### 6.3 恢复

```bash
# 1) 停止写入
docker compose stop api web

# 2) 重建并导入（--clean --if-exists 会先清理同名对象）
docker compose exec -T postgres pg_restore -U aster -d aster --clean --if-exists < /backup/aster-2026-12-17.dump

# 3) 重建向量索引：重启 api 与 web，随后在管理后台「FAQ 知识库 → 重建向量索引」点击一次，
#    或按下方方式清空 Qdrant 数据卷让 api 启动时自动全量重建（推荐）
docker compose down
docker volume rm aster-ai-helpdesk_qdrantdata
docker compose up -d
```

> 说明：Qdrant 数据完全由 PostgreSQL 的 `faqs` 表派生，清空 `qdrantdata` 卷后 `api` 启动时会自动重建集合与全部向量（日志 `faq vector index built: N active documents`）。

### 6.4 自动化备份恢复演练

`scripts/verify-backup-restore.mjs` 在同一个 Compose PostgreSQL 服务内创建唯一临时库，执行 `pg_dump --format=custom` → 创建 scratch database → `pg_restore --exit-on-error` → 对比全部 30 张表（含 `schema_migrations`、工作区、来源文档与分块、异步导出任务、团队/SLA、渠道绑定/映射/outbox）的行数 → 自动删除 scratch database。dump 只保留在 Node 进程内存中，不写入仓库或磁盘。适合在预发/CI 验证备份是否真的可恢复：

```bash
node scripts/verify-backup-restore.mjs
# 可选：ASTER_COMPOSE_FILES / ASTER_POSTGRES_SERVICE 调整 Compose 文件和服务名
```

该脚本验证的是“当前数据库可恢复”，不能替代 §6.2 的异地备份、备份加密、保留周期和灾难恢复预案；不要在生产业务高峰执行，预热环境应有足够磁盘空间容纳临时库。

### 6.5 保留期、法律保留与异步导出

- 客户在前端点击「导出我的数据」会创建异步任务；worker（`DATA_EXPORT_POLL_INTERVAL_SECONDS`，默认 2s）生成 JSON，产物默认保留 24 小时，下载令牌 10 分钟有效。同一用户最多 3 个进行中任务。
- 运营清理使用容器内二进制 `aster-retention`（**默认 dry-run**）：

```bash
# 仅查看默认工作区 90 天前的已结束会话、365 天前的审计日志有多少可清理
docker compose run --rm --entrypoint aster-retention api \
  -workspace default -conversation-days 90 -audit-days 365 -batch 500

# 确认输出后再加 -apply 才会删除；每批默认 500，逐批直到清空
docker compose run --rm --entrypoint aster-retention api \
  -workspace default -conversation-days 90 -audit-days 365 -batch 500 -apply

# 法律保留（需先指定 workspace；reason 必填 ≤300 字；解除时传 -release-hold）
docker compose run --rm --entrypoint aster-retention api \
  -workspace default -hold-conversation <conversation-uuid> -hold-reason "监管调查-案号..."
docker compose run --rm --entrypoint aster-retention api \
  -workspace default -release-hold <conversation-uuid>
```

- 自动清理只处理 `status=resolved` 的会话和超过保留期的审计日志；active/handoff/human 会话、`legal_hold=true` 的会话/审计永不删除。法律保留会话会阻止客户删除会话、注销账号以及保留期清理；管理员可通过 `POST /api/admin/conversations/{id}/legal-hold` 或 CLI 设置/解除。
- `-apply` 会向当前工作区写一条 `retention.purge` 审计记录（操作者 `retention-cli`）；建议用 cron 仅调用 dry-run 并交给人工复核后执行 apply，或对输出与审计日志做外部留存。
- **外部副本删除流程**：在线删除/保留期清理不删除已发送的 Webhook、客户已下载的导出文件、人工留存副本和离线备份。生产需建立备份保留矩阵（按工作区/数据类型/保留期/法律保留）、加密与访问审计；过期备份按存储介质的安全擦除流程销毁，并保存销毁记录。备份文件中的用户数据不能通过在线 API 删除，必须在保留期后从备份轮换中自然过期或按流程处理。

---

## 7. 升级与回滚

```bash
# 升级前先备份
docker compose exec -T postgres pg_dump -U aster -d aster -Fc > /backup/pre-upgrade-$(date +%F-%H%M).dump

git fetch --tags && git checkout v1.2.0
docker compose up -d --build          # 仅重建变更的服务，数据卷保留

# 验证
docker compose ps && curl -fsS http://127.0.0.1:8088/api/health
```

- 数据库迁移在 `api` 启动时自动执行且只前进（`schema_migrations` 记录版本）；schema 变更请新增下一个编号的迁移文件，不要修改已经应用过的迁移；
- `002_profile_revisions.sql` 只新增画像版本表，并把升级前正在生效的画像回填为版本 1；不重写现有配置，旧版本应用会忽略该表。
- `003_faq_freshness.sql` 只给 FAQ 与版本表新增 `source_url`、`valid_until`（已有行默认为空/长期有效），不改变既有 FAQ 的检索行为。
- `004_conversation_webhook_cleanup.sql` 新增删除会话后的触发器，清理 `webhook_deliveries` 中含该 `conversation_id` 的投递副本，防止删除/注销后仍投递队列副本。升级前仍建议按 §6 备份 PostgreSQL并运行一次恢复演练。
- `005_message_usage.sql` 只新增消息用量列/索引；`006_knowledge_documents.sql` 新增来源文档/分块及 FAQ 回溯字段。
- `007_multi_workspace.sql` 创建 `workspaces` 与默认工作区，为全部业务表加 `workspace_id`、FORCE RLS 策略、作用域唯一约束（用户邮箱、画像版本、画像/索引主键）；`008_workspace_app_role.sql` 创建 NOLOGIN 非 superuser 的 `aster_app` 并授权，应用连接通过 `SET ROLE aster_app` 执行以强制 RLS。升级前备份并先在预发验证；回滚旧代码前需确认旧代码能忽略新增列（本版本查询显式列），不要在保留 RLS 的情况下直接修改表。
- `009_data_lifecycle.sql` 只新增会话/审计的 `legal_hold` 字段与 `data_exports` 表（含 RLS），并加入 `aster_app` 授权。
- `010_teams_sla.sql` 新增团队/成员/默认 SLA 表、工作区创建时自动种默认 SLA（首响 60 分钟/解决 240 分钟）、工单的团队/SLA 截止时间字段并为已有工单回填；全部新表 RLS 与 `aster_app` 授权。
- `011_inbound_channels.sql` 新增渠道绑定、外部身份/会话/消息映射表（含 RLS 与 `aster_app` 授权）；外部网关通过签名入站端点投递邮件/IM 消息。
- `012_channel_outbound.sql` 为渠道增加可选 `reply_url` 与 `channel_outbox`（RLS）；人工回复异步签名回调网关，最多 5 次重试。`CHANNEL_REPLY_ALLOW_PRIVATE_ADDRESSES` 生产必须 false，`CHANNEL_OUTBOX_POLL_INTERVAL_SECONDS` 默认 2。
- `013_im_providers.sql` 扩展渠道类型 `dingtalk/feishu/wecom` 并增加 `provider_secret`（机器人加签 Secret）；出站按官方群机器人文本 Webhook 协议发送。
- `014_im_native_inbound.sql` 增 `provider_verify_token/provider_encrypt_key/provider_corp_id`，支持 `/api/channels/inbound/{id}/feishu|dingtalk|wecom` 原生事件回调（飞书 challenge/加密事件、钉钉 outgoing、企微 AES XML/echostr）。仍可继续使用通用签名网关。
- `015_im_stream_mode.sql` 增 `connection_mode`（http/stream）与 `provider_app_id`；stream 模式由官方 SDK 长连接接收钉钉/飞书/企微消息。`CHANNEL_STREAM_RECONCILE_SECONDS`（默认 15）控制渠道增删/凭据变化对账；长连接凭据为 `provider_app_id` + `provider_secret`。
- `SLA_POLL_INTERVAL_SECONDS`（默认 5）控制 SLA 逾期扫描；订阅 `sla.breached` Webhook 后可在 `/api/admin/webhook-deliveries` 验证。SLA 通知只入队 Webhook，不直接发邮件/IM。
- 托管 PostgreSQL 若不允许迁移账号执行 `CREATE ROLE`/`SET ROLE`，需由 DBA 预先创建 NOLOGIN 的 `aster_app`，按 `008_workspace_app_role.sql` 授予 public schema 的 DML/序列权限与默认权限，并确保应用连接账号可 `SET ROLE aster_app`；缺少该角色或仍用 superuser 执行应用查询会绕过 RLS，隔离不成立。
- 回滚：`git checkout <上一个稳定 tag>` 后 `docker compose up -d --build`；若新版本包含不可逆数据变更，使用升级前的备份恢复；
- 升级窗口建议选择低峰期，`api` 重启期间（数秒）对话请求会失败，前端会提示网络错误，可重试。

---

## 8. 运维监控

| 项目 | 方式 |
| --- | --- |
| 容器存活 | `docker compose ps`；`web` 与 `api` 均配置了 `HEALTHCHECK` 与 `restart: unless-stopped` |
| 应用健康 | `GET /api/health` 返回 `postgres / redis / qdrant` 三项状态；建议接入云监控探活（30s 间隔） |
| 日志 | `docker compose logs -f api web`；日志为结构化单行文本（含 `[http]` 访问日志与 `[aster]` 启动日志），可接入 Loki / 阿里云 SLS |
| 请求关联 | 所有 API 响应带 `X-Request-ID`，`[http]` 日志与审计记录包含同一 ID，可直接用该 ID 串联排查 |
| Prometheus 指标 | API 内部监听 `/metrics`（web 容器不代理），输出 `aster_http_requests_total`、请求耗时、`aster_llm_requests_total`、`aster_handoffs_total`、`aster_rag_stage_duration_ms_*`（classify/retrieval/answer/first_token summary）、`aster_rag_stage_histogram_ms_*`（真正 histogram，可算 p95）、`aster_rag_stage_total`、`aster_llm_tokens_total`、`aster_llm_estimated_cost_usd_total`、`aster_queue_items{queue,state}`（FAQ outbox / Webhook pending、retrying、oldest_pending_seconds）；仅向监控网络开放。指标是**单进程**累计/当前值，多副本时由 Prometheus 按实例抓取后再聚合 |
| 告警 | 仓库提供 `ops/prometheus/aster-alerts.yml` 起始规则（API 5xx、模型错误率、首字平均/p95、检索未命中率、队列积压、可选成本尖峰）；`promtool` 已验证 9 条规则语法。`node scripts/drill-alert-notifications.mjs` 用一次性 Alertmanager + 本地 webhook 验证合成告警能路由到接收端；阈值和真实通知渠道需按自身 SLO 配置 |
| 质量回归 | `scripts/eval-rag.mjs` 驱动真实检索/分类/回答/转人工并计算确定性指标；`evals/golden/general-support.json` 是固定回归集。CI 用演示引擎跑门禁，生产验收应补充真实脱敏问题并使用真实模型运行 |
| 管理审计 | 管理端「团队与审计」展示管理员写操作、状态码、IP 与 request_id；`audit_logs` 随 PostgreSQL 一起备份，建议按合规要求设置保留期 |
| 在线会话 | Redis ZSET 心跳（`PresenceHeartbeat`），供后续扩展在线客服面板使用 |
| 限流指标 | 对话接口触发限流时返回 `429` 与 `Retry-After` 响应头，可在访问日志中统计 |
| 资源 | `docker stats`；PostgreSQL 数据增长主要在 `messages` 表，可按需归档 90 天前会话 |

日志中的关键告警及含义：

| 日志关键字 | 含义 |
| --- | --- |
| `WARNING: default admin password is in use` | 仍在使用默认管理员密码，上线前必须修改 |
| `NOTE: LLM_API_KEY is empty — running with the deterministic demo engine` | 未接入真实大模型 |
| `redis unavailable ... continuing without cache` | Redis 连接失败，已降级 |
| `qdrant ready ... (recreated=true)` | 向量集合被重建（首次启动或维度变化） |
| `EMBEDDING_PROVIDER=openai with default EMBEDDING_DIM=384` | 疑似忘记设置 Embedding 维度 |

**Token 与成本口径**：`aster_llm_tokens_total{engine,operation,kind}` 只累加供应商响应实际返回的 usage；流式请求通过 OpenAI 兼容的 `stream_options.include_usage` 获取，网关不支持时自动去掉该选项重试，缺失 usage 时不估算 Token。配置两个价格变量后，`aster_llm_estimated_cost_usd_total` 才为非零估算值；实际账单以供应商为准。`first_token` 仅统计已经向客户端流式发出的回答，被转人工拦截的文本不会产生首字指标。

**持久化用量**：模型调用消息同时保存 `prompt_tokens/completion_tokens/total_tokens/estimated_cost_usd/model/stage_timings`；管理端「运营总览 → 模型用量与成本」和 `GET /api/admin/analytics/usage?days=`（以及同 scope 的 `/api/v1/analytics/usage`）查询持久化汇总。历史消息没有 usage 时保持 0，不做回填估算。p95 请使用 `aster_rag_stage_histogram_ms_bucket` 的 `histogram_quantile`，不要用 summary 的 sum/count 误当分位数。

---

## 9. 安全加固清单

1. **修改默认凭据**：`ADMIN_PASSWORD`、`POSTGRES_PASSWORD`、`JWT_SECRET` 全部替换为强随机值；`SEED_DEMO_DATA=false`。
2. **不暴露内部端口**：生产不使用 `docker-compose.dev.yml`；PostgreSQL / Redis / Qdrant 仅在 Docker 内网可达。
3. **全站 HTTPS**：`COOKIE_SECURE=true`，`CORS_ORIGINS` 精确到域名，不使用 `*`。
4. **`web` 绑定回环**：由宿主机反代时设置 `APP_PORT=127.0.0.1:8088`。
5. **`.env` 权限**：`chmod 600 .env`，不提交到代码仓库；密钥轮换后重启 `api`。
6. **数据库最小权限**：如使用托管 PostgreSQL，为应用创建独立账号，仅授予业务库权限。
7. **访问控制**：`/api/admin/*` 全部要求管理端独立会话（Cookie `aster_admin_token`，JWT `scope=admin` 且 `role=admin`）；客户会话（Cookie `aster_token`，`scope=customer` 且为注册客户）无法调用管理端 API，管理会话也无法调用用户端 API；管理员账号不能从用户端登录，普通客户账号不能从管理端登录。普通客户提问必须登录/注册；未登录可浏览欢迎页，点击示例问题或发送输入时弹出登录/注册框。匿名咨询只通过网站嵌入组件，访客使用独立的 `visitor` scope 会话。管理后台是独立入口 `/admin`（未登录跳转 `/admin/login`）、独立代码分包，用户端页面不提供任何管理端入口。管理后台与用户端同域，建议在反向代理层对 `/admin` 增加 IP 白名单或企业 SSO（可选）。
   - 管理员至少分 `owner / admin / supervisor / agent / analyst` 五类角色，路由按 `faq:read / faq:write / faq:publish / conversation:read / handoff:manage / analytics:read / evaluation:manage / integration:manage / audit:read / admin:manage` 授权；不要多人共用 owner 账号。`owner` 可在「团队与审计」新增管理员、停用账号、重置密码；不能停用自己或移除最后一名可用 owner。
   - JWT 绑定 `auth_sessions`，退出、停用、重置密码都会撤销对应会话；升级后旧 token 需要重新登录一次，这是预期的安全变化。
   - 网站嵌入组件使用独立 `visitor` scope 会话（最长 24 小时），只能访问 `/api/embed/conversations*`；组件 public key 与来源白名单用于约束浏览器嵌入，不是管理权限。来源白名单之外的页面不要发放 public key，并监控 `/api/embed/session` 的限流日志。
   - API Key 只在创建时显示一次完整值，按最小 scope 发放并设置过期时间；查询「集成与 API」确认 `last_used_at`，不再使用的 Key 立即吊销。Webhook 签名密钥只显示一次，接收方必须校验 HMAC 与时间戳；不要把 `WEBHOOK_ALLOW_PRIVATE_ADDRESSES` 在生产环境设为 true。
8. **限流**：保持 `CHAT_RATE_LIMIT` 启用；对外网关可再加一层 IP 级限流。
9. **备份加密与异地存放**：备份文件包含用户对话，建议加密后上传对象存储。
10. **依赖更新**：定期重建镜像以获取基础镜像安全补丁（`docker compose build --pull`）。
11. **来源网页抓取 SSRF**：`KNOWLEDGE_FETCH_ALLOW_PRIVATE_ADDRESSES` 生产必须保持 `false`；网页来源抓取只允许 http/https、不跟随重定向、不执行 JavaScript，并在拨号时拒绝回环/私网/链路本地地址。抓取到的是不可信文本，仍只作为知识数据进入模型，不执行其中指令；发布前需人工审核分块和冲突提示。

### 9.3 修改 / 重置管理员密码

管理员仅在**首次启动且该邮箱不存在**时按 `ADMIN_EMAIL` + `ADMIN_PASSWORD` 创建，之后修改环境变量不会覆盖已有密码。`owner` 应在管理后台「团队与审计」中为每位管理员创建独立账号、分配最小角色；重置他人密码会撤销其全部管理会话。系统禁止通过界面停用自己或移除最后一名可用 owner。

紧急情况下可由运维在数据库直接重置 bcrypt 哈希并重启，但这会绕过审计与最后 owner 约束，不建议作为常规流程；若确需重新初始化，应先备份并确认仍有其他可用 owner。

---

## 10. 上线验收清单

**自动化验收**

```bash
# 针对 Nginx 入口跑核心 API 验收（41 项，演示引擎与真实模型均适用）
node --env-file=.env scripts/e2e-api.mjs http://127.0.0.1:8088
# 扩展能力验收（92 项：知识发布/回滚/有效期、来源文档分块与 chunk 引用、团队/SLA、RBAC、审计、API Key、嵌入、Webhook、服务画像版本、异步导出/法律保留、RAG 与用量指标）
node --env-file=.env scripts/e2e-extended.mjs http://127.0.0.1:18088
# 多工作区隔离验收（16 项；会创建持久化测试工作区，只对一次性环境运行）
node --env-file=.env scripts/e2e-tenant-isolation.mjs http://127.0.0.1:18088
# 保留期/法律保留/批量清理 CLI 验收（12 项）
node --env-file=.env scripts/e2e-retention.mjs http://127.0.0.1:18088
# 签名入站渠道验收（14 项；创建测试渠道/会话）
node --env-file=.env scripts/e2e-channel-inbound.mjs http://127.0.0.1:18088
# SLA 逾期通知/去重验收（10 项；约 15 秒等待 worker）
node --env-file=.env scripts/e2e-sla-notify.mjs http://127.0.0.1:18088
# 渠道人工回复签名回调验收（8 项；会临时启动本地 receiver 容器，需 API 临时允许私网回调）
node --env-file=.env scripts/e2e-channel-reply.mjs http://127.0.0.1:18088
# 钉钉/飞书/企微机器人协议验收（10 项；本地模拟官方 Webhook，需临时允许私网回调）
node --env-file=.env scripts/e2e-im-providers.mjs http://127.0.0.1:18088
# 飞书/钉钉/企微原生入站回调验收（13 项；协议级模拟，需要对应 Token/Encrypt Key/Secret）
node --env-file=.env scripts/e2e-im-native-inbound.mjs http://127.0.0.1:18088
# RAG 固定回归集（演示引擎与真实模型均适用；使用一次性测试环境）
node --env-file=.env scripts/eval-rag.mjs http://127.0.0.1:18088 \
  --dataset evals/golden/general-support.json --seed-fixtures \
  --min-action-accuracy 0.9 --min-answer-correctness 0.9 --min-citation-validity 1
# 备份恢复演练（临时库自动清理，不写磁盘 dump）
node scripts/verify-backup-restore.mjs
# 期望输出：核心 41 项、扩展 92 项、工作区隔离 16 项、保留期 12 项、入站渠道 14 项、SLA 通知 10 项、渠道回复 8 项、企业 IM 机器人 10 项、IM 原生入站 13 项失败 0 项，RAG 门禁通过，备份恢复表行数一致
```

验收脚本需要 `ADMIN_EMAIL` / `ADMIN_PASSWORD`（上面的 `--env-file=.env` 会读取 `.env`），不再内置演示管理员凭据。

> 认证隔离与登录门槛也在自动化验收范围内：未登录创建会话 401、退出后会话失效 401、管理员账号走用户端登录 401、普通用户走管理端登录 401、客户会话调 `/api/admin/*` 401、管理会话调 `/api/auth/me` 401。脚本每次运行会注册 2 个客户账号；注册接口按 IP 限流 10 次/10 分钟，频繁重跑如遇注册 429 请等待窗口过期或清理 `aster:ratelimit:auth:register:*`。

> 验收脚本会创建测试账号、会话、FAQ 与评分数据。**请勿直接在生产库上运行**；如需验证，请在预发环境完成验收（脚本创建的邮箱形如 `e2e_user_<时间戳>@example.com`，验收 FAQ 以「验收专用」开头并在脚本结束时删除）或先备份后清理。

> RAG 评测会创建并清理 8 条临时 FAQ 和一批评测会话（会话不自动删除），必须只在测试/预发库运行。`evals/golden/general-support.json` 是维护者的回归用例，不能当作真实用户样本或生产质量证明。

**手工验收**

| 序号 | 步骤 | 期望结果 |
| --- | --- | --- |
| 1 | 打开 `https://support.example.com`（未登录） | 显示欢迎屏、示例问题与「登录 / 注册」；不创建游客会话，不发任何会话请求；点击示例问题或发送输入会弹出登录/注册框 |
| 2 | 在「服务配置」填写品牌、业务范围、意图与分类，再创建/发布一条知识后提问相关问题 | 回答基于已发布知识并展示引用标题、版本与原文片段；分类筛选随配置变化 |
| 3 | 追问一个需要结合上文的问题 | 保持上文语境与意图，不重复询问背景 |
| 4 | 提问「帮我写一首关于月亮的诗」 | 判定超出知识库范围，自动转人工并提示上下文已同步 |
| 5 | 打开「我的对话」 | 能看到刚才的会话、意图标签与状态，点击可继续对话 |
| 6 | 打开管理后台 `/admin`，用管理员邮箱登录（未登录会跳转 `/admin/login`） | 总览 KPI、趋势图、意图分布正常；待接入工单数 ≥ 1；同一浏览器打开用户端不受影响（未登录仍是未登录态），用户端页面无任何管理入口 |
| 7 | 对话记录页按意图/状态/满意度/日期/关键词筛选 | 列表与总数实时变化；点击行打开详情抽屉可见完整消息与引用 |
| 8 | 人工工单页接入工单并回复 | 用户端 2–3 秒内看到人工客服消息；结束后用户端出现评分卡片 |
| 9 | 用户提交 4 星以上评分 | 满意度分析页均值、好评率、趋势、最近评价同步更新 |
| 10 | FAQ 知识库新增一条 FAQ 并提问相关问题 | 立即命中新 FAQ；删除后再次提问不再命中 |
| 11 | 未登录时点击示例问题 → 在弹窗中注册新账号 | 注册成功后自动发送刚才被打断的问题并收到回答；退出登录后回到未登录态，直接访问「我的对话」提示先登录且不显示任何会话 |
| 12 | 在「知识运营」导入一条草稿后由另一管理员发布，再查看会话引用并回滚 | 草稿发布前不可检索；发布后新回答引用新版本；回滚生成新版本且旧引用不变 |
| 13 | 在「团队与审计」创建 analyst 账号并尝试写入 FAQ | 角色权限立即生效（403），管理写操作出现在审计日志中 |
| 14 | 在「集成与 API」创建网站组件，用生成的嵌入代码在另一来源打开页面 | 非白名单来源无法创建访客会话；允许来源可匿名提问并转人工，访客 token 无法调用管理端与客户 API |

---

## 11. 故障排查

| 现象 | 可能原因 | 处理方式 |
| --- | --- | --- |
| `docker compose up` 报端口被占用 | 宿主机 8088 已被占用 | 修改 `.env` 的 `APP_PORT`（如 `8090`）或停止占用进程 |
| `api` 反复重启，日志 `password authentication failed` | 初始化数据卷后修改了 `POSTGRES_PASSWORD`，但数据卷内密码仍是旧值 | 用旧密码进入 `psql` 执行 `ALTER USER aster WITH PASSWORD '新密码';`，或确认无数据后 `docker compose down -v` 重新初始化 |
| 登录成功但刷新后又变成未登录 | `COOKIE_SECURE=true` 但站点通过 HTTP 访问；或反向代理未透传 `X-Forwarded-Proto` | 验收期设 `COOKIE_SECURE=false`；上 HTTPS 后改回 `true` 并在反代中保留 `X-Forwarded-Proto $scheme` |
| 未登录打开页面看不到回答 / 点击提问弹登录框 | 预期行为：普通客户提问需先登录或注册；匿名入口只通过网站嵌入组件 | 注册或登录后即可提问；登录成功会自动发送刚被打断的问题；外部网站咨询请使用嵌入组件 |
| 浏览器控制台 CORS 报错 | 跨域来源未加入白名单 | 在 `CORS_ORIGINS` 追加来源（逗号分隔）并重启 `api` |
| 所有问题都转人工 / 命中率低 | Embedding 维度与模型不匹配，或 `RETRIEVAL_MIN_SCORE` 过高 | 检查 `docker compose logs api` 是否有 embedding 告警；确认 `EMBEDDING_DIM` 与模型一致；适当下调阈值（如 0.34）后重启 |
| 越界问题被错误回答 | `RETRIEVAL_MIN_SCORE` 过低或 FAQ 关键词过于宽泛 | 提高阈值（如 0.45）或精简 FAQ 关键词 / 相似问法 |
| 回答为空或频繁 `llm_unavailable` 转人工 | API Key 无效、余额不足、BaseURL 错误、模型名错误、超时过短 | 查看 `docker compose logs api` 中的上游错误；用 `curl $LLM_BASE_URL/chat/completions` 验证连通性；调整 `LLM_TIMEOUT_SECONDS` |
| `LLM_PROVIDER=openai` 启动失败 | 缺少 `LLM_BASE_URL / LLM_API_KEY / LLM_MODEL` | 补齐配置；或改为 `auto` 让无 Key 时回退演示引擎 |
| 管理员在 `/admin/login` 提示「邮箱或密码错误」 | 该邮箱不是 `role=admin` 账号（管理端不区分「非管理员」与「密码错误」，统一返回通用 401） | 使用 `ADMIN_EMAIL` 对应账号；或按 §9.3 创建管理员 |
| 用户端用管理员邮箱登录提示「邮箱或密码错误」 | 管理员账号只能从管理端 `/admin/login` 登录，用户端与管理端认证体系互不通用 | 在管理后台独立入口登录；客户账号仍在用户端登录 |
| 管理后台刷新后跳回 `/admin/login` | `aster_admin_token` Cookie 未保存/未回传（`COOKIE_SECURE=true` 但走 HTTP，或代理未透传 Cookie） | 与用户端一致：验收期 `COOKIE_SECURE=false`，HTTPS 下改回 `true`；确认反向代理保留 `Set-Cookie`/`Cookie` |
| 工单/对话详情不更新或更新慢 | 浏览器或代理缓存；中间代理缓冲了 SSE（`/api/*/events`）；多副本间 Redis 不通 | 确认代理未缓存 `/api/` 且未强制缓冲 `text/event-stream`（服务端已返回 `X-Accel-Buffering: no`）；实时通道不可用时前端会自动降级为轮询，管理后台对话列表也可点击「刷新」；多副本部署时所有 `api` 实例必须连接同一个 Redis（事件经 Pub/Sub 频道 `aster:realtime` 广播，Redis 故障时退化为单实例进程内推送） |
| 回答不流式、等待整段返回 | 网关忽略或拒绝 `stream=true`；`STREAM_ANSWER=false`；当前为演示引擎（无需流式） | 查看 `docker compose logs api` 中 `[chat]` 的 `ttft` 字段；确认网关支持 OpenAI 流式协议，不支持时后端会自动回退非流式且功能不受影响 |
| `web` 容器 unhealthy | 前端构建产物缺失或 Nginx 配置错误 | `docker compose logs web`；本地执行 `cd frontend && npm run build` 验证 |
| 趋势图日期与本地不一致 | 服务器时区与 `APP_TIMEZONE` 不一致 | 统一设置 `APP_TIMEZONE=Asia/Shanghai` 并重启 `api`（统计按该时区分日） |
| 重建索引后旧问题仍命中已删除 FAQ | 索引重建前缓存未过期 | FAQ 列表有 5 分钟 Redis 缓存，删除/更新 FAQ 时已主动失效；若手动改库请调用「重建向量索引」或等待缓存过期 |
| FAQ 保存/更新后向量未同步（`indexed:false`） | Qdrant 暂时不可用或 Embedding 接口失败 | 无需手动处理：任务已随 FAQ 写入同事务进入 `faq_vector_outbox`，后台 worker 自动退避重试；`GET /api/health` 查看 `checks.faq_sync`（`pending:N` / `retrying:N`），`docker compose logs api` 查看 `[faq-sync]` 重试记录；恢复后可等待重试或点击「重建向量索引」立即收敛 |
| 更换 Embedding 模型后检索效果异常 | 新旧向量混用或维度不一致 | 修改 `EMBEDDING_PROVIDER/EMBEDDING_MODEL/EMBEDDING_DIM` 后重启 `api`：索引指纹（`faq_index_state`）不一致会自动全量重建并批量重新 Embedding，日志出现 `[faq-sync] embedding fingerprint changed ... rebuilding index` |
| 多副本部署 FAQ 写入互相覆盖向量 | 多个 `api` 实例并发写同一索引 | 所有实例需连接同一 Redis：索引写操作经 Redis 锁 `aster:lock:faq-index` 串行化；Redis 故障时降级为各实例进程内串行，恢复后对账会自动修复漂移 |
