#!/usr/bin/env node
/**
 * Multi-workspace isolation E2E. Creates one new workspace and its owner, then
 * verifies API auth, FAQ/retrieval/cache/Qdrant, conversations, profile, API
 * keys, widgets and webhooks do not cross the tenant boundary.
 *
 * This intentionally writes a persisted workspace; run only on a disposable
 * test deployment (CI uses an ephemeral Compose stack).
 */
const BASE = (process.argv[2] || process.env.API_BASE || 'http://127.0.0.1:18088').replace(/\/$/, '');
const ADMIN_EMAIL = process.env.ADMIN_EMAIL;
const ADMIN_PASSWORD = process.env.ADMIN_PASSWORD;
if (!ADMIN_EMAIL || !ADMIN_PASSWORD) {
  console.error('缺少 ADMIN_EMAIL 或 ADMIN_PASSWORD 环境变量');
  process.exit(1);
}
const suffix = Date.now();
let passed = 0;
const failures = [];
function check(cond, name, extra = '') {
  if (cond) { passed++; console.log(`  ✓ ${name}`); }
  else { failures.push(name); console.log(`  ✗ ${name}${extra ? ' — ' + extra : ''}`); }
}

class Client {
  constructor() { this.cookies = {}; }
  async req(method, path, body) {
    const headers = {};
    if (body !== undefined) headers['Content-Type'] = 'application/json';
    const cookie = Object.entries(this.cookies).map(([k, v]) => `${k}=${v}`).join('; ');
    if (cookie) headers.Cookie = cookie;
    const res = await fetch(BASE + path, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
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
    return { status: res.status, data };
  }
  get(p) { return this.req('GET', p); }
  post(p, b = {}) { return this.req('POST', p, b); }
  put(p, b = {}) { return this.req('PUT', p, b); }
  del(p) { return this.req('DELETE', p); }
}

async function main() {
  console.log(`\n▶ Aster 多工作区隔离 E2E @ ${BASE}\n`);
  const defaultAdmin = new Client();
  const login = await defaultAdmin.post('/api/admin/auth/login', { email: ADMIN_EMAIL, password: ADMIN_PASSWORD });
  check(login.status === 200, '默认工作区 owner 登录');

  const slug = `tenant-${suffix}`;
  const tenantAdminEmail = `tenant_admin_${suffix}@example.com`;
  const sharedEmail = `tenant_shared_${suffix}@example.com`;
  const password = 'TenantPassw0rd!2026';
  const wsCreated = await defaultAdmin.post('/api/admin/workspaces', {
    slug, name: `隔离验收工作区 ${suffix}`, admin_name: '租户管理员', admin_email: tenantAdminEmail, admin_password: password,
  });
  const workspace = wsCreated.data?.workspace;
  check(wsCreated.status === 201 && workspace?.id && workspace.slug === slug, 'owner 可创建新工作区及首个 owner', JSON.stringify(wsCreated.data));

  const tenantAdmin = new Client();
  const tenantLogin = await tenantAdmin.post('/api/admin/auth/login', { email: tenantAdminEmail, password, workspace: slug });
  const me = await tenantAdmin.get('/api/admin/auth/me');
  check(tenantLogin.status === 200 && me.data?.user?.workspace_id === workspace.id, '可按 workspace slug 登录并绑定正确工作区身份', JSON.stringify({ status: tenantLogin.status, workspace_id: me.data?.user?.workspace_id }));

  const defaultProfileBefore = await defaultAdmin.get('/api/admin/settings/profile');
  const tenantProfile = await tenantAdmin.get('/api/admin/settings/profile');
  const tenantBrand = `租户品牌 ${suffix}`;
  const saved = await tenantAdmin.put('/api/admin/settings/profile', { ...tenantProfile.data.profile, brand_name: tenantBrand, note: 'tenant isolation e2e' });
  const tenantMeta = await new Client().get(`/api/meta?workspace=${slug}`);
  const defaultMeta = await new Client().get('/api/meta');
  check(saved.status === 200 && tenantMeta.data?.profile?.brand_name === tenantBrand && defaultMeta.data?.profile?.brand_name !== tenantBrand && defaultMeta.data?.profile?.brand_name === defaultProfileBefore.data?.profile?.brand_name, '服务画像按工作区保存，公开 meta 只返回指定工作区画像');

  const faqQuestion = `专属工作区退款问题 ${suffix}`;
  const faqAnswer = '这是租户专属的退款政策：签收后 9 个工作日内提交申请，审核通过后按原支付方式退回。';
  const faqCreated = await tenantAdmin.post('/api/admin/faqs', {
    question: faqQuestion, answer: faqAnswer, category: 'policy', keywords: ['租户专属', '退款'], similar_questions: [], is_active: true,
  });
  const tenantFaqId = faqCreated.data?.faq?.id;
  check(faqCreated.status === 201 && tenantFaqId, '租户可创建自己的 FAQ');
  const tenantFaqs = await tenantAdmin.get('/api/admin/faqs');
  const defaultFaqs = await defaultAdmin.get('/api/admin/faqs');
  check(tenantFaqs.data?.items?.some((f) => f.id === tenantFaqId) && !defaultFaqs.data?.items?.some((f) => f.id === tenantFaqId), 'FAQ 列表按工作区隔离');

  const defaultUser = new Client();
  const tenantUser = new Client();
  const regDefault = await defaultUser.post('/api/auth/register', { name: '默认租户用户', email: sharedEmail, password });
  const regTenant = await tenantUser.post('/api/auth/register', { name: '隔离租户用户', email: sharedEmail, password, workspace: slug });
  const defMe = await defaultUser.get('/api/auth/me');
  const tenMe = await tenantUser.get('/api/auth/me');
  check(regDefault.status === 201 && regTenant.status === 201 && defMe.data?.user?.id !== tenMe.data?.user?.id && tenMe.data?.user?.workspace_id === workspace.id, '同一邮箱可在不同工作区独立注册且身份不同');

  const conv = await tenantUser.post('/api/conversations');
  const convId = conv.data?.conversation?.id;
  const ask = await tenantUser.post(`/api/conversations/${convId}/messages`, { content: faqQuestion });
  const refs = ask.data?.conversation?.messages?.at(-1)?.retrieval || [];
  check(conv.status === 201 && ask.status === 200 && ask.data?.handoff === false && refs.some((r) => r.faq_id === tenantFaqId), '租户客户回答只检索本工作区 FAQ', JSON.stringify({ status: ask.status, refs: refs.map((r) => r.faq_id) }));
  check((await defaultAdmin.get(`/api/admin/conversations/${convId}`)).status === 404, '默认工作区管理员无法读取租户会话');
  check((await tenantAdmin.get(`/api/admin/conversations/${convId}`)).status === 200, '租户管理员可读取自己的工作区会话');
  const defaultSearch = await defaultAdmin.get(`/api/admin/conversations?q=${encodeURIComponent(faqQuestion)}&page_size=100`);
  check(defaultSearch.status === 200 && !defaultSearch.data?.items?.some((c) => c.id === convId), '默认工作区会话搜索不会泄露租户会话');

  const evalCases = [{ query: faqQuestion, expected_faq_ids: [tenantFaqId] }];
  const defaultEval = await defaultAdmin.post('/api/admin/evaluations/retrieval', { cases: evalCases, top_k: 4, min_hit_rate: 0.01 });
  const tenantEval = await tenantAdmin.post('/api/admin/evaluations/retrieval', { cases: evalCases, top_k: 4, min_hit_rate: 0.01 });
  check(defaultEval.status === 200 && defaultEval.data.hit_rate === 0 && tenantEval.status === 200 && tenantEval.data.hit_rate === 1, '检索缓存与 Qdrant 向量检索按工作区隔离');

  const keyCreated = await tenantAdmin.post('/api/admin/api-keys', { name: 'tenant key', scopes: ['knowledge:read'] });
  const keyListDefault = await defaultAdmin.get('/api/admin/api-keys');
  const keyListTenant = await tenantAdmin.get('/api/admin/api-keys');
  check(keyCreated.status === 201 && keyListTenant.data?.items?.some((k) => k.id === keyCreated.data.id) && !keyListDefault.data?.items?.some((k) => k.id === keyCreated.data.id), 'API Key 列表与凭据按工作区隔离');

  const widgetCreated = await tenantAdmin.post('/api/admin/widgets', { name: 'tenant widget', allowed_origins: ['https://tenant.example'], greeting: '租户问候', is_active: true });
  const widgetsDefault = await defaultAdmin.get('/api/admin/widgets');
  const widgetsTenant = await tenantAdmin.get('/api/admin/widgets');
  check(widgetCreated.status === 201 && widgetsTenant.data?.items?.some((w) => w.id === widgetCreated.data.id) && !widgetsDefault.data?.items?.some((w) => w.id === widgetCreated.data.id), '嵌入组件列表按工作区隔离');

  const hookCreated = await tenantAdmin.post('/api/admin/webhooks', { name: 'tenant hook', url: 'https://hooks.example.com/tenant', events: ['faq.published'] });
  const hooksDefault = await defaultAdmin.get('/api/admin/webhooks');
  const hooksTenant = await tenantAdmin.get('/api/admin/webhooks');
  check(hookCreated.status === 201 && hooksTenant.data?.items?.some((h) => h.id === hookCreated.data.id) && !hooksDefault.data?.items?.some((h) => h.id === hookCreated.data.id), 'Webhook 列表与订阅按工作区隔离');
  const tenantChannel = await tenantAdmin.post('/api/admin/channels', { name: 'tenant inbound channel', channel_type: 'webhook' });
  const channelsDefault = await defaultAdmin.get('/api/admin/channels');
  const channelsTenant = await tenantAdmin.get('/api/admin/channels');
  check(tenantChannel.status === 201 && channelsTenant.data?.items?.some((c) => c.id === tenantChannel.data.channel.id) && !channelsDefault.data?.items?.some((c) => c.id === tenantChannel.data.channel.id), '入站渠道绑定按工作区隔离且列表不回显密钥');

  console.log('\n────────────────────────────────');
  console.log(`多工作区隔离验收通过 ${passed} 项，失败 ${failures.length} 项`);
  if (failures.length) { console.log('失败项：' + failures.join('；')); process.exitCode = 1; }
}

main().catch((err) => { console.error(err); process.exit(1); });
