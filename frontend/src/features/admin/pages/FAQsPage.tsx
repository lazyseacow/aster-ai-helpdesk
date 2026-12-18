import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  BookOpen,
  Database,
  Pencil,
  Plus,
  RefreshCw,
  Search,
  Tag,
  Trash2,
  X,
} from 'lucide-react';
import { adminApi, ApiError } from '../api';
import type { FAQ, FAQInput } from '../types';
import type { Category } from '../../conversation';
import { formatDateTime } from '../../../shared/lib/format';
import { CATEGORY_LIST, CATEGORY_META } from '../../conversation';
import { CategoryBadge } from '../../conversation';
import { ConfirmModal, Modal, Spinner } from '../../../shared/ui/Modal';
import { useToast } from '../../../shared/providers/ToastContext';
import {
  AdminPageHeader,
  EmptyState,
  ErrorState,
  LoadingBlock,
} from '../components/AdminUI';

interface FormState {
  question: string;
  answer: string;
  category: Category;
  keywords: string;
  similar: string;
  isActive: boolean;
  sourceUrl: string;
  validUntil: string;
}

const EMPTY_FORM: FormState = {
  question: '',
  answer: '',
  category: 'general',
  keywords: '',
  similar: '',
  isActive: true,
  sourceUrl: '',
  validUntil: '',
};

function toDateTimeLocal(value?: string | null): string {
  if (!value) return '';
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return '';
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

function plainPreview(text: string): string {
  return (text || '')
    .replace(/\r/g, '')
    .split('\n')
    .map((line) => line.replace(/^\s*(?:[-*•]|\d+[.)、])\s*/, '').replace(/\*\*|`/g, '').trim())
    .filter(Boolean)
    .join(' · ');
}

function parseList(raw: string): string[] {  const seen = new Set<string>();
  const out: string[] = [];
  raw
    .split(/[,，\n]/)
    .map((s) => s.trim())
    .filter(Boolean)
    .forEach((s) => {
      if (!seen.has(s)) {
        seen.add(s);
        out.push(s);
      }
    });
  return out;
}

function Toggle({
  checked,
  onChange,
  disabled = false,
  label,
}: {
  checked: boolean;
  onChange: () => void;
  disabled?: boolean;
  label: string;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={onChange}
      className={`relative inline-flex h-5 w-9 shrink-0 items-center rounded-full transition-colors disabled:opacity-50 ${
        checked ? 'bg-brand-500' : 'bg-sand-300'
      }`}
    >
      <span
        className={`inline-block h-3.5 w-3.5 transform rounded-full bg-white shadow-sm transition-transform ${
          checked ? 'translate-x-[18px]' : 'translate-x-[3px]'
        }`}
      />
    </button>
  );
}

export function FAQsPage() {
  const toast = useToast();
  const [faqs, setFaqs] = useState<FAQ[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [search, setSearch] = useState('');
  const [category, setCategory] = useState<'all' | Category>('all');

  const [reindexing, setReindexing] = useState(false);
  const [refreshing, setRefreshing] = useState(false);

  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<FAQ | null>(null);
  const [form, setForm] = useState<FormState>(EMPTY_FORM);
  const [formError, setFormError] = useState('');
  const [saving, setSaving] = useState(false);

  const [deleteTarget, setDeleteTarget] = useState<FAQ | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [togglingId, setTogglingId] = useState<string | null>(null);

  const load = useCallback(async (silent = false) => {
    if (silent) setRefreshing(true);
    else setLoading(true);
    setError('');
    try {
      const res = await adminApi.faqs();
      setFaqs(res.items || []);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '加载 FAQ 列表失败');
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const counts = useMemo(() => {
    const base: Record<string, number> = { all: faqs.length };
    const options = Array.from(new Set([...CATEGORY_LIST, ...faqs.map((f) => f.category)]));
    options.forEach((c) => {
      base[c] = faqs.filter((f) => f.category === c).length;
    });
    return base;
  }, [faqs]);

  const categoryOptions = useMemo(
    () => Array.from(new Set([...CATEGORY_LIST, ...faqs.map((f) => f.category), form.category])),
    [faqs, form.category],
  );

  const filtered = useMemo(() => {
    const kw = search.trim().toLowerCase();
    return faqs.filter((f) => {
      if (category !== 'all' && f.category !== category) return false;
      if (!kw) return true;
      return (
        f.question.toLowerCase().includes(kw) ||
        f.answer.toLowerCase().includes(kw) ||
        f.keywords.some((k) => k.toLowerCase().includes(kw)) ||
        f.similar_questions.some((s) => s.toLowerCase().includes(kw))
      );
    });
  }, [faqs, category, search]);

  function openCreate() {
    setEditing(null);
    setForm(EMPTY_FORM);
    setFormError('');
    setModalOpen(true);
  }

  function openEdit(faq: FAQ) {
    setEditing(faq);
    setForm({
      question: faq.question,
      answer: faq.answer,
      category: (faq.category as Category) || 'general',
      keywords: (faq.keywords || []).join('，'),
      similar: (faq.similar_questions || []).join('\n'),
      isActive: faq.is_active,
      sourceUrl: faq.source_url || '',
      validUntil: toDateTimeLocal(faq.valid_until),
    });
    setFormError('');
    setModalOpen(true);
  }

  function closeModal() {
    if (saving) return;
    setModalOpen(false);
  }

  function buildInput(state: FormState): FAQInput {
    return {
      question: state.question.trim(),
      answer: state.answer.trim(),
      category: state.category,
      keywords: parseList(state.keywords),
      similar_questions: parseList(state.similar),
      is_active: state.isActive,
      source_url: state.sourceUrl.trim(),
      valid_until: state.validUntil ? new Date(state.validUntil).toISOString() : null,
    };
  }

  async function handleSave() {
    const input = buildInput(form);
    if (input.question.length < 4) {
      setFormError('问题描述至少需要 4 个字符');
      return;
    }
    if (!input.answer) {
      setFormError('请填写标准答案');
      return;
    }
    setFormError('');
    setSaving(true);
    try {
      const res = editing ? await adminApi.updateFAQ(editing.id, input) : await adminApi.createFAQ(input);
      if (res.indexed) {
        toast.success(editing ? 'FAQ 已更新并同步至向量索引' : 'FAQ 已创建并同步至向量索引');
      } else {
        toast.warning(res.warning || 'FAQ 已保存，但向量索引同步失败，请稍后点击「重建索引」');
      }
      setModalOpen(false);
      await load(true);
    } catch (err) {
      setFormError(err instanceof ApiError ? err.message : '保存失败，请稍后重试');
    } finally {
      setSaving(false);
    }
  }

  async function handleToggleActive(faq: FAQ) {
    setTogglingId(faq.id);
    try {
      const input: FAQInput = {
        question: faq.question,
        answer: faq.answer,
        category: (faq.category as Category) || 'general',
        keywords: faq.keywords || [],
        similar_questions: faq.similar_questions || [],
        is_active: !faq.is_active,
        source_url: faq.source_url || '',
        valid_until: faq.valid_until || null,
      };
      const res = await adminApi.updateFAQ(faq.id, input);
      setFaqs((list) => list.map((f) => (f.id === faq.id ? res.faq : f)));
      toast.success(
        res.faq.is_expired
          ? '该 FAQ 已启用，但有效期已过，仍不会参与检索'
          : res.faq.is_active
            ? '已启用该 FAQ，参与语义检索'
            : '已停用该 FAQ，不再参与检索',
      );
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '更新状态失败');
    } finally {
      setTogglingId(null);
    }
  }

  async function handleDelete() {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      const res = await adminApi.deleteFAQ(deleteTarget.id);
      if (res.indexed) {
        toast.success('FAQ 已删除，并已从向量索引中移除');
      } else {
        toast.warning(res.warning || 'FAQ 已删除，但向量索引移除失败，请稍后重建索引');
      }
      setDeleteTarget(null);
      await load(true);
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '删除失败，请稍后重试');
    } finally {
      setDeleting(false);
    }
  }

  async function handleReindex() {
    setReindexing(true);
    try {
      const res = await adminApi.reindex();
      toast.success(res.message || `已重建 ${res.indexed} 条 FAQ 向量索引`);
      await load(true);
    } catch (err) {
      toast.error(err instanceof ApiError ? err.message : '重建索引失败');
    } finally {
      setReindexing(false);
    }
  }

  return (
    <div className="space-y-5">
      <AdminPageHeader
        title="FAQ 知识库"
        actions={
          <>
            <button onClick={handleReindex} className="btn-outline btn-sm px-3 py-2" disabled={reindexing || loading}>
              {reindexing ? <Spinner className="h-3.5 w-3.5" /> : <Database className="h-3.5 w-3.5" />}
              {reindexing ? '正在重建…' : '重建向量索引'}
            </button>
            <button onClick={openCreate} className="btn-primary btn-sm px-3.5 py-2">
              <Plus className="h-4 w-4" />
              新增 FAQ
            </button>
          </>
        }
      />

      {/* Toolbar */}
      <div className="card p-4 sm:p-5">
        <div className="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
          <div className="flex flex-wrap items-center gap-1.5">
            <button
              onClick={() => setCategory('all')}
              className={`rounded-full px-3 py-1.5 text-xs font-bold transition ${
                category === 'all' ? 'bg-ink text-white shadow-sm' : 'bg-sand-100 text-ink-500 hover:bg-sand-200'
              }`}
            >
              全部 <span className="font-num ml-0.5 opacity-70">{counts.all}</span>
            </button>
            {categoryOptions.map((c) => {
              const meta = CATEGORY_META[c] || { color: '#6F837E', label: c };
              const active = category === c;
              return (
                <button
                  key={c}
                  onClick={() => setCategory(c)}
                  className={`inline-flex items-center gap-1.5 rounded-full px-3 py-1.5 text-xs font-bold transition ${
                    active ? 'bg-ink text-white shadow-sm' : 'bg-sand-100 text-ink-500 hover:bg-sand-200'
                  }`}
                >
                  <span className="h-1.5 w-1.5 rounded-full" style={{ backgroundColor: meta.color }} />
                  {meta.label}
                  <span className="font-num opacity-70">{counts[c] || 0}</span>
                </button>
              );
            })}
          </div>
          <div className="flex items-center gap-2">
            <div className="relative flex-1 lg:w-[260px]">
              <Search className="pointer-events-none absolute left-3.5 top-1/2 h-4 w-4 -translate-y-1/2 text-ink-300" />
              <input
                className="input py-2 pl-10 pr-9 text-[13px]"
                placeholder="搜索问题、答案或关键词…"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                aria-label="搜索 FAQ"
              />
              {search && (
                <button
                  onClick={() => setSearch('')}
                  className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded-lg p-1 text-ink-300 transition hover:bg-sand-100 hover:text-ink"
                  aria-label="清空搜索"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              )}
            </div>
            <button
              onClick={() => load(true)}
              className="btn-outline btn-sm shrink-0 px-2.5 py-2"
              disabled={loading || refreshing}
              aria-label="刷新列表"
            >
              {refreshing ? <Spinner className="h-3.5 w-3.5" /> : <RefreshCw className="h-3.5 w-3.5" />}
            </button>
          </div>
        </div>
      </div>

      {/* List */}
      <div className="card overflow-hidden">
        {loading && faqs.length === 0 ? (
          <LoadingBlock label="正在加载知识库…" />
        ) : error && faqs.length === 0 ? (
          <ErrorState message={error} onRetry={() => load()} />
        ) : filtered.length === 0 ? (
          <EmptyState
            icon={BookOpen}
            title={faqs.length === 0 ? '知识库还没有 FAQ' : '没有匹配的 FAQ'}
            action={
              faqs.length === 0 ? (
                <button onClick={openCreate} className="btn-primary btn-sm">
                  <Plus className="h-4 w-4" />
                  新增 FAQ
                </button>
              ) : (
                <button
                  onClick={() => {
                    setSearch('');
                    setCategory('all');
                  }}
                  className="btn-outline btn-sm"
                >
                  清空筛选
                </button>
              )
            }
          />
        ) : (
          <div className={`divide-y divide-sand-200/70 ${loading ? 'opacity-60' : ''}`}>
            {filtered.map((faq) => (
              <div key={faq.id} className="group px-5 py-4 transition hover:bg-sand-50/60">
                  <div className="flex items-start gap-3">
                    <div className="min-w-0 flex-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <CategoryBadge category={faq.category as Category} size="sm" />
                        <span
                          className={`chip px-2 py-0.5 text-[10px] ${
                            faq.is_expired
                              ? 'bg-coral-50 text-coral-600'
                              : faq.is_active
                                ? 'bg-brand-50 text-brand-700'
                                : 'bg-sand-100 text-ink-400'
                          }`}
                        >
                          <span
                            className={`h-1.5 w-1.5 rounded-full ${
                              faq.is_expired ? 'bg-coral-500' : faq.is_active ? 'bg-brand-500' : 'bg-ink-300'
                            }`}
                          />
                          {faq.is_expired ? '已过期' : faq.is_active ? '已启用' : '已停用'}
                        </span>
                        <span className="font-mono text-[10px] font-semibold text-ink-300">
                          #{faq.id.replace(/-/g, '').slice(0, 6).toUpperCase()}
                        </span>
                        <span className="text-[10px] font-medium text-ink-300">
                          更新于 {formatDateTime(faq.updated_at)}
                        </span>
                        {faq.valid_until && (
                          <span className={`text-[10px] font-medium ${faq.is_expired ? 'text-coral-500' : 'text-ink-300'}`}>
                            有效期至 {formatDateTime(faq.valid_until)}
                          </span>
                        )}
                        {faq.source_url && (
                          <a
                            href={faq.source_url}
                            target="_blank"
                            rel="noreferrer noopener"
                            className="text-[10px] font-semibold text-brand-600 hover:underline"
                          >
                            查看来源
                          </a>
                        )}
                      </div>
                      <button
                        onClick={() => openEdit(faq)}
                        className="mt-2 block text-left text-[14.5px] font-extrabold leading-snug tracking-tight text-ink transition hover:text-brand-700"
                      >
                        {faq.question}
                      </button>
                      <p className="mt-1.5 line-clamp-2 whitespace-pre-wrap text-[12.5px] leading-relaxed text-ink-500">
                        {plainPreview(faq.answer)}
                      </p>
                      {(faq.keywords.length > 0 || faq.similar_questions.length > 0) && (
                        <div className="mt-2.5 flex flex-wrap items-center gap-1.5">
                          {faq.keywords.slice(0, 6).map((k) => (
                            <span
                              key={k}
                              className="inline-flex items-center gap-1 rounded-lg border border-sand-200 bg-paper px-2 py-0.5 text-[10.5px] font-semibold text-ink-500"
                            >
                              <Tag className="h-2.5 w-2.5 text-ink-300" />
                              {k}
                            </span>
                          ))}
                          {faq.keywords.length > 6 && (
                            <span className="text-[10.5px] font-semibold text-ink-300">+{faq.keywords.length - 6}</span>
                          )}
                          {faq.similar_questions.length > 0 && (
                            <span className="text-[10.5px] font-semibold text-ink-400">
                              相似问法 {faq.similar_questions.length} 条
                            </span>
                          )}
                        </div>
                      )}
                    </div>

                    <div className="flex shrink-0 items-center gap-1.5">
                      <div className="mr-1 hidden items-center gap-2 sm:flex">
                        <span className="text-[10px] font-bold text-ink-400">
                          {faq.is_expired ? '已过期' : faq.is_active ? '检索中' : '已停用'}
                        </span>
                        <Toggle
                          checked={faq.is_active}
                          onChange={() => handleToggleActive(faq)}
                          disabled={togglingId === faq.id}
                          label={faq.is_active ? '停用 FAQ' : '启用 FAQ'}
                        />
                      </div>
                      <button
                        onClick={() => openEdit(faq)}
                        className="rounded-lg p-2 text-ink-400 transition hover:bg-brand-50 hover:text-brand-600"
                        title="编辑"
                        aria-label="编辑 FAQ"
                      >
                        <Pencil className="h-4 w-4" />
                      </button>
                      <button
                        onClick={() => setDeleteTarget(faq)}
                        className="rounded-lg p-2 text-ink-400 transition hover:bg-coral-50 hover:text-coral-600"
                        title="删除"
                        aria-label="删除 FAQ"
                      >
                        <Trash2 className="h-4 w-4" />
                      </button>
                    </div>
                  </div>
                </div>
            ))}
          </div>
        )}
      </div>

      {/* Create / Edit modal */}
      <Modal
        open={modalOpen}
        onClose={closeModal}
        size="lg"
        title={editing ? '编辑 FAQ' : '新增 FAQ'}
        footer={
          <>
            <button className="btn-outline" onClick={closeModal} disabled={saving}>
              取消
            </button>
            <button className="btn-primary" onClick={handleSave} disabled={saving}>
              {saving && <Spinner />}
              {saving ? '正在保存并同步索引…' : editing ? '保存修改' : '创建并同步索引'}
            </button>
          </>
        }
      >
        <div className="space-y-4">
          <div>
            <label className="label" htmlFor="faq-question">
              标准问题
            </label>
            <input
              id="faq-question"
              className="input"
              placeholder="例如：如何申请某项服务？"
              value={form.question}
              onChange={(e) => setForm((f) => ({ ...f, question: e.target.value }))}
              maxLength={200}
            />
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="faq-category">
                业务分类
              </label>
              <select
                id="faq-category"
                className="input"
                value={form.category}
                onChange={(e) => setForm((f) => ({ ...f, category: e.target.value as Category }))}
              >
                {categoryOptions.map((c) => (
                  <option key={c} value={c}>
                    {CATEGORY_META[c]?.label || c}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="label" htmlFor="faq-keywords">
                关键词（逗号分隔）
              </label>
              <input
                id="faq-keywords"
                className="input"
                placeholder="申请，办理流程，服务时间"
                value={form.keywords}
                onChange={(e) => setForm((f) => ({ ...f, keywords: e.target.value }))}
              />
            </div>
          </div>

          <div>
            <label className="label" htmlFor="faq-similar">
              相似问法（每行一条，可选）
            </label>
            <textarea
              id="faq-similar"
              className="input min-h-[84px] resize-y leading-relaxed"
              placeholder={'怎么申请？\n办理需要多久？'}
              value={form.similar}
              onChange={(e) => setForm((f) => ({ ...f, similar: e.target.value }))}
            />
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="faq-source-url">
                知识来源 URL（可选）
              </label>
              <input
                id="faq-source-url"
                type="url"
                className="input"
                placeholder="https://example.com/policy/refund"
                value={form.sourceUrl}
                onChange={(e) => setForm((f) => ({ ...f, sourceUrl: e.target.value }))}
                maxLength={500}
              />
            </div>
            <div>
              <label className="label" htmlFor="faq-valid-until">
                有效期至（本地时间，留空长期有效）
              </label>
              <input
                id="faq-valid-until"
                type="datetime-local"
                className="input"
                value={form.validUntil}
                onChange={(e) => setForm((f) => ({ ...f, validUntil: e.target.value }))}
              />
            </div>
          </div>
          <p className="-mt-1 text-[11px] leading-relaxed text-ink-400">
            来源仅作审计记录，不会抓取网页内容。FAQ 到期后会立即从检索和检索评测候选中排除，需编辑延长有效期或清空有效期。
          </p>

          <div>
            <label className="label" htmlFor="faq-answer">
              标准答案
            </label>
            <textarea
              id="faq-answer"
              className="input min-h-[168px] resize-y leading-relaxed"
              placeholder={'支持 Markdown 子集：**加粗**、`行内代码`、无序/有序列表。\n\n例如：\n提交申请后，通常会在 **3 个工作日** 内收到处理结果。'}
              value={form.answer}
              onChange={(e) => setForm((f) => ({ ...f, answer: e.target.value }))}
              maxLength={4000}
            />
          </div>

          <div className="flex items-center justify-between gap-4 rounded-2xl border border-sand-200 bg-sand-50/70 px-4 py-3">
            <p className="text-xs font-bold text-ink">启用该 FAQ</p>
            <Toggle
              checked={form.isActive}
              onChange={() => setForm((f) => ({ ...f, isActive: !f.isActive }))}
              label="启用该 FAQ"
            />
          </div>

          {formError && (
            <div className="rounded-xl border border-coral-200 bg-coral-50 px-3.5 py-2.5 text-xs font-semibold leading-relaxed text-coral-600">
              {formError}
            </div>
          )}
        </div>
      </Modal>

      <ConfirmModal
        open={!!deleteTarget}
        onClose={() => {
          if (!deleting) setDeleteTarget(null);
        }}
        onConfirm={handleDelete}
        title="删除这条 FAQ？"
        message={
          <>
            删除后将同时从向量索引中移除，依赖该知识的回答将不再命中。
            {deleteTarget && (
              <span className="mt-2 block rounded-xl bg-sand-50 px-3 py-2 text-xs font-semibold text-ink-500">
                {deleteTarget.question}
              </span>
            )}
          </>
        }
        confirmLabel="确认删除"
        danger
        loading={deleting}
      />
    </div>
  );
}
