#!/usr/bin/env node
/**
 * Signed inbound email/IM channel E2E: creates a channel, verifies HMAC and
 * timestamp checks, idempotent external message IDs, thread/sender mapping and
 * human-ticket/SLA creation. Writes a test channel conversation; disposable DB.
 */
import crypto from 'node:crypto';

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
  async req(method, p, body) {
    const headers = {};
    if (body !== undefined) headers['Content-Type'] = 'application/json';
    const cookie = Object.entries(this.cookies).map(([k, v]) => `${k}=${v}`).join('; ');
    if (cookie) headers.Cookie = cookie;
    const res = await fetch(BASE + p, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
    for (const c of (typeof res.headers.getSetCookie === 'function' ? res.headers.getSetCookie() : [])) {
      const pair = c.split(';')[0], eq = pair.indexOf('=');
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
function sign(secret, ts, raw) {
  return crypto.createHmac('sha256', secret).update(`${ts}.${raw}`).digest('hex');
}
async function inbound(url, payload, secret, timestamp = Math.floor(Date.now() / 1000)) {
  const raw = JSON.stringify(payload);
  const res = await fetch(BASE + url, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Aster-Timestamp': String(timestamp), 'X-Aster-Signature': sign(secret, timestamp, raw) },
    body: raw,
  });
  const text = await res.text();
  let data = null;
  try { data = text ? JSON.parse(text) : null; } catch { data = text; }
  return { status: res.status, data };
}
async function rawInbound(url, raw, sig, ts) {
  const res = await fetch(BASE + url, {
    method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Aster-Timestamp': String(ts), 'X-Aster-Signature': sig }, body: raw,
  });
  return { status: res.status, data: await res.json().catch(() => null) };
}
async function main() {
  console.log(`\n▶ Aster 邮件/IM 签名入站渠道 E2E @ ${BASE}\n`);
  const suffix = Date.now();
  const admin = new Client();
  check((await admin.post('/api/admin/auth/login', { email: ADMIN_EMAIL, password: ADMIN_PASSWORD })).status === 200, '管理员登录');
  const created = await admin.post('/api/admin/channels', { name: `邮件收件箱 ${suffix}`, channel_type: 'email' });
  const channel = created.data?.channel;
  const secret = created.data?.secret || '';
  check(created.status === 201 && channel?.id && secret.startsWith('chsec_') && created.data.inbound_url?.endsWith(channel.id), '可创建 email 入站渠道并一次性返回签名密钥');
  const list = await admin.get('/api/admin/channels');
  const listed = list.data?.items?.find((c) => c.id === channel.id);
  check(list.status === 200 && listed && !('secret' in listed), '渠道列表不回显签名密钥');

  const thread = `mail-thread-${suffix}`;
  const sender = `customer-${suffix}@example.com`;
  const first = { external_conversation_id: thread, external_message_id: `msg-${suffix}-1`, sender_id: sender, sender_name: '邮件客户', content: '我的订单一直没有发货，请人工协助查询。' };
  const r1 = await inbound(created.data.inbound_url, first, secret);
  const convID = r1.data?.conversation_id || '';
  check(r1.status === 201 && r1.data?.duplicate === false && convID && r1.data.message_id && r1.data.ticket_id, '有效 HMAC 入站消息创建会话、用户消息与人工工单', JSON.stringify(r1.data));
  const r1Again = await inbound(created.data.inbound_url, first, secret);
  check(r1Again.status === 200 && r1Again.data?.duplicate === true && r1Again.data.conversation_id === convID && r1Again.data.message_id === r1.data.message_id, '相同外部消息 ID 重放幂等返回原会话/消息');
  const second = { ...first, external_message_id: `msg-${suffix}-2`, content: '补充：订单号是 E2E-10086。' };
  const r2 = await inbound(created.data.inbound_url, second, secret);
  check(r2.status === 201 && r2.data?.duplicate === false && r2.data.conversation_id === convID && r2.data.message_id !== r1.data.message_id, '同一外部会话/发件人的新消息归入同一内部会话');
  const metrics = await new Client().get('/metrics');
  check(metrics.status === 200 && String(metrics.data).includes('aster_events_total{event="channel_inbound",label="created"}') && String(metrics.data).includes('aster_events_total{event="channel_inbound",label="duplicate"}'), '入站创建/幂等事件暴露 Prometheus 计数');

  const tampered = await rawInbound(created.data.inbound_url, JSON.stringify({ ...first, external_message_id: `msg-${suffix}-bad`, content: '被篡改' }), sign(secret, Math.floor(Date.now() / 1000), 'other'), Math.floor(Date.now() / 1000));
  check(tampered.status === 401, '错误签名被拒绝', JSON.stringify(tampered.data));
  const staleTs = Math.floor(Date.now() / 1000) - 900;
  const stale = await inbound(created.data.inbound_url, { ...first, external_message_id: `msg-${suffix}-stale` }, secret, staleTs);
  check(stale.status === 401 && stale.data?.error?.code === 'timestamp_expired', '超出 5 分钟窗口的时间戳被拒绝');
  const badRaw = JSON.stringify({ ...first, external_message_id: `msg-${suffix}-tamper`, content: '原始内容' });
  const ts = Math.floor(Date.now() / 1000);
  const tamper = await rawInbound(created.data.inbound_url, badRaw.replace('原始内容', '篡改内容'), sign(secret, ts, badRaw), ts);
  check(tamper.status === 401, '签名后篡改请求体被拒绝');

  const tickets = await admin.get('/api/admin/handoffs?status=waiting');
  const ticket = tickets.data?.items?.find((t) => t.id === r1.data.ticket_id);
  check(tickets.status === 200 && ticket && ticket.reason === 'external_channel' && ticket.conversation_id === convID && ticket.first_response_due_at && ticket.resolution_due_at, '入站消息进入人工队列并带默认 SLA 截止时间', JSON.stringify(ticket));
  const detail = await admin.get(`/api/admin/conversations/${convID}`);
  const userMessages = (detail.data?.conversation?.messages || []).filter((m) => m.role === 'user' && m.content.startsWith('我的订单') || m.content.startsWith('补充：'));
  check(detail.status === 200 && userMessages.length === 2 && detail.data.conversation.handoff_reason === 'external_channel', '会话详情包含去重后的两条入站消息与外部渠道标识', JSON.stringify({ status: detail.status, count: userMessages.length }));

  const removed = await admin.del(`/api/admin/channels/${channel.id}`);
  check(removed.status === 200, '可删除/停用入站渠道绑定');
  const afterDelete = await inbound(created.data.inbound_url, { ...first, external_message_id: `msg-${suffix}-3` }, secret);
  check(afterDelete.status === 404, '删除渠道后入站请求被拒绝');
  console.log('\n────────────────────────────────');
  console.log(`入站渠道验收通过 ${passed} 项，失败 ${failures.length} 项`);
  if (failures.length) { console.log('失败项：' + failures.join('；')); process.exitCode = 1; }
}
main().catch((err) => { console.error(err); process.exit(1); });
