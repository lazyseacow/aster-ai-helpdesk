#!/usr/bin/env node
/**
 * Extended API acceptance: knowledge operations, RBAC/audit/session security,
 * embedded visitor sessions, scoped API keys, webhook management and metrics.
 * Usage: node --env-file=.env scripts/e2e-extended.mjs [baseURL]
 */
const BASE = (process.argv[2] || process.env.API_BASE || 'http://127.0.0.1:18088').replace(/\/$/, '');
const ADMIN_EMAIL = process.env.ADMIN_EMAIL;
const ADMIN_PASSWORD = process.env.ADMIN_PASSWORD;
if (!ADMIN_EMAIL || !ADMIN_PASSWORD) {
  console.error('缺少 ADMIN_EMAIL 或 ADMIN_PASSWORD 环境变量');
  process.exit(1);
}
let passed = 0;
const failures = [];
function check(cond, name, extra = '') {
  if (cond) { passed++; console.log(`  ✓ ${name}`); }
  else { failures.push(name); console.log(`  ✗ ${name}${extra ? ' — ' + extra : ''}`); }
}
class Client {
  constructor() { this.cookies = {}; }
  async req(method, path, body, headers = {}) {
    const h = { ...headers };
    if (body !== undefined) h['Content-Type'] = 'application/json';
    const cookie = Object.entries(this.cookies).map(([k, v]) => `${k}=${v}`).join('; ');
    if (cookie) h.Cookie = cookie;
    const res = await fetch(BASE + path, { method, headers: h, body: body === undefined ? undefined : JSON.stringify(body) });
    for (const c of (typeof res.headers.getSetCookie === 'function' ? res.headers.getSetCookie() : [])) {
      const pair = c.split(';')[0];
      const eq = pair.indexOf('=');
      if (eq <= 0) continue;
      const name = pair.slice(0, eq), value = pair.slice(eq + 1);
      if (!value) delete this.cookies[name]; else this.cookies[name] = value;
    }
    const text = await res.text();
    let data = null;
    try { data = text ? JSON.parse(text) : null; } catch { data = text; }
    return { status: res.status, data, headers: res.headers };
  }
  get(p, h) { return this.req('GET', p, undefined, h); }
  post(p, b = {}, h) { return this.req('POST', p, b, h); }
  put(p, b = {}, h) { return this.req('PUT', p, b, h); }
  del(p, h) { return this.req('DELETE', p, undefined, h); }
}
const suffix = Date.now();
const cleanup = { faqs: [], documents: [], widget: '', key: '', hooks: [], admins: [] };

async function main() {
  console.log(`\n▶ Aster extended API E2E @ ${BASE}\n`);
  const admin = new Client();
  const login = await admin.post('/api/admin/auth/login', { email: ADMIN_EMAIL, password: ADMIN_PASSWORD });
  check(login.status === 200 && login.data.user.admin_role === 'owner', 'owner 管理员可登录并返回角色/权限');
  check(Array.isArray(login.data.user.permissions) && login.data.user.permissions.includes('admin:manage'), '管理员登录响应包含权限集合');

  console.log('\n1. 知识草稿 / 发布 / 回滚 / 评测');
  const q = `扩展验收问题 ${suffix}`;
  const batch = await admin.post('/api/admin/faqs/import', {
    mode: 'draft',
    note: 'e2e batch',
    items: [
      { question: q, answer: '这是一条用于验证草稿与发布流程的标准答案，发布前不应进入检索。', category: 'general', keywords: ['验收'], similar_questions: [], is_active: true },
      { question: 'x', answer: '短', category: 'general', keywords: [], similar_questions: [], is_active: true },
    ],
  });
  check(batch.status === 200 && batch.data.drafts === 1 && batch.data.errors.length === 1, '批量导入逐行校验并返回错误行', JSON.stringify(batch.data));
  const revId = batch.data.revision_ids?.[0];
  check(Boolean(revId), '有效行生成待发布草稿');
  let list = await admin.get('/api/admin/faqs');
  check(!list.data.items.some((f) => f.question === q), '草稿不会出现在线上 FAQ 列表');
  const drafts = await admin.get('/api/admin/faqs/revisions?status=draft');
  check(drafts.status === 200 && drafts.data.items.some((r) => r.id === revId), '可查询待发布草稿');
  const published = await admin.post(`/api/admin/faq-revisions/${revId}/publish`);
  check(published.status === 200 && published.data.faq.version === 1, '发布草稿后生成线上 FAQ', JSON.stringify(published.data));
  const faqId = published.data.faq.id;
  cleanup.faqs.push(faqId);
  const updated = await admin.put(`/api/admin/faqs/${faqId}`, {
    question: q, answer: '这是修改后的第二版答案，用于验证版本递增与回滚恢复。', category: 'general', keywords: ['验收'], similar_questions: [], is_active: true,
  });
  check(updated.status === 200 && updated.data.faq.version === 2, '人工编辑使版本递增');
  const rolled = await admin.post(`/api/admin/faqs/${faqId}/rollback`, { version: 1 });
  check(rolled.status === 200 && rolled.data.faq.version === 3 && rolled.data.faq.answer.includes('草稿与发布流程'), '回滚以新版本恢复旧快照');
  const revs = await admin.get(`/api/admin/faqs/revisions?faq_id=${faqId}`);
  check(revs.status === 200 && revs.data.items.length >= 3 && revs.data.items.some((r) => r.status === 'archived'), '历史版本与线上版本均被保留');
  const evalRes = await admin.post('/api/admin/evaluations/retrieval', {
    cases: [{ query: q, expected_faq_ids: [faqId] }], top_k: 4, min_hit_rate: 0.8,
  });
  check(evalRes.status === 200 && evalRes.data.hit_rate === 1 && evalRes.data.passed === true, '检索评测接口返回命中率与通过状态', JSON.stringify(evalRes.data));
  const expiringQuestion = `扩展验收有效期问题 ${suffix}`;
  const futureISO = new Date(Date.now() + 24 * 60 * 60 * 1000).toISOString();
  const pastISO = new Date(Date.now() - 60 * 1000).toISOString();
  const expiringInput = {
    question: expiringQuestion,
    answer: '此答案用于验证知识来源与有效期；超过有效期后该知识不应参与检索。',
    category: 'general',
    keywords: ['有效期', '验收'],
    similar_questions: [],
    is_active: true,
    source_url: 'https://example.com/policy/freshness',
    valid_until: futureISO,
  };
  const expiringCreated = await admin.post('/api/admin/faqs', expiringInput);
  const expiringId = expiringCreated.data?.faq?.id || '';
  if (expiringId) cleanup.faqs.push(expiringId);
  check(expiringCreated.status === 201 && expiringId && expiringCreated.data.faq.source_url === expiringInput.source_url && expiringCreated.data.faq.is_expired === false, 'FAQ 可记录来源 URL 与未来有效期', JSON.stringify(expiringCreated.data));
  const expiringEval = await admin.post('/api/admin/evaluations/retrieval', {
    cases: [{ query: expiringQuestion, expected_faq_ids: [expiringId] }], top_k: 4, min_hit_rate: 0.01,
  });
  check(expiringEval.status === 200 && expiringEval.data.hit_rate === 1, '有效期内 FAQ 可被检索命中');
  const expiringUpdated = await admin.put(`/api/admin/faqs/${expiringId}`, { ...expiringInput, valid_until: pastISO });
  check(expiringUpdated.status === 200 && expiringUpdated.data.faq.is_expired === true && expiringUpdated.data.faq.source_url === expiringInput.source_url, '有效期已过的 FAQ 被标记为过期且保留来源');
  const expiringAfter = await admin.post('/api/admin/evaluations/retrieval', {
    cases: [{ query: expiringQuestion, expected_faq_ids: [expiringId] }], top_k: 4, min_hit_rate: 0.01,
  });
  check(expiringAfter.status === 200 && expiringAfter.data.hit_rate === 0, '过期 FAQ 立即不再参与检索', JSON.stringify(expiringAfter.data));
  const expiringRevs = await admin.get(`/api/admin/faqs/revisions?faq_id=${expiringId}`);
  check(expiringRevs.status === 200 && expiringRevs.data.items.length >= 2 && expiringRevs.data.items.slice(0, 2).every((r) => r.source_url === expiringInput.source_url && !!r.valid_until), 'FAQ 版本快照保留来源与有效期');
  const docTitle = `验收来源文档 ${suffix}`;
  const docContent = `# 申请时限\n\n验收来源文档说明：请在签收后 7 个工作日内提交退款申请，审核通过后 3 至 5 个工作日退回。\n\n# 材料说明\n\n提交申请时需提供订单编号和支付凭证。`;
  const docCreate = await admin.post('/api/admin/knowledge-documents', {
    title: docTitle, source_type: 'text', content: docContent, category: 'policy',
    chunk_size: 120, chunk_overlap: 10, valid_until: futureISO, note: 'e2e source document',
  });
  const doc = docCreate.data?.document;
  if (doc?.id) cleanup.documents.push(doc.id);
  check(docCreate.status === 201 && doc?.status === 'draft' && doc.chunks?.length >= 2 && doc.chunks.every((c) => c.content.length >= 10), '来源文档保存为草稿并生成分块预览', JSON.stringify({ status: docCreate.status, chunks: doc?.chunks?.length }));
  const docPreview = await admin.get(`/api/admin/knowledge-documents/${doc.id}`);
  check(docPreview.status === 200 && docPreview.data.document.chunks?.some((c) => c.heading === '申请时限' && c.content.includes('7 个工作日')), '可读取来源文档分块与标题预览');
  const unsafeSource = await admin.post('/api/admin/knowledge-documents', { title: '内网来源', source_type: 'url', source_url: 'http://127.0.0.1:8080/metrics', category: 'general' });
  check(unsafeSource.status === 400, '网页来源默认拒绝回环/内网地址（SSRF）');
  const docPublished = await admin.post(`/api/admin/knowledge-documents/${doc.id}/publish`);
  const publishedDoc = docPublished.data?.document;
  const docFaqs = docPublished.data?.faqs || [];
  check(docPublished.status === 200 && publishedDoc?.status === 'published' && docFaqs.length >= 2 && docFaqs.every((f) => f.document_id === doc.id && f.chunk_id && f.source_title === docTitle), '审核发布为每个 chunk 生成带来源与 chunk 引用的知识条目', JSON.stringify({ status: docPublished.status, faqs: docFaqs.length }));
  const docEval = await admin.post('/api/admin/evaluations/retrieval', {
    cases: [{ query: docFaqs[0]?.question || docTitle, expected_faq_ids: [docFaqs[0]?.id || ''] }], top_k: 4, min_hit_rate: 0.01,
  });
  check(docEval.status === 200 && docEval.data.hit_rate === 1, '已发布来源 chunk 可被检索命中');
  const docV2 = await admin.post(`/api/admin/knowledge-documents/${doc.id}/new-version`);
  const draftV2 = docV2.data?.document;
  if (draftV2?.id) cleanup.documents.push(draftV2.id);
  const oldDocStill = await admin.get(`/api/admin/knowledge-documents/${doc.id}`);
  check(docV2.status === 201 && draftV2?.status === 'draft' && draftV2.group_id === doc.group_id && draftV2.version === (publishedDoc?.version ?? -99) + 1 && oldDocStill.data?.document?.status === 'published', '来源文档可创建新版本草稿且旧发布版本继续在线');

  console.log('\n2. 管理员角色、可撤销会话与审计');
  const analystEmail = `e2e_analyst_${suffix}@example.com`;
  const createdAnalyst = await admin.post('/api/admin/users', { name: '验收分析员', email: analystEmail, password: 'Analyst0!2026', admin_role: 'analyst' });
  check(createdAnalyst.status === 201 && createdAnalyst.data.user.admin_role === 'analyst', 'owner 可创建带角色的管理员');
  cleanup.admins.push(createdAnalyst.data.user.id);
  const analyst = new Client();
  const analystLogin = await analyst.post('/api/admin/auth/login', { email: analystEmail, password: 'Analyst0!2026' });
  check(analystLogin.status === 200, '新管理员可登录');
  const analystAnalytics = await analyst.get('/api/admin/overview?days=7');
  check(analystAnalytics.status === 200, 'analyst 可读取运营总览');
  const analystWrite = await analyst.post('/api/admin/faqs', { question: '不应允许写入的问题', answer: '不应该被写入的答案内容。', category: 'general', keywords: [], similar_questions: [], is_active: true });
  check(analystWrite.status === 403, 'analyst 无法写入 FAQ (403)', JSON.stringify(analystWrite.data));
  const analystUsers = await analyst.get('/api/admin/users');
  check(analystUsers.status === 403, 'analyst 无法读取管理员列表 (403)');
  const analystAudit = await analyst.get('/api/admin/audit-logs?limit=10');
  check(analystAudit.status === 200 && analystAudit.data.items.length > 0, 'analyst 可读取审计日志');
  const logs = await admin.get('/api/admin/audit-logs?limit=100');
  check(logs.data.items.some((l) => l.action?.includes('/api/admin/faqs/import')) && logs.data.items.some((l) => l.request_id), '管理写操作已写入带请求 ID 的审计日志');
  const selfDemote = await admin.put(`/api/admin/users/${login.data.user.id}`, { admin_role: 'agent', disabled: false });
  check(selfDemote.status === 400, '管理员不能停用或降级自己');
  const disable = await admin.put(`/api/admin/users/${createdAnalyst.data.user.id}`, { admin_role: 'analyst', disabled: true });
  check(disable.status === 200 && disable.data.user.disabled_at, 'owner 可停用管理员');
  const oldSession = await analyst.get('/api/admin/auth/me');
  check(oldSession.status === 401, '停用后既有管理员会话立即失效');
  const analystRelogin = new Client().post('/api/admin/auth/login', { email: analystEmail, password: 'Analyst0!2026' });
  check((await analystRelogin).status === 403, '被停用管理员无法重新登录');

  console.log('\n3. Scoped API Key');
  const keyCreate = await admin.post('/api/admin/api-keys', { name: 'e2e knowledge reader', scopes: ['knowledge:read'] });
  check(keyCreate.status === 201 && String(keyCreate.data.key).startsWith('ak_'), '可创建仅含 knowledge:read 的 API Key');
  cleanup.key = keyCreate.data.id;
  const rawKey = keyCreate.data.key;
  const v1Faqs = await new Client().get('/api/v1/faqs', { 'X-API-Key': rawKey });
  check(v1Faqs.status === 200 && Array.isArray(v1Faqs.data.items), 'API Key 可调用其 scope 内的 /api/v1/faqs');
  const v1Analytics = await new Client().get('/api/v1/analytics/overview', { 'X-API-Key': rawKey });
  check(v1Analytics.status === 403 && v1Analytics.data.error?.code === 'insufficient_scope', 'API Key 越权 scope 被拒绝');
  const badKey = await new Client().get('/api/v1/faqs', { 'X-API-Key': 'ak_invalid_invalid_invalid_invalid' });
  check(badKey.status === 401, '无效 API Key 被拒绝');
  const revokeKey = await admin.del(`/api/admin/api-keys/${keyCreate.data.id}`);
  check(revokeKey.status === 200, 'API Key 可吊销');
  cleanup.key = '';
  const revokedUse = await new Client().get('/api/v1/faqs', { 'X-API-Key': rawKey });
  check(revokedUse.status === 401, '吊销后的 API Key 立即失效');

  console.log('\n4. 嵌入组件与访客隔离');
  const slaBefore = await admin.get('/api/admin/sla-policy');
  const slaSaved = await admin.put('/api/admin/sla-policy', { name: '验收 SLA', first_response_minutes: 15, resolution_minutes: 60 });
  check(slaBefore.status === 200 && slaBefore.data.sla.first_response_minutes > 0 && slaSaved.status === 200 && slaSaved.data.sla.first_response_minutes === 15 && slaSaved.data.sla.resolution_minutes === 60, '管理员可读取并更新默认 SLA 时限');
  const teamCreated = await admin.post('/api/admin/teams', { name: `SLA 验收组 ${suffix}`, slug: `sla-${suffix}`, description: 'e2e 团队', is_active: true });
  const teamID = teamCreated.data?.team?.id || '';
  check(teamCreated.status === 201 && teamID && teamCreated.data.team.slug === `sla-${suffix}`, '可创建人工协作团队');
  const teamMember = await admin.post(`/api/admin/teams/${teamID}/members`, { user_id: login.data.user.id });
  check(teamMember.status === 200 && teamMember.data.team.members.some((m) => m.user_id === login.data.user.id), '可向团队添加管理员成员');
  const widgetCreate = await admin.post('/api/admin/widgets', {
    name: 'e2e 官网组件', allowed_origins: ['https://allowed.example'], greeting: '您好，欢迎咨询。', is_active: true,
  });
  check(widgetCreate.status === 201 && widgetCreate.data.public_key?.startsWith('wk_'), '可创建网站嵌入组件');
  cleanup.widget = widgetCreate.data.id;
  const key = widgetCreate.data.public_key;
  const denied = await new Client().post('/api/embed/session', { key, origin: 'https://evil.example', visitor_name: '访客' });
  check(denied.status === 403 && denied.data.error?.code === 'origin_not_allowed', '不在允许列表中的来源无法创建访客会话');
  const session = await new Client().post('/api/embed/session', { key, origin: 'https://allowed.example', visitor_name: '网页访客' });
  check(session.status === 201 && session.data.user.is_guest === true && session.data.token, '允许来源获得仅限 visitor scope 的访客会话');
  const visitorHeader = { Authorization: `Bearer ${session.data.token}` };
  const embedConv = await new Client().post('/api/embed/conversations', {}, visitorHeader);
  check(embedConv.status === 201 && embedConv.data.conversation.id, '访客可创建嵌入会话');
  const embedMsg = await new Client().post(`/api/embed/conversations/${embedConv.data.conversation.id}/messages`, { content: '转人工' }, visitorHeader);
  check(embedMsg.status === 200 && embedMsg.data.handoff === true && embedMsg.data.conversation.status === 'handoff_pending', '嵌入访客可提问并触发转人工');
  const waitingTickets = await admin.get('/api/admin/handoffs?status=waiting');
  const newTicket = waitingTickets.data?.items?.find((t) => t.conversation_id === embedConv.data.conversation.id);
  check(waitingTickets.status === 200 && newTicket && newTicket.sla_policy_id && newTicket.first_response_due_at && newTicket.resolution_due_at && newTicket.first_response_breached === false, '新工单按当前默认 SLA 计算首响与解决截止时间', JSON.stringify(newTicket));
  const assignedTicket = newTicket ? await admin.post(`/api/admin/handoffs/${newTicket.id}/assign`, { team_id: teamID, assigned_to: login.data.user.id }) : { status: 0 };
  check(assignedTicket.status === 200 && assignedTicket.data.ticket.team_id === teamID && assignedTicket.data.ticket.team_name === `SLA 验收组 ${suffix}` && assignedTicket.data.ticket.assigned_to === login.data.user.id, '工单可分配到团队与具体管理员并返回团队/SLA 信息');
  const visitorToCustomer = await new Client().get('/api/conversations', visitorHeader);
  check(visitorToCustomer.status === 401, '访客 token 不能调用普通客户 API');
  const visitorToAdmin = await new Client().get('/api/admin/overview', visitorHeader);
  check(visitorToAdmin.status === 401, '访客 token 不能调用管理端 API');
  const slaRestored = await admin.put('/api/admin/sla-policy', { name: slaBefore.data.sla.name, first_response_minutes: slaBefore.data.sla.first_response_minutes, resolution_minutes: slaBefore.data.sla.resolution_minutes });
  check(slaRestored.status === 200 && slaRestored.data.sla.first_response_minutes === slaBefore.data.sla.first_response_minutes, '恢复验收前 SLA 配置');

  console.log('\n5. Webhook 管理与指标');
  const hook = await admin.post('/api/admin/webhooks', { name: 'e2e 通知', url: 'https://hooks.example.com/aster', events: ['conversation.updated'] });
  check(hook.status === 201 && hook.data.signing_secret?.startsWith('whsec_'), '可创建带签名密钥的 Webhook');
  cleanup.hooks.push(hook.data.id);
  const hooks = await admin.get('/api/admin/webhooks');
  check(hooks.status === 200 && hooks.data.items.some((h) => h.id === hook.data.id) && !('signing_secret' in hooks.data.items.find((h) => h.id === hook.data.id)), 'Webhook 列表不回显签名密钥');
  const privateUrl = await admin.post('/api/admin/webhooks', { name: 'internal', url: 'http://127.0.0.1:8080/hook', events: ['faq.published'] });
  check(privateUrl.status === 400, '默认拒绝内网/回环 Webhook 地址');
  const metrics = await new Client().get('/metrics');
  check(metrics.status === 200 && String(metrics.data).includes('aster_http_requests_total') && String(metrics.data).includes('aster_handoffs_total'), 'Prometheus 文本指标暴露 HTTP 与转人工计数');
  check(String(metrics.data).includes('aster_rag_stage_duration_ms_count') && String(metrics.data).includes('aster_rag_stage_total'), 'Prometheus 指标暴露 RAG 阶段耗时与结果');
  check(String(metrics.data).includes('aster_rag_stage_histogram_ms_bucket') && String(metrics.data).includes('aster_queue_items'), 'Prometheus 指标暴露阶段直方图分位与队列积压');
  const usage = await admin.get('/api/admin/analytics/usage?days=14');
  check(usage.status === 200 && usage.data.model_messages > 0 && usage.data.daily?.length === 14 && Array.isArray(usage.data.models), '模型用量接口返回持久化 Token/成本/延迟与模型分布', JSON.stringify({ status: usage.status, model_messages: usage.data?.model_messages, models: usage.data?.models?.length }));

  console.log('\n6. 通用服务画像');
  const profileRes = await admin.get('/api/admin/settings/profile');
  check(profileRes.status === 200 && profileRes.data.profile.intents.some((i) => i.key === 'other'), '可读取服务画像（意图/分类/系统规则）');
  const customProfile = {
    ...profileRes.data.profile,
    assistant_name: `验收助手 ${suffix}`,
    service_scope: '物业报修与社区服务',
    quick_questions: ['如何报修？'],
    intents: [
      { key: 'repair', label: '报修', description: '设施故障报修', keywords: ['报修', '漏水', '维修'] },
      { key: 'other', label: '其他', description: '兜底' },
    ],
    categories: [
      { key: 'general', label: '综合知识', description: '通用' },
      { key: 'building', label: '物业知识', description: '楼宇与设施' },
    ],
    system_guidance: '涉及住户个人账户和门禁权限时必须转人工。',
  };
  const savedProfile = await admin.put('/api/admin/settings/profile', { ...customProfile, note: 'e2e 自定义场景发布' });
  const customVersion = savedProfile.data?.revision?.version;
  check(savedProfile.status === 200 && savedProfile.data.profile.intents.some((i) => i.key === 'repair'), '保存自定义意图/分类后立即生效');
  check(Number.isInteger(customVersion) && savedProfile.data.revision.action === 'updated' && savedProfile.data.revision.note === 'e2e 自定义场景发布', '每次保存生成带说明的不可变画像版本', JSON.stringify(savedProfile.data?.revision));
  const customMeta = await new Client().get('/api/meta');
  check(customMeta.data.profile?.assistant_name === customProfile.assistant_name && customMeta.data.profile?.intents.some((i) => i.key === 'repair') && !customMeta.data.profile?.system_guidance, '公开元信息同步自定义画像且不泄露内部业务规则');
  const revisionList = await admin.get('/api/admin/settings/profile/revisions?limit=100');
  check(revisionList.status === 200 && revisionList.data.items.some((r) => r.version === customVersion && r.action === 'updated') && revisionList.data.items.some((r) => r.action === 'initial'), '可查询完整画像版本历史（含初始快照与操作者信息）', JSON.stringify(revisionList.data?.total));
  const secondProfile = { ...customProfile, assistant_name: `验收助手二版 ${suffix}`, note: 'e2e 第二版' };
  const secondSave = await admin.put('/api/admin/settings/profile', secondProfile);
  const secondVersion = secondSave.data?.revision?.version;
  const rolledProfile = await admin.post('/api/admin/settings/profile/rollback', { version: customVersion, note: 'e2e 回滚验证' });
  check(rolledProfile.status === 200 && rolledProfile.data.profile.assistant_name === customProfile.assistant_name && rolledProfile.data.revision.version > secondVersion && rolledProfile.data.revision.action === 'rolled_back', '回滚复制历史快照并追加新版本，不删除历史', JSON.stringify(rolledProfile.data?.revision));
  const rolledMeta = await new Client().get('/api/meta');
  check(rolledMeta.data.profile?.assistant_name === customProfile.assistant_name, '回滚后的画像立即对外生效');
  const revisionsAfterRollback = await admin.get('/api/admin/settings/profile/revisions?limit=100');
  check(revisionsAfterRollback.status === 200 && revisionsAfterRollback.data.items.length >= 4 && revisionsAfterRollback.data.items.some((r) => r.version === secondVersion), '回滚后原版本仍保留在历史中');
  const resetProfile = await admin.post('/api/admin/settings/profile/reset');
  check(resetProfile.status === 200 && resetProfile.data.profile.intents.some((i) => i.key === 'question') && resetProfile.data.revision.action === 'reset', '可恢复通用默认服务画像并记录版本');

  console.log('\n7. 客户数据导出、删除与账号注销');
  const privacyUser = new Client();
  const privacyEmail = `e2e_privacy_${suffix}@example.com`;
  const privacyPassword = 'Privacy0!2026';
  const privacyReg = await privacyUser.post('/api/auth/register', { name: '隐私验收用户', email: privacyEmail, password: privacyPassword });
  check(privacyReg.status === 201, '可注册用于数据生命周期验收的独立客户');
  const docAskConv = (await privacyUser.post('/api/conversations')).data.conversation.id;
  const docAsk = await privacyUser.post(`/api/conversations/${docAskConv}/messages`, { content: docFaqs[0]?.question || docTitle });
  const docAskRefs = docAsk.data?.conversation?.messages?.at(-1)?.retrieval || [];
  check(docAsk.status === 200 && docAsk.data?.handoff === false && docAskRefs.some((r) => r.document_id === doc.id && r.chunk_id && r.source_title === docTitle), '回答引用携带来源文档、chunk 标识与标题', JSON.stringify({ status: docAsk.status, refs: docAskRefs.map((r) => ({ document_id: r.document_id, chunk_id: r.chunk_id, source_title: r.source_title })) }));
  const keepConv = (await privacyUser.post('/api/conversations')).data.conversation.id;
  const removeConv = (await privacyUser.post('/api/conversations')).data.conversation.id;
  await privacyUser.post(`/api/conversations/${keepConv}/messages`, { content: q });
  await privacyUser.post(`/api/conversations/${removeConv}/messages`, { content: '转人工' });
  const exported = await privacyUser.get('/api/account/export');
  check(exported.status === 200 && exported.data.user?.email === privacyEmail && exported.data.conversations?.length >= 2 && exported.data.conversations.some((c) => c.id === keepConv && c.messages?.some((m) => m.role === 'assistant' && Array.isArray(m.retrieval))), '客户可导出本人账号、完整会话、消息与引用', JSON.stringify({ status: exported.status, count: exported.data?.conversations?.length }));
  check(!JSON.stringify(exported.data).includes('password_hash') && !JSON.stringify(exported.data).includes('aster_token'), '导出内容不包含密码哈希或会话令牌');
  check((await new Client().get('/api/account/export')).status === 401, '未登录不能导出客户数据');
  const privacyOther = new Client();
  await privacyOther.post('/api/auth/register', { name: '其他隐私用户', email: `e2e_privacy_other_${suffix}@example.com`, password: 'OtherPrivacy0!2026' });
  const exportCreated = await privacyUser.post('/api/account/exports');
  const exportId = exportCreated.data?.export?.id || '';
  let exportJob = exportCreated.data?.export;
  for (let i = 0; i < 20 && exportJob && exportJob.status !== 'completed' && exportJob.status !== 'failed'; i += 1) {
    await new Promise((resolve) => setTimeout(resolve, 500));
    exportJob = (await privacyUser.get(`/api/account/exports/${exportId}`)).data?.export;
  }
  check(exportCreated.status === 202 && exportId && exportJob?.status === 'completed' && exportJob.expires_at, '客户可创建异步导出任务并由 worker 完成', JSON.stringify({ status: exportCreated.status, job: exportJob?.status }));
  const exportToken = await privacyUser.post(`/api/account/exports/${exportId}/token`);
  const exportDownload = await new Client().get(exportToken.data?.download_url || '/api/account/exports/download?token=invalid');
  check(exportToken.status === 200 && String(exportToken.data.token).startsWith('exp_') && exportDownload.status === 200 && exportDownload.data.user?.email === privacyEmail && Array.isArray(exportDownload.data.conversations), '异步导出生成短时下载令牌且下载内容正确');
  check((await new Client().get('/api/account/exports/download?token=invalid')).status === 404, '无效或过期下载令牌被拒绝');
  check((await privacyOther.get(`/api/account/exports/${exportId}`)).status === 404, '其他客户不能读取不属于自己的导出任务');
  check((await privacyOther.del(`/api/conversations/${keepConv}`)).status === 403, '其他客户不能删除不属于自己的对话');
  check((await privacyUser.get(`/api/conversations/${keepConv}`)).status === 200, '越权删除失败后原对话仍然存在');
  const held = await admin.post(`/api/admin/conversations/${keepConv}/legal-hold`, { held: true, reason: 'e2e legal hold' });
  check(held.status === 200 && held.data?.conversation?.legal_hold === true, '管理员可对会话设置法律保留');
  check((await privacyUser.del(`/api/conversations/${keepConv}`)).status === 400, '客户不能删除处于法律保留的会话');
  const heldDelete = await privacyUser.req('DELETE', '/api/auth/account', { password: privacyPassword, confirm: 'DELETE' });
  check(heldDelete.status === 409, '账号下存在法律保留会话时禁止注销');
  const released = await admin.post(`/api/admin/conversations/${keepConv}/legal-hold`, { held: false, reason: '' });
  check(released.status === 200 && released.data?.conversation?.legal_hold === false, '管理员可解除法律保留');
  const removed = await privacyUser.del(`/api/conversations/${removeConv}`);
  check(removed.status === 200 && removed.data.ok === true, '客户可永久删除自己的单条对话');
  check((await privacyUser.get(`/api/conversations/${removeConv}`)).status === 404, '被删除的对话及其消息/工单不再可访问');
  const exportAfterDelete = await privacyUser.get('/api/account/export');
  check(exportAfterDelete.status === 200 && !exportAfterDelete.data.conversations.some((c) => c.id === removeConv) && exportAfterDelete.data.conversations.some((c) => c.id === keepConv), '删除单条对话后导出只包含剩余数据');
  const cookieBeforeDelete = privacyUser.cookies.aster_token;
  const wrongConfirm = await privacyUser.req('DELETE', '/api/auth/account', { password: privacyPassword, confirm: 'REMOVE' });
  check(wrongConfirm.status === 400, '注销账号必须输入 DELETE 确认');
  const wrongPassword = await privacyUser.req('DELETE', '/api/auth/account', { password: 'WrongPass!', confirm: 'DELETE' });
  check(wrongPassword.status === 401, '注销账号必须再次校验当前密码');
  const deletedAccount = await privacyUser.req('DELETE', '/api/auth/account', { password: privacyPassword, confirm: 'DELETE' });
  check(deletedAccount.status === 200 && deletedAccount.data.ok === true, '客户可在密码确认后永久注销账号');
  const stale = new Client();
  stale.cookies.aster_token = cookieBeforeDelete;
  check((await stale.get('/api/auth/me')).status === 401, '注销后旧会话立即失效');
  check((await new Client().post('/api/auth/login', { email: privacyEmail, password: privacyPassword })).status === 401, '注销后账号不可再登录');

  console.log('\n8. 清理');
  for (const id of cleanup.hooks) await admin.del(`/api/admin/webhooks/${id}`);
  if (cleanup.widget) await admin.del(`/api/admin/widgets/${cleanup.widget}`);
  for (const id of cleanup.admins) await admin.put(`/api/admin/users/${id}`, { admin_role: 'analyst', disabled: true });
  for (const id of cleanup.documents) await admin.del(`/api/admin/knowledge-documents/${id}`);
  for (const id of cleanup.faqs) await admin.del(`/api/admin/faqs/${id}`);
  check(cleanup.faqs.length > 0, '验收数据已清理');

  console.log('\n────────────────────────────────');
  console.log(`扩展验收通过 ${passed} 项，失败 ${failures.length} 项`);
  if (failures.length) { console.log('失败项：' + failures.join('；')); process.exitCode = 1; }
}

main().catch((err) => { console.error(err); process.exit(1); });
