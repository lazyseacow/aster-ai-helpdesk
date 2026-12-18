#!/usr/bin/env node
/**
 * Data-retention E2E: creates resolved conversations aged 40 days, verifies
 * legal hold protection, batch apply and dry-run of the in-container CLI,
 * then cleans up the test account. Run only against a disposable stack.
 */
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
  put(p, b = {}) { return this.req('PUT', p, b); }
  del(p) { return this.req('DELETE', p); }
}
function compose(args, options = {}) {
  const result = spawnSync('docker', [
    'compose', '-f', 'docker-compose.yml', '-f', 'docker-compose.dev.yml', ...args,
  ], { cwd: root, encoding: 'utf8', timeout: 120_000, ...options });
  if (result.error) throw result.error;
  if (result.status !== 0) throw new Error(`docker compose ${args.slice(0, 2).join(' ')} failed: ${(result.stderr || '').trim().slice(0, 800)}`);
  return result.stdout.trim();
}
function retention(args) {
  const raw = compose(['run', '--rm', '--entrypoint', 'aster-retention', 'api', ...args]);
  return JSON.parse(raw);
}
function ageConversations(userID) {
  if (!/^[0-9a-f-]{36}$/i.test(userID)) throw new Error('invalid user id');
  const sql = `UPDATE conversations SET resolved_at = now() - interval '40 days', updated_at = now() - interval '40 days' WHERE user_id = '${userID}'::uuid;`;
  compose(['exec', '-T', 'postgres', 'sh', '-c', 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -v ON_ERROR_STOP=1 -At'], { input: sql });
}
async function main() {
  console.log(`\n▶ Aster 数据保留期/法律保留 E2E @ ${BASE}\n`);
  const admin = new Client();
  const suffix = Date.now();
  const email = `retention_${suffix}@example.com`;
  const password = 'Retention0!2026';
  check((await admin.post('/api/admin/auth/login', { email: ADMIN_EMAIL, password: ADMIN_PASSWORD })).status === 200, '管理员登录');
  const user = new Client();
  const reg = await user.post('/api/auth/register', { name: '保留期验收用户', email, password });
  const userID = reg.data?.user?.id || '';
  check(reg.status === 201 && userID, '创建保留期验收用户');
  const keep = (await user.post('/api/conversations')).data.conversation.id;
  const remove = (await user.post('/api/conversations')).data.conversation.id;
  for (const id of [keep, remove]) {
    await user.post(`/api/conversations/${id}/messages`, { content: '转人工' });
    const resolved = await user.post(`/api/conversations/${id}/resolve`);
    if (resolved.status !== 200) throw new Error(`resolve ${id}: HTTP ${resolved.status}`);
  }
  const hold = await admin.post(`/api/admin/conversations/${keep}/legal-hold`, { held: true, reason: 'e2e retention hold' });
  check(hold.status === 200 && hold.data?.conversation?.legal_hold === true, '为一条已结束会话设置法律保留');
  ageConversations(userID);

  const dry = retention(['-workspace', 'default', '-conversation-days', '30', '-batch', '1']);
  const d = dry.find((x) => x.workspace === 'default');
  check(d?.dry_run === true && d.conversation_eligible >= 1 && d.conversation_held >= 1 && d.conversation_deleted === 0, 'CLI dry-run 不删除数据并报告可清理/受保留数量', JSON.stringify(d));
  check((await admin.get(`/api/admin/conversations/${remove}`)).status === 200, 'dry-run 后可清理会话仍存在');

  const applied = retention(['-workspace', 'default', '-conversation-days', '30', '-batch', '1', '-apply']);
  const a = applied.find((x) => x.workspace === 'default');
  check(a?.dry_run === false && a.conversation_deleted >= 1 && a.conversation_held >= 1, 'CLI apply 按批清理可删除会话并跳过法律保留', JSON.stringify(a));
  check((await admin.get(`/api/admin/conversations/${remove}`)).status === 404, '超过保留期且未保留的会话已清理');
  check((await admin.get(`/api/admin/conversations/${keep}`)).status === 200, '法律保留会话未被清理');
  const heldAgain = retention(['-workspace', 'default', '-conversation-days', '30', '-batch', '1', '-apply']);
  check(heldAgain.find((x) => x.workspace === 'default')?.conversation_held >= 1, '再次执行仍跳过法律保留会话');

  const release = await admin.post(`/api/admin/conversations/${keep}/legal-hold`, { held: false, reason: '' });
  check(release.status === 200 && release.data?.conversation?.legal_hold === false, '解除法律保留');
  retention(['-workspace', 'default', '-conversation-days', '30', '-batch', '1', '-apply']);
  check((await admin.get(`/api/admin/conversations/${keep}`)).status === 404, '解除保留后过期会话可被清理');
  const deleted = await user.req('DELETE', '/api/auth/account', { password, confirm: 'DELETE' });
  check(deleted.status === 200, '清理验收账号');
  console.log('\n────────────────────────────────');
  console.log(`数据保留期验收通过 ${passed} 项，失败 ${failures.length} 项`);
  if (failures.length) { console.log('失败项：' + failures.join('；')); process.exitCode = 1; }
}
main().catch((err) => { console.error(err); process.exit(1); });
