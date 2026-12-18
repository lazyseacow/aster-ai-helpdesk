# 第四轮增量：来源文档/网页知识源与 chunk 引用

> **历史审计记录（已归档）**：本文记述当时的实现与验证状态，不代表当前版本。当前有效文档见 [docs/README.md](../../README.md)，全部历史记录见 [archive/README.md](../README.md)。

日期：2026-12-17。本轮继续推进五项路线，完成第 2 项「文档/网页知识源：来源文档 → 分块预览 → 审核发布 → chunk 引用 → 有效期/冲突提示」。其余状态：多租户尚未开始；数据生命周期自动化尚未开始（导出仍同步）；观测深化已在前一轮完成；渠道/SLA/发布工程尚未开始。

## 1. 实现

### 1.1 迁移与模型

- 新迁移 `006_knowledge_documents.sql`：
  - `knowledge_documents`：`id, group_id, version, title, source_type(text|url), source_url, raw_content, category, chunk_size, chunk_overlap, valid_until, status(draft|published|archived), note, created_by, created_at, updated_at, published_at`；`UNIQUE(group_id,version)`。
  - `knowledge_chunks`：`id, document_id, ordinal, heading, content, char_count, faq_id`，`UNIQUE(document_id,ordinal)`。
  - `faqs` 新增 `document_id`、`chunk_id`、`source_title`，原有 FAQ/版本/检索路径保持兼容。
- 未修改任何已应用迁移；旧 FAQ 的 `source_url`/`valid_until` 与来源文档字段互不破坏。

### 1.2 来源导入与分块

- `POST /api/admin/knowledge-documents`（`faq:write`）：接收 `title,source_type,source_url,content,category,chunk_size,chunk_overlap,valid_until,note`，保存为草稿并生成分块。
- 文本/Markdown 使用无依赖、确定性的 `ChunkDocument`：识别 `#` 标题、优先按段落合并到大小上限，超长段按 rune 切片并保留 overlap；每个 chunk 保存 heading/content/char_count。
- 网页来源：当 `content` 为空时由服务端抓取静态页面，支持 `text/html`、`text/plain`、`text/markdown`；移除 script/style/注释后提取正文和 `<title>`，最多 2 MiB、12 秒超时、**不跟随重定向**。
- SSRF 防护：`KNOWLEDGE_FETCH_ALLOW_PRIVATE_ADDRESSES` 默认 `false`；URL 必须 http/https 且无凭证，字面 IP 与拨号解析后的 IP 都拒绝回环/私网/链路本地/未指定/组播地址；测试通过显式参数放开 loopback。生产保持 false。
- `GET/PUT /api/admin/knowledge-documents/{id}`：查看/编辑草稿并重新生成分块；已发布文档不可直接编辑，`POST .../new-version` 复制为新版本草稿，旧发布版本在新版本发布前保持在线。
- `POST .../publish`（`faq:publish`）：事务内归档同组旧发布版本、停用旧 FAQ 并联 outbox、为每个 ≥10 字符的 chunk 创建 FAQ（`answer`=chunk 内容、`question`=标题+heading/段号、继承来源 URL/有效期/分类）、写入 FAQ 发布版本快照与向量 outbox。发布后每个 chunk 是可检索、可引用的知识单元。
- `DELETE /api/admin/knowledge-documents/{id}`：删除来源文档与生成的 FAQ，并给每个 FAQ 写向量删除 outbox；FAQ 历史修订保留快照（`faq_id` 置空）。用于纠错和测试清理。

### 1.3 审核预览、冲突/有效期提示与引用

- `GET .../{id}` 返回 `chunks[]` 与 `warnings[]`：
  - `expired`：文档有效期已过；发布接口拒绝已过期草稿；
  - `too_short`：分块不足 10 字符，发布时不会生成 FAQ；
  - `duplicate_source`：相同来源 URL 已被其他组的已发布文档使用；
  - `similar_faq`：chunk 与其他组已发布 FAQ 的字符 bigram Jaccard 相似度 ≥0.55，列出最高 3 条及分数。
- 冲突提示是确定性词面信号，**不自动阻断发布、也不证明语义重复**；发布者需人工判断。
- 用户/嵌入/管理端答案引用 `RetrievalRef` 新增服务端生成的 `document_id, chunk_id, source_title, source_url`（只来自数据库已发布 FAQ/chunk，不采用模型输出），前端引用卡片展示来源标题与 chunk 短 ID。
- 管理端新增按页面懒加载的「来源文档」页（`/admin/documents`）：导入表单（文本/URL、分类、分块大小/重叠、有效期、备注）、草稿预览、编辑草稿、创建新版本、审核发布、冲突提示与 chunk 列表。

## 2. GitHub 对照与许可证

沿用 2026-12-17 查看的 Dify `1.21.0`、RAGFlow `v1.1.0`、MaxKB `v3.0.0`：

- **RAGFlow** 的解析/分块与 Retrieval 指南验证了“先看 chunk 召回、再看最终回答”的流程；Dify 数据集导入也区分文档解析/分块与后续检索。本轮借鉴“来源→分块→审核→发布”和保留分块级引用，不引入 DeepDoc/OCR/PDF 等重型解析器，只做纯文本/Markdown 与基础静态 HTML。
- **MaxKB** 的知识版本/发布说明验证了草稿需与在线版本分离；本轮实现 `group_id+version`、新版本草稿与发布时归档旧版，不做其工作流、Agent 或门户。
- 本轮没有复制上游代码。许可证边界不变：Dify 修改版 Apache 2.0、RAGFlow Apache-2.0、MaxKB GPL-3.0；行为参考不改变 Aster MIT。

## 3. 验证

最终实跑（2026-12-17）：

| 检查 | 结果 |
| --- | --- |
| `go build ./...` / `vet ./...` / `test ./...` | PASS，87 个顶层 Go `Test` 函数 |
| `npm test` / `npm run build` | PASS，12 tests，TypeScript + Vite 构建成功 |
| 核心 E2E | PASS 41 项，真实模型 |
| 扩展 E2E | PASS **78 项**；覆盖文档草稿/预览/SSRF 拒绝/发布/检索/chunk 引用/新版本及清理 |
| 迁移 | 001→006 全部应用成功；来源文档与分块表存在 |
| 备份恢复演练 | PASS：**20 张表**行数一致，合计 1697 行，`schema_migrations=6`，scratch DB 自动清理 |
| 真实模型 chunk 引用 | 扩展 E2E 中客户提问命中文档 chunk，回答 `retrieval[]` 含 `document_id/chunk_id/source_title` |
| 测试数据清理 | 文档删除接口清理后管理端剩余来源文档为 0，RAG 固定集运行前无测试文档污染 |
| 第四轮 RAG 复测 | 15 条：检索/意图/动作/转人工/引用有效=1.0；答案要点与引用支撑=0.9（固定词断言误报）；`personal-order-status` 动作正确但原因期望 `llm_insufficient` 实际 `out_of_scope`；门禁阈值通过。报告 `docs/archive/evidence/rag-round4-2026-12-17.json` |

### 本轮发现并修复的问题

- 首次发布文档返回 500：`faqs.source_url` 为 NOT NULL，而发布 INSERT 对空来源使用了 `NULLIF`；改为直接写入空字符串，重跑发布成功。
- 来源文档测试曾留在发布状态，可能污染后续 RAG 固定集；补充文档删除接口与 E2E 清理，清理后剩余文档 0。
- 扩展 E2E 的画像历史断言只查最近 20 条，长期重复运行后初始版本超出窗口导致误报；改为查询最近 100 条后通过。
- 核心 E2E 的重复邮箱断言在重复运行后触发本机 IP 注册限流（429 而非 409），清理本地测试 Redis 注册限流后重跑 41 项通过；不是功能回归。

**未验证**：网页抓取只通过 `httptest` 单测验证（含不跟随重定向和 loopback 拒绝），未对真实公网网站/JS 渲染页面做依赖外部网络的验收；未做浏览器自动点击；本地仍无 gcc 无法跑 race；未触发远端 CI；未做高并发/大文档（接近 200k 字符）压力测试。

## 4. 边界与下一步

- 目前仍是单组织部署，来源文档、FAQ、chunk 没有 workspace 作用域；在完成多租户迁移前不能作为多租户平台。
- 来源抓取只支持静态文本/HTML，不执行 JS、不处理附件/PDF/图片；不处理登录态/robots/站点条款，运营方须确保来源合法并自行审核。
- 分块是确定性段落/字符切分，不支持语义分块、手工编辑单个 chunk、页码/字节偏移溯源；相似冲突只是词面 Jaccard，不是语义去重。
- 文档没有定时重新抓取/到期提醒；有效期只在检索时判定，到期前不会主动通知运营。
- 未做保留期/法律保留、异步导出、租户隔离、渠道/SLA/发布工程；后续继续按依赖顺序推进。
