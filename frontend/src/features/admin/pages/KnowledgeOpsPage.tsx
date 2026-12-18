import { useCallback, useEffect, useMemo, useState } from 'react';
import { ClipboardCheck, FileUp, FlaskConical, GitBranch, RefreshCw, RotateCcw } from 'lucide-react';
import { adminApi, ApiError } from '../api';
import type { FAQ, FAQRevision, ImportFAQResult } from '../types';
import type { Category } from '../../conversation';
import { useToast } from '../../../shared/providers/ToastContext';
import { formatDateTime } from '../../../shared/lib/format';
import { AdminPageHeader, EmptyState, LoadingBlock, SectionCard } from '../components/AdminUI';

type ImportMode = 'draft' | 'publish';

function parseCSV(text: string): string[][] {
  const rows: string[][] = [];
  let row: string[] = [];
  let cell = '';
  let quoted = false;
  const source = text.replace(/^\uFEFF/, '');
  for (let i = 0; i < source.length; i += 1) {
    const ch = source[i];
    if (ch === '"') {
      if (quoted && source[i + 1] === '"') {
        cell += '"';
        i += 1;
      } else {
        quoted = !quoted;
      }
    } else if (ch === ',' && !quoted) {
      row.push(cell);
      cell = '';
    } else if ((ch === '\n' || ch === '\r') && !quoted) {
      if (ch === '\r' && source[i + 1] === '\n') i += 1;
      row.push(cell);
      rows.push(row);
      row = [];
      cell = '';
    } else {
      cell += ch;
    }
  }
  if (cell !== '' || row.length > 0) {
    row.push(cell);
    rows.push(row);
  }
  return rows.filter((r) => r.some((c) => c.trim() !== ''));
}

function splitList(value: string): string[] {
  return value
    .split(/\||；|;/)
    .map((s) => s.trim())
    .filter(Boolean);
}

function csvToItems(csv: string) {
  const rows = parseCSV(csv);
  if (rows.length < 2) throw new Error('请提供表头和至少一行数据');
  const headers = rows[0].map((h) => h.trim().toLowerCase());
  const at = (name: string) => headers.indexOf(name);
  if (at('question') < 0 || at('answer') < 0) throw new Error('表头必须包含 question 和 answer');
  return rows.slice(1).map((r) => {
    const get = (name: string) => {
      const index = at(name);
      return index >= 0 ? (r[index] || '').trim() : '';
    };
    const category = get('category') || 'general';
    const activeRaw = get('is_active').toLowerCase();
    return {
      question: get('question'),
      answer: get('answer'),
      category: category as Category,
      keywords: splitList(get('keywords')),
      similar_questions: splitList(get('similar_questions')),
      is_active: !['false', '0', '否', '停用'].includes(activeRaw),
    };
  });
}

const SAMPLE_CSV = [
  'question,answer,category,keywords,similar_questions,is_active',
  '如何申请某项服务,请在服务页面填写申请信息并提交；通常会在 3 个工作日内收到处理结果。,guide,申请|办理,怎么申请|申请需要多久,true',
].join('\n');

export function KnowledgeOpsPage() {
  const toast = useToast();
  const [faqs, setFaqs] = useState<FAQ[]>([]);
  const [drafts, setDrafts] = useState<FAQRevision[]>([]);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState('');
  const [csv, setCsv] = useState(SAMPLE_CSV);
  const [mode, setMode] = useState<ImportMode>('draft');
  const [note, setNote] = useState('');
  const [importResult, setImportResult] = useState<ImportFAQResult | null>(null);
  const [versionFaqId, setVersionFaqId] = useState('');
  const [revisions, setRevisions] = useState<FAQRevision[]>([]);
  const [evalText, setEvalText] = useState('');
  const [evalResult, setEvalResult] = useState<Awaited<ReturnType<typeof adminApi.evaluateRetrieval>> | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [list, pending] = await Promise.all([adminApi.faqs(), adminApi.faqRevisions({ status: 'draft' })]);
      setFaqs(list.items || []);
      setDrafts(pending.items || []);
      setVersionFaqId((current) => current || list.items?.[0]?.id || '');
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '加载知识运营数据失败');
    } finally {
      setLoading(false);
    }
  }, [toast]);

  useEffect(() => {
    load();
  }, [load]);

  const loadRevisions = useCallback(async (faqId: string) => {
    if (!faqId) {
      setRevisions([]);
      return;
    }
    try {
      const res = await adminApi.faqRevisions({ faq_id: faqId });
      setRevisions(res.items || []);
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '加载版本记录失败');
    }
  }, [toast]);

  useEffect(() => {
    loadRevisions(versionFaqId);
  }, [versionFaqId, loadRevisions]);

  const selectedFaq = useMemo(() => faqs.find((f) => f.id === versionFaqId), [faqs, versionFaqId]);

  async function handleImport() {
    let items;
    try {
      items = csvToItems(csv);
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'CSV 格式不正确');
      return;
    }
    if (items.length === 0) {
      toast.error('没有可导入的数据行');
      return;
    }
    if (items.length > 500) {
      toast.error('单次最多导入 500 条，请拆分文件');
      return;
    }
    setBusy('import');
    try {
      const res = await adminApi.importFAQs({ items, mode, note });
      setImportResult(res);
      toast.success(mode === 'draft' ? `已生成 ${res.drafts} 条草稿，待发布后生效` : `已导入并发布 ${res.published} 条 FAQ`);
      await load();
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '批量导入失败');
    } finally {
      setBusy('');
    }
  }

  async function handlePublish(id: string) {
    setBusy(id);
    try {
      const res = await adminApi.publishRevision(id);
      toast.success(res.indexed ? `已发布版本 v${res.faq.version}` : res.warning || '已发布，向量索引将自动重试');
      await load();
      await loadRevisions(versionFaqId);
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '发布失败');
    } finally {
      setBusy('');
    }
  }

  async function handleRollback(version: number) {
    if (!selectedFaq) return;
    if (!window.confirm(`确认将「${selectedFaq.question}」回滚到版本 v${version}？当前版本会保留在历史中。`)) return;
    setBusy(`rollback-${version}`);
    try {
      const res = await adminApi.rollbackFAQ(selectedFaq.id, version);
      toast.success(res.indexed ? `已回滚，当前版本为 v${res.faq.version}` : res.warning || '已回滚，向量索引将自动重试');
      await load();
      await loadRevisions(selectedFaq.id);
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '回滚失败');
    } finally {
      setBusy('');
    }
  }

  function loadEvalTemplate() {
    const cases = faqs.slice(0, 5).map((f) => ({ query: f.question, expected_faq_ids: [f.id] }));
    setEvalText(JSON.stringify(cases, null, 2));
    setEvalResult(null);
  }

  async function handleEvaluate() {
    if (!evalText.trim()) {
      toast.error('请填写评测问题 JSON');
      return;
    }
    try {
      const cases = JSON.parse(evalText) as { query: string; expected_faq_ids: string[]; expected_intent?: string }[];
      if (!Array.isArray(cases)) throw new Error('应为 JSON 数组');
      setBusy('eval');
      const res = await adminApi.evaluateRetrieval({ cases, min_hit_rate: 0.8 });
      setEvalResult(res);
      toast.info(res.passed ? '评测通过基线' : '评测未达到 80% 命中率基线');
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '评测失败');
    } finally {
      setBusy('');
    }
  }

  return (
    <div className="space-y-5">
      <AdminPageHeader
        title="知识运营"
        actions={
          <button type="button" onClick={load} className="btn-outline btn-sm px-3 py-2" disabled={loading}>
            <RefreshCw className="h-3.5 w-3.5" />
            刷新
          </button>
        }
      />

      <div className="grid gap-5 xl:grid-cols-2">
        <SectionCard
          title={<span className="inline-flex items-center gap-2"><FileUp className="h-4 w-4" />批量导入 FAQ</span>}
          className="xl:col-span-2"
        >
          <div className="grid gap-4 lg:grid-cols-[1.2fr_0.8fr]">
            <div>
              <textarea
                value={csv}
                onChange={(e) => setCsv(e.target.value)}
                spellCheck={false}
                aria-label="FAQ CSV 内容"
                className="input min-h-[220px] w-full resize-y font-mono text-[11.5px] leading-relaxed"
              />
              <p className="mt-2 text-[11px] leading-relaxed text-ink-400">
                首行表头：question, answer, category, keywords, similar_questions, is_active。多个关键词或相似问法用 <code>|</code> 分隔；支持带引号的字段与字段内换行。单次最多 500 条。
              </p>
            </div>
            <div className="space-y-3">
              <div>
                <label className="mb-1.5 block text-[11px] font-semibold text-ink-400" htmlFor="import-mode">导入后处理</label>
                <select id="import-mode" className="input py-2" value={mode} onChange={(e) => setMode(e.target.value as ImportMode)}>
                  <option value="draft">保存为待发布草稿</option>
                  <option value="publish">导入后立即发布</option>
                </select>
              </div>
              <div>
                <label className="mb-1.5 block text-[11px] font-semibold text-ink-400" htmlFor="import-note">批次备注（可选）</label>
                <input id="import-note" className="input py-2" maxLength={200} value={note} onChange={(e) => setNote(e.target.value)} placeholder="例如：2026 年服务规则更新" />
              </div>
              <button type="button" className="btn-primary w-full justify-center" onClick={handleImport} disabled={busy === 'import'}>
                <ClipboardCheck className="h-4 w-4" />
                {busy === 'import' ? '正在校验并导入…' : '校验并导入'}
              </button>
              {importResult && (
                <div className="rounded-xl border border-sand-200 bg-sand-50 p-3 text-[11.5px] leading-relaxed text-ink-500">
                  <p>草稿 {importResult.drafts} 条 · 立即发布 {importResult.published} 条 · 匹配到已有 FAQ {importResult.updated} 条</p>
                  {importResult.errors.length > 0 && (
                    <ul className="mt-2 space-y-1 text-coral-600">
                      {importResult.errors.slice(0, 12).map((e) => (
                        <li key={`${e.row}-${e.message}`}>第 {e.row} 行：{e.message}</li>
                      ))}
                    </ul>
                  )}
                </div>
              )}
            </div>
          </div>
        </SectionCard>

        <SectionCard
          title={<span className="inline-flex items-center gap-2"><GitBranch className="h-4 w-4" />待发布草稿</span>}
          right={<span className="font-mono text-[11px] text-ink-400">{drafts.length} 条</span>}
        >
          {loading ? (
            <LoadingBlock label="加载草稿…" />
          ) : drafts.length === 0 ? (
            <EmptyState title="没有待发布草稿" />
          ) : (
            <div className="space-y-2.5">
              {drafts.map((d) => (
                <div key={d.id} className="rounded-xl border border-sand-200 p-3">
                  <div className="flex items-start gap-3">
                    <div className="min-w-0 flex-1">
                      <p className="text-[13px] font-semibold text-ink">{d.question}</p>
                      <p className="mt-1 line-clamp-2 text-[11.5px] leading-relaxed text-ink-400">{d.answer}</p>
                      <p className="mt-1.5 font-mono text-[10px] text-ink-300">
                        {d.faq_id ? `待更新 v${d.version}` : '新增 FAQ'} · {d.note || '无备注'} · {formatDateTime(d.created_at)}
                      </p>
                    </div>
                    <button type="button" className="btn-primary btn-sm shrink-0" onClick={() => handlePublish(d.id)} disabled={busy === d.id}>
                      {busy === d.id ? '发布中…' : '发布'}
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </SectionCard>

        <SectionCard
          title={<span className="inline-flex items-center gap-2"><RotateCcw className="h-4 w-4" />版本与回滚</span>}
        >
          <select className="input mb-3 py-2" value={versionFaqId} onChange={(e) => setVersionFaqId(e.target.value)} aria-label="选择 FAQ">
            {faqs.length === 0 && <option value="">暂无 FAQ</option>}
            {faqs.map((f) => (
              <option key={f.id} value={f.id}>{f.question} · v{f.version}</option>
            ))}
          </select>
          {selectedFaq && <p className="mb-2 text-[11px] text-ink-400">当前线上版本 v{selectedFaq.version}。回滚会生成一个新版本，不会删除任何历史。</p>}
          <div className="max-h-[300px] space-y-2 overflow-y-auto">
            {revisions.map((r) => (
              <div key={r.id} className="flex items-center gap-3 rounded-lg border border-sand-200/70 px-3 py-2">
                <div className="min-w-0 flex-1">
                  <p className="font-mono text-[11px] text-ink">{r.version ? `v${r.version}` : 'v-'} <span className="ml-1 text-ink-400">{r.status === 'published' ? '线上' : r.status === 'draft' ? '草稿' : '历史'}</span></p>
                  <p className="mt-0.5 truncate text-[10.5px] text-ink-400">{r.note || r.question} · {formatDateTime(r.created_at)}</p>
                </div>
                {selectedFaq && r.status !== 'draft' && r.version < selectedFaq.version && (
                  <button type="button" className="btn-outline btn-sm shrink-0" disabled={busy === `rollback-${r.version}`} onClick={() => handleRollback(r.version)}>
                    回滚
                  </button>
                )}
              </div>
            ))}
            {revisions.length === 0 && <p className="py-5 text-center text-[11.5px] text-ink-400">暂无版本记录</p>}
          </div>
        </SectionCard>

        <SectionCard
          title={<span className="inline-flex items-center gap-2"><FlaskConical className="h-4 w-4" />检索评测</span>}
          className="xl:col-span-2"
          right={<button type="button" className="btn-outline btn-sm" onClick={loadEvalTemplate} disabled={faqs.length === 0}>载入种子模板</button>}
        >
          <p className="mb-2 text-[11.5px] leading-relaxed text-ink-400">
            用真实用户问法替换模板中的问题，保留期望命中的 FAQ ID。结果为 Top-K 召回率、命中率与 MRR；请勿把种子问题自身当作真实评测的全部样本。
          </p>
          <textarea
            value={evalText}
            onChange={(e) => setEvalText(e.target.value)}
            spellCheck={false}
            aria-label="评测问题 JSON"
            placeholder='[{"query":"如何申请服务","expected_faq_ids":["FAQ_UUID"]}]'
            className="input min-h-[150px] w-full resize-y font-mono text-[11.5px] leading-relaxed"
          />
          <div className="mt-3 flex flex-wrap items-center gap-3">
            <button type="button" className="btn-primary btn-sm" onClick={handleEvaluate} disabled={busy === 'eval'}>
              {busy === 'eval' ? '评测中…' : '运行评测'}
            </button>
            {evalResult && (
              <p className="font-mono text-[11.5px] text-ink-500">
                {evalResult.cases} 个问题 · Hit@{evalResult.top_k} {(evalResult.hit_rate * 100).toFixed(1)}% · Recall {(evalResult.recall * 100).toFixed(1)}% · MRR {evalResult.mrr.toFixed(3)} ·{' '}
                <span className={evalResult.passed ? 'text-brand-600' : 'text-coral-600'}>{evalResult.passed ? '通过' : '未通过'}</span>
              </p>
            )}
          </div>
          {evalResult && (
            <div className="mt-3 space-y-1.5">
              {evalResult.results.map((r, i) => (
                <div key={`${r.query}-${i}`} className="flex items-center gap-2 rounded-lg border border-sand-200/70 px-2.5 py-1.5 text-[11px]">
                  <span className={`font-mono ${r.hit ? 'text-brand-600' : 'text-coral-600'}`}>{r.hit ? 'HIT' : 'MISS'}</span>
                  <span className="min-w-0 flex-1 truncate text-ink-500">{r.query}</span>
                  <span className="shrink-0 font-mono text-ink-400">RR {r.reciprocal_rank.toFixed(2)}</span>
                </div>
              ))}
            </div>
          )}
        </SectionCard>
      </div>
    </div>
  );
}
