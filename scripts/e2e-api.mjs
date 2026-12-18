#!/usr/bin/env node
/**
 * Aster AI Helpdesk — 核心 API 端到端验收
 * 用法：node --env-file=.env scripts/e2e-api.mjs [baseURL]
 * 需要 ADMIN_EMAIL / ADMIN_PASSWORD；会写入并清理验收 FAQ，不要对生产库运行。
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
  hasCookie(name) { return Boolean(this.cookies[name]); }
}

async function main() {
  console.log(`\n▶ Aster AI Helpdesk API E2E @ ${BASE}\n`);
  const suffix = Date.now();
  const faqQuestion = `验收专用：如何申请服务 ${suffix}？`;
  const faqAnswer = '验收答案：请在服务页面填写信息并提交申请，通常会在 3 个工作日内处理。办理时通常需要准备身份证明和联系方式。';
  let faqId = '';

  console.log('1. 健康检查、通用服务画像与匿名访问边界');
  const anon = new Client();
  const health = await anon.get('/api/health');
  check(health.status === 200 && health.data.checks.postgres === 'ok' && health.data.checks.redis === 'ok' && health.data.checks.qdrant === 'ok', 'PostgreSQL / Redis / Qdrant 均可用', JSON.stringify(health.data));
  const meta = await anon.get('/api/meta');
  check(meta.status === 200 && meta.data.profile?.assistant_name && meta.data.profile?.welcome_message, '元信息返回可配置服务画像', JSON.stringify(meta.data?.profile));
  check(meta.data.profile?.intents?.some((i) => i.key === 'other') && meta.data.profile?.categories?.some((c) => c.key === 'general'), '意图包含 other、分类包含 general 兜底');
  check((await anon.post('/api/conversations')).status === 401, '未登录不能创建普通客户会话');

  console.log('\n2. 管理员与知识准备');
  const admin = new Client();
  const adminLogin = await admin.post('/api/admin/auth/login', { email: ADMIN_EMAIL, password: ADMIN_PASSWORD });
  check(adminLogin.status === 200 && adminLogin.data.user.role === 'admin' && admin.hasCookie('aster_admin_token'), '管理员独立入口登录');
  check(adminLogin.data.user.permissions?.includes('settings:manage'), '管理员响应包含服务配置权限');
  const faqCreate = await admin.post('/api/admin/faqs', {
    question: faqQuestion, answer: faqAnswer, category: 'guide', keywords: ['验收', '申请服务'], similar_questions: ['怎么申请服务'], is_active: true,
  });
  faqId = faqCreate.data?.faq?.id || '';
  check(faqCreate.status === 201 && faqId && faqCreate.data.faq.version === 1, '管理员创建自定义知识（分类由服务画像配置驱动）', JSON.stringify(faqCreate.data));
  const evalRes = await admin.post('/api/admin/evaluations/retrieval', { cases: [{ query: faqQuestion, expected_faq_ids: [faqId] }], top_k: 4, min_hit_rate: 0.8 });
  check(evalRes.status === 200 && evalRes.data.hit_rate === 1, '检索评测可按期望 FAQ 计算 Hit@K', JSON.stringify(evalRes.data));

  console.log('\n3. 客户注册、问答、引用与超出范围转人工');
  const user = new Client();
  const userEmail = `e2e_user_${suffix}@example.com`;
  const reg = await user.post('/api/auth/register', { name: '验收用户', email: userEmail, password: 'Passw0rd!2026' });
  check(reg.status === 201 && reg.data.user.is_guest === false && user.hasCookie('aster_token'), '客户注册并建立可撤销会话');
  const created = await user.post('/api/conversations');
  check(created.status === 201, '客户创建会话');
  const convId = created.data.conversation.id;
  let r = await user.post(`/api/conversations/${convId}/messages`, { content: faqQuestion });
  check(r.status === 200 && r.data.handoff === false && r.data.conversation.status === 'active', '基于已发布通用知识回答（不转人工）', JSON.stringify({ status: r.status, handoff: r.data?.handoff, reason: r.data?.handoff_reason }));
  const msgs = r.data.conversation.messages || [];
  const answerMsg = msgs.at(-1);
  check(answerMsg?.role === 'assistant' && String(answerMsg?.content || '').length >= 8, '回答包含可读内容');
  const refs = answerMsg?.retrieval || [];
  check(refs.some((x) => x.faq_id === faqId) && refs.every((x) => Number(x.version) >= 1 && typeof x.answer_excerpt === 'string' && x.answer_excerpt.length > 0), '引用携带 FAQ ID、版本与答案原文片段', JSON.stringify(refs));
  const intent = r.data.conversation.intent;
  check(typeof intent === 'string' && intent.length > 0, '会话记录配置化的意图 key', intent);

  r = await user.post(`/api/conversations/${convId}/messages`, { content: '那办理时通常要准备哪些材料？' });
  check(r.status === 200 && r.data.handoff === false, '多轮追问保持上下文并基于同一知识回答');
  r = await user.post(`/api/conversations/${convId}/messages`, { content: '帮我写一首关于月亮的诗' });
  check(r.status === 200 && r.data.handoff === true && r.data.handoff_reason === 'out_of_scope' && r.data.conversation.status === 'handoff_pending', '知识范围之外自动转人工', JSON.stringify({ handoff: r.data?.handoff, reason: r.data?.handoff_reason }));
  const ticketId = r.data.conversation.ticket?.id;
  check(Boolean(ticketId) && r.data.conversation.ticket.status === 'waiting', '转人工创建等待中的工单');

  console.log('\n4. 人工接管、回复、结束与评价');
  const queue = await admin.get('/api/admin/handoffs?status=waiting');
  check(queue.status === 200 && queue.data.items.some((t) => t.id === ticketId), '人工队列可见新工单');
  const claim = await admin.post(`/api/admin/handoffs/${ticketId}/claim`);
  check(claim.status === 200 && claim.data.ticket.status === 'active' && claim.data.ticket.assigned_to, '客服接入工单');
  const reply = await admin.post(`/api/admin/handoffs/${ticketId}/messages`, { content: '您好，已收到您的反馈，我们正在为您核实。' });
  check(reply.status === 200 && reply.data.message.role === 'agent', '人工发送回复');
  let detail = await user.get(`/api/conversations/${convId}`);
  check(detail.data.conversation.status === 'human' && detail.data.conversation.messages.some((m) => m.role === 'agent' && m.content.includes('正在为您核实')), '客户看到人工状态与回复');
  r = await user.post(`/api/conversations/${convId}/messages`, { content: '好的，谢谢。' });
  check(r.status === 200 && r.data.handoff === true && r.data.conversation.messages.at(-1).role === 'user', '人工服务期间消息直通，不触发 AI');
  const resolved = await admin.post(`/api/admin/handoffs/${ticketId}/resolve`);
  check(resolved.status === 200 && resolved.data.ticket.status === 'resolved', '客服结束工单');
  detail = await user.get(`/api/conversations/${convId}`);
  check(detail.data.conversation.status === 'resolved' && detail.data.conversation.messages.at(-1).role === 'system', '客户看到会话结束与系统提示');
  check((await user.post(`/api/conversations/${convId}/rating`, { score: 4, comment: '人工响应及时。' })).status === 200, '提交满意度评分');
  const rateAgain = await user.post(`/api/conversations/${convId}/rating`, { score: 5, comment: '已更新为五星。' });
  check(rateAgain.status === 200 && rateAgain.data.conversation.rating.score === 5, '同一会话可更新评分');
  check((await user.post(`/api/conversations/${convId}/rating`, { score: 9 })).status === 400, '非法评分被拒绝');
  const history = await user.get('/api/conversations?limit=10');
  check(history.status === 200 && history.data.items.some((c) => c.id === convId && c.rating_score === 5), '历史对话包含会话与评分');

  console.log('\n5. 数据隔离与管理端分析');
  const other = new Client();
  await other.post('/api/auth/register', { name: '其他用户', email: `e2e_other_${suffix}@example.com`, password: 'Passw0rd!2026' });
  check((await other.get(`/api/conversations/${convId}`)).status === 403, '其他客户无法访问他人会话');
  const overview = await admin.get('/api/admin/overview?days=14');
  check(overview.status === 200 && overview.data.totals.conversations >= 1 && Array.isArray(overview.data.intent_distribution), '运营总览返回对话、趋势和动态意图分布');
  const adminDetail = await admin.get(`/api/admin/conversations/${convId}`);
  check(adminDetail.status === 200 && adminDetail.data.user?.email === userEmail, '管理端可查看会话详情与用户');
  const finalIntent = adminDetail.data.conversation.intent;
  const filtered = await admin.get(`/api/admin/conversations?intent=${encodeURIComponent(finalIntent)}&rating=good&page_size=100`);
  check(filtered.status === 200 && filtered.data.items.some((c) => c.id === convId), '管理端可按配置意图 key 与评分筛选');
  const satisfaction = await admin.get('/api/admin/analytics/satisfaction?days=30');
  check(satisfaction.status === 200 && satisfaction.data.rating_count >= 1 && satisfaction.data.by_intent.some((x) => x.intent === finalIntent), '满意度分析包含动态意图维度');

  console.log('\n6. 知识更新、版本与评测');
  const update = await admin.put(`/api/admin/faqs/${faqId}`, {
    question: faqQuestion, answer: `${faqAnswer} 更新说明：如页面无法提交，请刷新后重试或联系人工客服。`, category: 'guide', keywords: ['验收', '申请服务'], similar_questions: ['怎么申请服务'], is_active: true,
  });
  check(update.status === 200 && update.data.faq.version === 2, '更新 FAQ 产生新版本');
  const revs = await admin.get(`/api/admin/faqs/revisions?faq_id=${faqId}`);
  check(revs.status === 200 && revs.data.items.length >= 2, '版本历史可查询');
  const reindex = await admin.post('/api/admin/faqs/reindex');
  check(reindex.status === 200 && reindex.data.indexed >= 1, '向量索引可重建');

  console.log('\n7. 会话撤销、持久化与限流');
  const dup = await other.post('/api/auth/register', { name: '重复邮箱', email: userEmail, password: 'Passw0rd!2026' });
  check(dup.status === 409, '重复邮箱注册被拒绝');
  await user.post('/api/auth/logout');
  check((await user.get('/api/auth/me')).status === 401, '退出后旧会话令牌立即失效');
  const relogin = await user.post('/api/auth/login', { email: userEmail, password: 'Passw0rd!2026' });
  check(relogin.status === 200, '退出后可重新登录');
  check((await user.get('/api/conversations')).data.items.some((c) => c.id === convId), '重新登录后历史记录仍持久化');
  const rlConv = (await user.post('/api/conversations')).data.conversation.id;
  const handoff = await user.post(`/api/conversations/${rlConv}/messages`, { content: '转人工' });
  let limited = false, retryAfter = null;
  if (handoff.data?.handoff) {
    for (let i = 0; i < 40 && !limited; i += 5) {
      const batch = await Promise.all(Array.from({ length: 5 }, () => user.post(`/api/conversations/${rlConv}/messages`, { content: '补充一条留言' })));
      for (const resp of batch) if (resp.status === 429) { limited = true; retryAfter = resp.headers.get('retry-after'); break; }
    }
  }
  check(limited && !!retryAfter, '超过消息频率限制返回 429 与 Retry-After');

  if (faqId) await admin.del(`/api/admin/faqs/${faqId}`);
  console.log('\n────────────────────────────────');
  console.log(`引擎模式：${meta.data.llm_mode} | 通过 ${passed} 项，失败 ${failures.length} 项`);
  if (failures.length) { console.log('失败项：\n - ' + failures.join('\n - ')); process.exitCode = 1; }
  else console.log('全部核心 API 验收通过 ✅\n');
}

main().catch((err) => { console.error(err); process.exit(1); });
