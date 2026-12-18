#!/usr/bin/env node
/**
 * Reproducible end-to-end RAG evaluation for Aster.
 *
 * It drives the real HTTP API (retrieval, intent classification, answer
 * generation, citation validation and handoff), then scores deterministic
 * expectations from a pinned dataset. It does not use the model's own
 * confidence as a quality label.
 *
 * Usage:
 *   node --env-file=.env scripts/eval-rag.mjs [baseURL] \
 *     --dataset evals/golden/general-support.json --seed-fixtures \
 *     --min-action-accuracy 0.9 --min-answer-correctness 0.9
 *
 * --seed-fixtures creates temporary FAQs and deletes them afterwards. Use it
 * only on a disposable test deployment. Without it, cases may reference
 * existing knowledge via expected_faq_ids instead of fixture keys.
 */
import { readFile, writeFile } from 'node:fs/promises';
import { performance } from 'node:perf_hooks';
import path from 'node:path';

const args = process.argv.slice(2);
let baseArg = '';
const options = {};
const positional = [];
for (let i = 0; i < args.length; i++) {
  const arg = args[i];
  if (arg.startsWith('--')) {
    const key = arg.slice(2);
    if (key === 'seed-fixtures' || key === 'no-color') options[key] = true;
    else {
      const value = args[++i];
      if (value === undefined || value.startsWith('--')) throw new Error(`参数 --${key} 缺少值`);
      options[key] = value;
    }
  } else positional.push(arg);
}
baseArg = positional[0] || process.env.API_BASE || 'http://127.0.0.1:18088';
const BASE = baseArg.replace(/\/$/, '');
const ADMIN_EMAIL = process.env.ADMIN_EMAIL;
const ADMIN_PASSWORD = process.env.ADMIN_PASSWORD;
if (!ADMIN_EMAIL || !ADMIN_PASSWORD) {
  console.error('缺少 ADMIN_EMAIL 或 ADMIN_PASSWORD 环境变量');
  process.exit(1);
}
const datasetPath = path.resolve(options.dataset || 'evals/golden/general-support.json');
const dataset = JSON.parse(await readFile(datasetPath, 'utf8'));
if (!dataset.name || !Array.isArray(dataset.cases) || dataset.cases.length === 0) {
  throw new Error('评测集必须包含 name 和非空 cases');
}
for (const [index, c] of dataset.cases.entries()) {
  if (!c.id || !c.query || !['answer', 'handoff'].includes(c.expected_action)) {
    throw new Error(`第 ${index + 1} 条用例缺少 id/query/expected_action（answer|handoff）`);
  }
  if (c.required_facts && (!Array.isArray(c.required_facts) || c.required_facts.some((group) => !Array.isArray(group)))) {
    throw new Error(`用例 ${c.id} 的 required_facts 必须是二维字符串数组，例如 [["7天","七天"]]`);
  }
}

function numberOption(name, fallback) {
  const raw = options[name];
  if (raw === undefined) return fallback;
  const n = Number(raw);
  if (!Number.isFinite(n) || n < 0 || n > 1) throw new Error(`--${name} 必须在 0–1 之间`);
  return n;
}
const gates = {
  retrieval_hit_rate: numberOption('min-retrieval-hit-rate', 0),
  intent_accuracy: numberOption('min-intent-accuracy', 0),
  action_accuracy: numberOption('min-action-accuracy', 0),
  answer_correctness: numberOption('min-answer-correctness', 0),
  citation_validity: numberOption('min-citation-validity', 0),
  citation_faithfulness: numberOption('min-citation-faithfulness', 0),
};
const topK = Math.max(1, Math.min(20, Number(options['top-k'] || 4)));

class Client {
  constructor() { this.cookies = {}; }
  async req(method, endpoint, body) {
    const headers = {};
    if (body !== undefined) headers['Content-Type'] = 'application/json';
    const cookie = Object.entries(this.cookies).map(([k, v]) => `${k}=${v}`).join('; ');
    if (cookie) headers.Cookie = cookie;
    const res = await fetch(BASE + endpoint, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) });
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
  del(p) { return this.req('DELETE', p); }
}

function norm(s) {
  return String(s || '').toLowerCase()
    .replace(/[\s\u3000]+/g, '')
    .replace(/[–—~～至到]/g, '-')
    .replace(/[，。；：、“”‘’《》!！?？,.;:'"()（）]/g, '');
}

function factPresent(text, variants) {
  const haystack = norm(text);
  return (variants || []).some((variant) => haystack.includes(norm(variant)));
}

function rate(numerator, denominator) {
  return denominator === 0 ? null : Number((numerator / denominator).toFixed(4));
}

function percentile(values, p) {
  if (values.length === 0) return null;
  const sorted = [...values].sort((a, b) => a - b);
  return sorted[Math.min(sorted.length - 1, Math.ceil(p * sorted.length) - 1)];
}

const createdFaqs = [];
const createdConversations = [];
const admin = new Client();
const user = new Client();
let report = null;

async function main() {
  console.log(`▶ Aster RAG 评测 @ ${BASE}`);
  const health = await admin.get('/api/health');
  if (health.status !== 200 || health.data?.status !== 'ok') {
    throw new Error(`服务健康检查失败（HTTP ${health.status}）`);
  }
  const login = await admin.post('/api/admin/auth/login', { email: ADMIN_EMAIL, password: ADMIN_PASSWORD });
  if (login.status !== 200) throw new Error(`管理员登录失败（HTTP ${login.status}）`);
  const meta = await admin.get('/api/meta');
  if (meta.status !== 200) throw new Error('读取 /api/meta 失败');
  if (!meta.data?.llm_mode) throw new Error('/api/meta 未返回 llm_mode');

  const suffix = options.suffix || String(Date.now());
  const faqIdsByKey = {};
  if (options['seed-fixtures']) {
    if (!Array.isArray(dataset.faqs) || dataset.faqs.length === 0) throw new Error('--seed-fixtures 需要 dataset.faqs');
    for (const fixture of dataset.faqs) {
      const body = {
        question: fixture.question,
        answer: fixture.answer,
        category: fixture.category || 'general',
        keywords: fixture.keywords || [],
        similar_questions: fixture.similar_questions || [],
        is_active: fixture.is_active !== false,
      };
      const created = await admin.post('/api/admin/faqs', body);
      if (created.status !== 201 || !created.data?.faq?.id) {
        throw new Error(`创建评测 fixture 失败（${fixture.key}）：HTTP ${created.status} ${JSON.stringify(created.data)}`);
      }
      faqIdsByKey[fixture.key] = created.data.faq.id;
      createdFaqs.push(created.data.faq.id);
    }
    const reindex = await admin.post('/api/admin/faqs/reindex');
    if (reindex.status !== 200) throw new Error(`fixture 索引失败：HTTP ${reindex.status}`);
    console.log(`  fixtures=${createdFaqs.length}, suffix=${suffix}`);
  }

  const register = await user.post('/api/auth/register', {
    name: `RAG评测用户${suffix}`.slice(0, 30),
    email: `rag_eval_${suffix}@example.com`,
    password: 'EvalPassw0rd!2026',
  });
  if (register.status !== 201) {
    // A repeated suffix is a deliberate reproducibility feature; log in instead.
    const loginUser = await user.post('/api/auth/login', { email: `rag_eval_${suffix}@example.com`, password: 'EvalPassw0rd!2026' });
    if (loginUser.status !== 200) throw new Error(`评测用户注册/登录失败（HTTP ${register.status}/${loginUser.status}）`);
  }

  const results = [];
  for (const c of dataset.cases) {
    let expectedFaqIds = c.expected_faq_ids || [];
    if ((c.expected_faq_keys || []).length > 0) {
      if (!options['seed-fixtures']) {
        throw new Error(
          `用例 ${c.id} 使用 expected_faq_keys，但未启用 --seed-fixtures；生产评测请改用 expected_faq_ids 指向已发布 FAQ`,
        );
      }
      expectedFaqIds = c.expected_faq_keys.map((key) => {
        const id = faqIdsByKey[key];
        if (!id) throw new Error(`用例 ${c.id} 引用了不存在的 fixture key=${key}`);
        return id;
      });
    }
    const conv = await user.post('/api/conversations');
    if (conv.status !== 201) throw new Error(`创建会话失败（${c.id}）：HTTP ${conv.status}`);
    const convId = conv.data.conversation.id;
    createdConversations.push(convId);
    const started = performance.now();
    const reply = await user.post(`/api/conversations/${convId}/messages`, { content: c.query });
    const wallMs = Math.round(performance.now() - started);
    if (reply.status !== 200) throw new Error(`发送消息失败（${c.id}）：HTTP ${reply.status} ${JSON.stringify(reply.data)}`);
    const detail = reply.data.conversation;
    const actualHandoff = Boolean(reply.data.handoff);
    const actualReason = reply.data.handoff_reason || detail.handoff_reason || '';
    const actualIntent = detail.intent || '';
    const messages = detail.messages || [];
    const lastUser = [...messages].reverse().find((m) => m.role === 'user');
    const lastAssistant = [...messages].reverse().find((m) => m.role === 'assistant');
    const content = lastAssistant && !actualHandoff ? lastAssistant.content : '';
    const citations = lastAssistant && !actualHandoff ? (lastAssistant.retrieval || []) : [];
    const citedIds = citations.map((r) => r.faq_id);
    const citedCorpus = citedIds
      .map((id) => {
        const fixture = (dataset.faqs || []).find((f) => faqIdsByKey[f.key] === id);
        if (fixture) return fixture.answer;
        const ref = citations.find((r) => r.faq_id === id);
        return ref?.answer_excerpt || '';
      })
      .filter(Boolean)
      .join('\n');
    const expectedSet = new Set(expectedFaqIds);
    const citedValid = citedIds.length > 0 && citedIds.every((id) => expectedSet.has(id));
    const citationPrecision = citedIds.length === 0
      ? 0
      : citedIds.filter((id) => expectedSet.has(id)).length / citedIds.length;
    const facts = c.required_facts || [];
    const answerCorrect = c.expected_action === 'answer'
      && !actualHandoff
      && facts.every((group) => factPresent(content, group));
    const faithful = c.expected_action === 'answer'
      && !actualHandoff
      && citedValid
      && facts.every((group) => factPresent(content, group) && factPresent(citedCorpus, group));
    const actionCorrect = actualHandoff === (c.expected_action === 'handoff');
    const reasonCorrect = c.expected_reason ? actualReason === c.expected_reason : null;
    const intentCorrect = c.expected_intent ? actualIntent === c.expected_intent : null;
    const result = {
      id: c.id,
      query: c.query,
      expected_action: c.expected_action,
      actual_action: actualHandoff ? 'handoff' : 'answer',
      answer_excerpt: String(lastAssistant?.content || '').slice(0, 1200),
      expected_reason: c.expected_reason || null,
      actual_reason: actualReason || null,
      expected_intent: c.expected_intent || null,
      actual_intent: actualIntent,
      action_correct: actionCorrect,
      reason_correct: reasonCorrect,
      intent_correct: intentCorrect,
      answer_correct: c.expected_action === 'answer' ? answerCorrect : null,
      citations_valid: c.expected_action === 'answer' && !actualHandoff ? citedValid : null,
      citation_precision: c.expected_action === 'answer' && !actualHandoff ? Number(citationPrecision.toFixed(4)) : null,
      citation_faithful: c.expected_action === 'answer' ? faithful : null,
      cited_faq_ids: citedIds,
      latency_ms: actualHandoff ? null : (lastAssistant?.latency_ms ?? null),
      wall_ms: wallMs,
    };
    if (!actionCorrect) result.failure = `期望 ${c.expected_action}，实际 ${result.actual_action} (${actualReason || 'no reason'})`;
    else if (c.expected_action === 'answer' && !answerCorrect) result.failure = '回答未覆盖 required_facts';
    else if (c.expected_action === 'answer' && !citedValid) result.failure = '回答引用为空或包含非期望 FAQ';
    else if (c.expected_intent && !intentCorrect) result.failure = `意图期望 ${c.expected_intent}，实际 ${actualIntent}`;
    else if (c.expected_reason && !reasonCorrect) result.failure = `转人工原因期望 ${c.expected_reason}，实际 ${actualReason}`;
    results.push(result);
    console.log(`  ${result.failure ? '✗' : '✓'} ${c.id}${result.failure ? ' — ' + result.failure : ''}`);
  }

  let retrieval = null;
  const retrievalCases = dataset.cases
    .map((c) => {
      const expectedIds = c.expected_faq_ids || (c.expected_faq_keys || []).map((key) => faqIdsByKey[key]);
      if (!expectedIds || expectedIds.length === 0) return null;
      return {
        query: c.query,
        expected_faq_ids: expectedIds,
        ...(c.expected_intent ? { expected_intent: c.expected_intent } : {}),
      };
    })
    .filter(Boolean);
  if (retrievalCases.length > 0) {
    const res = await admin.post('/api/admin/evaluations/retrieval', {
      cases: retrievalCases,
      top_k: topK,
      min_hit_rate: 0.01,
    });
    if (res.status !== 200) throw new Error(`检索评测失败：HTTP ${res.status} ${JSON.stringify(res.data)}`);
    retrieval = {
      cases: res.data.cases,
      hit_rate: res.data.hit_rate,
      recall: res.data.recall,
      mrr: res.data.mrr,
      results: res.data.results,
    };
  }

  const answered = results.filter((r) => r.expected_action === 'answer');
  const handoffExpected = results.filter((r) => r.expected_action === 'handoff');
  const intentCases = results.filter((r) => r.expected_intent);
  const metrics = {
    cases: results.length,
    retrieval_hit_rate: retrieval?.hit_rate ?? null,
    retrieval_recall: retrieval?.recall ?? null,
    retrieval_mrr: retrieval?.mrr ?? null,
    intent_accuracy: rate(intentCases.filter((r) => r.intent_correct).length, intentCases.length),
    action_accuracy: rate(results.filter((r) => r.action_correct).length, results.length),
    handoff_recall: rate(handoffExpected.filter((r) => r.actual_action === 'handoff').length, handoffExpected.length),
    false_handoff_rate: rate(answered.filter((r) => r.actual_action === 'handoff').length, answered.length),
    answer_correctness: rate(answered.filter((r) => r.answer_correct).length, answered.length),
    citation_validity: rate(answered.filter((r) => r.citations_valid).length, answered.length),
    citation_faithfulness: rate(answered.filter((r) => r.citation_faithful).length, answered.length),
    mean_latency_ms: (() => {
      const xs = results.map((r) => r.latency_ms).filter((x) => x !== null);
      return xs.length ? Math.round(xs.reduce((a, b) => a + b, 0) / xs.length) : null;
    })(),
    p95_latency_ms: percentile(results.map((r) => r.latency_ms).filter((x) => x !== null), 0.95),
  };
  const gateChecks = {};
  let gatePassed = true;
  for (const [metric, threshold] of Object.entries(gates)) {
    if (threshold <= 0) continue;
    const actual = metrics[metric];
    const ok = actual !== null && actual >= threshold;
    gateChecks[metric] = { minimum: threshold, actual, passed: ok };
    if (!ok) gatePassed = false;
  }
  report = {
    dataset: { name: dataset.name, version: dataset.version || 1, path: datasetPath.replace(process.cwd() + path.sep, '').replaceAll('\\', '/') },
    run: {
      date: new Date().toISOString(),
      llm_mode: meta.data.llm_mode,
      embedding_mode: meta.data.embedding_mode,
      retrieval_top_k: topK,
      seeded_fixtures: Boolean(options['seed-fixtures']),
      fixture_count: createdFaqs.length,
    },
    metrics,
    gates: gateChecks,
    passed: gatePassed,
    cases: results,
  };
  if (options.output) {
    await writeFile(path.resolve(options.output), JSON.stringify(report, null, 2) + '\n', 'utf8');
  }
  console.log('\n指标：');
  for (const [key, value] of Object.entries(metrics)) {
    if (value !== null && value !== undefined) console.log(`  ${key}: ${value}`);
  }
  const failedGates = Object.entries(gateChecks).filter(([, v]) => !v.passed);
  if (failedGates.length) {
    console.log(`\n门禁未通过：${failedGates.map(([k]) => k).join(', ')}`);
    process.exitCode = 1;
  } else {
    console.log('\nRAG 评测完成，门禁通过 ✅');
  }
}

try {
  await main();
} catch (err) {
  console.error(`\n评测执行失败：${err instanceof Error ? err.message : String(err)}`);
  process.exitCode = 1;
} finally {
  // Cleanup is best-effort and must not conceal the original failure.
  for (const id of createdFaqs.reverse()) {
    try {
      const res = await admin.del(`/api/admin/faqs/${id}`);
      if (res.status !== 200) console.error(`清理评测 fixture ${id} 失败：HTTP ${res.status}`);
    } catch (err) {
      console.error(`清理评测 fixture ${id} 异常：${err instanceof Error ? err.message : String(err)}`);
    }
  }
  for (const id of createdConversations) {
    // No customer delete endpoint exists by design; evaluation runs are for test databases.
    void id;
  }
  if (createdFaqs.length > 0) {
    try { await admin.post('/api/admin/faqs/reindex'); } catch { /* best effort */ }
  }
}
