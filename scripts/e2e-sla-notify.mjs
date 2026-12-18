#!/usr/bin/env node
/**
 * SLA notification E2E: creates a sla.breached webhook + signed inbound ticket,
 * backdates SLA deadlines, then verifies the worker enqueues exactly one event
 * per stage and does not duplicate them. Writes a test channel conversation.
 */
import crypto from 'node:crypto';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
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
  del(p) { return this.req('DELETE', p); }
}
function compose(args, options = {}) {
  const result = spawnSync('docker', ['compose', '-f', 'docker-compose.yml', '-f', 'docker-compose.dev.yml', ...args], {
    cwd: root, encoding: 'utf8', timeout: 120_000, ...options,
  });
  if (result.error) throw result.error;
  if (result.status !== 0) throw new Error(`docker compose failed: ${(result.stderr || '').trim().slice(0, 600)}`);
  return result.stdout.trim();
}
function sign(secret, ts, raw) {
  return crypto.createHmac('sha256', secret).update(`${ts}.${raw}`).digest('hex');
}
async function main() {
  console.log(`\n▶ Aster SLA 逾期通知/去重 E2E @ ${BASE}\n`);
  const suffix = Date.now();
  const admin = new Client();
  check((await admin.post('/api/admin/auth/login', { email: ADMIN_EMAIL, password: ADMIN_PASSWORD })).status === 200, '管理员登录');
  const hook = await admin.post('/api/admin/webhooks', { name: `SLA 通知 ${suffix}`, url: 'https://hooks.example.com/sla-breach', events: ['sla.breached'] });
  const hookID = hook.data?.id || '';
  check(hook.status === 201 && hookID, '可订阅 sla.breached Webhook 事件');
  const channel = await admin.post('/api/admin/channels', { name: `SLA 渠道 ${suffix}`, channel_type: 'email' });
  const ch = channel.data?.channel;
  check(channel.status === 201 && ch?.id && channel.data.secret, '创建入站渠道用于生成 SLA 工单');
  const payload = {
    external_conversation_id: `sla-thread-${suffix}`, external_message_id: `sla-msg-${suffix}`,
    sender_id: `sla-user-${suffix}@example.com`, sender_name: 'SLA 验收客户', content: '请人工处理，测试 SLA 逾期通知。',
  };
  const raw = JSON.stringify(payload);
  const ts = Math.floor(Date.now() / 1000);
  const inbound = await fetch(BASE + channel.data.inbound_url, {
    method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Aster-Timestamp': String(ts), 'X-Aster-Signature': sign(channel.data.secret, ts, raw) }, body: raw,
  });
  const inboundData = await inbound.json();
  const ticketID = inboundData.ticket_id || '';
  check(inbound.status === 201 && ticketID, '入站消息生成待处理工单');
  if (!/^[0-9a-f-]{36}$/i.test(ticketID)) throw new Error('invalid ticket id');
  compose(['exec', '-T', 'postgres', 'sh', '-c', 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1 -At'], {
    input: `UPDATE handoff_tickets SET first_response_due_at = now() - interval '2 minutes', resolution_due_at = now() - interval '1 minute' WHERE id = '${ticketID}'::uuid;`,
  });
  const loadEvents = async () => (await admin.get(`/api/admin/webhook-deliveries?webhook_id=${hookID}&limit=200`)).data?.items || [];
  let events = [];
  for (let i = 0; i < 30; i += 1) {
    await new Promise((resolve) => setTimeout(resolve, 1000));
    events = (await loadEvents()).filter((e) => e.event_type === 'sla.breached' && e.payload?.ticket_id === ticketID);
    if (events.some((e) => e.payload?.stage === 'first_response') && events.some((e) => e.payload?.stage === 'resolution')) break;
  }
  const firstEvents = events.filter((e) => e.payload?.stage === 'first_response');
  const resEvents = events.filter((e) => e.payload?.stage === 'resolution');
  check(firstEvents.length === 1 && firstEvents[0].payload?.conversation_id === inboundData.conversation_id, '首响逾期只入队一次 sla.breached Webhook 事件');
  check(resEvents.length === 1 && resEvents[0].payload?.team_id === '' && resEvents[0].payload?.due_at, '解决逾期只入队一次 sla.breached Webhook 事件');
  await new Promise((resolve) => setTimeout(resolve, 6500));
  const after = (await loadEvents()).filter((e) => e.event_type === 'sla.breached' && e.payload?.ticket_id === ticketID);
  check(after.length === events.length && after.length === 2, '下一轮扫描不会重复通知已逾期的工单阶段');
  const metrics = await admin.get('/metrics');
  check(String(metrics.data).includes('aster_events_total{event="sla_breach_notification",label="first_response"}') && String(metrics.data).includes('aster_events_total{event="sla_breach_notification",label="resolution"}') && String(metrics.data).includes('aster_queue_items{queue="sla_overdue",state="first_response"}'), 'SLA 通知计数与当前逾期队列 gauge 暴露于 /metrics', String(metrics.data).split('\n').filter((l) => l.includes('sla_')).slice(0, 6).join(' | '));
  check((await admin.del(`/api/admin/webhooks/${hookID}`)).status === 200, '清理 SLA 验收 Webhook');
  check((await admin.del(`/api/admin/channels/${ch.id}`)).status === 200, '清理 SLA 验收渠道绑定');
  console.log('\n────────────────────────────────');
  console.log(`SLA 通知验收通过 ${passed} 项，失败 ${failures.length} 项`);
  if (failures.length) { console.log('失败项：' + failures.join('；')); process.exitCode = 1; }
}
main().catch((err) => { console.error(err); process.exit(1); });
