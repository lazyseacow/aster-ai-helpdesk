#!/usr/bin/env node
/**
 * Aster 智能客服 — API 端到端验收脚本
 * 用法：node --env-file=.env scripts/e2e-api.mjs [baseURL]
 * 默认 baseURL: http://127.0.0.1:18088
 * 需要环境变量 ADMIN_EMAIL / ADMIN_PASSWORD（可用 --env-file 从 .env 读取）
 *
 * 断言语义按 /api/meta 的 llm_mode 自动切换：
 * - demo：内置演示引擎输出确定，内容断言严格比对固定文案；
 * - openai:*：真实大模型措辞会波动，内容断言改为结构化校验
 *   （已作答、未转人工、引用命中等），避免文案差异造成误报。
 */
const BASE = (process.argv[2] || process.env.API_BASE || 'http://127.0.0.1:18088').replace(/\/$/, '');
const ADMIN_EMAIL = process.env.ADMIN_EMAIL;
const ADMIN_PASSWORD = process.env.ADMIN_PASSWORD;
if (!ADMIN_EMAIL || !ADMIN_PASSWORD) {
  console.error('缺少 ADMIN_EMAIL 或 ADMIN_PASSWORD 环境变量；请先设置，或使用 node --env-file=.env scripts/e2e-api.mjs');
  process.exit(1);
}

let ENGINE_MODE = '';
const isDemoEngine = () => ENGINE_MODE.startsWith('demo');

let passed = 0;
const failures = [];
function check(cond, name, extra = '') {
  if (cond) {
    passed++;
    console.log(`  ✓ ${name}`);
  } else {
    failures.push(name);
    console.log(`  ✗ ${name} ${extra ? '— ' + extra : ''}`);
  }
}

class Client {
  constructor(name) { this.name = name; this.cookies = {}; }
  async req(method, path, body) {
    const headers = {};
    if (body !== undefined) headers['Content-Type'] = 'application/json';
    const cookie = Object.entries(this.cookies).map(([k, v]) => `${k}=${v}`).join('; ');
    if (cookie) headers.Cookie = cookie;
    const res = await fetch(BASE + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
    const setCookies = typeof res.headers.getSetCookie === 'function' ? res.headers.getSetCookie() : [];
    for (const c of setCookies) {
      const pair = c.split(';')[0];
      const eq = pair.indexOf('=');
      if (eq <= 0) continue;
      const name = pair.slice(0, eq);
      const value = pair.slice(eq + 1);
      // Two independent sessions can coexist in one browser: the customer cookie
      // (aster_token) and the admin console cookie (aster_admin_token).
      if (name !== 'aster_token' && name !== 'aster_admin_token') continue;
      if (!value) delete this.cookies[name];
      else this.cookies[name] = value;
    }
    const text = await res.text();
    let data = null;
    try { data = text ? JSON.parse(text) : null; } catch { data = text; }
    return { status: res.status, data, headers: res.headers };
  }
  hasCookie(name) { return Boolean(this.cookies[name]); }
  get(p) { return this.req('GET', p); }
  post(p, b = {}) { return this.req('POST', p, b); }
  put(p, b = {}) { return this.req('PUT', p, b); }
  del(p) { return this.req('DELETE', p); }
}

async function send(client, convId, content) {
  return client.post(`/api/conversations/${convId}/messages`, { content });
}

// 结构化断言工具：真实大模型回答的措辞不可预测，只校验可观察行为。
function lastAssistant(r) {
  const m = r?.data?.conversation?.messages?.at(-1);
  return m && m.role === 'assistant' ? m : null;
}
function lastAnswerText(r) {
  return String(lastAssistant(r)?.content || '').trim();
}

async function main() {
  console.log(`\n▶ Aster API E2E @ ${BASE}\n`);

  console.log('1. 健康检查与元信息');
  const anon = new Client('anon');
  const health = await anon.get('/api/health');
  check(health.status === 200 && health.data.status !== 'unhealthy', '健康检查返回 200');
  check(health.data.checks.postgres === 'ok' && health.data.checks.redis === 'ok' && health.data.checks.qdrant === 'ok', 'PostgreSQL / Redis / Qdrant 均可用', JSON.stringify(health.data.checks));
  const meta = await anon.get('/api/meta');
  check(meta.status === 200 && meta.data.app_name, '元信息接口可用', JSON.stringify(meta.data));
  ENGINE_MODE = String(meta.data.llm_mode || '');
  console.log(`  · 引擎：${ENGINE_MODE}（${isDemoEngine() ? '严格文案断言' : '结构化断言'}）`);

  // Asking questions requires a registered account: anonymous calls are
  // rejected and the implicit guest-session endpoint is disabled.
  const anonConv = await anon.post('/api/conversations');
  check(anonConv.status === 401, '未登录创建会话被拒绝（401）', JSON.stringify({ status: anonConv.status }));
  const anonGuest = await anon.post('/api/auth/guest');
  check(anonGuest.status === 403 && !anon.hasCookie('aster_token'), '游客会话入口已关闭（403）', JSON.stringify({ status: anonGuest.status, code: anonGuest.data?.error?.code }));

  console.log('\n2. 注册登录与多轮对话（退款 / 订单 / 技术支持 / 越界转人工）');
  const user = new Client('user');
  const userEmail = `e2e_u_${Date.now()}@example.com`;
  const userReg = await user.post('/api/auth/register', { name: '测试用户', email: userEmail, password: 'Passw0rd!2026' });
  check(userReg.status === 201 && userReg.data.user.is_guest === false && user.hasCookie('aster_token'), '注册正式账号并写入 HttpOnly Cookie');
  const created = await user.post('/api/conversations');
  check(created.status === 201, '创建会话');
  const convId = created.data.conversation.id;

  let r = await send(user, convId, '我昨天申请了退款，钱什么时候能到账？');
  check(r.status === 200 && r.data.conversation.intent === 'refund' && r.data.handoff === false, '意图识别：退款申请', JSON.stringify({ status: r.status, intent: r.data?.conversation?.intent, handoff: r.data?.handoff }));
  let msgs = r.data.conversation.messages;
  const refundMsg = msgs[1];
  const refundText = String(refundMsg?.content || '').trim();
  const refundCited = (refundMsg?.retrieval ?? []).map(x => String(x.question || ''));
  check(msgs.length === 2 && refundMsg?.role === 'assistant' && refundText.length >= 8 && (!isDemoEngine() || refundText.includes('工作日')), '基于 FAQ 生成退款到账回答');
  check(refundCited.length > 0 && (isDemoEngine() ? refundCited[0].includes('退款多久能到账') : refundCited.some(q => q.includes('退款'))), '回答附带知识库引用');
  check(r.data.conversation.title.includes('退款'), '会话标题自动生成');

  r = await send(user, convId, '那用银行卡呢？');
  check(r.status === 200 && r.data.conversation.intent === 'refund' && r.data.handoff === false, '多轮追问保持退款意图');
  msgs = r.data.conversation.messages;
  const bankText = String(msgs[msgs.length - 1]?.content || '');
  check(isDemoEngine()
    ? bankText.includes('银行卡') && bankText.includes('3–7')
    : /银行卡|储蓄卡|借记卡/.test(bankText) && /\d/.test(bankText), '多轮上下文生效：追问“那用银行卡呢”命中银行卡到账时效');

  r = await send(user, convId, '我的快递三天没更新了');
  check(r.status === 200 && r.data.conversation.intent === 'order_query' && r.data.handoff === false, '意图识别：订单查询（不被上文退款意图带偏）', JSON.stringify({ intent: r.data?.conversation?.intent }));
  msgs = r.data.conversation.messages;
  const logMsg = msgs[msgs.length - 1];
  const logText = String(logMsg?.content || '');
  const logCited = (logMsg?.retrieval ?? []).map(x => String(x.question || ''));
  check(/物流|快递/.test(logText) && (isDemoEngine() ? Boolean(logCited[0]?.includes('物流')) : logCited.some(q => /物流|快递|发货/.test(q))), '回答命中物流 FAQ');

  r = await send(user, convId, 'App 打开一直闪退怎么办？');
  check(r.status === 200 && r.data.conversation.intent === 'tech_support' && r.data.handoff === false, '意图识别：技术支持');
  msgs = r.data.conversation.messages;
  const crashMsg = msgs[msgs.length - 1];
  const crashText = String(crashMsg?.content || '');
  const crashCited = (crashMsg?.retrieval ?? []).map(x => String(x.question || ''));
  check(/闪退/.test(crashText) && (isDemoEngine() ? Boolean(crashCited[0]?.includes('闪退')) : crashCited.some(q => q.includes('闪退'))), '回答命中 App 闪退 FAQ');

  r = await send(user, convId, '帮我写一首关于月亮的诗');
  check(r.status === 200 && r.data.handoff === true && r.data.handoff_reason === 'out_of_scope', '超出知识库范围自动转人工', JSON.stringify({ handoff: r.data?.handoff, reason: r.data?.handoff_reason }));
  check(r.data.conversation.status === 'handoff_pending' && r.data.conversation.ticket?.status === 'waiting', '会话状态 handoff_pending，工单 waiting');
  const ticketId = r.data.conversation.ticket.id;
  check(r.data.conversation.messages.length === 10, '转人工保留全部上下文消息（10 条）');

  console.log('\n3. 人工客服接管、回复与结束');
  const admin = new Client('admin');
  // The admin console has its own sign-in endpoint and session cookie.
  const adminLoginAsCustomer = await admin.post('/api/auth/login', { email: ADMIN_EMAIL, password: ADMIN_PASSWORD });
  check(adminLoginAsCustomer.status === 401, '管理员账号不能从用户端登录', JSON.stringify({ status: adminLoginAsCustomer.status }));
  const login = await admin.post('/api/admin/auth/login', { email: ADMIN_EMAIL, password: ADMIN_PASSWORD });
  check(login.status === 200 && login.data.user.role === 'admin' && admin.hasCookie('aster_admin_token'), '管理员登录（独立会话）');
  const adminMe = await admin.get('/api/admin/auth/me');
  check(adminMe.status === 200 && adminMe.data.user.role === 'admin', '管理员会话 /api/admin/auth/me');

  // Cross-session isolation: a customer session must not open the admin API and
  // the admin session must not be usable as a customer session.
  const custToAdmin = await user.get('/api/admin/overview');
  check(custToAdmin.status === 401, '用户端会话不能访问管理端 API', JSON.stringify({ status: custToAdmin.status }));
  const adminToCustomer = await admin.get('/api/auth/me');
  check(adminToCustomer.status === 401, '管理端会话不能访问用户端 API', JSON.stringify({ status: adminToCustomer.status }));

  const list = await admin.get('/api/admin/handoffs?status=waiting');
  check(list.status === 200 && list.data.items.some(t => t.id === ticketId), '人工工单队列可见新工单');
  const claim = await admin.post(`/api/admin/handoffs/${ticketId}/claim`);
  check(claim.status === 200 && claim.data.ticket.status === 'active' && claim.data.ticket.assigned_to, '管理员接入工单');

  const agentMsg = '您好，我是人工客服小星。写诗不在我们的业务范围内，不过已经收到您的反馈，如有订单或退款问题随时告诉我。';
  const reply = await admin.post(`/api/admin/handoffs/${ticketId}/messages`, { content: agentMsg });
  check(reply.status === 200 && reply.data.message.role === 'agent' && reply.data.ticket.status === 'active', '人工客服发送回复');

  let detail = await user.get(`/api/conversations/${convId}`);
  check(detail.data.conversation.status === 'human', '用户端会话状态切换为人工服务中');
  check(detail.data.conversation.messages.some(m => m.role === 'agent' && m.content === agentMsg), '用户端可见人工客服回复');

  r = await send(user, convId, '谢谢，那可以再帮我查一下订单吗？');
  check(r.status === 200 && r.data.handoff === true && r.data.conversation.status === 'human', '人工接管期间用户消息不触发 AI 回复');
  msgs = r.data.conversation.messages;
  check(msgs[msgs.length - 1].role === 'user', '人工接管期间消息直接进入人工队列');

  const resolved = await admin.post(`/api/admin/handoffs/${ticketId}/resolve`);
  check(resolved.status === 200 && resolved.data.ticket.status === 'resolved', '管理员结束工单');
  detail = await user.get(`/api/conversations/${convId}`);
  check(detail.data.conversation.status === 'resolved' && detail.data.conversation.messages.at(-1).role === 'system', '用户端显示会话结束与系统提示');

  console.log('\n4. 满意度评分与用户历史');
  const rated = await user.post(`/api/conversations/${convId}/rating`, { score: 4, comment: '人工客服很耐心，响应也快。' });
  check(rated.status === 200 && rated.data.conversation.rating.score === 4, '提交满意度评分与评价');
  const ratedAgain = await user.post(`/api/conversations/${convId}/rating`, { score: 5, comment: '更新：问题已解决，改成五星。' });
  check(ratedAgain.status === 200 && ratedAgain.data.conversation.rating.score === 5, '同一会话可更新评分');
  const badRating = await user.post(`/api/conversations/${convId}/rating`, { score: 9 });
  check(badRating.status === 400, '非法评分被拒绝');

  const history = await user.get('/api/conversations?limit=10');
  check(history.status === 200 && history.data.items.some(c => c.id === convId && c.rating_score === 5), '用户端历史记录包含会话与评分');
  const summary = history.data.items.find(c => c.id === convId);
  check(summary.last_message && summary.message_count >= 12, '历史列表包含最后消息与消息数');

  const other = new Client('other');
  const otherReg = await other.post('/api/auth/register', { name: '其他用户', email: `e2e_o_${Date.now()}@example.com`, password: 'Passw0rd!2026' });
  check(otherReg.status === 201, '注册另一个客户账号（用于数据隔离验证）');
  const forbidden = await other.get(`/api/conversations/${convId}`);
  check(forbidden.status === 403, '其他用户无法访问他人会话（数据隔离）');

  console.log('\n5. 管理后台：总览、对话筛选、满意度分析');
  const overview = await admin.get('/api/admin/overview?days=14');
  check(overview.status === 200 && overview.data.trend.length === 14, '总览趋势返回 14 天数据');
  check(overview.data.totals.conversations >= 18 && overview.data.totals.rating_count >= 15, '总览统计包含对话与评分', JSON.stringify(overview.data.totals));
  check(overview.data.rating_distribution.length === 5 && overview.data.intent_distribution.length === 4, '评分分布与意图分布完整');

  const refundList = await admin.get('/api/admin/conversations?intent=refund&page=1&page_size=50');
  check(refundList.status === 200 && refundList.data.items.length > 0 && refundList.data.items.every(c => c.intent === 'refund'), '按意图 refund 筛选对话');
  const searchList = await admin.get('/api/admin/conversations?q=' + encodeURIComponent('月亮') + '&page_size=20');
  check(searchList.status === 200 && searchList.data.items.some(c => c.id === convId), '按关键词搜索完整对话内容');
  const goodList = await admin.get('/api/admin/conversations?rating=good&page_size=50');
  check(goodList.status === 200 && goodList.data.items.every(c => c.rating_score >= 4), '按好评（4–5 星）筛选');

  const adminDetail = await admin.get(`/api/admin/conversations/${convId}`);
  check(adminDetail.status === 200 && adminDetail.data.conversation.messages.length >= 12 && adminDetail.data.user, '管理员查看完整对话记录与用户信息');

  const sat = await admin.get('/api/admin/analytics/satisfaction?days=30');
  check(sat.status === 200 && sat.data.trend.length === 30 && sat.data.rating_count >= 15, '满意度分析：30 天趋势与评分汇总');
  check(sat.data.recent_comments.some(c => c.comment.includes('改成五星')), '满意度分析包含最新评价内容');
  check(sat.data.by_intent.length === 4 && sat.data.by_intent.some(i => i.ratings > 0), '满意度按意图维度统计');

  console.log('\n6. FAQ 知识库管理与向量索引实时更新');
  const faqCreate = await admin.post('/api/admin/faqs', {
    question: '如何修改会员绑定的手机号？',
    answer: '请进入「我的」→「设置」→「账号与安全」→「手机号」→「更换手机号」，通过原手机号验证码与新手机号验证码校验后即可完成换绑。如原手机号已停用，请转接人工客服处理。',
    category: 'general',
    keywords: ['换绑手机号', '修改手机号', '更换手机号', '会员手机号'],
    similar_questions: ['怎么换绑手机号？', '手机号不用了怎么修改？'],
  });
  check(faqCreate.status === 201 && faqCreate.data.indexed === true, '新增 FAQ 并写入向量库', JSON.stringify(faqCreate.data));
  const faqId = faqCreate.data.faq.id;

  const conv2 = await user.post('/api/conversations');
  const conv2Id = conv2.data.conversation.id;
  r = await send(user, conv2Id, '我想修改会员绑定的手机号');
  const faqMsg = r.data.conversation.messages.at(-1);
  const faqText = String(faqMsg?.content || '').trim();
  const faqCited = (faqMsg?.retrieval ?? []).map(x => String(x.question || ''));
  check(r.status === 200 && r.data.handoff === false && faqText.length >= 8 && (isDemoEngine() ? faqText.includes('更换手机号') : /手机号|换绑/.test(faqText)), '新增 FAQ 立即生效并命中语义检索');
  check((faqMsg?.retrieval ?? []).some(x => x.faq_id === faqId) || faqCited.some(q => q.includes('手机号')), '引用指向新建 FAQ');

  const faqUpdate = await admin.put(`/api/admin/faqs/${faqId}`, {
    question: '如何修改会员绑定的手机号？',
    answer: '【更新版】请进入「我的」→「设置」→「账号与安全」→「手机号」→「更换手机号」，完成双向验证码校验即可换绑；原手机号停用请转人工客服。',
    category: 'general',
    keywords: ['换绑手机号', '修改手机号', '更换手机号', '会员手机号'],
    similar_questions: ['怎么换绑手机号？', '手机号不用了怎么修改？'],
  });
  check(faqUpdate.status === 200 && faqUpdate.data.indexed === true, '更新 FAQ 并同步向量');
  r = await send(user, conv2Id, '那怎么换绑手机号呢？');
  const updatedMsg = r.data.conversation.messages.at(-1);
  const updatedText = String(updatedMsg?.content || '').trim();
  const updatedCited = (updatedMsg?.retrieval ?? []).some(x => x.faq_id === faqId);
  check(r.status === 200 && r.data.handoff === false && updatedText.length >= 8 && (isDemoEngine() ? updatedText.includes('【更新版】') : updatedCited), '更新后的 FAQ 立即生效');

  const faqDelete = await admin.del(`/api/admin/faqs/${faqId}`);
  check(faqDelete.status === 200, '删除 FAQ');
  const conv3 = await user.post('/api/conversations');
  r = await send(user, conv3.data.conversation.id, '我想修改会员绑定的手机号');
  check(r.status === 200 && r.data.handoff === true, '删除 FAQ 后该问题不再被回答并转人工', JSON.stringify({ handoff: r.data?.handoff, reason: r.data?.handoff_reason }));

  const reindex = await admin.post('/api/admin/faqs/reindex');
  check(reindex.status === 200 && reindex.data.indexed >= 20, '重建向量索引', JSON.stringify(reindex.data));

  console.log('\n7. 账号注册/登录与会话持久化');
  const mig = new Client('migrate');
  const email = `e2e_${Date.now()}@example.com`;
  const reg = await mig.post('/api/auth/register', { name: '测试用户', email, password: 'Passw0rd!2026' });
  check(reg.status === 201 && reg.data.user.is_guest === false && mig.hasCookie('aster_token'), '注册正式账号');
  const customerAsAdmin = new Client('customer-as-admin');
  const wrongDoor = await customerAsAdmin.post('/api/admin/auth/login', { email, password: 'Passw0rd!2026' });
  check(wrongDoor.status === 401 && !customerAsAdmin.hasCookie('aster_admin_token'), '普通用户账号不能从管理端登录', JSON.stringify({ status: wrongDoor.status }));
  const mc = await mig.post('/api/conversations');
  await send(mig, mc.data.conversation.id, '下单后多久发货？');
  const migHist = await mig.get('/api/conversations');
  check(migHist.data.items.some(c => c.id === mc.data.conversation.id), '新账号的会话进入历史列表');
  const dup = await other.post('/api/auth/register', { name: '重复', email, password: 'Passw0rd!2026' });
  check(dup.status === 409, '重复邮箱注册被拒绝');
  await mig.post('/api/auth/logout');
  const afterLogout = await mig.get('/api/auth/me');
  check(afterLogout.status === 401, '退出后旧会话失效（401）', JSON.stringify({ status: afterLogout.status }));
  const relogin = await mig.post('/api/auth/login', { email, password: 'Passw0rd!2026' });
  check(relogin.status === 200 && relogin.data.user.email === email, '退出后重新登录');
  const migHist2 = await mig.get('/api/conversations');
  check(migHist2.data.items.some(c => c.id === mc.data.conversation.id), '重新登录后历史记录仍持久化');

  console.log('\n8. Redis 限流');
  // Reuse the just-logged-in account; keep `user` clear for the semantic checks below.
  const rl = mig;
  const rlConv = (await rl.post('/api/conversations')).data.conversation.id;
  let limited = false;
  let retryAfter = null;
  // 并发发送：真实大模型单轮响应较慢，串行打满 30 次可能跨越 60s 限流窗口导致漏报。
  for (let i = 0; i < 36 && !limited; i += 6) {
    const batch = await Promise.all(Array.from({ length: Math.min(6, 36 - i) }, () => send(rl, rlConv, '你好')));
    for (const resp of batch) {
      if (resp.status === 429) { limited = true; retryAfter = resp.headers.get('retry-after'); break; }
    }
  }
  check(limited, '超过每分钟消息上限返回 429');
  check(!!retryAfter, '429 响应携带 Retry-After 头');

  if (!isDemoEngine()) {
    console.log('\n9. 大模型语义策略：个人背景政策问题 vs 纯个人实时状态');
    const policyConv = await user.post('/api/conversations');
    r = await send(user, policyConv.data.conversation.id, '我昨天申请了退款，钱什么时候能到账？');
    check(r.status === 200 && r.data.handoff === false && lastAnswerText(r).length >= 8, '带个人背景的政策问题正常作答（不误转人工）', JSON.stringify({ handoff: r.data?.handoff, reason: r.data?.handoff_reason }));

    const statusConv = await user.post('/api/conversations');
    r = await send(user, statusConv.data.conversation.id, '我的退款现在到哪一步了？');
    check(r.status === 200 && r.data.handoff === true && r.data.handoff_reason === 'llm_insufficient' && r.data.conversation.status === 'handoff_pending', '纯个人实时状态查询转人工', JSON.stringify({ handoff: r.data?.handoff, reason: r.data?.handoff_reason }));
  }

  console.log(`\n${'─'.repeat(48)}`);
  console.log(`引擎模式：${ENGINE_MODE}  |  断言模式：${isDemoEngine() ? '严格文案' : '结构化'}  |  通过 ${passed} 项，失败 ${failures.length} 项`);
  if (failures.length) {
    console.log('失败项：\n - ' + failures.join('\n - '));
    process.exit(1);
  }
  console.log('全部 API 验收通过 ✅\n');
}

main().catch(err => { console.error(err); process.exit(1); });
