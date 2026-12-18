#!/usr/bin/env node
/**
 * Provider-native inbound callback E2E for Feishu / DingTalk / WeCom.
 * Simulates the official event payload, encryption and signature formats,
 * verifies normalized ingestion into a human ticket and replay idempotency.
 * Uses local protocol simulation; does not contact provider clouds.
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
  async req(method, p, body, rawBody = false) {
    const headers = {};
    if (body !== undefined) headers['Content-Type'] = rawBody ? 'text/xml' : 'application/json';
    const cookie = Object.entries(this.cookies).map(([k, v]) => `${k}=${v}`).join('; ');
    if (cookie) headers.Cookie = cookie;
    const res = await fetch(BASE + p, { method, headers, body: body === undefined ? undefined : (rawBody ? body : JSON.stringify(body)) });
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
  post(p, b = {}, raw = false) { return this.req('POST', p, b, raw); }
  del(p) { return this.req('DELETE', p); }
}
const sha256hex = (s) => crypto.createHash('sha256').update(s).digest('hex');
const sha1hex = (s) => crypto.createHash('sha1').update(s).digest('hex');
function feishuEncrypt(keyMaterial, plain) {
  const key = crypto.createHash('sha256').update(keyMaterial).digest();
  const iv = crypto.randomBytes(16);
  const cipher = crypto.createCipheriv('aes-256-cbc', key, iv);
  return Buffer.concat([iv, cipher.update(plain, 'utf8'), cipher.final()]).toString('base64');
}
function wecomEncrypt(encodingKey, plain, corpId) {
  const key = Buffer.from(encodingKey + '=', 'base64');
  const random = crypto.randomBytes(16);
  const msg = Buffer.from(plain, 'utf8');
  const len = Buffer.alloc(4); len.writeUInt32BE(msg.length, 0);
  let buf = Buffer.concat([random, len, msg, Buffer.from(corpId, 'utf8')]);
  const pad = 32 - (buf.length % 32);
  buf = Buffer.concat([buf, Buffer.alloc(pad, pad)]);
  const cipher = crypto.createCipheriv('aes-256-cbc', key, key.subarray(0, 16));
  cipher.setAutoPadding(false);
  return Buffer.concat([cipher.update(buf), cipher.final()]).toString('base64');
}
async function rawFetch(path, opts) {
  const res = await fetch(BASE + path, opts);
  const text = await res.text();
  let data = null;
  try { data = text ? JSON.parse(text) : null; } catch { data = text; }
  return { status: res.status, data };
}
async function findConversation(admin, unique) {
  const list = await admin.get(`/api/admin/conversations?q=${encodeURIComponent(unique)}&page_size=20`);
  const item = (list.data?.items || []).find((c) => c.id);
  if (!item) return null;
  const detail = await admin.get(`/api/admin/conversations/${item.id}`);
  return detail.data?.conversation || null;
}
async function main() {
  console.log(`\n▶ Aster 飞书/钉钉/企微原生入站回调 E2E @ ${BASE}\n`);
  const suffix = Date.now();
  const admin = new Client();
  check((await admin.post('/api/admin/auth/login', { email: ADMIN_EMAIL, password: ADMIN_PASSWORD })).status === 200, '管理员登录');
  const channels = [];
  try {
    // ---- Feishu ----
    const fVerify = `feishu-verify-${suffix}`, fEncrypt = `feishu-encrypt-${suffix}`;
    const fChan = await admin.post('/api/admin/channels', { name: `飞书事件 ${suffix}`, channel_type: 'feishu', reply_url: 'https://open.feishu.cn/open-apis/bot/v2/hook/test', provider_verify_token: fVerify, provider_encrypt_key: fEncrypt });
    const fid = fChan.data?.channel?.id;
    channels.push(fid);
    const challenge = await admin.post(`/api/channels/inbound/${fid}/feishu`, { type: 'url_verification', challenge: `ch-${suffix}`, token: fVerify });
    check(fChan.status === 201 && challenge.status === 200 && challenge.data?.challenge === `ch-${suffix}`, '飞书 URL verification challenge 校验通过');
    const fContent = `飞书客户消息-${suffix}`;
    const fBody = {
      schema: '2.0',
      header: { event_id: `evt-${suffix}`, event_type: 'im.message.receive_v1', token: fVerify },
      event: { sender: { sender_id: { open_id: `ou_${suffix}` } }, message: { message_id: `om_${suffix}`, chat_id: `oc_${suffix}`, message_type: 'text', content: JSON.stringify({ text: fContent }) } },
    };
    const fRawEnvelope = JSON.stringify({ encrypt: feishuEncrypt(fEncrypt, JSON.stringify(fBody)) });
    async function sendFeishu() {
      const ts = String(Math.floor(Date.now() / 1000)), nonce = `n${suffix}`;
      const sig = sha256hex(ts + nonce + fEncrypt + fRawEnvelope);
      return rawFetch(`/api/channels/inbound/${fid}/feishu`, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Lark-Request-Timestamp': ts, 'X-Lark-Request-Nonce': nonce, 'X-Lark-Signature': sig }, body: fRawEnvelope });
    }
    check((await sendFeishu()).status === 200, '飞书加密事件签名/解密通过');
    const fConv1 = await findConversation(admin, fContent);
    check(Boolean(fConv1) && fConv1.handoff_reason === 'external_channel' && fConv1.messages?.some((m) => m.role === 'user' && m.content === fContent), '飞书消息归一化为外部渠道会话并进入人工队列');
    await sendFeishu();
    const fConv2 = await findConversation(admin, fContent);
    check((fConv2?.messages || []).filter((m) => m.role === 'user').length === 1, '飞书重复事件按 message_id 幂等');
    const badFeishu = await rawFetch(`/api/channels/inbound/${fid}/feishu`, { method: 'POST', headers: { 'Content-Type': 'application/json', 'X-Lark-Request-Timestamp': '1', 'X-Lark-Request-Nonce': 'x', 'X-Lark-Signature': 'bad' }, body: fRawEnvelope });
    check(badFeishu.status === 401, '飞书错误签名被拒绝');

    // ---- DingTalk outgoing ----
    const dSecret = `ding-app-secret-${suffix}`;
    const dChan = await admin.post('/api/admin/channels', { name: `钉钉 outgoing ${suffix}`, channel_type: 'dingtalk', reply_url: 'https://oapi.dingtalk.com/robot/send?access_token=test', provider_secret: dSecret });
    const did = dChan.data?.channel?.id;
    channels.push(did);
    const dContent = `钉钉客户消息-${suffix}`;
    const dPayload = { msgId: `dmsg-${suffix}`, conversationId: `dconv-${suffix}`, senderId: `s_${suffix}`, senderStaffId: `staff_${suffix}`, senderNick: '钉钉客户', msgtype: 'text', text: { content: dContent } };
    const dTs = String(Date.now());
    const dSign = crypto.createHmac('sha256', dSecret).update(`${dTs}\n${dSecret}`).digest('base64');
    const dRes = await rawFetch(`/api/channels/inbound/${did}/dingtalk`, { method: 'POST', headers: { 'Content-Type': 'application/json', timestamp: dTs, sign: dSign }, body: JSON.stringify(dPayload) });
    check(dChan.status === 201 && dRes.status === 200, '钉钉 outgoing timestamp/sign 校验通过');
    const dConv = await findConversation(admin, dContent);
    check(Boolean(dConv) && dConv.handoff_reason === 'external_channel' && dConv.messages?.some((m) => m.role === 'user' && m.content === dContent), '钉钉消息归一化为外部渠道会话并进入人工队列', JSON.stringify({ reason: dConv?.handoff_reason, msgs: dConv?.messages?.length }));
    const dBad = await rawFetch(`/api/channels/inbound/${did}/dingtalk`, { method: 'POST', headers: { 'Content-Type': 'application/json', timestamp: dTs, sign: 'bad' }, body: JSON.stringify(dPayload) });
    check(dBad.status === 401, '钉钉错误签名被拒绝');

    // ---- WeCom app callback ----
    const wToken = `wecom-token-${suffix}`;
    const wAes = crypto.randomBytes(32).toString('base64').slice(0, 43);
    const wCorp = `ww-corp-${suffix}`;
    const wChan = await admin.post('/api/admin/channels', { name: `企微回调 ${suffix}`, channel_type: 'wecom', reply_url: 'https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=test', provider_verify_token: wToken, provider_encrypt_key: wAes, provider_corp_id: wCorp });
    const wid = wChan.data?.channel?.id;
    channels.push(wid);
    const wTs = String(Math.floor(Date.now() / 1000)), wNonce = `wn${suffix}`;
    const wEcho = `echo-${suffix}`;
    const wEchoEnc = wecomEncrypt(wAes, wEcho, wCorp);
    const wEchoSig = sha1hex([wToken, wTs, wNonce, wEchoEnc].sort().join(''));
    const wVerify = await rawFetch(`/api/channels/inbound/${wid}/wecom?msg_signature=${wEchoSig}&timestamp=${wTs}&nonce=${wNonce}&echostr=${encodeURIComponent(wEchoEnc)}`, { method: 'GET' });
    check(wChan.status === 201 && wVerify.status === 200 && wVerify.data === wEcho, '企微 URL 验证 SHA1 签名与 AES 解密 echostr 通过', JSON.stringify(wVerify));
    const wContent = `企微客户消息-${suffix}`;
    const wInner = `<xml><ToUserName><![CDATA[${wCorp}]]></ToUserName><FromUserName><![CDATA[user_${suffix}]]></FromUserName><CreateTime>${wTs}</CreateTime><MsgType><![CDATA[text]]></MsgType><Content><![CDATA[${wContent}]]></Content><MsgId>wmsg-${suffix}</MsgId><AgentID>1000002</AgentID></xml>`;
    const wEnc = wecomEncrypt(wAes, wInner, wCorp);
    const wSig = sha1hex([wToken, wTs, wNonce, wEnc].sort().join(''));
    const wOuter = `<xml><ToUserName><![CDATA[${wCorp}]]></ToUserName><Encrypt><![CDATA[${wEnc}]]></Encrypt><AgentID><![CDATA[1000002]]></AgentID></xml>`;
    const wPost = await rawFetch(`/api/channels/inbound/${wid}/wecom?msg_signature=${wSig}&timestamp=${wTs}&nonce=${wNonce}`, { method: 'POST', headers: { 'Content-Type': 'text/xml' }, body: wOuter });
    check(wPost.status === 200 && wPost.data === 'success', '企微加密 XML 事件验签/解密并应答 success', JSON.stringify(wPost));
    const wConv = await findConversation(admin, wContent);
    check(Boolean(wConv) && wConv.handoff_reason === 'external_channel' && wConv.messages?.some((m) => m.role === 'user' && m.content === wContent), '企微消息归一化为外部渠道会话并进入人工队列');
    const wBad = await rawFetch(`/api/channels/inbound/${wid}/wecom?msg_signature=bad&timestamp=${wTs}&nonce=${wNonce}`, { method: 'POST', headers: { 'Content-Type': 'text/xml' }, body: wOuter });
    check(wBad.status === 401, '企微错误签名被拒绝');
  } finally {
    for (const id of channels) {
      if (!id) continue;
      try {
        const admin = new Client();
        await admin.post('/api/admin/auth/login', { email: ADMIN_EMAIL, password: ADMIN_PASSWORD });
        await admin.del(`/api/admin/channels/${id}`);
      } catch { /* best effort */ }
    }
  }
  console.log('\n────────────────────────────────');
  console.log(`企业 IM 原生入站回调验收通过 ${passed} 项，失败 ${failures.length} 项`);
  if (failures.length) { console.log('失败项：' + failures.join('；')); process.exitCode = 1; }
}
main().catch((err) => { console.error(err); process.exit(1); });
