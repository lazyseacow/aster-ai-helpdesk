#!/usr/bin/env node
/**
 * Enterprise IM provider E2E: creates DingTalk / Feishu / WeCom bot channels,
 * routes an inbound ticket and an admin reply through channel_outbox, then
 * verifies each provider's official group-bot text payload and signing scheme
 * against a local simulated webhook receiver. No real provider credentials.
 */
import crypto from 'node:crypto';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const BASE = (process.argv[2] || process.env.API_BASE || 'http://127.0.0.1:18088').replace(/\/$/, '');
const RECEIVER_URL = 'http://127.0.0.1:18091';
const RECEIVER_NAME = `aster-e2e-im-${Date.now()}`;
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
function signGateway(secret, ts, raw) {
  return crypto.createHmac('sha256', secret).update(`${ts}.${raw}`).digest('hex');
}
async function main() {
  console.log(`\n▶ Aster 钉钉/飞书/企微机器人适配 E2E @ ${BASE}\n`);
  let receiverName = '';
  const channels = [];
  const admin = new Client();
  try {
    receiverName = RECEIVER_NAME;
    const run = docker(['run', '-d', '--rm', '--name', receiverName, '--network', 'aster-ai-helpdesk_aster', '-p', '127.0.0.1:18091:18090', '-e', 'RECEIVER_PORT=18090', '-v', `${path.join(root, 'scripts', 'test-channel-receiver.mjs')}:/app/receiver.mjs:ro`, 'node:22-alpine', 'node', '/app/receiver.mjs']);
    if (run.status !== 0) throw new Error(`receiver start failed: ${(run.stderr || '').slice(0, 500)}`);
    await new Promise((r) => setTimeout(r, 1500));
    check((await admin.post('/api/admin/auth/login', { email: ADMIN_EMAIL, password: ADMIN_PASSWORD })).status === 200, '管理员登录');
    const streamCfg = await admin.post('/api/admin/channels', { name: `长连接配置 ${Date.now()}`, channel_type: 'feishu', connection_mode: 'stream', provider_app_id: 'cli_stream_test', provider_secret: 'stream-secret-test' });
    const streamCh = streamCfg.data?.channel;
    check(streamCfg.status === 201 && streamCh?.connection_mode === 'stream' && streamCh?.provider_app_id === 'cli_stream_test' && !('secret' in streamCh) && !('provider_secret' in streamCh), '可创建 WebSocket/Stream 长连接配置渠道且不回显密钥');
    if (streamCh?.id) await admin.del(`/api/admin/channels/${streamCh.id}`);
    const suffix = Date.now();
    const providers = [
      { type: 'dingtalk', secret: `ding-secret-${suffix}` },
      { type: 'feishu', secret: `feishu-secret-${suffix}` },
      { type: 'wecom', secret: '' },
    ];
    const expected = {};
    for (const p of providers) {
      const created = await admin.post('/api/admin/channels', {
        name: `${p.type} 机器人 ${suffix}`, channel_type: p.type,
        reply_url: `http://${receiverName}:18090/${p.type}`, provider_secret: p.secret,
      });
      const ch = created.data?.channel;
      check(created.status === 201 && ch?.id && ch.reply_url.includes(receiverName), `可创建 ${p.type} 机器人渠道并绑定回复 Webhook`);
      channels.push(ch?.id);
      const inboundPayload = {
        external_conversation_id: `${p.type}-thread-${suffix}`, external_message_id: `${p.type}-msg-${suffix}`,
        sender_id: `${p.type}-user-${suffix}`, sender_name: `${p.type} 客户`, content: `请人工回复（${p.type}）`,
      };
      const raw = JSON.stringify(inboundPayload);
      const ts = Math.floor(Date.now() / 1000);
      const inbound = await fetch(BASE + created.data.inbound_url, {
        method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Aster-Timestamp': String(ts), 'X-Aster-Signature': signGateway(created.data.secret, ts, raw) }, body: raw,
      });
      const inboundData = await inbound.json();
      if (inbound.status !== 201 || !inboundData.ticket_id) throw new Error(`${p.type} inbound failed: ${inbound.status}`);
      await admin.post(`/api/admin/handoffs/${inboundData.ticket_id}/claim`);
      const replyText = `${p.type} 人工回复-${suffix}`;
      const reply = await admin.post(`/api/admin/handoffs/${inboundData.ticket_id}/messages`, { content: replyText });
      if (reply.status !== 200) throw new Error(`${p.type} reply failed: ${reply.status}`);
      expected[p.type] = { replyText, messageID: reply.data.message.id, providerSecret: p.secret };

      let item = null;
      for (let i = 0; i < 20 && !item; i += 1) {
        await new Promise((r) => setTimeout(r, 700));
        try {
          const res = await fetch(`${RECEIVER_URL}/received`);
          const items = (await res.json()).items || [];
          item = items.find((x) => x.path === `/${p.type}` && (x.body?.text?.content === replyText || x.body?.content?.text === replyText)) || null;
        } catch { item = null; }
      }
      check(Boolean(item), `${p.type} 人工回复已发往官方机器人 Webhook`);
      if (!item) continue;
      if (p.type === 'dingtalk') {
        const tsParam = new URLSearchParams((item.url.split('?')[1]) || '').get('timestamp') || '';
        const signParam = new URLSearchParams((item.url.split('?')[1]) || '').get('sign') || '';
        const mac = crypto.createHmac('sha256', p.secret).update(`${tsParam}\n${p.secret}`).digest('base64');
        check(item.body?.msgtype === 'text' && item.body?.text?.content === replyText && signParam === mac && /^\d{13}$/.test(tsParam), '钉钉文本体与 timestamp/sign 加签正确');
      } else if (p.type === 'feishu') {
        const ts = String(item.body?.timestamp || '');
        const mac = crypto.createHmac('sha256', `${ts}\n${p.secret}`).digest('base64');
        check(item.body?.msg_type === 'text' && item.body?.content?.text === replyText && item.body?.sign === mac && /^\d{10}$/.test(ts), '飞书文本体与 timestamp/sign 加签正确');
      } else {
        check(item.body?.msgtype === 'text' && item.body?.text?.content === replyText && !item.body?.sign && !item.url.includes('sign='), '企微文本体正确且无需签名');
      }
    }
  } finally {
    for (const id of channels) {
      if (!id) continue;
      try {
        await admin.del(`/api/admin/channels/${id}`);
      } catch { /* best effort */ }
    }
    if (receiverName) docker(['rm', '-f', receiverName]);
  }
  console.log('\n────────────────────────────────');
  console.log(`企业 IM 机器人适配验收通过 ${passed} 项，失败 ${failures.length} 项`);
  if (failures.length) { console.log('失败项：' + failures.join('；')); process.exitCode = 1; }
}
main().catch((err) => { console.error(err); process.exit(1); });
