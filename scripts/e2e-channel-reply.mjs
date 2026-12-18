#!/usr/bin/env node
/**
 * Outbound channel reply E2E. Starts a private local receiver container on the
 * Compose network, creates a channel with reply_url, creates an inbound ticket,
 * sends an admin reply and verifies the signed callback is delivered exactly
 * once with the expected content. Requires the API to allow private targets
 * for this disposable test (CHANNEL_REPLY_ALLOW_PRIVATE_ADDRESSES=true).
 */
import crypto from 'node:crypto';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const BASE = (process.argv[2] || process.env.API_BASE || 'http://127.0.0.1:18088').replace(/\/$/, '');
const RECEIVER_URL = 'http://127.0.0.1:18091';
const RECEIVER_NAME = `aster-e2e-receiver-${Date.now()}`;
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
function docker(args) {
  const r = spawnSync('docker', args, { cwd: root, encoding: 'utf8', timeout: 120_000 });
  if (r.error) throw r.error;
  return r;
}
function compose(args) {
  const r = docker(['compose', '-f', 'docker-compose.yml', '-f', 'docker-compose.dev.yml', ...args]);
  if (r.status !== 0) throw new Error(`docker compose failed: ${(r.stderr || '').trim().slice(0, 600)}`);
  return r.stdout.trim();
}
function sign(secret, ts, raw) {
  return crypto.createHmac('sha256', secret).update(`${ts}.${raw}`).digest('hex');
}
async function main() {
  console.log(`\n▶ Aster 渠道人工回复回调 E2E @ ${BASE}\n`);
  const suffix = Date.now();
  let receiverName = '';
  let channelID = '';
  try {
    // The receiver runs on the Compose network so the API can resolve it by DNS.
    const networkName = 'aster-ai-helpdesk_aster';
    receiverName = RECEIVER_NAME;
    const run = docker(['run', '-d', '--rm', '--name', receiverName, '--network', networkName, '-p', '127.0.0.1:18091:18090', '-e', 'RECEIVER_PORT=18090', '-v', `${path.join(root, 'scripts', 'test-channel-receiver.mjs')}:/app/receiver.mjs:ro`, 'node:22-alpine', 'node', '/app/receiver.mjs']);
    if (run.status !== 0) throw new Error(`receiver start failed: ${(run.stderr || '').slice(0, 500)}`);
    await new Promise((r) => setTimeout(r, 1500));

    const admin = new Client();
    check((await admin.post('/api/admin/auth/login', { email: ADMIN_EMAIL, password: ADMIN_PASSWORD })).status === 200, '管理员登录');
    const created = await admin.post('/api/admin/channels', { name: `双向渠道 ${suffix}`, channel_type: 'email', reply_url: `http://${receiverName}:18090/hook` });
    const ch = created.data?.channel;
    channelID = ch?.id || '';
    check(created.status === 201 && channelID && ch.reply_url.includes(receiverName), '可创建带回复回调 URL 的渠道');
    const inboundPayload = {
      external_conversation_id: `reply-thread-${suffix}`, external_message_id: `reply-msg-${suffix}`,
      sender_id: `reply-user-${suffix}@example.com`, sender_name: '邮件客户', content: '请人工回复我。',
    };
    const raw = JSON.stringify(inboundPayload);
    const ts = Math.floor(Date.now() / 1000);
    const inbound = await fetch(BASE + created.data.inbound_url, {
      method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Aster-Timestamp': String(ts), 'X-Aster-Signature': sign(created.data.secret, ts, raw) }, body: raw,
    });
    const inboundData = await inbound.json();
    check(inbound.status === 201 && inboundData.ticket_id, '签名入站创建人工工单');
    const claim = await admin.post(`/api/admin/handoffs/${inboundData.ticket_id}/claim`);
    check(claim.status === 200, '管理员接入工单');
    const replyText = `人工回复内容-${suffix}`;
    const reply = await admin.post(`/api/admin/handoffs/${inboundData.ticket_id}/messages`, { content: replyText });
    check(reply.status === 200 && reply.data.message?.id, '管理员发送人工回复');

    let received = [];
    for (let i = 0; i < 20; i += 1) {
      await new Promise((r) => setTimeout(r, 700));
      try {
        const res = await fetch(`${RECEIVER_URL}/received`);
        received = (await res.json()).items || [];
      } catch { received = []; }
      if (received.length > 0) break;
    }
    const items = received.filter((x) => x.event === 'channel.reply' && x.body?.external_conversation_id === `reply-thread-${suffix}`);
    const item = items[0];
    check(items.length === 1 && item?.body?.content === replyText && item?.body?.external_user_id === `reply-user-${suffix}@example.com` && item?.body?.message_id === reply.data.message.id, '人工回复经签名回调投递到网关且内容/外部会话/消息 ID 正确', JSON.stringify(received).slice(0, 500));
    check(item && crypto.timingSafeEqual(Buffer.from(item.signature), Buffer.from(sign(created.data.secret, Number(item.timestamp), item.raw))), '回复回调携带可验证的 HMAC 签名与时间戳');
    await new Promise((r) => setTimeout(r, 2500));
    const later = await (await fetch(`${RECEIVER_URL}/received`)).json();
    check((later.items || []).filter((x) => x.body?.message_id === reply.data.message.id).length === 1, 'outbox 投递成功后不重复回调');
  } finally {
    if (channelID) {
      try {
        const admin = new Client();
        await admin.post('/api/admin/auth/login', { email: ADMIN_EMAIL, password: ADMIN_PASSWORD });
        await admin.del(`/api/admin/channels/${channelID}`);
      } catch { /* best-effort cleanup */ }
    }
    if (receiverName) docker(['rm', '-f', receiverName]);
  }
  console.log('\n────────────────────────────────');
  console.log(`渠道回复回调验收通过 ${passed} 项，失败 ${failures.length} 项`);
  if (failures.length) { console.log('失败项：' + failures.join('；')); process.exitCode = 1; }
}
main().catch((err) => { console.error(err); process.exit(1); });
